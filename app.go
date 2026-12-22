//go:build !headless

package main

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jdbnet/icetray/config"
	"github.com/jdbnet/icetray/exportbundle"
	"github.com/jdbnet/icetray/history"
	"github.com/jdbnet/icetray/images"
	"github.com/jdbnet/icetray/logger"
	"github.com/jdbnet/icetray/mediasession"
	"github.com/jdbnet/icetray/metadata"
	"github.com/jdbnet/icetray/player"
	"github.com/jdbnet/icetray/startup"
	"github.com/jdbnet/icetray/stream"
)

// StreamView is a stream exposed to the frontend.
type StreamView struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	Group     string `json:"group,omitempty"`
	Image     string `json:"image,omitempty"`
	ImageData string `json:"imageData,omitempty"`
}

// PlaybackState describes current playback.
type PlaybackState struct {
	Playing  bool   `json:"playing"`
	Paused   bool   `json:"paused"`
	Loading  bool   `json:"loading"`
	StreamID string `json:"streamId"`
	Volume   int    `json:"volume"`
	Error    string `json:"error,omitempty"`
}

// SettingsView exposes app settings to the frontend.
type SettingsView struct {
	Autoplay         bool   `json:"autoplay"`
	LaunchOnLogin    bool   `json:"launchOnLogin"`
	LaunchMinimized  bool   `json:"launchMinimized"`
	Volume           int    `json:"volume"`
	CrossfadeSeconds int    `json:"crossfadeSeconds"`
	Desktop          bool   `json:"desktop"`
	Version          string `json:"version"`
}

// App is the Wails application binding layer.
type App struct {
	wails  *application.App
	window application.Window

	cfg        *config.Config
	player     *player.Player
	supervisor *stream.Supervisor
	startupMgr startup.StartupManager

	playbackMu   sync.Mutex
	metaMu       sync.Mutex
	metaGen      uint64
	shellMu      sync.Mutex
	shellRefresh func()
	publishedID  atomic.Value
	metaCancel   context.CancelFunc
	nowPlaying   metadata.NowPlaying
	currentID    string
	// liveURL, inline and problem describe the connection now playing (metaMu).
	liveURL string
	inline  stream.Info
	problem string
	history *history.Store

	sleepMu     sync.Mutex
	sleepTimer  *time.Timer
	sleepGen    uint64
	sleepEndsAt int64
	// androidPlayback is the local play/pause/loading state when Android uses ExoPlayer
	// instead of the beep/oto engine.
	androidPlayback androidLocalPlayback
}

// androidLocalPlayback tracks ExoPlayer intent on Android. Desktop leaves it zero.
type androidLocalPlayback struct {
	running bool
	paused  bool
	loading bool
}

// NewApp creates the Wails app bindings.
func NewApp(cfg *config.Config, p *player.Player, sup *stream.Supervisor, sm startup.StartupManager) *App {
	a := &App{
		cfg:        cfg,
		player:     p,
		supervisor: sup,
		startupMgr: sm,
		history:    history.Open(filepath.Dir(cfg.ImagesDir())),
	}
	sup.SetListeners(a.onStationInfo, a.onStationStatus)
	p.SetTitleListener(a.onStreamTitle)
	p.AddStateChangeListener(a.emitPlaybackState)
	a.applyCrossfadeFromConfig()
	return a
}

func (a *App) applyCrossfadeFromConfig() {
	player.SetCrossfadeDuration(time.Duration(a.cfg.GetCrossfadeSeconds()) * time.Second)
}

func (a *App) setWindow(window application.Window) {
	a.window = window
	if window != nil {
		mediasession.SetWindowHandle(uintptr(window.NativeWindow()))
	}
}

func (a *App) publishMediaSession() {
	if a.window != nil {
		mediasession.SetWindowHandle(uintptr(a.window.NativeWindow()))
	}
	state := a.GetPlaybackState()
	status := mediasession.StatusStopped
	if state.Playing || state.Loading {
		status = mediasession.StatusPlaying
	} else if state.Paused {
		status = mediasession.StatusPaused
	}
	artist := a.sessionStationName()
	title := a.GetNowPlaying().Title
	if title == "" {
		title = artist
	}
	mediasession.Update(mediasession.Snapshot{
		Title:   title,
		Artist:  artist,
		ArtPath: a.sessionArtworkPath(),
		Status:  status,
		CanSkip: len(a.cfg.GetStreams()) > 0,
	})
}

