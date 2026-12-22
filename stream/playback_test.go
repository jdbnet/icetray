package stream

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func icyBlock(meta string) []byte {
	blocks := (len(meta) + 15) / 16
	out := make([]byte, 1+blocks*16)
	out[0] = byte(blocks)
	copy(out[1:], meta)
	return out
}

func TestICYReaderStripsMetadata(t *testing.T) {
	var src bytes.Buffer
	src.WriteString("aaaa")
	src.Write(icyBlock("StreamTitle='Guns N' Roses - Paradise; City';StreamUrl='';"))
	src.WriteString("bbbb")
	src.Write([]byte{0})
	src.WriteString("cc")

	var titles []string
	got, err := io.ReadAll(newICYReader(&src, 4, func(s string) { titles = append(titles, s) }))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "aaaabbbbcc" {
		t.Fatalf("audio %q", got)
	}
	if !reflect.DeepEqual(titles, []string{"Guns N' Roses - Paradise; City"}) {
		t.Fatalf("titles %q", titles)
	}
}

func TestReaderDropsStalledConnection(t *testing.T) {
	old := idleTimeout
	idleTimeout = 100 * time.Millisecond
	defer func() { idleTimeout = old }()

	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte("abc"))
		w.(http.Flusher).Flush()
		<-release
	}))
	defer srv.Close()
	defer close(release)

	if err := NewStreamReader(srv.URL, 1024).Start(); err != errStalled {
		t.Fatalf("got %v", err)
	}
}

func TestReaderReportsUnsupportedCodec(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/aacp")
		_, _ = w.Write([]byte(strings.Repeat("x", 8192)))
	}))
	defer srv.Close()

	err := NewStreamReader(srv.URL, 1<<20).Start()
	if err == nil || !strings.HasPrefix(err.Error(), "AAC ") {
		t.Fatalf("got %v", err)
	}
}

func TestParsePlaylists(t *testing.T) {
	m3u, err := ParsePlaylist([]byte("#EXTM3U\n#EXTINF:-1,One FM\nhttp://a.example/one\n\n/local/file.mp3\nhttps://a.example/two\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := []PlaylistEntry{{Name: "One FM", URL: "http://a.example/one"}, {URL: "https://a.example/two"}}
	if !reflect.DeepEqual(m3u, want) {
		t.Fatalf("m3u %+v", m3u)
	}
	pls, err := ParsePlaylist([]byte("[playlist]\nFile1=http://a.example/one\nTitle1=One FM\nNumberOfEntries=1\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pls, want[:1]) {
		t.Fatalf("pls %+v", pls)
	}
	if _, err := ParsePlaylist([]byte("#EXTM3U\n#EXT-X-VERSION:3\n")); err == nil {
		t.Fatal("HLS should be rejected")
	}
}
