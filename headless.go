package main

import (
	"fmt"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"

	"github.com/jdbnet/icetray/config"
	"github.com/jdbnet/icetray/logger"
	"github.com/jdbnet/icetray/player"
	"github.com/jdbnet/icetray/stream"
)

// printStations lists the saved library for --list.
func printStations(cfg *config.Config) {
	streams := cfg.GetStreams()
	if len(streams) == 0 {
		fmt.Println("No saved stations.")
		return
	}
	for i, s := range streams {
		fmt.Printf("%3d  %s  (%s)\n", i+1, s.Name, s.URL)
	}
}

// findStation matches a saved station by name or by its number in --list.
func findStation(streams []config.Stream, query string) (config.Stream, bool) {
	for i, s := range streams {
		if strings.EqualFold(s.Name, query) || fmt.Sprint(i+1) == query {
			return s, true
		}
	}
	return config.Stream{}, false
}

// playInTerminal plays one stream until interrupted. A volume below zero keeps the saved one.
func playInTerminal(cfg *config.Config, streamURL, name string, volume int) {
	p := player.NewPlayer()
	defer p.Close()

	if volume < 0 {
		volume = 100
		if cfg != nil {
			volume = cfg.GetVolume()
		}
	}
	p.SetVolume(volume)

	supervisor := stream.NewSupervisor(p)
	defer supervisor.Stop()

	var mu sync.Mutex
	var lastTitle, lastProblem string
	printTitle := func(title string) {
		mu.Lock()
		defer mu.Unlock()
		if title != "" && title != lastTitle {
			lastTitle = title
			fmt.Println("Now playing: " + title)
		}
	}
	supervisor.SetListeners(
		func(_ string, info stream.Info) { printTitle(info.Title) },
		func(_, problem string) {
			mu.Lock()
			defer mu.Unlock()
			if problem != lastProblem {
				lastProblem = problem
				if problem != "" {
					fmt.Println(problem)
				}
			}
		},
	)
	p.SetTitleListener(printTitle)

	if err := p.Play(streamURL); err != nil {
		logger.LogFatal("Failed to start stream", err)
	}
	fmt.Printf("Playing %s\nPress Ctrl+C to stop...\n", name)
	supervisor.Start(streamURL)

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan
	fmt.Println("\nStopping playback...")
}