// ServiceStartup initialises Wails runtime access and optional autoplay.
func (a *App) ServiceStartup(_ context.Context, _ application.ServiceOptions) error {
	a.wails = application.Get()
	bindAndroidApp(a)
	mediasession.Open(a)

	if a.cfg.GetAutoplay() {
		go func() {
			time.Sleep(500 * time.Millisecond)
			a.playbackMu.Lock()
			defer a.playbackMu.Unlock()
			// Android Auto may already have handed over a station.
			if a.currentID != "" {
				return
			}
			if err := a.playLastStreamLocked(); err != nil {
				logger.LogError("Autoplay failed", err)
			}
			a.emitPlaybackState()
		}()
	} else if a.player.IsRunning() {
		a.currentID = a.cfg.GetLastStreamID()
		if a.currentID != "" {
			if s, ok := a.cfg.GetStreamByID(a.currentID); ok {
				a.startMetadataPoller(s.URL)
			}
		}
	}
	a.emitPlaybackState()
	return nil
}

// ServiceShutdown stops playback on application exit.
func (a *App) ServiceShutdown() error {
	a.Shutdown()
	return nil
}

func (a *App) emitPlaybackState() {
	a.publishedID.Store(a.currentID)
	if a.wails == nil {
		return
	}
	state := a.GetPlaybackState()
	a.wails.Event.Emit("playback:state", state)
	pushAndroidSession(a, state, a.nowPlaying)
	a.refreshShell()
	a.publishMediaSession()
}

func (a *App) emitNowPlaying() {
	np := a.GetNowPlaying()
	if a.wails == nil {
		return
	}
	a.wails.Event.Emit("nowplaying:update", np)
	a.recordHistory(np)
	a.refreshShell()
	pushAndroidSession(a, a.GetPlaybackState(), np)
	a.publishMediaSession()
}

func (a *App) emitStreamsChanged() {
	if a.wails == nil {
		return
	}
	a.wails.Event.Emit("streams:changed", nil)
	a.refreshShell()
	a.publishMediaSession()
}

// SetShellRefresh registers a callback for tray menu rebuilds.
func (a *App) SetShellRefresh(fn func()) {
	a.shellMu.Lock()
	a.shellRefresh = fn
	a.shellMu.Unlock()
}

func (a *App) refreshShell() {
	a.shellMu.Lock()
	fn := a.shellRefresh
	a.shellMu.Unlock()
	if fn != nil {
		fn()
	}
}

// CurrentStreamID returns the station selected for playback, including while paused.
func (a *App) CurrentStreamID() string {
	id, _ := a.publishedID.Load().(string)
	return id
}

// PlayStreamID starts a station from the system tray.
func (a *App) PlayStreamID(id string) {
	_ = a.PlayStream(id)
}

// GetStreams returns all saved streams with optional embedded image data.
func (a *App) GetStreams() []StreamView {
	streams := a.cfg.GetStreams()
	out := make([]StreamView, 0, len(streams))
	for _, s := range streams {
		view := StreamView{
			ID:    s.ID,
			Name:  s.Name,
			URL:   s.URL,
			Image: s.Image,
			Group: s.Group,
		}
		if s.Image != "" {
			path := images.ImagePath(a.cfg.ImagesDir(), s.Image)
			if data, err := os.ReadFile(path); err == nil {
				view.ImageData = "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
			}
		}
		out = append(out, view)
	}
	return out
}

