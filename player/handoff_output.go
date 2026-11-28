//go:build !android

package player

import "github.com/gopxl/beep/v2"

func stabilizeHandoffOutput(_ beep.Streamer) {}

func logOutputStarvation() {}
