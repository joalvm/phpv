package list

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
)

func plainView(l List) []string {
	lines := l.View()
	for i := range lines {
		lines[i] = strings.TrimRight(ansi.Strip(lines[i]), " ")
	}

	return lines
}

func TestView_NeverOverflowsAndKeepsTheCursorInSight(t *testing.T) {
	t.Parallel()

	text := "A text about the row that is long enough to take two lines in a narrow terminal, and more."
	heights := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 24, 60}

	for _, count := range []int{0, 1, 11, 300} {
		l := newList(t, Options{Search: true, Color: true}).SetContent(content(count, 5, text))
		if count > 0 {
			l = press(t, l.Resize(79, 20), slices.Repeat([]string{"down"}, count/2)...)
		}

		for _, width := range []int{20, 21, 31, 40, 50, 79, 80, 119, 160, 200} {
			for _, height := range heights {
				checkRoom(t, l.Resize(width, height), count)
			}
		}
	}
}

// checkRoom fails when l shows more lines than it has, one aside for the
// second line of a text, or a wider one, or has rows and not the line of the
// cursor.
func checkRoom(t *testing.T, l List, rows int) {
	t.Helper()

	lines := l.View()
	if len(lines) > l.height+1 || len(lines) > l.height && len(l.rowText()) < 2 {
		t.Fatalf("%dx%d: %d lines", l.width, l.height, len(lines))
	}

	for _, line := range lines {
		if console.Width(line) > l.width {
			t.Fatalf("%dx%d: a line of %d columns: %q", l.width, l.height, console.Width(line), line)
		}
	}

	if rows > 0 && cursorLine(l) == "" {
		t.Fatalf("%dx%d: the cursor is out of sight:\n%s", l.width, l.height, strings.Join(lines, "\n"))
	}
}

func TestView_DrawsTheSectionsTheRowsAndTheText(t *testing.T) {
	t.Parallel()

	rows := Content{
		Header: []string{"package", "version"},
		Total:  "0 packages",
		Rows: []Row{
			{
				ID: "composer", Section: "Composer", Name: "composer/composer",
				Mark:  console.Cell{Text: "○", Tone: console.ToneFaint},
				Cells: []console.Cell{{Text: "composer/composer"}, {Text: "2.11.4"}},
				Text:  "It is not installed.\nIt runs with the active PHP.",
			},
			{Section: "Global packages", Empty: "none yet"},
		},
	}

	l := newList(t, Options{Search: true}).Resize(40, 20).SetContent(rows)

	want := []string{
		"  / search                    0 packages",
		"      package              version",
		"    Composer",
		"  › ○ composer/composer    2.11.4",
		"    Global packages",
		"      none yet",
		"",
		"  It is not installed.",
		"  It runs with the active PHP.",
	}

	got := plainView(l)
	for i := range got {
		got[i] = strings.Join(strings.Fields(got[i]), " ")
	}

	for i := range want {
		want[i] = strings.Join(strings.Fields(want[i]), " ")
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("View() (-want +got):\n%s", diff)
	}
}

func TestView_GivesTheTextOfTheRowItsLines(t *testing.T) {
	t.Parallel()

	one := "Short."
	two := "First line of the text of the row,\nand its second line."
	five := "One.\nTwo.\nThree.\nFour.\nFive."

	cases := []struct {
		name   string
		count  int
		height int
		text   string
		want   []string
	}{
		{"one_line_and_the_rows_fit", 3, 20, one, []string{"", "  Short."}},
		{"two_lines_and_the_rows_fit", 3, 20, two, []string{"", "  First line of the text of the row,", "  and its second line."}},
		{"five_lines_end_with_a_cut", 3, 20, five, []string{"", "  One.", "  Two. Three. Four. Five."}},
		{"five_lines_cut_to_the_width", 3, 20, five + " " + strings.Repeat("more ", 20), []string{
			"", "  One.", "  Two. Three. Four. Five. more more mor…",
		}},
		{"a_word_wider_than_the_line", 3, 20, strings.Repeat("x", 50), []string{
			"", "  " + strings.Repeat("x", 38), "  " + strings.Repeat("x", 12),
		}},
		{"no_text", 3, 20, "", []string{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			l := newList(t, Options{}).Resize(40, tc.height).SetContent(content(tc.count, 0, tc.text))

			// The header and the rows come first.
			got := plainView(l)[1+tc.count:]
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("the lines below the rows (-want +got):\n%s", diff)
			}
		})
	}
}