// AddStream creates a new stream.
func (a *App) AddStream(name, url, group string) (StreamView, error) {
	name = strings.TrimSpace(name)
	url = strings.TrimSpace(url)
	group = strings.TrimSpace(group)
	if name == "" || url == "" {
		return StreamView{}, errInvalidInput("name and URL are required")
	}
	url, err := resolveStreamURL(url)
	if err != nil {
		return StreamView{}, err
	}
	s, err := a.cfg.AddStream(name, url, group)
	if err != nil {
		return StreamView{}, err
	}
	a.emitStreamsChanged()
	return StreamView{ID: s.ID, Name: s.Name, URL: s.URL, Group: s.Group}, nil
}

// StreamTestView is the result of testing a stream URL from the add/edit dialog.
type StreamTestView struct {
	OK          bool   `json:"ok"`
	Name        string `json:"name,omitempty"`
	ContentType string `json:"contentType,omitempty"`
	Bitrate     string `json:"bitrate,omitempty"`
	Genre       string `json:"genre,omitempty"`
	Error       string `json:"error,omitempty"`
}

// UpdateStream updates a stream's name, URL and group.
func (a *App) UpdateStream(id, name, url, group string) error {
	name = strings.TrimSpace(name)
	url = strings.TrimSpace(url)
	if name == "" || url == "" {
		return errInvalidInput("name and URL are required")
	}
	url, err := resolveStreamURL(url)
	if err != nil {
		return err
	}
	if err := a.cfg.UpdateStream(id, name, url, strings.TrimSpace(group)); err != nil {
		return err
	}
	a.emitStreamsChanged()
	return nil
}

// ReorderStreams saves a new stream list order.
func (a *App) ReorderStreams(ids []string) error {
	if err := a.cfg.ReorderStreams(ids); err != nil {
		return err
	}
	a.emitStreamsChanged()
	return nil
}

// RemoveStream deletes a stream and its artwork.
func (a *App) RemoveStream(id string) error {
	removed, err := a.cfg.RemoveStreamByID(id)
	if err != nil {
		return err
	}
	images.DeleteStreamImage(a.cfg.ImagesDir(), removed.Image)
	a.emitStreamsChanged()
	a.emitPlaybackState()
	return nil
}

// PickStreamImage opens a file dialog and saves artwork for a stream.
func (a *App) PickStreamImage(streamID string) (StreamView, error) {
	if a.wails == nil {
		return StreamView{}, errInvalidInput("application not ready")
	}
	path, err := a.wails.Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
		Title:          "Choose stream artwork",
		CanChooseFiles: true,
		Filters: []application.FileFilter{
			{DisplayName: "Images", Pattern: "*.png;*.jpg;*.jpeg;*.webp"},
		},
	}).PromptForSingleSelection()
	if err != nil {
		return StreamView{}, err
	}
	if path == "" {
		return StreamView{}, errDialogCancelled
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return StreamView{}, err
	}

	filename, err := images.SaveStreamImage(a.cfg.ImagesDir(), streamID, data)
	if err != nil {
		return StreamView{}, err
	}
	if err := a.cfg.SetStreamImage(streamID, filename); err != nil {
		return StreamView{}, err
	}

	a.emitStreamsChanged()
	s, ok := a.cfg.GetStreamByID(streamID)
	if !ok {
		return StreamView{}, errInvalidInput("stream not found")
	}
	view := StreamView{ID: s.ID, Name: s.Name, URL: s.URL, Group: s.Group, Image: s.Image}
	saved, err := os.ReadFile(images.ImagePath(a.cfg.ImagesDir(), filename))
	if err == nil {
		view.ImageData = "data:image/png;base64," + base64.StdEncoding.EncodeToString(saved)
	}
	return view, nil
}

// ImportStreamsResult reports how many streams were added from a bundle.
type ImportStreamsResult struct {
	Imported int `json:"imported"`
}

// ExportStreams writes streams, artwork, and portable settings to a zip file.
func (a *App) ExportStreams() error {
	if a.wails == nil {
		return errInvalidInput("application not ready")
	}
	if runtime.GOOS == "android" {
		return a.exportStreamsAndroid()
	}
	path, err := a.wails.Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
		Title:    "Export streams",
		Filename: "icetray-streams.zip",
		Filters: []application.FileFilter{
			{DisplayName: "IceTray backup", Pattern: "*.zip"},
		},
	}).PromptForSingleSelection()
	if err != nil {
		return err
	}
	if path == "" {
		return errDialogCancelled
	}
	if !strings.HasSuffix(strings.ToLower(path), ".zip") {
		path += ".zip"
	}

	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	data := a.cfg.SnapshotForExport()
	if err := exportbundle.Write(file, data, a.cfg.ImagesDir()); err != nil {
		return err
	}
	return file.Close()
}

