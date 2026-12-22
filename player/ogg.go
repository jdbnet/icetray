package player

import (
	"bytes"
	"errors"
	"io"
	"strings"

	"github.com/gopxl/beep/v2"
	"github.com/jfreymuth/oggvorbis"
)

// Icecast Ogg streams are chained: each track change ends one logical stream and
// starts another with fresh headers. oggLink hands the decoder one link at a time.

const oggFlagBeginning = 2

var oggCapture = []byte("OggS")

func isOgg(buf StreamBuffer) bool {
	head := make([]byte, 4)
	n, _ := buf.Peek(head)
	return n == 4 && bytes.Equal(head, oggCapture)
}

type oggLink struct {
	src     io.Reader
	pending []byte
	held    []byte // first page of the next link
	inBody  bool
	ended   bool
}

func (l *oggLink) Read(p []byte) (int, error) {
	for len(l.pending) == 0 {
		if l.ended {
			return 0, io.EOF
		}
		page, err := l.readPage()
		if err != nil {
			return 0, err
		}
		beginning := page[5]&oggFlagBeginning != 0
		if beginning && l.inBody {
			l.held = page
			l.ended = true
			return 0, io.EOF
		}
		if !beginning {
			l.inBody = true
		}
		l.pending = page
	}
	n := copy(p, l.pending)
	l.pending = l.pending[n:]
	return n, nil
}

// next moves to the following link. It reports false when the source is finished.
func (l *oggLink) next() bool {
	if l.held == nil {
		return false
	}
	l.pending, l.held = l.held, nil
	l.inBody, l.ended = false, false
	return true
}

func (l *oggLink) readPage() ([]byte, error) {
	header := make([]byte, 27)
	if _, err := io.ReadFull(l.src, header); err != nil {
		return nil, err
	}
	// Resynchronise if the connection was joined part way through a page.
	for !bytes.Equal(header[:4], oggCapture) {
		copy(header, header[1:])
		if _, err := io.ReadFull(l.src, header[26:]); err != nil {
			return nil, err
		}
	}
	segments := make([]byte, int(header[26]))
	if _, err := io.ReadFull(l.src, segments); err != nil {
		return nil, err
	}
	size := 0
	for _, s := range segments {
		size += int(s)
	}
	page := make([]byte, len(header)+len(segments)+size)
	n := copy(page, header)
	n += copy(page[n:], segments)
	if _, err := io.ReadFull(l.src, page[n:]); err != nil {
		return nil, err
	}
	return page, nil
}

// vorbisStream decodes every link of a chained stream at one sample rate.
type vorbisStream struct {
	link    *oggLink
	current beep.Streamer
	rate    beep.SampleRate
	onTitle func(string)
	err     error
}

// openVorbis decodes the first link. The returned format applies to the whole stream.
func openVorbis(src io.Reader, onTitle func(string)) (beep.StreamSeekCloser, beep.Format, error) {
	v := &vorbisStream{link: &oggLink{src: src}, onTitle: onTitle}
	if err := v.openLink(); err != nil {
		return nil, beep.Format{}, err
	}
	return v, beep.Format{SampleRate: v.rate, NumChannels: 2, Precision: 2}, nil
}

func (v *vorbisStream) openLink() error {
	r, err := oggvorbis.NewReader(v.link)
	if err != nil {
		return err
	}
	if r.Channels() < 1 {
		return errors.New("vorbis: no audio channels")
	}
	rate := beep.SampleRate(r.SampleRate())
	var s beep.Streamer = &vorbisLink{r: r, frame: make([]float32, r.Channels()*1024)}
	if v.rate == 0 {
		v.rate = rate
	} else if rate != v.rate {
		s = beep.Resample(4, rate, v.rate, s)
	}
	v.current = s
	if title := vorbisTitle(r.CommentHeader().Comments); title != "" && v.onTitle != nil {
		v.onTitle(title)
	}
	return nil
}

func (v *vorbisStream) Stream(samples [][2]float64) (int, bool) {
	for v.err == nil {
		n, ok := v.current.Stream(samples)
		if n > 0 || ok {
			return n, true
		}
		// The decoder stops at the link's last packet without reading past it.
		if _, err := io.Copy(io.Discard, v.link); err != nil || !v.link.next() {
			break
		}
		v.err = v.openLink()
	}
	return 0, false
}

func (v *vorbisStream) Err() error     { return v.err }
func (v *vorbisStream) Len() int       { return 0 }
func (v *vorbisStream) Position() int  { return 0 }
func (v *vorbisStream) Seek(int) error { return errors.New("live streams cannot seek") }
func (v *vorbisStream) Close() error   { return nil }

type vorbisLink struct {
	r     *oggvorbis.Reader
	frame []float32
	done  bool
}

// Stream fills samples completely: beep's resampler treats a short read as the end.
func (l *vorbisLink) Stream(samples [][2]float64) (int, bool) {
	channels := l.r.Channels()
	right := 0
	if channels > 1 {
		right = 1
	}
	filled := 0
	for filled < len(samples) && !l.done {
		want := min((len(samples)-filled)*channels, len(l.frame))
		n, err := l.r.Read(l.frame[:want])
		if err != nil {
			l.done = true
		}
		for i := 0; i < n/channels; i++ {
			samples[filled] = [2]float64{float64(l.frame[i*channels]), float64(l.frame[i*channels+right])}
			filled++
		}
	}
	return filled, filled > 0 || !l.done
}

func (l *vorbisLink) Err() error { return nil }

func vorbisTitle(comments []string) string {
	var artist, title string
	for _, comment := range comments {
		key, value, ok := strings.Cut(comment, "=")
		if !ok {
			continue
		}
		switch strings.ToUpper(key) {
		case "ARTIST":
			artist = strings.TrimSpace(value)
		case "TITLE":
			title = strings.TrimSpace(value)
		}
	}
	if artist != "" && title != "" {
		return artist + " - " + title
	}
	return title
}
