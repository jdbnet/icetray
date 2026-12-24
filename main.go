package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"

	"github.com/jdbnet/icetray/assets"
	"github.com/jdbnet/icetray/config"
	"github.com/jdbnet/icetray/logger"
	"github.com/jdbnet/icetray/player"
	"github.com/jdbnet/icetray/startup"
	"github.com/jdbnet/icetray/stream"
)

// started guards against main running twice in one process.
var started atomic.Bool

func main() {
	// On Android, Wails calls main again whenever the activity is recreated.
	// The app is still running then, and starting it twice panics.
	if !started.CompareAndSwap(false, true) {
		return
	}

	streamURL := flag.String("stream", "", "Stream URL to play directly in terminal mode")
	station := flag.String("station", "", "Saved station to play in terminal mode, by name or --list number")
	list := flag.Bool("list", false, "List saved stations and exit")
	volume := flag.Int("volume", -1, "Terminal mode volume, 0-100 (default: the saved volume)")
	flag.Parse()

	// Get or create config directory
	configDir, err := getConfigDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get config directory: %v\n", err)
		os.Exit(1)
	}

	// Initialize logger
	if err := logger.Init(configDir); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	defer logger.Close()

	// Terminal modes
	if *list || *station != "" || *streamURL != "" {
		cfg, err := loadLibrary(configDir)
		if err != nil {
			logger.LogError("Failed to load config", err)
			cfg = nil
		}
		url, name := *streamURL, *streamURL
		if *list || *station != "" {
			if cfg == nil {
				fmt.Fprintln(os.Stderr, "Could not load the station library.")
				os.Exit(1)
			}
			if *list {
				printStations(cfg)
				return
			}
			s, ok := findStation(cfg.GetStreams(), *station)
			if !ok {
				fmt.Fprintf(os.Stderr, "No saved station %q. Use --list to see them.\n", *station)
				os.Exit(1)
			}
			url, name = s.URL, s.Name
		}
		logger.Log("Running in terminal mode, playing stream: " + url)
		playInTerminal(cfg, url, name, *volume)
		return
	}

	// If running on Linux, check and install if running from non-target path
	checkAndInstallLinux()

	logger.Log("IceTray starting up")

	// Load configuration
	cfg, err := loadLibrary(configDir)
	if err != nil {
		logger.LogFatal("Failed to load config", err)
	}

	logger.Log("Config loaded successfully")

	// Initialize player
	player := player.NewPlayer()
	defer player.Close()

	// Initialize stream supervisor
	supervisor := stream.NewSupervisor(player)
	defer supervisor.Stop()

	// Initialize startup manager
	startupMgr := startup.New()

	// Apply launch on login setting from config
	if cfg.GetLaunchOnLogin() {
		if err := startupMgr.Enable(); err != nil {
			logger.LogError("Failed to enable launch on login", err)
		}
	}

	// Autoplay runs from App.startup once the UI is ready.
	// Initialize and run system tray (or block if headless)
	runHeaded(cfg, player, supervisor, startupMgr)

	logger.Log("IceTray shutting down")
}

// loadLibrary loads the config, giving a brand new one the demo station.
func loadLibrary(configDir string) (*config.Config, error) {
	cfg, err := config.LoadConfig(configDir)
	if err != nil {
		return nil, err
	}
	if err := cfg.SeedDemoStation(assets.DemoStation); err != nil {
		logger.LogError("Failed to add the demo station", err)
	}
	return cfg, nil
}

// getConfigDir returns the IceTray config directory, creating it if necessary.
func getConfigDir() (string, error) {
	configDir, err := platformConfigDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return "", err
	}
	return configDir, nil
}

// checkAndInstallLinux checks if the application is running from the target local bin directory.
// If not, it copies itself there, installs the desktop entry and icon, launches the installed binary, and exits.
func checkAndInstallLinux() {
	if runtime.GOOS != "linux" {
		return
	}

	execPath, err := os.Executable()
	if err != nil {
		return
	}
	execPath, err = filepath.Abs(execPath)
	if err != nil {
		return
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		return
	}

	targetDir := filepath.Join(homeDir, ".local", "bin")
	targetPath := filepath.Join(targetDir, "icetray")

	// If the current executable is already the installed one, do nothing
	if execPath == targetPath {
		return
	}

	logger.Log("Running from temporary location. Installing to " + targetPath)
	fmt.Printf("Installing IceTray to %s...\n", targetPath)

	// Create directories
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		logger.LogError("Failed to create bin directory", err)
		return
	}

	iconDir := filepath.Join(homeDir, ".local", "share", "icons")
	if err := os.MkdirAll(iconDir, 0755); err != nil {
		logger.LogError("Failed to create icons directory", err)
		return
	}

	appDir := filepath.Join(homeDir, ".local", "share", "applications")
	if err := os.MkdirAll(appDir, 0755); err != nil {
		logger.LogError("Failed to create applications directory", err)
		return
	}

	// Remove old binary if it exists to avoid "text file busy" error
	os.Remove(targetPath)

	// Copy binary
	srcFile, err := os.Open(execPath)
	if err != nil {
		logger.LogError("Failed to open source binary", err)
		return
	}
	defer srcFile.Close()

	destFile, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		logger.LogError("Failed to open destination binary", err)
		return
	}
	defer destFile.Close()

	if _, err := io.Copy(destFile, srcFile); err != nil {
		logger.LogError("Failed to copy binary", err)
		return
	}
	destFile.Close()

	// Write icon
	iconPath := filepath.Join(iconDir, "icetray.png")
	if err := os.WriteFile(iconPath, assets.Icon, 0644); err != nil {
		logger.LogError("Failed to write icon", err)
		return
	}

	// Write desktop entry
	desktopContent := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=IceTray
Comment=Internet Radio Player
Exec=%s
Icon=%s
Terminal=false
Categories=AudioVideo;Audio;Player;
`, targetPath, iconPath)

	desktopPath := filepath.Join(appDir, "icetray.desktop")
	if err := os.WriteFile(desktopPath, []byte(desktopContent), 0644); err != nil {
		logger.LogError("Failed to write desktop entry", err)
		return
	}

	// Run update-desktop-database if available
	if path, err := exec.LookPath("update-desktop-database"); err == nil {
		exec.Command(path, appDir).Run()
	}

	logger.Log("Installation successful. Launching target binary: " + targetPath)
	fmt.Println("IceTray installed successfully! Launching...")

	// Launch the newly installed binary
	cmd := exec.Command(targetPath)
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.Stdin = nil
	if err := cmd.Start(); err != nil {
		logger.LogError("Failed to start installed binary", err)
		return
	}

	// Exit the current process
	os.Exit(0)
}
