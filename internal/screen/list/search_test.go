package list

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
)

// named returns rows with the names given, in the sections given, a name and
// its section per pair.
func named(pairs ...[2]string) Content {
	rows := make([]Row, len(pairs))

	for i, pair := range pairs {
		rows[i] = Row{
			ID:      pair[0],
			Name:    pair[0],
			Section: pair[1],
			Cells:   []console.Cell{{Text: pair[0]}},
			Text:    "About " + pair[0],
		}
	}

	return Content{Header: []string{"name"}, Rows: rows, Total: "3 names"}
}

func searched(t *testing.T, rows Content) List {
	t.Helper()

	return newList(t, Options{Search: true}).Resize(79, 20).SetContent(rows)
}

func shown(l List) string {
	return ansi.Strip(strings.Join(l.View(), "\n"))
}

func TestSearch_ComparesWithoutCaseOrAccents(t *testing.T) {
	t.Parallel()

	cases := []struct{ name, row, query string }{
		{"upper_case_in_the_query", "opcache.enable", "OPCache"},
		{"upper_case_in_the_name", "SMTP", "smtp"},
		{"accent_in_the_query", "opcache.enable", "opcáche"},
		{"accent_in_the_name", "Sesión", "sesion"},
		{"upper_case_accent", "sesion", "SESIÓN"},
		{"combining_accent", "Sesio\u0301n", "sesion"},
		{"any_place_of_the_name", "laravel/installer", "vel/inst"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			l := searched(t, named([2]string{"other", ""}, [2]string{tc.row, ""}))
			l = press(t, l, "/", tc.query)

			if got := current(l); got != tc.row {
				t.Errorf("search %q: the cursor is on %q, want %q", tc.query, got, tc.row)
			}
		})
	}
}

func TestSearch_HidesTheRowsAndTitlesThatDoNotMatchAndCountsTheRest(t *testing.T) {
	t.Parallel()

	rows := named([2]string{"alpha", "First"}, [2]string{"beta", "Second"}, [2]string{"gamma", "Second"})
	rows.Rows = append(rows.Rows, Row{Section: "Third", Empty: "none yet"})

	l := searched(t, rows)
	l = press(t, l, "down", "down", "/", "bet")

	view := shown(l)
	for _, gone := range []string{"First", "alpha", "gamma", "Third", "none yet", "3 names"} {
		if strings.Contains(view, gone) {
			t.Errorf("the view still has %q:\n%s", gone, view)
		}
	}

	for _, want := range []string{"/ bet_", "1 of 3  esc clears", "    Second", "› ", "About beta"} {
		if !strings.Contains(view, want) {
			t.Errorf("the view has no %q:\n%s", want, view)
		}
	}

	if got := current(l); got != "beta" {
		t.Errorf("the cursor is on %q, want beta", got)
	}
}

func TestSearch_StaysWhenTheRowsChange(t *testing.T) {
	t.Parallel()

	rows := named([2]string{"alpha", ""}, [2]string{"beta", ""}, [2]string{"betamax", ""}, [2]string{"betel", ""})
	l := press(t, searched(t, rows), "/", "bet", "down", "enter")

	rows.Rows = slices.Delete(slices.Clone(rows.Rows), 2, 3)
	l = l.SetContent(rows)

	if got := current(l); got != "betel" || !strings.Contains(shown(l), "2 of 3") {
		t.Errorf("the cursor is on %q, want betel, which took the place of its row:\n%s", got, shown(l))
	}
}

func TestSearch_SaysThatNothingMatches(t *testing.T) {
	t.Parallel()

	l := press(t, searched(t, named([2]string{"alpha", "First"})), "/", "zzz")

	view := shown(l)
	for _, want := range []string{`nothing matches "zzz"`, "0 of 1  esc clears", "name"} {
		if !strings.Contains(view, want) {
			t.Errorf("the view has no %q:\n%s", want, view)
		}
	}

	if strings.Contains(view, "About") || strings.Contains(view, "First") {
		t.Errorf("the view has a title or the text of a row:\n%s", view)
	}

	if got := current(l); got != "" {
		t.Errorf("the cursor is on %q, want no row", got)
	}
}

func TestSearch_EnterKeepsItAndEscDropsIt(t *testing.T) {
	t.Parallel()

	rows := named([2]string{"alpha", ""}, [2]string{"beta", ""}, [2]string{"betamax", ""})
	l := press(t, searched(t, rows), "/", "bet", "down")

	if got := current(l); got != "betamax" || !l.Typing() {
		t.Fatalf("after down, the cursor is on %q and Typing() = %t, want betamax and true", got, l.Typing())
	}

	l = press(t, l, "enter")
	if l.Typing() || !strings.Contains(shown(l), "2 of 3") {
		t.Fatalf("after enter, Typing() = %t, want false and the search kept:\n%s", l.Typing(), shown(l))
	}

	// Once it is kept, a letter is no longer text of the search.
	if _, handled := l.Press(tea.KeyPressMsg{Code: 'u', Text: "u"}); handled {
		t.Error("Press(u) handled = true after enter, want false")
	}

	l, handled := l.Press(tea.KeyPressMsg{Code: tea.KeyEscape})
	if !handled || !strings.Contains(shown(l), "/ search") || current(l) != "alpha" {
		t.Errorf("after esc, handled = %t and the cursor is on %q:\n%s", handled, current(l), shown(l))
	}

	// With nothing to drop, esc belongs to the screen.
	if _, handled := l.Press(tea.KeyPressMsg{Code: tea.KeyEscape}); handled {
		t.Error("Press(esc) handled = true with no search, want false")
	}
}

