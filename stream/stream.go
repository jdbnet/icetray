package stream

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jdbnet/icetray/logger"
	"github.com/jdbnet/icetray/player"
)

// RingBuffer is a fixed-size circular byte buffer.
type RingBuffer struct {
	buffer   []byte
	size     int
	readPos  int
	writePos int
	mu       sync.Mutex
	notEmpty *sync.Cond
	notFull  *sync.Cond
	closed   bool
}

// NewRingBuffer creates a new ring buffer with the given size.
func NewRingBuffer(size int) *RingBuffer {
	rb := &RingBuffer{
		buffer: make([]byte, size),
		size:   size,
	}
	rb.notEmpty = sync.NewCond(&rb.mu)
	rb.notFull = sync.NewCond(&rb.mu)
	return rb
}

// Write writes data to the buffer, blocking if full.
func (rb *RingBuffer) Write(data []byte) error {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	if rb.closed {
		return fmt.Errorf("buffer is closed")
	}

	// Write all data, blocking as needed
	for len(data) > 0 {
		// Wait until there's space
		for rb.isFull() {
			rb.notFull.Wait()
			if rb.closed {
				return fmt.Errorf("buffer is closed")
			}
		}

		// Calculate space available
		space := rb.availableSpace()
		toWrite := len(data)
		if toWrite > space {
			toWrite = space
		}

		// Handle wrap-around: write in chunks
		if rb.writePos+toWrite <= rb.size {
			// Direct write without wrap
			copy(rb.buffer[rb.writePos:], data[:toWrite])
			rb.writePos += toWrite
			if rb.writePos == rb.size {
				rb.writePos = 0
			}
		} else {
			// Write wraps around
			firstPart := rb.size - rb.writePos
			copy(rb.buffer[rb.writePos:], data[:firstPart])
			copy(rb.buffer[0:], data[firstPart:toWrite])
			rb.writePos = toWrite - firstPart
		}

		data = data[toWrite:]
		rb.notEmpty.Broadcast()
	}

	return nil
}

// Read reads bytes from the buffer, blocking if empty. It implements io.Reader.
func (rb *RingBuffer) Read(p []byte) (n int, err error) {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	// Wait until there's data or the buffer is closed
	for rb.isEmpty() && !rb.closed {
		rb.notEmpty.Wait()
	}

	if rb.isEmpty() {
		if rb.closed {
			return 0, io.EOF
		}
		return 0, nil
	}

	// Calculate how much data is available
	available := rb.availableData()
	toRead := len(p)
	if toRead > available {
		toRead = available
	}

	// Copy data out, handling wrap-around
	if rb.readPos+toRead <= rb.size {
		copy(p[:toRead], rb.buffer[rb.readPos:])
		rb.readPos += toRead
	} else {
		firstPart := rb.size - rb.readPos
		copy(p[:firstPart], rb.buffer[rb.readPos:])
		copy(p[firstPart:toRead], rb.buffer[0:toRead-firstPart])
		rb.readPos = toRead - firstPart
	}

	rb.notFull.Broadcast()
	return toRead, nil
}

// Close closes the buffer and signals all waiters.
func (rb *RingBuffer) Close() error {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	rb.closed = true
	rb.notEmpty.Broadcast()
	rb.notFull.Broadcast()
	return nil
}

// AvailableData returns the number of bytes available to read.
func (rb *RingBuffer) AvailableData() int {
	rb.mu.Lock()
	defer rb.mu.Unlock()
	return rb.availableData()
}

// IsClosed returns whether the buffer is closed.
func (rb *RingBuffer) IsClosed() bool {
	rb.mu.Lock()
	defer rb.mu.Unlock()
	return rb.closed
}

// isFull checks if the buffer is full.
func (rb *RingBuffer) isFull() bool {
	return (rb.writePos+1)%rb.size == rb.readPos
}

// isEmpty checks if the buffer is empty.
func (rb *RingBuffer) isEmpty() bool {
	return rb.readPos == rb.writePos
}

