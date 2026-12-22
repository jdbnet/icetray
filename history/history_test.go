package history

import "testing"

func TestAddDeduplicatesPerStationAndPersists(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir)
	s.Add("One", "A", "a")
	s.Add("Two", "B", "b")
	if added, _ := s.Add("One", "A", "a"); added {
		t.Fatal("repeat of the last track on a station should be ignored")
	}
	if added, _ := s.Add("Three", "A", "a"); !added {
		t.Fatal("new track should be added")
	}
	got := Open(dir).List()
	if len(got) != 3 || got[0].Title != "Three" {
		t.Fatalf("history %+v", got)
	}
}
