//go:build !headless

package main

// adjacentStreamID picks the next or previous station id.
// delta is 1 for next and -1 for previous.
// An empty result means the caller should leave playback unchanged.
func adjacentStreamID(ids []string, current string, delta int) string {
	n := len(ids)
	if n == 0 || (delta != 1 && delta != -1) {
		return ""
	}
	if current == "" {
		if delta > 0 {
			return ids[0]
		}
		return ids[n-1]
	}
	idx := -1
	for i, id := range ids {
		if id == current {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ids[0]
	}
	if n == 1 {
		return ""
	}
	next := idx + delta
	if next < 0 {
		next = n - 1
	} else if next >= n {
		next = 0
	}
	return ids[next]
}