// availableSpace returns the number of bytes that can be written.
func (rb *RingBuffer) availableSpace() int {
	if rb.writePos >= rb.readPos {
		return rb.size - rb.writePos + rb.readPos - 1
	}
	return rb.readPos - rb.writePos - 1
}

// availableData returns the number of bytes available to read.
func (rb *RingBuffer) availableData() int {
	if rb.writePos >= rb.readPos {
		return rb.writePos - rb.readPos
	}
	return rb.size - rb.readPos + rb.writePos
}

// Peek copies up to len(p) bytes from the read position without consuming them.
func (rb *RingBuffer) Peek(p []byte) (int, error) {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	if rb.isEmpty() {
		return 0, nil
	}

	available := rb.availableData()
	toRead := len(p)
	if toRead > available {
		toRead = available
	}
	if toRead == 0 {
		return 0, nil
	}

	if rb.readPos+toRead <= rb.size {
		copy(p[:toRead], rb.buffer[rb.readPos:rb.readPos+toRead])
	} else {
		firstPart := rb.size - rb.readPos
		copy(p[:firstPart], rb.buffer[rb.readPos:])
		copy(p[firstPart:toRead], rb.buffer[0:toRead-firstPart])
	}
	return toRead, nil
}

// Discard advances the read position by up to n bytes.
func (rb *RingBuffer) Discard(n int) error {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	if n <= 0 {
		return nil
	}
	available := rb.availableData()
	if n > available {
		n = available
	}
	if n == 0 {
		return nil
	}

	if rb.readPos+n <= rb.size {
		rb.readPos += n
	} else {
		rb.readPos = n - (rb.size - rb.readPos)
	}
	rb.notFull.Broadcast()
	return nil
}

// idleTimeout is how long a connection may deliver nothing before it is dropped.
var idleTimeout = 15 * time.Second

// healthyBytes is how much a connection must deliver for the next retry to be quick again.
const healthyBytes = 64 * 1024

var errStalled = errors.New("the station stopped sending data")

// Info is what a connected station says about itself and what it is playing.
type Info struct {
	Station string
	Genre   string
	Title   string
}

type unsupportedError string

func (e unsupportedError) Error() string {
	return string(e) + " streams cannot be played on this device"
}

// StreamReader reads from an HTTP stream into a ring buffer.
type StreamReader struct {
	url        string
	buffer     *RingBuffer
	connected  atomic.Bool
	received   atomic.Int64
	onConnect  func()
	onInfo     func(Info)
	ctx        context.Context
	cancelFunc context.CancelFunc
}

// NewStreamReader creates a new stream reader.
func NewStreamReader(url string, bufferSize int) *StreamReader {
	ctx, cancel := context.WithCancel(context.Background())
	return &StreamReader{
		url:        url,
		buffer:     NewRingBuffer(bufferSize),
		ctx:        ctx,
		cancelFunc: cancel,
	}
}

