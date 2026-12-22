package player

import (
	"bytes"
	"os"
	"reflect"
	"testing"
)

func TestVorbisPlaysEveryLinkOfAChainedStream(t *testing.T) {
	data, err := os.ReadFile("testdata/chained.ogg")
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	// Leading junk stands in for joining part way through a page.
	src := bytes.NewReader(append([]byte("junk"), data...))
	s, format, err := openVorbis(src, func(title string) { titles = append(titles, title) })
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	buf := make([][2]float64, 4096)
	for {
		n, ok := s.Stream(buf)
		total += n
		if !ok {
			break
		}
	}
	seconds := float64(total) / float64(format.SampleRate)
	if seconds < 1.9 || seconds > 2.1 {
		t.Fatalf("decoded %.2fs, want 2s; titles %q err %v", seconds, titles, s.Err())
	}
	if !reflect.DeepEqual(titles, []string{"A - One", "Two"}) {
		t.Fatalf("titles %q", titles)
	}
}
