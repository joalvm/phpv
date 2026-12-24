package list

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

func newList(t *testing.T, opts Options) List {
	t.Helper()

	texts, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatalf("i18n.New(%q) error = %v", i18n.English, err)
	}

	opts.Translator = texts

	return New(opts)
}

// content returns count rows named row-000 and on, in sections of perSection
// rows when perSection is not 0, each with text as its text.
func content(count, perSection int, text string) Content {
	rows := make([]Row, count)

	for i := range rows {
		name := fmt.Sprintf("row-%03d", i)
		rows[i] = Row{
			ID:    name,
			Name:  name,
			Mark:  console.Cell{Text: "●", Tone: console.ToneGood},
			Cells: []console.Cell{{Text: name}, {Text: "1.0"}},
			Text:  text,
		}

		if perSection > 0 {
			rows[i].Section = fmt.Sprintf("Section %d", i/perSection)
		}
	}

	return Content{Header: []string{"name", "version"}, Rows: rows, Total: fmt.Sprintf("%d rows", count)}
}

func press(t *testing.T, l List, keys ...string) List {
	t.Helper()

	codes := map[string]tea.Key{
		"up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown},
		"pgup": {Code: tea.KeyPgUp}, "pgdown": {Code: tea.KeyPgDown},
		"home": {Code: tea.KeyHome}, "end": {Code: tea.KeyEnd},
		"enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape},
	}

	for _, name := range keys {
		pressed, known := codes[name]
		if !known {
			for _, r := range name {
				l, _ = l.Press(tea.KeyPressMsg{Code: r, Text: string(r)})
			}

			continue
		}

		l, _ = l.Press(tea.KeyPressMsg(pressed))
	}

	return l
}

func current(l List) string {
	row, ok := l.Current()
	if !ok {
		return ""
	}

	return row.ID
}

// cursorLine returns the line of the view that has the cursor, without color.
func cursorLine(l List) string {
	for _, line := range l.View() {
		if plain := ansi.Strip(line); strings.HasPrefix(plain, "  › ") {
			return plain
		}
	}

	return ""
}

func TestList_MovesTheCursorOverRowsOnlyAndStopsAtBothEnds(t *testing.T) {
	t.Parallel()

	rows := content(30, 4, "")
	rows.Rows = slices.Insert(rows.Rows, 4, Row{Section: "Empty", Empty: "none yet"})

	// A window of 12 lines holds the header and 11 lines, so a page is 10 rows.
	l := newList(t, Options{}).Resize(79, 12).SetContent(rows)

	cases := []struct{ key, want string }{
		{"up", "row-000"},
		{"down", "row-001"},
		{"down", "row-002"},
		{"down", "row-003"},
		{"down", "row-004"},
		{"pgdown", "row-014"},
		{"pgup", "row-004"},
		{"pgup", "row-000"},
		{"end", "row-029"},
		{"down", "row-029"},
		{"home", "row-000"},
	}

	for i, tc := range cases {
		l = press(t, l, tc.key)
		if got := current(l); got != tc.want {
			t.Fatalf("step %d, after %q the cursor is on %q, want %q", i, tc.key, got, tc.want)
		}
	}
}

func TestList_LeavesAKeyThatIsNotItsOwn(t *testing.T) {
	t.Parallel()

	l := newList(t, Options{}).Resize(79, 20).SetContent(content(3, 0, ""))

	// A list without a search has no use for /, enter, esc or a letter.
	for _, msg := range []tea.KeyPressMsg{
		{Code: '/', Text: "/"},
		{Code: 'u', Text: "u"},
		{Code: tea.KeyEnter},
		{Code: tea.KeyEscape},
		{Code: tea.KeyLeft},
	} {
		if _, handled := l.Press(msg); handled {
			t.Errorf("Press(%q) handled = true, want false", msg.String())
		}
	}
}

// without returns all without the rows at the places gone.
func without(all Content, gone ...int) Content {
	kept := all
	kept.Rows = nil

	for i, row := range all.Rows {
		if !slices.Contains(gone, i) {
			kept.Rows = append(kept.Rows, row)
		}
	}

	return kept
}