// Start reads the stream until it ends, stalls or is stopped.
func (sr *StreamReader) Start() error {
	defer sr.buffer.Close()

	ctx, cancel := context.WithCancel(sr.ctx)
	defer cancel()
	var stalled atomic.Bool
	idle := time.AfterFunc(idleTimeout, func() {
		stalled.Store(true)
		cancel()
	})
	defer idle.Stop()

	fail := func(err error) error {
		if sr.ctx.Err() != nil {
			return nil
		}
		if stalled.Load() {
			return errStalled
		}
		return err
	}

	req, err := http.NewRequestWithContext(ctx, "GET", sr.url, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("User-Agent", "IceTray")
	req.Header.Set("Icy-MetaData", "1")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fail(fmt.Errorf("failed to connect to stream: %w", err))
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return fmt.Errorf("stream server returned status %d", resp.StatusCode)
	}

	info := Info{
		Station: strings.ToValidUTF8(resp.Header.Get("Icy-Name"), ""),
		Genre:   strings.ToValidUTF8(resp.Header.Get("Icy-Genre"), ""),
	}
	sr.report(info)

	var body io.Reader = resp.Body
	if metaInt, err := strconv.Atoi(resp.Header.Get("Icy-Metaint")); err == nil && metaInt > 0 {
		body = newICYReader(resp.Body, metaInt, func(title string) {
			info.Title = title
			sr.report(info)
		})
	}

	sr.connected.Store(true)
	defer sr.connected.Store(false)

	contentType := resp.Header.Get("Content-Type")
	checked := false
	sourceAttached := false

	buf := make([]byte, 4096)
	for {
		idle.Reset(idleTimeout)
		n, err := body.Read(buf)
		// A full buffer blocks the write below, which is not the server stalling.
		idle.Stop()
		if n > 0 {
			sr.received.Add(int64(n))
			if werr := sr.buffer.Write(buf[:n]); werr != nil {
				return fail(werr)
			}
			available := sr.buffer.AvailableData()
			if !sourceAttached && available >= player.SourceAttachMinBytes {
				if !checked {
					checked = true
					head := make([]byte, 512)
					m, _ := sr.buffer.Peek(head)
					if codec := UnsupportedCodec(contentType, head[:m]); codec != "" {
						return unsupportedError(codec)
					}
				}
				sourceAttached = true
				if sr.onConnect != nil {
					sr.onConnect()
				}
			}
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return fail(err)
		}
	}
}

func (sr *StreamReader) report(info Info) {
	if sr.onInfo != nil {
		sr.onInfo(info)
	}
}

// IsConnected returns whether the stream is currently connected.
func (sr *StreamReader) IsConnected() bool {
	return sr.connected.Load()
}

// Stop stops reading from the stream.
func (sr *StreamReader) Stop() {
	sr.cancelFunc()
	sr.buffer.Close()
}

// GetBuffer returns the underlying ring buffer.
func (sr *StreamReader) GetBuffer() *RingBuffer {
	return sr.buffer
}

// Supervisor monitors the stream and handles auto-reconnection with exponential backoff.
type Supervisor struct {
	player *player.Player

	mu       sync.Mutex
	stopChan chan struct{}
	// readers holds every live connection. During a crossfade the outgoing one
	// is still here, until the incoming one has taken over.
	readers  map[*StreamReader]struct{}
	onInfo   func(url string, info Info)
	onStatus func(url, problem string)

	isRunning  atomic.Bool
	session    atomic.Uint64
	wg         sync.WaitGroup
	maxBackoff time.Duration
}

// NewSupervisor creates a new stream supervisor.
func NewSupervisor(p *player.Player) *Supervisor {
	return &Supervisor{
		player:     p,
		readers:    map[*StreamReader]struct{}{},
		maxBackoff: 30 * time.Second,
	}
}