func (a *App) exportStreamsAndroid() error {
	dir := filepath.Join(filepath.Dir(a.cfg.ImagesDir()), "exports")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, "icetray-streams.zip")
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	writeErr := exportbundle.Write(file, a.cfg.SnapshotForExport(), a.cfg.ImagesDir())
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return shareAndroidFile(path)
}

// ImportStreams loads streams from an IceTray zip backup.
func (a *App) ImportStreams(replace bool) (ImportStreamsResult, error) {
	if a.wails == nil {
		return ImportStreamsResult{}, errInvalidInput("application not ready")
	}
	path, err := a.wails.Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
		Title:          "Import streams",
		CanChooseFiles: true,
		Filters: []application.FileFilter{
			{DisplayName: "IceTray backup", Pattern: "*.zip"},
		},
	}).PromptForSingleSelection()
	if err != nil {
		return ImportStreamsResult{}, err
	}
	if path == "" {
		return ImportStreamsResult{}, errDialogCancelled
	}

	bundle, err := exportbundle.Read(path)
	if err != nil {
		return ImportStreamsResult{}, errInvalidInput(err.Error())
	}

	a.playbackMu.Lock()
	a.stopPlaybackLocked()
	a.currentID = ""
	a.setNowPlaying(metadata.NowPlaying{})
	a.playbackMu.Unlock()

	count, err := a.cfg.ApplyBundle(bundle, replace)
	if err != nil {
		return ImportStreamsResult{}, err
	}

	a.emitNowPlaying()
	a.emitStreamsChanged()
	a.emitPlaybackState()
	return ImportStreamsResult{Imported: count}, nil
}

// PlayStream starts playback for a stream by ID.
func (a *App) PlayStream(id string) error {
	a.playbackMu.Lock()
	defer a.playbackMu.Unlock()
	return a.playStreamLocked(id)
}

func (a *App) stopPlaybackLocked() {
	a.stopMetadataPoller()
	a.player.Stop()
	a.supervisor.Stop()
}

func (a *App) playStreamLocked(id string) error {
	s, ok := a.cfg.GetStreamByID(id)
	if !ok {
		return errInvalidInput("stream not found")
	}

	if a.outputPlayingLocked() && a.currentID == id {
		return nil
	}

	if runtime.GOOS == "android" {
		return a.playStreamAndroidLocked(s, id)
	}

	if a.supervisor.IsRunning() && a.player.IsRunning() && a.currentID != "" {
		_ = a.cfg.SetLastStreamID(id)
		a.currentID = id
		a.startMetadataPoller(s.URL)
		a.supervisor.SwitchStream(s.URL)
		a.emitPlaybackState()
		return nil
	}

	a.stopPlaybackLocked()

	if err := a.player.Play(s.URL); err != nil {
		return err
	}
	_ = a.cfg.SetLastStreamID(id)
	a.currentID = id
	a.startMetadataPoller(s.URL)
	a.supervisor.Start(s.URL)
	a.player.SetVolume(a.playbackVolume())
	a.emitPlaybackState()
	return nil
}

// Pause pauses playback.
func (a *App) Pause() error {
	a.playbackMu.Lock()
	defer a.playbackMu.Unlock()

	if runtime.GOOS == "android" {
		if !a.androidPlayback.running || a.androidPlayback.paused {
			return nil
		}
		a.androidPlayback.paused = true
		a.emitPlaybackState()
		return nil
	}

	if !a.player.IsRunning() || a.player.IsPaused() {
		return nil
	}
	// Disconnect, so that resuming rejoins the broadcast live.
	if err := a.player.Pause(); err != nil {
		return err
	}
	a.supervisor.Stop()
	a.player.ClearSource()
	a.emitPlaybackState()
	return nil
}

