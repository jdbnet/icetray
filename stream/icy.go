package stream

import (
	"io"
	"strings"
)

// icyReader removes the metadata blocks that a server interleaves with the
// audio every metaInt bytes, reporting each new StreamTitle.
type icyReader struct {
	r       io.Reader
	metaInt int
	left    int
	onTitle func(string)
}

func newICYReader(r io.Reader, metaInt int, onTitle func(string)) *icyReader {
	return &icyReader{r: r, metaInt: metaInt, left: metaInt, onTitle: onTitle}
}

func (ir *icyReader) Read(p []byte) (int, error) {
	if ir.left == 0 {
		if err := ir.readMetadata(); err != nil {
			return 0, err
		}
		ir.left = ir.metaInt
	}
	if len(p) > ir.left {
		p = p[:ir.left]
	}
	n, err := ir.r.Read(p)
	ir.left -= n
	return n, err
}

func (ir *icyReader) readMetadata() error {
	var length [1]byte
	if _, err := io.ReadFull(ir.r, length[:]); err != nil {
		return err
	}
	if length[0] == 0 {
		return nil
	}
	meta := make([]byte, int(length[0])*16)
	if _, err := io.ReadFull(ir.r, meta); err != nil {
		return err
	}
	if title, ok := parseStreamTitle(strings.TrimRight(string(meta), "\x00")); ok && ir.onTitle != nil {
		ir.onTitle(strings.ToValidUTF8(title, ""))
	}
	return nil
}

// parseStreamTitle reads StreamTitle='...'; allowing quotes and semicolons inside the title.
func parseStreamTitle(meta string) (string, bool) {
	const key = "StreamTitle='"
	start := strings.Index(meta, key)
	if start < 0 {
		return "", false
	}
	rest := meta[start+len(key):]
	end := strings.Index(rest, "';")
	if end < 0 {
		end = strings.LastIndex(rest, "'")
	}
	if end < 0 {
		return "", false
	}
	return strings.TrimSpace(rest[:end]), true
}