func TestView_ATextOfTwoLinesGoesUnderTheListSoNoRowMoves(t *testing.T) {
	t.Parallel()

	rows := content(30, 0, "Short.")
	rows.Rows[1].Text = "One line.\nAnother line."

	l := newList(t, Options{}).Resize(60, 12).SetContent(rows)
	first := plainView(l)

	second := plainView(press(t, l, "down"))

	// 12 lines are the header, 9 rows, an empty line and 1 line of text. A
	// second line of text goes under them.
	if len(first) != 12 || len(second) != 13 {
		t.Fatalf("lines = %d and %d, want 12 and 13:\n%s", len(first), len(second), strings.Join(second, "\n"))
	}

	if diff := cmp.Diff(first[9], second[9]); diff != "" {
		t.Errorf("the last row in sight moved with the cursor (-before +after):\n%s", diff)
	}

	if first[10] != "" || second[10] != "" {
		t.Errorf("the line before the text is %q and %q, want it empty", first[10], second[10])
	}
}

func TestView_HidesTheTextWhenAMessageTakesItsPlaceOrTheWindowIsLow(t *testing.T) {
	t.Parallel()

	l := newList(t, Options{}).Resize(60, 12).SetContent(content(30, 0, "The text.\nMore of it."))

	if view := strings.Join(plainView(l.HideText(true)), "\n"); strings.Contains(view, "The text.") {
		t.Errorf("a list with its text hidden shows it:\n%s", view)
	}

	if got := len(l.HideText(true).View()); got != 12 {
		t.Errorf("lines with the text hidden = %d, want 12, all rows", got)
	}

	// 6 lines are the header, 3 rows, an empty line and 1 of text. With one
	// less the text goes, and its rows take its place.
	for height, kept := range map[int]bool{6: true, 5: false, 2: false} {
		view := strings.Join(plainView(l.Resize(60, height)), "\n")
		if strings.Contains(view, "The text.") != kept {
			t.Errorf("height %d: text in sight = %t, want %t:\n%s", height, !kept, kept, view)
		}
	}
}

func TestView_CutsANameLongerThanItsColumnAndMovesNoColumn(t *testing.T) {
	t.Parallel()

	rows := content(30, 0, "")
	rows.Rows[29].Cells[0].Text = strings.Repeat("long-name-", 10)
	rows.Rows[29].Name = rows.Rows[29].Cells[0].Text

	l := newList(t, Options{Search: true}).Resize(50, 8).SetContent(rows)
	header := plainView(l)[1]

	end := press(t, l, "end")
	if moved := plainView(end); moved[1] != header {
		t.Errorf("scrolling moved the columns: %q, then %q", header, moved[1])
	}

	if line := cursorLine(end); !strings.Contains(line, "long-name-") || !strings.Contains(line, "…") {
		t.Errorf("the long name is not cut: %q", line)
	}

	if found := plainView(press(t, l, "/", "row-001")); found[1] != header {
		t.Errorf("the search moved the columns: %q, then %q", header, found[1])
	}
}

func TestView_ReadsTheSameWithColorAndWithout(t *testing.T) {
	t.Parallel()

	rows := content(30, 4, "A text.")
	draw := func(color bool) []string {
		l := newList(t, Options{Search: true, Color: color}).Resize(79, 10).SetContent(rows)

		return plainView(press(t, l, "down", "/", "row-0", "down"))
	}

	plain := newList(t, Options{Search: true}).Resize(79, 10).SetContent(rows)
	for _, line := range plain.View() {
		if strings.Contains(line, "\x1b") {
			t.Errorf("a list without color has an escape sequence: %q", line)
		}
	}

	if diff := cmp.Diff(draw(false), draw(true)); diff != "" {
		t.Errorf("color changes the text (-plain +colored):\n%s", diff)
	}
}

func TestView_CutsTheColumnThatYieldsBeforeAnyOther(t *testing.T) {
	t.Parallel()

	name := "mysqlnd.collect_memory_statistics_long"
	rows := Content{
		Header:   []string{"directive", "in PHP 8.5", "set by"},
		Minimums: []int{33, 10, 26},
		Yield:    1,
		Rows: []Row{{
			ID: name, Name: name,
			Cells: []console.Cell{{Text: name}, {Text: strings.Repeat("x", 300)}, {Text: "PHP"}},
		}},
	}
	l := newList(t, Options{}).SetContent(rows).Resize(79, 10)

	if line := cursorLine(l); !strings.Contains(line, name+"  x") || !strings.Contains(line, "x…  PHP") {
		t.Errorf("at 79 columns the row is %q, want the whole name, the value cut with … and PHP", line)
	}

	// With no room left for the value, it keeps the width of its header before
	// the name gives one column.
	if got, want := l.Resize(50, 10).ColumnWidth(1), len("in PHP 8.5"); got != want {
		t.Errorf("at 50 columns the value takes %d columns, want %d", got, want)
	}
}