// Resume resumes playback.
func (a *App) Resume() error {
	a.playbackMu.Lock()
	defer a.playbackMu.Unlock()

	if runtime.GOOS == "android" {
		if !a.androidPlayback.running || !a.androidPlayback.paused {
			return nil
		}
		a.androidPlayback.paused = false
		a.emitPlaybackState()
		return nil
	}

	if !a.player.IsPaused() {
		return nil
	}
	s, ok := a.cfg.GetStreamByID(a.currentID)
	if !ok {
		return nil
	}
	if err := a.player.Resume(); err != nil {
		return err
	}
	a.supervisor.Start(s.URL)
	a.emitPlaybackState()
	return nil
}

// NextStream plays the next station in library order, wrapping at the end.
func (a *App) NextStream() error {
	a.playbackMu.Lock()
	defer a.playbackMu.Unlock()
	return a.stepStreamLocked(1)
}

// PreviousStream plays the previous station in library order, wrapping at the start.
func (a *App) PreviousStream() error {
	a.playbackMu.Lock()
	defer a.playbackMu.Unlock()
	return a.stepStreamLocked(-1)
}

func (a *App) stepStreamLocked(delta int) error {
	streams := a.cfg.GetStreams()
	ids := make([]string, len(streams))
	for i, s := range streams {
		ids[i] = s.ID
	}
	id := adjacentStreamID(ids, a.currentID, delta)
	if id == "" {
		return nil
	}
	return a.playStreamLocked(id)
}

// MediaPlay starts or resumes playback for OS media controls.
func (a *App) MediaPlay() { a.TrayPlay() }

// MediaPause pauses playback for OS media controls.
func (a *App) MediaPause() { a.TrayPause() }

// MediaPlayPause toggles playback for OS media controls.
func (a *App) MediaPlayPause() {
	state := a.GetPlaybackState()
	if state.Playing || state.Loading {
		a.TrayPause()
		return
	}
	a.TrayPlay()
}

// MediaStop stops playback for OS media controls.
func (a *App) MediaStop() { a.TrayStop() }

// MediaNext skips to the next station.
func (a *App) MediaNext() { _ = a.NextStream() }

// MediaPrevious skips to the previous station.
func (a *App) MediaPrevious() { _ = a.PreviousStream() }

// Stop stops playback.
func (a *App) Stop() error {
	a.playbackMu.Lock()
	defer a.playbackMu.Unlock()

	a.SetSleepTimer(0)
	a.stopPlaybackLocked()
	a.androidPlayback = androidLocalPlayback{}
	a.currentID = ""
	a.setNowPlaying(metadata.NowPlaying{})
	a.emitNowPlaying()
	a.emitPlaybackState()
	return nil
}

// GetPlaybackState returns current playback state.
func (a *App) GetPlaybackState() PlaybackState {
	if runtime.GOOS == "android" {
		ap := a.androidPlayback
		return PlaybackState{
			Playing:  ap.running && !ap.paused && !ap.loading,
			Paused:   ap.running && ap.paused,
			Loading:  ap.running && !ap.paused && ap.loading,
			StreamID: a.currentID,
			Volume:   a.cfg.GetVolume(),
			Error:    a.playbackProblem(),
		}
	}
	return PlaybackState{
		Playing:  a.player.IsPlaying(),
		Paused:   a.player.IsRunning() && a.player.IsPaused(),
		Loading:  a.player.IsBuffering(),
		StreamID: a.currentID,
		Volume:   a.cfg.GetVolume(),
		Error:    a.playbackProblem(),
	}
}

func (a *App) outputPlayingLocked() bool {
	if runtime.GOOS == "android" {
		return a.androidPlayback.running && !a.androidPlayback.paused
	}
	return a.player.IsPlaying()
}

func (a *App) playStreamAndroidLocked(s config.Stream, id string) error {
	switching := a.androidPlayback.running && a.currentID != "" && a.currentID != id
	a.stopMetadataPoller()
	a.androidPlayback.running = true
	a.androidPlayback.paused = false
	if !switching {
		a.androidPlayback.loading = true
	}
	_ = a.cfg.SetLastStreamID(id)
	a.currentID = id
	a.startMetadataPoller(s.URL)
	a.emitPlaybackState()
	return nil
}

