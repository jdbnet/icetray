package config

import (
	"os"
	"testing"

	"github.com/jdbnet/icetray/assets"
	"github.com/jdbnet/icetray/images"
)

func TestDemoStationSeededOnceOnly(t *testing.T) {
	dir := t.TempDir()
	cfg, err := LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.SeedDemoStation(assets.DemoStation); err != nil {
		t.Fatal(err)
	}
	streams := cfg.GetStreams()
	if len(streams) != 1 || streams[0].URL != demoURL {
		t.Fatalf("streams = %+v, want the demo station", streams)
	}
	if _, err := os.Stat(images.ImagePath(cfg.ImagesDir(), streams[0].Image)); err != nil {
		t.Fatalf("demo artwork missing: %v", err)
	}

	if _, err := cfg.RemoveStreamByID(streams[0].ID); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := reloaded.SeedDemoStation(assets.DemoStation); err != nil {
		t.Fatal(err)
	}
	if got := reloaded.GetStreams(); len(got) != 0 {
		t.Fatalf("removed demo came back: %+v", got)
	}
}
