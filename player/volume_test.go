package player

import (
	"math"
	"testing"
)

func decibels(volume float64) float64 { return 20 * math.Log10(math.Pow(2, volume)) }

func TestVolumeStepsAreEvenInDecibels(t *testing.T) {
	for vol := 1; vol < 100; vol++ {
		low, _ := uiVolumeToEffect(vol)
		high, _ := uiVolumeToEffect(vol + 1)
		if step := decibels(high) - decibels(low); math.Abs(step-0.4) > 1e-9 {
			t.Fatalf("%d to %d changes by %f dB, want 0.4", vol, vol+1, step)
		}
	}
}

func TestVolumeEnds(t *testing.T) {
	if full, silent := uiVolumeToEffect(100); full != 0 || silent {
		t.Errorf("full volume = %f, silent %v; want unchanged", full, silent)
	}
	if _, silent := uiVolumeToEffect(0); !silent {
		t.Error("zero volume is not silent")
	}
}
