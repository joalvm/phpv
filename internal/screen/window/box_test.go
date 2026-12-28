package window

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
)

func TestBox_DrawsItsFrameAroundItsLines(t *testing.T) {
	t.Parallel()

	got := Box(false, 30, "PHP 8.4", []string{"Installed.", "Folder  versions"}, "")

	want := []string{
		" ┌ PHP 8.4 ──────────────────┐",
		" │ Installed.                │",
		" │ Folder  versions          │",
		" └───────────────────────────┘",
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Box() mismatch (-want +got):\n%s", diff)
	}
}

func TestBox_PutsTheBottomTextBeforeTheCorner(t *testing.T) {
	t.Parallel()

	got := Box(false, 30, "gd", []string{"One line."}, "1 change not saved")

	want := " └───── 1 change not saved ──┘"
	if got[len(got)-1] != want {
		t.Errorf("bottom line = %q, want %q", got[len(got)-1], want)
	}
}

func TestBox_CutsWhatDoesNotFitAndKeepsEveryLineAsWideAsTheBox(t *testing.T) {
	t.Parallel()

	got := Box(false, 20, "A very long title for it", []string{"A line that is far wider than the box"}, "")

	for i, line := range got {
		if width := console.Width(line); width != 20 {
			t.Errorf("line %d = %q is %d columns wide, want 20", i, line, width)
		}
	}

	if !strings.Contains(got[0], "…") || !strings.Contains(got[1], "…") {
		t.Errorf("the title and the line are cut with …, got %q and %q", got[0], got[1])
	}
}

func TestBox_PaintsOnlyTheLinesOfTheFrameAndLeavesTheColorOfEachLine(t *testing.T) {
	t.Parallel()

	faint := console.Paint(console.ToneFaint, "Folder")
	got := Box(true, 30, "PHP 8.4", []string{faint}, "")

	if !strings.Contains(got[1], faint) {
		t.Errorf("the line %q lost the color of its text", got[1])
	}

	if want := console.Paint(console.ToneAccent, "│"); !strings.HasPrefix(got[1], " "+want) {
		t.Errorf("the line %q does not start with an accent │", got[1])
	}
}
