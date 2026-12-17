package matrix

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
)

// manyRows is the extensions e01 to e12 of one version, whose layers leave
// every one alone.
func manyRows() phpini.ExtensionMatrix {
	matrix := phpini.ExtensionMatrix{Versions: []string{"8.5", "8.6"}}

	for i := 1; i <= 12; i++ {
		matrix.Extensions = append(matrix.Extensions, extRow(fmt.Sprintf("e%02d", i), inherit,
			map[string]phpini.ExtensionState{"8.5": inherit, "8.6": inherit}))
	}

	return matrix
}

// versionsWide is the extensions of the versions 8.1 to 8.5, each of which
// turns curl off in its layer, so that Spanish gives each column the width
// of "desactivada".
func versionsWide(name string) phpini.ExtensionMatrix {
	versions := []string{"8.1", "8.2", "8.3", "8.4", "8.5"}
	layers := map[string]phpini.ExtensionState{}

	for _, version := range versions {
		layers[version] = off
	}

	return phpini.ExtensionMatrix{Versions: versions, Extensions: []phpini.ExtensionRow{extRow(name, off, layers)}}
}

// head returns the line of the column heads of a frame, which is its first.
func head(frame string) string {
	line, _, _ := strings.Cut(frame, "\n")

	return line
}

// scrollCase is a row of the table of the version columns: the keys that
// move the cursor, the first and the last version that the head must show,
// and whether it hints at columns out of sight before and after them.
type scrollCase struct {
	name       string
	keys       []string
	wantFirst  string
	wantLast   string
	wantBefore bool
	wantAfter  bool
}

// checkHead fails the test when the head does not show three versions, from
// test.wantFirst to test.wantLast, with the hints of test.
func checkHead(t *testing.T, line string, test scrollCase) {
	t.Helper()

	if !strings.Contains(line, test.wantFirst) || !strings.Contains(line, test.wantLast) {
		t.Errorf("the head after %v is %q, want it to show %s to %s", test.keys, line, test.wantFirst, test.wantLast)
	}

	if shown := strings.Count(line, "8."); shown != 3 {
		t.Errorf("the head after %v shows %d versions, want 3: %q", test.keys, shown, line)
	}

	if before, after := strings.Contains(line, "‹"), strings.Contains(line, "›"); before != test.wantBefore || after != test.wantAfter {
		t.Errorf("the head after %v hints at columns before = %v, after = %v, want %v and %v: %q", test.keys, before, after, test.wantBefore, test.wantAfter, line)
	}
}

func TestGrid_TheVersionColumnsScrollWithTheCursor(t *testing.T) {
	t.Parallel()

	tests := []scrollCase{
		{"it_shows_the_first_versions", nil, "8.1", "8.3", false, true},
		{"the_window_stays_while_the_cursor_is_in_it", []string{"right", "right", "right"}, "8.1", "8.3", false, true},
		{"it_scrolls_right_when_the_cursor_leaves", []string{"right", "right", "right", "right"}, "8.2", "8.4", true, true},
		{"it_scrolls_to_the_last_version", []string{"right", "right", "right", "right", "right", "right"}, "8.3", "8.5", true, false},
		{"it_scrolls_back_left", []string{"right", "right", "right", "right", "right", "right", "left", "left", "left", "left", "left"}, "8.1", "8.3", false, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			opts := Options{Translator: translator(t, "es")}
			got := play(t, screenOf(t, opts, versionsWide("curl"), 45, 10), test.keys...)

			checkHead(t, head(got.View().Content), test)

			if cells := cellsOf(got.View().Content, "curl"); len(cells) != 4 {
				t.Errorf("the row of curl after %v is %q, want the global cell and the cells of three versions", test.keys, cells)
			}
		})
	}
}

func TestGrid_OneVersionColumnStaysEvenWhenItDoesNotFit(t *testing.T) {
	t.Parallel()

	name := strings.Repeat("x", 36)
	matrix := phpini.ExtensionMatrix{
		Versions:   []string{"8.5"},
		Extensions: []phpini.ExtensionRow{extRow(name, off, map[string]phpini.ExtensionState{"8.5": off})},
	}

	opts := Options{Translator: translator(t, "es")}
	got := play(t, screenOf(t, opts, matrix, 60, 10), "right", "right")

	if got.position().col != 1 {
		t.Errorf("the cursor is on column %d, want the column of 8.5", got.position().col)
	}

	frame := got.View().Content
	if !strings.Contains(head(frame), "8.5") {
		t.Errorf("the head lacks the only version:\n%s", frame)
	}

	for _, line := range strings.Split(frame, "\n") {
		if utf8.RuneCountInString(line) > 60 {
			t.Errorf("the line %q is wider than the terminal", line)
		}
	}
}

