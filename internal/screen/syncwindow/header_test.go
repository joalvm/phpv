package syncwindow

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestModel_HeadGivesWayFromTheBottomOfTheHeader(t *testing.T) {
	t.Parallel()

	m := press(open(t, refused(), plain()), "esc")

	tests := []struct {
		room          int
		shows, hidden []string
	}{
		{room: 20, shows: []string{"SYNC", "PHP it asks for", "Extensions it asks", "1 Extensions"}},
		{room: 6, shows: []string{"SYNC", "PHP it asks for", "1 Extensions"}, hidden: []string{"Extensions it asks"}},
		{room: 4, shows: []string{"SYNC", "1 Extensions"}, hidden: []string{"PHP it asks for"}},
		{room: 3, shows: []string{"SYNC"}, hidden: []string{"1 Extensions"}},
		{room: -5, shows: []string{"SYNC"}, hidden: []string{"1 Extensions"}},
	}
	for _, tt := range tests {
		got := ansi.Strip(strings.Join(m.head(79, tt.room), "\n"))

		for _, want := range tt.shows {
			if !strings.Contains(got, want) {
				t.Errorf("head(79, %d) has no %q:\n%s", tt.room, want, got)
			}
		}

		for _, unwanted := range tt.hidden {
			if strings.Contains(got, unwanted) {
				t.Errorf("head(79, %d) still has %q:\n%s", tt.room, unwanted, got)
			}
		}
	}
}