func TestList_KeepsTheCursorOnItsRowWhenTheRowsChange(t *testing.T) {
	t.Parallel()

	all := content(10, 0, "")

	cases := []struct {
		name  string
		start int
		next  Content
		want  string
	}{
		{"a_row_above_goes", 5, without(all, 0), "row-005"},
		{"the_row_of_the_cursor_goes", 5, without(all, 5), "row-006"},
		{"the_last_row_goes", 9, without(all, 9), "row-008"},
		{"the_tail_goes", 8, without(all, 7, 8, 9), "row-006"},
		{"every_row_goes", 3, without(all, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9), ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			l := newList(t, Options{}).Resize(79, 8).SetContent(all)
			for range tc.start {
				l = press(t, l, "down")
			}

			l = l.SetContent(tc.next)
			if got := current(l); got != tc.want {
				t.Errorf("the cursor is on %q, want %q", got, tc.want)
			}

			if tc.want != "" && !strings.Contains(cursorLine(l), tc.want) {
				t.Errorf("the line of the cursor is %q, want %q in sight", cursorLine(l), tc.want)
			}
		})
	}
}

func TestList_StartsOnTheFirstRowWhenTheRowsArriveLate(t *testing.T) {
	t.Parallel()

	l := newList(t, Options{}).Resize(79, 20).SetContent(Content{})
	l = press(t, l, "down", "end")
	l = l.SetContent(content(3, 0, ""))

	if got := current(l); got != "row-000" {
		t.Errorf("the cursor is on %q, want %q", got, "row-000")
	}
}

func TestList_WalksThreeHundredRowsWithTheCursorAndItsTitleInSight(t *testing.T) {
	t.Parallel()

	const count, perSection, height = 300, 7, 10

	l := newList(t, Options{Search: true}).Resize(79, height).SetContent(content(count, perSection, "A text."))

	check := func(at int, upwards bool) {
		t.Helper()

		view := ansi.Strip(strings.Join(l.View(), "\n"))
		want := fmt.Sprintf("row-%03d", at)

		if !strings.Contains(cursorLine(l), want) {
			t.Fatalf("row %d: the line of the cursor is %q, want %s in it, in:\n%s", at, cursorLine(l), want, view)
		}

		if lines := len(l.View()); lines > height {
			t.Fatalf("row %d: %d lines, want %d at most", at, lines, height)
		}

		title := fmt.Sprintf("    Section %d\n", at/perSection)
		if upwards && at%perSection == 0 && !strings.Contains(view, title) {
			t.Fatalf("row %d: the title of its section is out of sight:\n%s", at, view)
		}
	}

	for at := 1; at < count; at++ {
		l = press(t, l, "down")
		check(at, false)
	}

	for at := count - 2; at >= 0; at-- {
		l = press(t, l, "up")
		check(at, true)
	}
}

func TestList_ShowsWhatFollowsTheLastRow(t *testing.T) {
	t.Parallel()

	rows := content(20, 0, "")
	rows.Rows = append(rows.Rows, Row{Section: "Global packages", Empty: "none yet"})

	l := press(t, newList(t, Options{}).Resize(79, 6).SetContent(rows), "end")

	view := ansi.Strip(strings.Join(l.View(), "\n"))
	if !strings.Contains(view, "Global packages") || !strings.Contains(view, "none yet") {
		t.Errorf("the empty section after the last row is out of sight:\n%s", view)
	}
}

func TestList_SaysHowWideAColumnIs(t *testing.T) {
	t.Parallel()

	rows := content(2, 0, "")
	rows.Minimums = []int{20, 10}

	l := newList(t, Options{}).Resize(79, 20).SetContent(rows)

	// 79 columns less the 6 before the cells and the 2 between them leave 71.
	if got := []int{l.ColumnWidth(0), l.ColumnWidth(1)}; got[0]+got[1] != 71 || got[1] < 10 {
		t.Errorf("widths of the columns = %v, want 71 in all, 10 or more of them in the last", got)
	}
}
