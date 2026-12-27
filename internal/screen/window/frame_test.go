package window

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
)

func TestFoot_NoLineIsWiderThanTheWindowFrom20To200Columns(t *testing.T) {
	t.Parallel()

	look := lookOf(t, "en")
	hints := []Hint{{"↑↓", "move"}, {"space", "check"}, {"ctrl+s", "save 2"}, {"v", "change PHP"}, {"?", "help"}, {"q", "quit"}}

	for width := 20; width <= 200; width++ {
		lines := look.Foot(hints, width)
		for _, line := range lines {
			if console.Width(line) > width {
				t.Fatalf("in %d columns the line %q is wider", width, line)
			}
		}

		foot := strings.Join(strings.Fields(strings.Join(lines[2:], " ")), " ")
		if foot != "↑↓ move space check ctrl+s save 2 v change PHP ? help q quit" {
			t.Fatalf("in %d columns the footer is %q, want every key", width, foot)
		}
	}
}

func TestTabs_ANarrowWindowNamesTheOpenTabOnly(t *testing.T) {
	t.Parallel()

	names := []string{"Extensions", "Settings"}

	for width, want := range map[int][2]string{
		80: {"  1 Extensions   2 Settings", "                 ══════════"},
		20: {"  1   2 Settings", "      ══════════"},
	} {
		tabs, mark := Look{}.Tabs(names, 1, width)
		if diff := cmp.Diff(want, [2]string{tabs, mark}); diff != "" {
			t.Errorf("Tabs() in %d columns mismatch (-want +got):\n%s", width, diff)
		}
	}
}

func TestLayout_TheTopGoesWhenTheWindowIsTooLow(t *testing.T) {
	t.Parallel()

	layout := Place([]string{"title", "", "tabs", "mark"}, nil, nil, []string{"", "rule", "foot"}, 5)

	if diff := cmp.Diff([]string{"tabs", "mark", "row", "rule", "foot"}, layout.Lines([]string{"row"}, 80, 5)); diff != "" {
		t.Errorf("Lines() mismatch (-want +got):\n%s", diff)
	}
}

func TestTitle_TheRightPartEndsAtTheEdge(t *testing.T) {
	t.Parallel()

	got := []string{Title("left", "right", 14), Title("left", "right", 4), Title("left", "", 14)}
	want := []string{"left     right", "left  right", "left"}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Title() mismatch (-want +got):\n%s", diff)
	}
}
