package syncwindow

import (
	"bytes"
	"strings"
	"testing"
)

func TestModel_LeavesAndAsksOnlyOverWhatTheUserChanged(t *testing.T) {
	t.Parallel()

	s := shop(t, "gd", "intl").build(t)

	tests := []struct {
		name  string
		keys  []string
		asks  bool
		quits bool
	}{
		{name: "q_over_proposals", keys: []string{"q"}, quits: true},
		{name: "ctrl_c_over_proposals", keys: []string{"ctrl+c"}, quits: true},
		{name: "q_over_a_change", keys: []string{"space", "q"}, asks: true},
		{name: "yes", keys: []string{"space", "q", "y"}, quits: true},
		{name: "no", keys: []string{"space", "q", "n"}},
		{name: "ctrl_c_twice", keys: []string{"space", "ctrl+c", "ctrl+c"}, quits: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			d := driven(t, openSite(t, s, plain())).press(tt.keys...)
			if tt.quits {
				d.until(func() bool { return d.quit })
			}

			asks := strings.Contains(shown(d.m), "Quit without saving your changes?")
			if asks != tt.asks && !tt.quits {
				t.Errorf("after %v the question shows = %t, want %t", tt.keys, asks, tt.asks)
			}
		})
	}
}

func TestRun_DrawsOnTheTerminalUntilTheUserLeaves(t *testing.T) {
	t.Parallel()

	s := shop(t).build(t)
	window := unread(t, s, plain())

	var out bytes.Buffer

	opts := window.opts
	opts.Stdin, opts.Stdout = strings.NewReader("q"), &out

	if err := Run(t.Context(), opts); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if out.Len() == 0 {
		t.Error("Run() drew nothing")
	}
}
