package window

import "testing"

func TestScroll_NeverGoesBeforeTheFirstRowNorSoFarThatRowsAreMissing(t *testing.T) {
	t.Parallel()

	lines := []string{"0", "1", "2", "3", "4", "5", "6"}
	scroll := Scroll{}.Fit(3, len(lines))

	for _, step := range []struct{ key, first string }{
		{"up", "0"}, {"down", "1"}, {"pgdown", "3"}, {"pgdown", "4"}, {"pgup", "2"}, {"end", "4"}, {"home", "0"},
	} {
		scroll = scroll.Moved(step.key, len(lines))
		if got := scroll.Shown(lines); got[0] != step.first || len(got) != 3 {
			t.Errorf("after %s the rows that show are %v, want three from %s", step.key, got, step.first)
		}
	}

	scroll = scroll.Moved("end", len(lines)).Fit(20, len(lines))
	if got := scroll.Shown(lines); len(got) != len(lines) || scroll.Hides(len(lines)) {
		t.Errorf("in a window that fits them all, %v show", got)
	}
}