// lastWord returns the column where the word of the last cell of line starts,
// which is the last word that is no mark of a change.
func lastWord(line string) int {
	fields := strings.Fields(line)
	if fields[len(fields)-1] == pendingMark {
		fields = fields[:len(fields)-1]
	}

	last := fields[len(fields)-1]

	return utf8.RuneCountInString(line[:strings.LastIndex(line, last)])
}

// checkAligned fails the test when the last cell of a row of frame does not
// start under the last title of the head.
func checkAligned(t *testing.T, frame string) {
	t.Helper()

	want := lastWord(head(frame))

	for _, name := range []string{"curl", "gd", "pcov", "xdebug"} {
		for line := range strings.SplitSeq(frame, "\n") {
			if words := wordsOf(line); len(words) > 0 && words[0] == name && lastWord(line) != want {
				t.Errorf("the last cell of %s starts at column %d, want %d, as the head:\n%s", name, lastWord(line), want, frame)
			}
		}
	}
}

func TestGrid_EveryRowAlignsItsCellsUnderTheHead(t *testing.T) {
	t.Parallel()

	for _, lang := range []i18n.Lang{i18n.English, "es"} {
		t.Run(string(lang), func(t *testing.T) {
			t.Parallel()

			got := play(t, screenOf(t, Options{Translator: translator(t, lang)}, twoVersions(), 80, 12), "space", "down", "down", "down", "right", "right", "space")
			checkAligned(t, got.View().Content)
		})
	}
}

// settingsGrid is the grid of one directive, with the value of the active
// version in the column that stays at the right.
func settingsGrid() gridData {
	return gridData{
		titles:   [2]string{"setting", "all"},
		versions: []string{"8.4", "8.5"},
		tail:     "applies in 8.5",
		rows: []gridRow{{
			name:  "memory_limit",
			cells: []cell{{text: "-1"}, {text: "·"}, {text: "·"}},
			tail:  cell{text: "-1"},
		}},
		visible: []int{0},
	}
}

func TestLayout_KeepsTheTailColumnAtTheRight(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		width        int
		wantHead     []string
		wantRow      []string
		wantVersions int
	}{
		{"it_follows_the_versions", 80, []string{"setting", "all", "8.4", "8.5", "applies", "in", "8.5"}, []string{"memory_limit", "-1", "·", "·", "-1"}, 2},
		{"it_stays_when_a_version_goes", 46, []string{"setting", "all", "8.4", "›", "applies", "in", "8.5"}, []string{"memory_limit", "-1", "·", "-1"}, 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			data := settingsGrid()
			lay := layoutOf(data, test.width, 0, painter{})

			head, row := lay.head(), lay.line(data.row(0), -1)
			if diff := cmp.Diff(test.wantHead, strings.Fields(head)); diff != "" {
				t.Errorf("the head (-want +got):\n%s", diff)
			}

			if diff := cmp.Diff(test.wantRow, strings.Fields(row)); diff != "" {
				t.Errorf("the row (-want +got):\n%s", diff)
			}

			title := utf8.RuneCountInString(head[:strings.Index(head, "applies")])
			if value := lastWord(row); value != title {
				t.Errorf("the value of the tail starts at column %d, want %d, under its title", value, title)
			}

			if lay.versions != test.wantVersions {
				t.Errorf("the layout shows %d versions, want %d", lay.versions, test.wantVersions)
			}
		})
	}
}

func TestLayout_FollowsTheWidthOfTheTerminal(t *testing.T) {
	t.Parallel()

	data := settingsGrid()
	data.rows = append(data.rows, gridRow{
		name:  "upload_max_filesize",
		cells: []cell{{text: "America/Lima"}, {text: "·"}, {text: "512M"}},
		tail:  cell{text: "America/Lima"},
	})
	data.visible = []int{1}

	tests := []struct {
		name  string
		width int
		want  string
	}{
		{"every_column_takes_an_equal_part_of_what_is_left", 129, "    upload_max_filesize              America/Lima              ·                    512M                 America/Lima"},
		{"the_width_of_the_approved_screens", 79, "    upload_max_filesize    America/Lima    ·          512M      America/Lima"},
		{"the_widest_ones_are_cut_first", 49, "    upload_max… America/L…  512M    America/Lima"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			lay := layoutOf(data, test.width, 0, painter{})
			if lay.versions == 1 {
				lay.left = 1
			}

			if diff := cmp.Diff(test.want, lay.line(data.row(0), -1)); diff != "" {
				t.Errorf("the row in %d columns (-want +got):\n%s", test.width, diff)
			}
		})
	}
}