// SetListeners registers callbacks for station metadata and connection problems.
// An empty problem means the station connected.
func (s *Supervisor) SetListeners(onInfo func(string, Info), onStatus func(string, string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onInfo, s.onStatus = onInfo, onStatus
}

// Start begins monitoring the stream with auto-reconnect.
func (s *Supervisor) Start(streamURL string) {
	s.Stop()

	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopChan = make(chan struct{})
	s.isRunning.Store(true)
	s.superviseLocked(streamURL)
}

// SwitchStream changes the stream URL while keeping the player running for crossfade.
func (s *Supervisor) SwitchStream(streamURL string) {
	if !s.isRunning.Load() {
		s.Start(streamURL)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.superviseLocked(streamURL)
}

// superviseLocked retires the previous supervision loop by starting a new session.
func (s *Supervisor) superviseLocked(streamURL string) {
	session := s.session.Add(1)
	stopChan := s.stopChan
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.supervise(streamURL, session, stopChan)
	}()
}

func (s *Supervisor) supervise(url string, session uint64, stopChan chan struct{}) {
	backoff := time.Second
	for s.session.Load() == session {
		reader, err := s.attemptConnection(url, session, stopChan)
		if reader == nil || s.session.Load() != session {
			return
		}
		if reader.received.Load() >= healthyBytes {
			backoff = time.Second
		}

		problem := "Connection lost, reconnecting"
		if err != nil {
			logger.LogError("Stream connection lost", err)
			var unsupported unsupportedError
			if errors.As(err, &unsupported) {
				s.status(url, unsupported.Error())
				s.player.ClearSource()
				return
			}
			if reader.received.Load() == 0 {
				problem = "Can't reach this station, retrying"
			}
		}
		s.status(url, problem)

		select {
		case <-stopChan:
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, s.maxBackoff)
		logger.Log("Reconnecting to stream: " + url)
	}
}

func (s *Supervisor) status(url, problem string) {
	s.mu.Lock()
	fn := s.onStatus
	s.mu.Unlock()
	if fn != nil {
		fn(url, problem)
	}
}

// attemptConnection tries to connect and read from the stream.
func (s *Supervisor) attemptConnection(url string, session uint64, stopChan chan struct{}) (*StreamReader, error) {
	reader := NewStreamReader(url, 1024*1024) // 1MB buffer

	s.mu.Lock()
	if s.session.Load() != session {
		s.mu.Unlock()
		return nil, nil
	}
	s.readers[reader] = struct{}{}
	s.mu.Unlock()

	reader.onInfo = func(info Info) {
		if s.session.Load() != session {
			return
		}
		s.mu.Lock()
		fn := s.onInfo
		s.mu.Unlock()
		if fn != nil {
			fn(url, info)
		}
	}
	reader.onConnect = func() {
		if s.session.Load() != session {
			return
		}
		s.status(url, "")
		s.mu.Lock()
		var outgoing []*StreamReader
		for other := range s.readers {
			if other != reader {
				outgoing = append(outgoing, other)
			}
		}
		s.mu.Unlock()
		// SetSource releases the player lock before touching the speaker so we
		// never block HTTP reads while waiting on the audio thread.
		if len(outgoing) > 0 {
			s.player.SetHandoffRetire(func() {
				for _, old := range outgoing {
					old.Stop()
				}
			})
		}
		s.player.SetSource(reader.GetBuffer())
	}

	attachStop := make(chan struct{})
	defer close(attachStop)
	go s.monitorSourceAttach(attachStop, stopChan, session, reader)

	logger.Log("Attempting to connect to stream: " + url)
	err := reader.Start()

	s.mu.Lock()
	delete(s.readers, reader)
	stale := s.session.Load() != session
	s.mu.Unlock()

	if !stale {
		s.player.ClearSource()
	}
	return reader, err
}

// monitorSourceAttach re-attaches the decoder if the HTTP stream is flowing but playback never started.
func (s *Supervisor) monitorSourceAttach(attachStop chan struct{}, stopChan chan struct{}, session uint64, reader *StreamReader) {
	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-attachStop:
			return
		case <-stopChan:
			return
		case <-ticker.C:
			if s.session.Load() != session {
				return
			}
			if !s.player.IsRunning() {
				return
			}
			if s.player.IsPlaying() {
				return
			}
			if s.player.SourceAttachActive() {
				continue
			}
			if reader.GetBuffer().AvailableData() < player.SourceAttachMinBytes {
				continue
			}
			logger.Log("monitorSourceAttach: re-attaching decoder to live stream buffer")
			s.player.SetSource(reader.GetBuffer())
		}
	}
}

// Stop stops the supervisor and closes the stream.
func (s *Supervisor) Stop() {
	if !s.isRunning.Swap(false) {
		return
	}

	s.mu.Lock()
	s.session.Add(1)
	stopChan := s.stopChan
	s.stopChan = nil
	readers := make([]*StreamReader, 0, len(s.readers))
	for r := range s.readers {
		readers = append(readers, r)
	}
	s.mu.Unlock()

	if stopChan != nil {
		close(stopChan)
	}
	for _, r := range readers {
		r.Stop()
	}

	s.wg.Wait()
	logger.Log("Stream supervisor stopped")
}

// IsRunning returns whether the supervisor is currently running.
func (s *Supervisor) IsRunning() bool {
	return s.isRunning.Load()
}
