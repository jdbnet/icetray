package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReorderStreams(t *testing.T) {
	dir := t.TempDir()
	cfg, err := LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}

	a, err := cfg.AddStream("A", "https://a.example/stream", "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := cfg.AddStream("B", "https://b.example/stream", "")
	if err != nil {
		t.Fatal(err)
	}
	c, err := cfg.AddStream("C", "https://c.example/stream", "")
	if err != nil {
		t.Fatal(err)
	}

	if err := cfg.ReorderStreams([]string{c.ID, a.ID, b.ID}); err != nil {
		t.Fatal(err)
	}

	reloaded, err := LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := reloaded.GetStreams()
	if len(got) != 3 {
		t.Fatalf("expected 3 streams, got %d", len(got))
	}
	if got[0].ID != c.ID || got[1].ID != a.ID || got[2].ID != b.ID {
		t.Fatalf("unexpected order: %+v", got)
	}

	if err := cfg.ReorderStreams([]string{a.ID}); err == nil {
		t.Fatal("expected length mismatch error")
	}
}

func TestDamagedConfigRecoversFromBackup(t *testing.T) {
	dir := t.TempDir()
	cfg, err := LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.AddStream("A", "https://a.example/stream", "News"); err != nil {
		t.Fatal(err)
	}
	// A second save puts the library above into the backup.
	if err := cfg.SetVolume(30); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"streams":[`), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	streams := got.GetStreams()
	if len(streams) != 1 || streams[0].Group != "News" {
		t.Fatalf("expected recovery from backup, got %+v", streams)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json.corrupt")); err != nil {
		t.Fatal("damaged file should be kept")
	}
}