// markAndroidPlaybackProblem shows ExoPlayer reconnecting.
func (a *App) markAndroidPlaybackProblem(url, problem string) {
	a.playbackMu.Lock()
	if a.androidPlayback.running && !a.androidPlayback.paused {
		a.androidPlayback.loading = true
	}
	a.playbackMu.Unlock()
	a.onStationStatus(url, problem)
}

// markAndroidPlaybackReady clears the loading flag once ExoPlayer is producing audio.
func (a *App) markAndroidPlaybackReady() {
	a.playbackMu.Lock()
	if !a.androidPlayback.running || !a.androidPlayback.loading {
		a.playbackMu.Unlock()
		return
	}
	a.androidPlayback.loading = false
	a.playbackMu.Unlock()
	a.metaMu.Lock()
	a.problem = ""
	a.metaMu.Unlock()
	a.emitPlaybackState()
}

// SetVolume sets volume 0-100. Android uses the device volume only.
func (a *App) SetVolume(vol int) error {
	if runtime.GOOS == "android" {
		return nil
	}
	if err := a.cfg.SetVolume(vol); err != nil {
		return err
	}
	if err := a.player.SetVolume(vol); err != nil {
		return err
	}
	a.emitPlaybackState()
	return nil
}

func (a *App) playbackVolume() int {
	if runtime.GOOS == "android" {
		return 100
	}
	return a.cfg.GetVolume()
}

// GetSettings returns app settings.
func (a *App) GetSettings() SettingsView {
	return SettingsView{
		Autoplay:         a.cfg.GetAutoplay(),
		LaunchOnLogin:    a.cfg.GetLaunchOnLogin(),
		LaunchMinimized:  a.cfg.GetLaunchMinimized(),
		Volume:           a.cfg.GetVolume(),
		CrossfadeSeconds: a.cfg.GetCrossfadeSeconds(),
		Desktop:          runtime.GOOS != "android",
		Version:          appVersion(),
	}
}

// SetAutoplay toggles autoplay on startup.
func (a *App) SetAutoplay(enabled bool) error {
	return a.cfg.SetAutoplay(enabled)
}

// SetLaunchOnLogin toggles launch on login.
func (a *App) SetLaunchOnLogin(enabled bool) error {
	if enabled {
		if err := a.startupMgr.Enable(); err != nil {
			return err
		}
	} else {
		if err := a.startupMgr.Disable(); err != nil {
			return err
		}
	}
	return a.cfg.SetLaunchOnLogin(enabled)
}

// SetLaunchMinimized toggles whether the player window starts hidden (desktop tray only).
func (a *App) SetLaunchMinimized(enabled bool) error {
	return a.cfg.SetLaunchMinimized(enabled)
}

// SetCrossfadeSeconds sets stream crossfade duration (0–8 seconds).
func (a *App) SetCrossfadeSeconds(seconds int) error {
	if err := a.cfg.SetCrossfadeSeconds(seconds); err != nil {
		return err
	}
	a.applyCrossfadeFromConfig()
	return nil
}

// GetNowPlaying returns the latest metadata snapshot.
func (a *App) GetNowPlaying() metadata.NowPlaying {
	a.metaMu.Lock()
	defer a.metaMu.Unlock()
	np := a.nowPlaying
	// The stream's own title matches what is audible; the server stats lag behind.
	if a.inline.Title != "" {
		np.Title = a.inline.Title
	}
	if np.Station == "" {
		np.Station = a.inline.Station
	}
	if np.Genre == "" {
		np.Genre = a.inline.Genre
	}
	np.Generation = a.metaGen
	return np
}

func (a *App) setNowPlaying(np metadata.NowPlaying) {
	a.metaMu.Lock()
	a.nowPlaying = np
	a.inline = stream.Info{}
	a.liveURL, a.problem = "", ""
	a.metaMu.Unlock()
}

