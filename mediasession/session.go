package mediasession

// Status is the playback state reported to the operating system.
type Status int

const (
	StatusStopped Status = iota
	StatusPlaying
	StatusPaused
)

// Snapshot is the now-playing state published to the OS.
type Snapshot struct {
	Title   string
	Artist  string
	ArtPath string
	Status  Status
	CanSkip bool
}

// Commands receives transport actions from the OS.
type Commands interface {
	MediaPlay()
	MediaPause()
	MediaPlayPause()
	MediaStop()
	MediaNext()
	MediaPrevious()
}