func TestSearch_TakesEveryOtherKeyAsText(t *testing.T) {
	t.Parallel()

	l := press(t, searched(t, named([2]string{"q?1", ""})), "/")

	for _, r := range "q?1/u" {
		var handled bool
		if l, handled = l.Press(tea.KeyPressMsg{Code: r, Text: string(r)}); !handled {
			t.Errorf("Press(%q) handled = false while typing", r)
		}
	}

	if !strings.Contains(shown(l), "/ q?1/u_") {
		t.Errorf("the search has not the text q?1/u:\n%s", shown(l))
	}

	// The keys that move the cursor move it, and write nothing.
	l = press(t, l, "up", "down", "pgup", "pgdown", "home", "end")
	if !strings.Contains(shown(l), "/ q?1/u_") || !l.Typing() {
		t.Errorf("a key that moves the cursor changed the search:\n%s", shown(l))
	}
}

func TestSearch_TakesAPasteWithLineBreaksAsOneLine(t *testing.T) {
	t.Parallel()

	rows := named([2]string{"alpha", ""}, [2]string{"beta gamma", ""})
	l := press(t, searched(t, rows), "/")

	// A line copied whole brings the break at its end.
	l = l.Paste(tea.PasteMsg{Content: "\r\nbeta\r\ngam\r\n"})

	if got := current(l); got != "beta gamma" || !strings.Contains(shown(l), "/ beta gam_") {
		t.Errorf("the cursor is on %q, want the row and the text beta gam:\n%s", got, shown(l))
	}
}

func TestSearch_IgnoresAPasteWhenItIsNotTyped(t *testing.T) {
	t.Parallel()

	l := searched(t, named([2]string{"alpha", ""})).Paste(tea.PasteMsg{Content: "zzz"})

	if view := shown(l); !strings.Contains(view, "/ search") {
		t.Errorf("a paste changed a search that was not typed:\n%s", view)
	}
}

func TestSearch_ShowsTheEndOfATextLongerThanItsLine(t *testing.T) {
	t.Parallel()

	l := newList(t, Options{Search: true}).Resize(24, 20).SetContent(named([2]string{"alpha", ""}))
	l = press(t, l, "/", strings.Repeat("a", 40)+"zz")

	line := ansi.Strip(l.View()[0])
	if !strings.Contains(line, "zz_") || console.Width(line) > 24 {
		t.Errorf("the line of the search is %q, want its end and the caret in 24 columns", line)
	}
}

func TestTyped_ShowsTheTextAroundTheCaret(t *testing.T) {
	t.Parallel()

	input := newInput()
	input.SetValue("abcdefghij")
	input.SetCursor(5)

	for room, want := range map[int][2]string{11: {"abcde", "fghij"}, 5: {"…e", "f…"}} {
		if before, after := Typed(input, room); before != want[0] || after != want[1] {
			t.Errorf("Typed(%d) = %q and %q, want %q and %q", room, before, after, want[0], want[1])
		}
	}
}

func TestList_DeliversWhatIsTyped(t *testing.T) {
	t.Parallel()

	l := newList(t, Options{Search: true, Delivers: true, Unmarked: true}).Resize(40, 10)
	l = l.SetContent(Content{Header: []string{"name"}, Rows: []Row{
		{ID: "a", Name: "a/one", Cells: []console.Cell{{Text: "a/one"}}},
		{ID: "b", Name: "b/two", Cells: []console.Cell{{Text: "b/two"}}},
	}, Total: "elsewhere"})

	// q, / and the keys that jump are text, and no row is filtered.
	l = press(t, l, "q", "/", "home", "z")
	want := []string{"  / zq/                        elsewhere", "    name", "  › a/one", "    b/two"}
	if diff := cmp.Diff(want[1:], plainView(l)[1:]); diff != "" || l.Query() != "zq/" {
		t.Errorf("Query() = %q, view (-want +got):\n%s", l.Query(), diff)
	}

	// The caret shows while it is not after all of the text.
	if got := plainView(l)[0]; !strings.HasPrefix(got, "  / z_q/") || !strings.HasSuffix(got, "elsewhere") {
		t.Errorf("the line of the search = %q, want the caret after z and the total", got)
	}

	l = press(t, l, "end", "down")
	if got := plainView(l); got[0] != want[0] || got[3] != "  › b/two" {
		t.Errorf("view = %q, want no caret and the cursor on b/two", got)
	}

	if got := plainView(l.Blur(true))[3]; got != "    b/two" {
		t.Errorf("the row of a blurred list = %q, want no cursor", got)
	}
}