// ShowPlayer shows and focuses the main window.
func (a *App) ShowPlayer() {
	if a.window == nil {
		return
	}
	a.window.Show()
	a.window.UnMinimise()
	a.window.Focus()
}

// QuitApp exits the application.
func (a *App) QuitApp() {
	if a.wails == nil {
		return
	}
	a.wails.Quit()
}

func (a *App) startMetadataPoller(streamURL string) {
	a.stopMetadataPoller()
	a.metaMu.Lock()
	a.metaGen++
	gen := a.metaGen
	a.nowPlaying = metadata.NowPlaying{}
	a.inline = stream.Info{}
	a.liveURL, a.problem = streamURL, ""
	a.metaMu.Unlock()
	a.emitNowPlaying()

	ctx, cancel := context.WithCancel(context.Background())
	a.metaCancel = cancel

	go func() {
		p := metadata.NewPoller(10*time.Second, func(np metadata.NowPlaying) {
			a.metaMu.Lock()
			if gen != a.metaGen {
				a.metaMu.Unlock()
				return
			}
			a.nowPlaying = np
			a.metaMu.Unlock()
			a.emitNowPlaying()
		})
		p.Run(ctx, streamURL)
	}()
}

func (a *App) stopMetadataPoller() {
	if a.metaCancel != nil {
		a.metaCancel()
		a.metaCancel = nil
	}
	a.metaMu.Lock()
	a.metaGen++
	a.metaMu.Unlock()
}

type invalidInputError string

var errDialogCancelled = errors.New("dialog cancelled")

func (e invalidInputError) Error() string { return string(e) }

func errInvalidInput(msg string) error {
	return invalidInputError(msg)
}

// PlayLastStream plays the last selected stream if any.
func (a *App) PlayLastStream() error {
	a.playbackMu.Lock()
	defer a.playbackMu.Unlock()
	return a.playLastStreamLocked()
}

func (a *App) playLastStreamLocked() error {
	id := a.cfg.GetLastStreamID()
	if id != "" {
		return a.playStreamLocked(id)
	}
	url := a.cfg.GetLastStream()
	if url == "" {
		return nil
	}
	for _, s := range a.cfg.GetStreams() {
		if s.URL == url {
			return a.playStreamLocked(s.ID)
		}
	}
	return nil
}

// TrayPlay handles play from the system tray.
func (a *App) TrayPlay() {
	state := a.GetPlaybackState()
	if state.Paused {
		_ = a.Resume()
		return
	}
	if state.Playing {
		return
	}

	id := a.cfg.GetLastStreamID()
	if id == "" {
		url := a.cfg.GetLastStream()
		for _, s := range a.cfg.GetStreams() {
			if s.URL == url {
				id = s.ID
				break
			}
		}
	}
	if id != "" {
		_ = a.PlayStream(id)
	}
}

// TrayPause handles pause from the system tray.
func (a *App) TrayPause() {
	_ = a.Pause()
}

// TrayStop handles stop from the system tray.
func (a *App) TrayStop() {
	_ = a.Stop()
}

// Shutdown cleans up on application exit.
func (a *App) Shutdown() {
	a.playbackMu.Lock()
	a.stopPlaybackLocked()
	a.playbackMu.Unlock()
	a.SetSleepTimer(0)
	mediasession.Close()
	clearAndroidSession()
	logger.Log("Application shutdown")
}

// GetImagePath returns the filesystem path for a stream image (for tray/debug).
func (a *App) GetImagePath(filename string) string {
	return filepath.Join(a.cfg.ImagesDir(), filename)
}

func (a *App) sessionArtworkPath() string {
	if a.currentID == "" {
		return ""
	}
	s, ok := a.cfg.GetStreamByID(a.currentID)
	if !ok || s.Image == "" {
		return ""
	}
	return images.ImagePath(a.cfg.ImagesDir(), s.Image)
}

func (a *App) sessionStationName() string {
	if a.currentID == "" {
		return "IceTray"
	}
	s, ok := a.cfg.GetStreamByID(a.currentID)
	if !ok {
		return "IceTray"
	}
	return s.Name
}
