package stream

import (
	"bytes"
	"strings"
)

// UnsupportedCodec names the codec if the desktop and headless engine cannot
// decode it. It plays MP3 and Ogg Vorbis. An empty result means playable.
func UnsupportedCodec(contentType string, head []byte) string {
	ct := strings.ToLower(contentType)
	switch {
	case bytes.HasPrefix(head, []byte("OggS")):
		if bytes.Contains(head, []byte("OpusHead")) {
			return "Opus"
		}
		if bytes.Contains(head, []byte("\x7fFLAC")) {
			return "FLAC"
		}
		return ""
	case strings.Contains(ct, "aac"), strings.Contains(ct, "audio/mp4"):
		return "AAC"
	case strings.Contains(ct, "opus"):
		return "Opus"
	case strings.Contains(ct, "flac"), bytes.HasPrefix(head, []byte("fLaC")):
		return "FLAC"
	}
	return ""
}
