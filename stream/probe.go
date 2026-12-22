package stream

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const probeTimeout = 8 * time.Second

// ErrPlaylist means the URL is a playlist file rather than a stream.
var ErrPlaylist = errors.New("that URL is a playlist file")

// ProbeInfo describes a stream that responded to a connection test.
type ProbeInfo struct {
	Name        string
	ContentType string
	Bitrate     string
	Genre       string
	// Unsupported names a codec the desktop engine cannot decode.
	Unsupported string
}

// Probe checks that a URL responds like an audio stream.
func Probe(ctx context.Context, rawURL string) (ProbeInfo, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return ProbeInfo{}, fmt.Errorf("stream URL must start with http:// or https://")
	}

	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return ProbeInfo{}, fmt.Errorf("could not check that stream")
	}
	req.Header.Set("User-Agent", "IceTray")
	req.Header.Set("Icy-MetaData", "1")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return ProbeInfo{}, fmt.Errorf("could not connect to the stream")
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ProbeInfo{}, fmt.Errorf("stream server returned status %d", resp.StatusCode)
	}

	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	switch {
	case isPlaylist(contentType):
		return ProbeInfo{}, ErrPlaylist
	case isWebPage(contentType):
		return ProbeInfo{}, fmt.Errorf("that URL returned a web page, not an audio stream")
	case isAudio(contentType) || resp.Header.Get("Icy-Metaint") != "" || resp.Header.Get("Icy-Name") != "":
		info := probeInfo(resp.Header)
		// Ogg holds several codecs, so look inside; icy-metaint would corrupt the peek.
		var head []byte
		if strings.Contains(contentType, "ogg") {
			head = make([]byte, 512)
			n, _ := io.ReadFull(resp.Body, head)
			head = head[:n]
		}
		info.Unsupported = UnsupportedCodec(contentType, head)
		return info, nil
	}

	buf := make([]byte, 1024)
	n, err := resp.Body.Read(buf)
	if n > 0 {
		info := probeInfo(resp.Header)
		info.Unsupported = UnsupportedCodec(contentType, buf[:n])
		return info, nil
	}
	if err != nil && err != io.EOF {
		return ProbeInfo{}, fmt.Errorf("could not read audio from the stream")
	}
	return ProbeInfo{}, fmt.Errorf("that URL did not return an audio stream")
}

func probeInfo(header http.Header) ProbeInfo {
	contentType := header.Get("Content-Type")
	if i := strings.Index(contentType, ";"); i >= 0 {
		contentType = strings.TrimSpace(contentType[:i])
	}
	bitrate := strings.TrimSpace(header.Get("Icy-Br"))
	if bitrate != "" && !strings.Contains(strings.ToLower(bitrate), "kb") {
		bitrate += " kbps"
	}
	return ProbeInfo{
		Name:        strings.TrimSpace(header.Get("Icy-Name")),
		ContentType: contentType,
		Bitrate:     bitrate,
		Genre:       strings.TrimSpace(header.Get("Icy-Genre")),
	}
}

func isAudio(contentType string) bool {
	return strings.Contains(contentType, "audio/") ||
		strings.Contains(contentType, "application/ogg") ||
		strings.Contains(contentType, "application/flac")
}

func isWebPage(contentType string) bool {
	return strings.Contains(contentType, "text/html") ||
		strings.Contains(contentType, "application/xhtml") ||
		strings.Contains(contentType, "application/json") ||
		strings.Contains(contentType, "text/plain")
}

func isPlaylist(contentType string) bool {
	return strings.Contains(contentType, "mpegurl") ||
		strings.Contains(contentType, "scpls") ||
		strings.Contains(contentType, "audio/x-scpls")
}
