package player

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/gopxl/beep/v2"
)

const (
	playbackAheadDuration = 350 * time.Millisecond
	playbackReadyDuration = 200 * time.Millisecond
	playbackReadyTimeout  = 3 * time.Second
)

type playbackBuffer interface {
	waitReady(min int, timeout time.Duration, cancel <-chan struct{})
	stopFill()
}

// aheadStreamer decodes into a PCM queue on a background goroutine so the
// audio device is never fed silence just because a decode or network read is slow.
type aheadStreamer struct {
	src    beep.Streamer
	mu     sync.Mutex
	cond   *sync.Cond
	buf    [][2]float64
	ahead  int
	closed bool
	eof    bool

	// starveCount increments when Stream blocks waiting for fill (diagnostics).
	starveCount atomic.Uint64
}

func newAheadStreamer(src beep.Streamer, ahead int) *aheadStreamer {
	if ahead < 1 {
		ahead = 1
	}
	a := &aheadStreamer{
		src:   src,
		ahead: ahead,
		buf:   make([][2]float64, 0, ahead),
	}
	a.cond = sync.NewCond(&a.mu)
	go a.fill()
	return a
}

func (a *aheadStreamer) fill() {
	tmp := make([][2]float64, 4096)
	for {
		a.mu.Lock()
		for len(a.buf) >= a.ahead && !a.closed {
			a.cond.Wait()
		}
		closed := a.closed
		a.mu.Unlock()
		if closed {
			return
		}

		n, ok := a.src.Stream(tmp)
		if n == 0 && ok {
			time.Sleep(2 * time.Millisecond)
		}
		a.mu.Lock()
		if n > 0 {
			a.buf = append(a.buf, tmp[:n]...)
		}
		if !ok {
			a.eof = true
			a.cond.Broadcast()
			a.mu.Unlock()
			return
		}
		a.cond.Broadcast()
		a.mu.Unlock()
	}
}

func (a *aheadStreamer) Stream(samples [][2]float64) (int, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for len(a.buf) == 0 && !a.eof && !a.closed {
		a.starveCount.Add(1)
		a.cond.Wait()
	}
	if len(a.buf) == 0 {
		return 0, false
	}
	n := copy(samples, a.buf)
	a.buf = a.buf[n:]
	a.cond.Signal()
	return n, true
}

// TryStream returns buffered PCM without blocking. ok is false only when the stream has ended.
func (a *aheadStreamer) TryStream(samples [][2]float64) (int, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.buf) == 0 {
		if a.eof || a.closed {
			return 0, false
		}
		return 0, true
	}
	n := copy(samples, a.buf)
	a.buf = a.buf[n:]
	a.cond.Signal()
	return n, true
}

func (a *aheadStreamer) Err() error {
	return a.src.Err()
}

func (a *aheadStreamer) stopFill() {
	a.mu.Lock()
	a.closed = true
	a.cond.Broadcast()
	a.mu.Unlock()
}

func (a *aheadStreamer) flush() {
	a.mu.Lock()
	a.buf = a.buf[:0]
	a.cond.Broadcast()
	a.mu.Unlock()
}

func (a *aheadStreamer) takeStarveCount() uint64 {
	return a.starveCount.Swap(0)
}

func (a *aheadStreamer) waitReady(min int, timeout time.Duration, cancel <-chan struct{}) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		select {
		case <-cancel:
			return
		default:
		}
		a.mu.Lock()
		ready := len(a.buf) >= min || a.eof || a.closed
		a.mu.Unlock()
		if ready {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func bufferPlayback(src beep.Streamer) beep.Streamer {
	capacity := speakerSampleRate.N(playbackAheadDuration)
	if capacity < 4096 {
		capacity = 4096
	}
	return newAheadStreamer(src, capacity)
}

func waitPlaybackReady(buffered playbackBuffer, cancel <-chan struct{}) {
	min := speakerSampleRate.N(playbackReadyDuration)
	if min < 2048 {
		min = 2048
	}
	buffered.waitReady(min, playbackReadyTimeout, cancel)
}
