package console

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestBar_FillsTheCellsAsFarAsTheBytesArrivedAndRoundsTheLineDown(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		width           int
		received, total int64
		full            int
		percent         int
	}{
		{name: "nothing", width: 20, received: 0, total: 100, full: 0, percent: 0},
		{name: "half", width: 20, received: 50, total: 100, full: 10, percent: 50},
		{name: "a_cell_is_full_from_half_of_it", width: 20, received: 48, total: 100, full: 10, percent: 48},
		{name: "the_last_cell_waits_for_every_byte", width: 20, received: 99, total: 100, full: 19, percent: 99},
		{name: "the_percentage_rounds_down", width: 20, received: 2, total: 3, full: 13, percent: 66},
		{name: "all", width: 20, received: 100, total: 100, full: 20, percent: 100},
		{name: "more_than_all_stays_at_all", width: 20, received: 120, total: 100, full: 20, percent: 100},
		{name: "a_narrow_bar", width: 4, received: 50, total: 100, full: 2, percent: 50},
		{name: "no_room", width: 0, received: 50, total: 100, full: 0, percent: 50},
		{name: "a_negative_room_is_none", width: -3, received: 50, total: 100, full: 0, percent: 50},
		{name: "an_unknown_total_is_empty", width: 20, received: 50, total: 0, full: 0, percent: 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			want := []Cell{
				{Text: strings.Repeat("█", tc.full), Tone: ToneAccent},
				{Text: strings.Repeat("░", max(tc.width, 0)-tc.full), Tone: ToneRule},
			}

			got, percent := Bar(tc.width, tc.received, tc.total)
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("Bar(%d, %d, %d) cells (-want +got):\n%s", tc.width, tc.received, tc.total, diff)
			}

			if percent != tc.percent {
				t.Errorf("Bar(%d, %d, %d) percentage = %d, want %d", tc.width, tc.received, tc.total, percent, tc.percent)
			}
		})
	}
}
