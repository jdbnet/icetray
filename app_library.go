//go:build !headless

package main

import (
	"context"
	"errors"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jdbnet/icetray/history"
	"github.com/jdbnet/icetray/metadata"
	"github.com/jdbnet/icetray/stream"
)

// ImportPlaylist adds the streams listed in an .m3u or .pls file the user picks.
func (a *App) ImportPlaylist() (ImportStreamsResult, error) {
	if a.wails == nil {
		return ImportStreamsResult{}, errInvalidInput("application not ready")
	}
	path, err := a.wails.Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
		Title:          "Import playlist",
		CanChooseFiles: true,
		Filters: []application.FileFilter{
			{DisplayName: "Playlists", Pattern: "*.m3u;*.m3u8;*.pls"},
		},
	}).PromptForSingleSelection()
	if err != nil {
		return ImportStreamsResult{}, err
	}
	if path == "" {
		return ImportStreamsResult{}, errDialogCancelled
	}
	info, err := os.Stat(path)
	if err != nil {
		return ImportStreamsResult{}, err
	}
	if info.Size() > 256*1024 {
		return ImportStreamsResult{}, errInvalidInput("that file is too large to be a playlist")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ImportStreamsResult{}, err
	}
	entries, err := stream.ParsePlaylist(data)
	if err != nil {
		return ImportStreamsResult{}, errInvalidInput(err.Error())
	}

	known := map[string]bool{}
	for _, s := range a.cfg.GetStreams() {
		known[s.URL] = true
	}
	added := 0
	for _, entry := range entries {
		if known[entry.URL] {
			continue
		}
		known[entry.URL] = true
		name := strings.TrimSpace(entry.Name)
		if name == "" {
			name = entry.URL
		}
		if _, err := a.cfg.AddStream(name, entry.URL, ""); err != nil {
			return ImportStreamsResult{Imported: added}, err
		}
		added++
	}
	a.emitStreamsChanged()
	return ImportStreamsResult{Imported: added}, nil
}

// resolveStreamURL swaps a pasted playlist link for the first stream it lists.
func resolveStreamURL(url string) (string, error) {
	if !stream.IsPlaylistURL(url) {
		return url, nil
	}
	entries, err := stream.ResolvePlaylist(context.Background(), url)
	if err != nil {
		return "", errInvalidInput(err.Error())
	}
	return entries[0].URL, nil
}

// TestStream checks a stream URL and returns connection details or an error message.
func (a *App) TestStream(rawURL string) StreamTestView {
	url, err := resolveStreamURL(strings.TrimSpace(rawURL))
	if err != nil {
		return StreamTestView{Error: err.Error()}
	}
	info, err := stream.Probe(context.Background(), url)
	if errors.Is(err, stream.ErrPlaylist) {
		var entries []stream.PlaylistEntry
		if entries, err = stream.ResolvePlaylist(context.Background(), url); err == nil {
			info, err = stream.Probe(context.Background(), entries[0].URL)
		}
	}
	if err != nil {
		return StreamTestView{Error: err.Error()}
	}
	// Android plays through ExoPlayer, which handles more codecs.
	if info.Unsupported != "" && runtime.GOOS != "android" {
		return StreamTestView{Error: info.Unsupported + " streams cannot be played on this device"}
	}
	return StreamTestView{
		OK:          true,
		Name:        info.Name,
		ContentType: info.ContentType,
		Bitrate:     info.Bitrate,
		Genre:       info.Genre,
	}
}

// GetHistory returns recently heard tracks, newest first.
func (a *App) GetHistory() []history.Entry {
	return a.history.List()
}

// ClearHistory empties the track history.
func (a *App) ClearHistory() error {
	if err := a.history.Clear(); err != nil {
		return err
	}
	a.emit("history:changed", nil)
	return nil
}

// SetSleepTimer stops playback after the given minutes. Zero cancels the timer.
// It returns when playback will stop, in Unix milliseconds.
func (a *App) SetSleepTimer(minutes int) int64 {
	a.sleepMu.Lock()
	if a.sleepTimer != nil {
		a.sleepTimer.Stop()
		a.sleepTimer = nil
	}
	a.sleepGen++
	gen := a.sleepGen
	a.sleepEndsAt = 0
	if minutes > 0 {
		wait := time.Duration(min(minutes, 24*60)) * time.Minute
		a.sleepEndsAt = time.Now().Add(wait).UnixMilli()
		a.sleepTimer = time.AfterFunc(wait, func() {
			a.sleepMu.Lock()
			current := gen == a.sleepGen
			a.sleepMu.Unlock()
			if current {
				_ = a.Stop()
			}
		})
	}
	endsAt := a.sleepEndsAt
	a.sleepMu.Unlock()
	a.emit("sleeptimer:update", endsAt)
	return endsAt
}

// GetSleepTimer returns when playback will stop, or zero.
func (a *App) GetSleepTimer() int64 {
	a.sleepMu.Lock()
	defer a.sleepMu.Unlock()
	return a.sleepEndsAt
}

func (a *App) emit(name string, data any) {
	if a.wails != nil {
		a.wails.Event.Emit(name, data)
	}
}

// onStationInfo records what the playing stream says about itself.
func (a *App) onStationInfo(url string, info stream.Info) {
	a.metaMu.Lock()
	if url != a.liveURL || info == a.inline {
		a.metaMu.Unlock()
		return
	}
	a.inline = info
	a.metaMu.Unlock()
	a.emitNowPlaying()
}

// onStreamTitle takes a title read from inside the audio, such as Ogg comments.
func (a *App) onStreamTitle(title string) {
	a.metaMu.Lock()
	a.inline.Title = title
	a.metaMu.Unlock()
	a.emitNowPlaying()
}

// onStationStatus records a connection problem. An empty string clears it.
func (a *App) onStationStatus(url, problem string) {
	a.metaMu.Lock()
	if url != a.liveURL || problem == a.problem {
		a.metaMu.Unlock()
		return
	}
	a.problem = problem
	a.metaMu.Unlock()
	a.emitPlaybackState()
}

func (a *App) playbackProblem() string {
	a.metaMu.Lock()
	defer a.metaMu.Unlock()
	return a.problem
}

// NowPlayingTitle is the current track, for the tray menu.
func (a *App) NowPlayingTitle() string {
	return a.GetNowPlaying().Title
}

func (a *App) recordHistory(np metadata.NowPlaying) {
	id := a.CurrentStreamID()
	if np.Title == "" || id == "" {
		return
	}
	s, ok := a.cfg.GetStreamByID(id)
	if !ok {
		return
	}
	if added, _ := a.history.Add(np.Title, s.Name, id); added {
		a.emit("history:changed", nil)
	}
}
