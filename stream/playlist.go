package stream

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
)

const maxPlaylistBytes = 256 * 1024

// PlaylistEntry is one stream listed in an .m3u or .pls file.
type PlaylistEntry struct {
	Name string
	URL  string
}

// IsPlaylistURL reports whether the URL path looks like a playlist file.
func IsPlaylistURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	switch strings.ToLower(path.Ext(u.Path)) {
	case ".m3u", ".m3u8", ".pls":
		return true
	}
	return false
}

// ParsePlaylist reads the http and https entries of an M3U or PLS playlist.
func ParsePlaylist(data []byte) ([]PlaylistEntry, error) {
	text := strings.TrimPrefix(string(data), "\ufeff")
	if strings.Contains(text, "#EXT-X-") {
		return nil, fmt.Errorf("HLS streams are not supported")
	}

	var entries []PlaylistEntry
	var title string
	titles := map[string]string{}
	var plsKeys []string
	plsURLs := map[string]string{}
	pls := strings.HasPrefix(strings.ToLower(strings.TrimSpace(text)), "[playlist]")

	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if pls {
			key, value, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			key = strings.ToLower(strings.TrimSpace(key))
			value = strings.TrimSpace(value)
			if n, found := strings.CutPrefix(key, "file"); found && isHTTP(value) {
				plsKeys = append(plsKeys, n)
				plsURLs[n] = value
			} else if n, found := strings.CutPrefix(key, "title"); found {
				titles[n] = value
			}
			continue
		}
		if info, found := strings.CutPrefix(line, "#EXTINF:"); found {
			_, title, _ = strings.Cut(info, ",")
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if isHTTP(line) {
			entries = append(entries, PlaylistEntry{Name: strings.TrimSpace(title), URL: line})
		}
		title = ""
	}
	for _, n := range plsKeys {
		entries = append(entries, PlaylistEntry{Name: titles[n], URL: plsURLs[n]})
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("no stream URLs found in that playlist")
	}
	return entries, nil
}

// ResolvePlaylist downloads a playlist the user pasted and returns its entries.
func ResolvePlaylist(ctx context.Context, rawURL string) ([]PlaylistEntry, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSpace(rawURL), nil)
	if err != nil {
		return nil, fmt.Errorf("invalid playlist URL")
	}
	req.Header.Set("User-Agent", "IceTray")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not download the playlist")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("playlist server returned status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPlaylistBytes))
	if err != nil {
		return nil, fmt.Errorf("could not read the playlist")
	}
	return ParsePlaylist(data)
}

func isHTTP(value string) bool {
	u, err := url.Parse(value)
	return err == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https")
}
