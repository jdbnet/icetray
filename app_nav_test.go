//go:build !headless

package main

import "testing"

func TestAdjacentStreamID(t *testing.T) {
	ids := []string{"a", "b", "c"}
	if got := adjacentStreamID(ids, "", 1); got != "a" {
		t.Fatalf("next from idle = %q", got)
	}
	if got := adjacentStreamID(ids, "", -1); got != "c" {
		t.Fatalf("previous from idle = %q", got)
	}
	if got := adjacentStreamID(ids, "c", 1); got != "a" {
		t.Fatalf("wrap next = %q", got)
	}
	if got := adjacentStreamID(ids, "a", -1); got != "c" {
		t.Fatalf("wrap previous = %q", got)
	}
	if got := adjacentStreamID(ids, "missing", 1); got != "a" {
		t.Fatalf("missing id = %q", got)
	}
	if got := adjacentStreamID([]string{"only"}, "only", 1); got != "" {
		t.Fatalf("single current = %q", got)
	}
	if got := adjacentStreamID([]string{"only"}, "", 1); got != "only" {
		t.Fatalf("single idle = %q", got)
	}
	if got := adjacentStreamID(nil, "", 1); got != "" {
		t.Fatalf("empty = %q", got)
	}
}
