package stream

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProbeAcceptsAudio(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("mp3"))
	}))
	defer srv.Close()

	info, err := Probe(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if info.ContentType != "audio/mpeg" {
		t.Fatalf("content type %q", info.ContentType)
	}
}

func TestProbeAcceptsICY(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Icy-Name", "Test FM")
		w.Header().Set("Icy-Br", "128")
		w.Header().Set("Icy-Genre", "Jazz")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	info, err := Probe(context.Background(), srv.URL+"/stream")
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "Test FM" || info.Bitrate != "128 kbps" || info.Genre != "Jazz" {
		t.Fatalf("info %+v", info)
	}
}

func TestProbeRejectsWebPage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html></html>"))
	}))
	defer srv.Close()

	if _, err := Probe(context.Background(), srv.URL); err == nil {
		t.Fatal("expected web page to be rejected")
	}
}

func TestProbeRejectsBadURL(t *testing.T) {
	if _, err := Probe(context.Background(), "not a url"); err == nil {
		t.Fatal("expected invalid URL to be rejected")
	}
}
