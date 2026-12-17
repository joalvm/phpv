package picker

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

// resized returns a model of opts that the terminal has told its size.
func resized(opts Options, choose choice, width, height int) *model {
	m := newModel(opts, choose)
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})

	return m
}

// shown returns the lines that the model draws.
func shown(m *model) []string {
	return strings.Split(m.render(), "\n")
}

func TestRender_DrawsTheBoxOfPHPAsTerminalMdHasIt(t *testing.T) {
	t.Parallel()

	m := resized(phpBox(t), choiceOne, 80, 24)

	got := shown(m)
	want := strings.Split(sample(t, "sample_php.txt"), "\n")

	if diff := cmp.Diff(want, got[:len(want)]); diff != "" {
		t.Errorf("the box of PHP differs from the sample (-want +got):\n%s", diff)
	}

	wantBelow := []string{"", "", "  ↑↓ move   enter use it   esc leave"}
	if diff := cmp.Diff(wantBelow, got[len(want):]); diff != "" {
		t.Errorf("below the box of PHP (-want +got):\n%s", diff)
	}
}

func TestRender_DrawsTheBoxOfExtensionsAsTerminalMdHasIt(t *testing.T) {
	t.Parallel()

	m := resized(extensionsBox(t), choiceSeveral, 80, 24)

	want := sample(t, "sample_extensions.txt")
	if diff := cmp.Diff(want, m.render()); diff != "" {
		t.Errorf("the box of extensions differs from the sample (-want +got):\n%s", diff)
	}
}

func TestRender_DrawsBeforeTheTerminalSaysItsSize(t *testing.T) {
	t.Parallel()

	m := newModel(extensionsBox(t), choiceSeveral)

	want := sample(t, "sample_extensions.txt")
	if diff := cmp.Diff(want, m.render()); diff != "" {
		t.Errorf("the box before any size differs from the sample (-want +got):\n%s", diff)
	}
}

func TestRender_FollowsTheCursorAndTheMarks(t *testing.T) {
	t.Parallel()

	m := resized(extensionsBox(t), choiceSeveral, 80, 24)
	play(m, "space", "down", "down", "down")

	got := shown(m)

	wantRows := []string{
		" │   □ gd            phpoffice/phpspreadsheet, +1     off      turns on       │",
		" │   ■ intl          composer.json                    off      turns on       │",
		" │   ● mbstring      laravel/framework, +6            on       active         │",
		" │ › ! redis         composer.json                    missing  is in PECL     │",
	}

	if diff := cmp.Diff(wantRows, got[2:6]); diff != "" {
		t.Errorf("the rows after space and three downs (-want +got):\n%s", diff)
	}

	wantBottom := " └──────────────────────────────────────────────────────────────── 1 marked ──┘"
	if got[6] != wantBottom {
		t.Errorf("the bottom line is %q, want %q", got[6], wantBottom)
	}

	if got[7] != "" {
		t.Errorf("the redis row has no detail, but the line below the box is %q", got[7])
	}

	wantKeys := "  ↑↓ move  space mark  a all  enter turn on 1  v change PHP  esc leave"
	if got[9] != wantKeys {
		t.Errorf("the keys line is %q, want %q", got[9], wantKeys)
	}
}

func TestRender_TheKeysLineHasOnlyTheKeysThatWork(t *testing.T) {
	t.Parallel()

	// A box to choose one marks no row, so its count is 0.
	tests := []struct {
		name   string
		choose choice
		tweak  func(*Options)
		want   string
	}{
		{
			name:   "one_without_an_extra_key",
			choose: choiceOne,
			tweak:  func(o *Options) { o.ExtraKey = "" },
			want:   "  ↑↓ move   enter turn on 0   esc leave",
		},
		{
			name:   "one_with_an_extra_key",
			choose: choiceOne,
			tweak:  func(o *Options) { o.ExtraKey = "v" },
			want:   "  ↑↓ move   enter turn on 0   v change PHP   esc leave",
		},
		{
			name:   "one_with_its_own_hint_of_esc",
			choose: choiceOne,
			tweak:  func(o *Options) { o.ExtraKey, o.Leave = "", "esc back" },
			want:   "  ↑↓ move   enter turn on 0   esc back",
		},
		{
			name:   "several_with_its_own_hint_of_esc",
			choose: choiceSeveral,
			tweak:  func(o *Options) { o.ExtraKey, o.Leave = "", "esc back" },
			want:   "  ↑↓ move  space mark  a all  enter turn on 2  esc back",
		},
		{
			name:   "several_without_an_extra_key",
			choose: choiceSeveral,
			tweak:  func(o *Options) { o.ExtraKey = "" },
			want:   "  ↑↓ move  space mark  a all  enter turn on 2  esc leave",
		},
		{
			name:   "no_enter_hint",
			choose: choiceSeveral,
			tweak:  func(o *Options) { o.Enter = nil },
			want:   "  ↑↓ move  space mark  a all  v change PHP  esc leave",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			opts := extensionsBox(t)
			tc.tweak(&opts)

			lines := shown(newModel(opts, tc.choose))
			if got := lines[len(lines)-1]; got != tc.want {
				t.Errorf("the keys line is %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRender_SaysTheKeysInTheLanguageOfTheUser(t *testing.T) {
	t.Parallel()

	opts := extensionsBox(t)
	opts.Translator = words(t, i18n.Lang("es"))

	lines := shown(newModel(opts, choiceSeveral))

	want := "  ↑↓ mueve  espacio marca  a todas  enter turn on 2  v change PHP  esc salir"
	if got := lines[len(lines)-1]; got != want {
		t.Errorf("the keys line in Spanish is %q, want %q", got, want)
	}
}

func TestRender_ABoxWithNoTextsAroundItStillDraws(t *testing.T) {
	t.Parallel()

	opts := phpBox(t)
	opts.Bottom = nil
	opts.Enter = nil

	got := shown(resized(opts, choiceOne, 80, 24))

	wantBottom := " └" + strings.Repeat("─", 76) + "┘"
	if got[5] != wantBottom {
		t.Errorf("the bottom line with no text is %q, want %q", got[5], wantBottom)
	}

	if want := "  ↑↓ move   esc leave"; got[8] != want {
		t.Errorf("the keys line with no enter hint is %q, want %q", got[8], want)
	}
}

func TestRender_TheLineBelowTheBoxIsTheDetailOfTheRowOfTheCursor(t *testing.T) {
	t.Parallel()

	opts := extensionsBox(t)
	opts.Rows[1].Detail = func(int) string { return "intl: asked for by composer.json" }

	m := resized(opts, choiceSeveral, 80, 24)

	tests := []struct {
		keys []string
		want string
	}{
		{keys: nil, want: "  gd: asked for by phpoffice/phpspreadsheet and intervention/image"},
		{keys: []string{"down"}, want: "  intl: asked for by composer.json"},
		{keys: []string{"down"}, want: ""},
		{keys: []string{"up", "up"}, want: "  gd: asked for by phpoffice/phpspreadsheet and intervention/image"},
	}

	for _, tc := range tests {
		play(m, tc.keys...)

		if got := shown(m)[7]; got != tc.want {
			t.Errorf("after %v the detail line is %q, want %q", tc.keys, got, tc.want)
		}
	}
}

func TestRender_AnUnmarkedRowShowsItsOwnLastCell(t *testing.T) {
	t.Parallel()

	opts := extensionsBox(t)
	opts.Rows[0].Unmarked = console.Cell{Text: "stays as it is"}
	opts.Rows[2].Unmarked = console.Cell{Text: "never shown: a row that is there is not free"}

	m := resized(opts, choiceSeveral, 80, 24)
	marked := shown(m)

	tests := []struct {
		keys     []string
		wantLast string
	}{
		{keys: nil, wantLast: "turns on"},
		{keys: []string{"space"}, wantLast: "stays as it is"},
		{keys: []string{"space"}, wantLast: "turns on"},
		{keys: []string{"a", "a"}, wantLast: "turns on"},
	}

	for _, tc := range tests {
		play(m, tc.keys...)

		got := shown(m)
		if !strings.Contains(got[2], tc.wantLast) {
			t.Errorf("after %v the row of gd is %q, want its last cell to be %q", tc.keys, got[2], tc.wantLast)
		}

		if len(got) != len(marked) || console.Width(got[2]) != console.Width(marked[2]) {
			t.Errorf("after %v the row of gd is %d columns wide, want the %d of the marked row", tc.keys, console.Width(got[2]), console.Width(marked[2]))
		}

		if got[4] != marked[4] {
			t.Errorf("after %v the row that is already there is %q, want it as it was: %q", tc.keys, got[4], marked[4])
		}
	}
}

func TestRender_CutsTheDetailToTheWidthAndWrapsTheKeys(t *testing.T) {
	t.Parallel()

	got := shown(resized(extensionsBox(t), choiceSeveral, 41, 24))

	wantDetail := "  gd: asked for by phpoffice/phpspreads…"
	if got[7] != wantDetail {
		t.Errorf("the detail line in a terminal of 41 columns is %q, want %q", got[7], wantDetail)
	}

	wantKeys := []string{"  ↑↓ move  space mark  a all", "  enter turn on 2  v change PHP", "  esc leave"}
	if diff := cmp.Diff(wantKeys, got[9:]); diff != "" {
		t.Errorf("the lines of the keys in a terminal of 41 columns (-want +got):\n%s", diff)
	}
}

func TestRender_CutsTheQuestionAndTheBottomTextToTheWidth(t *testing.T) {
	t.Parallel()

	opts := phpBox(t)
	opts.Question = "Which PHP do you use in this project, the one that every terminal gets?"
	opts.Bottom = func(State) string { return "4 versions meet ^8.3 and nothing else on this earth" }

	got := shown(resized(opts, choiceOne, 41, 24))

	wantTop := " ┌ Which PHP do you use in this proj… ─┐"
	if got[0] != wantTop {
		t.Errorf("the top line in a terminal of 41 columns is %q, want %q", got[0], wantTop)
	}

	wantBottom := " └─ 4 versions meet ^8.3 and nothin… ──┘"
	if got[5] != wantBottom {
		t.Errorf("the bottom line in a terminal of 41 columns is %q, want %q", got[5], wantBottom)
	}
}

func TestRender_TheFrameStaysWholeInAnyWidth(t *testing.T) {
	t.Parallel()

	boxes := map[string]func(*testing.T) (Options, choice){
		"php": func(t *testing.T) (Options, choice) {
			t.Helper()

			return phpBox(t), choiceOne
		},
		"extensions": func(t *testing.T) (Options, choice) {
			t.Helper()

			return extensionsBox(t), choiceSeveral
		},
	}

	for name, build := range boxes {
		for width := 1; width <= 200; width++ {
			opts, choose := build(t)
			opts.Rows[0].Cells[0].Text = "ñandú, ñandú, ñandú, ñandú, ñandú, ñandú, ñandú"

			// A box leaves the last column of the terminal free, down to 12
			// columns.
			assertWholeFrame(t, fmt.Sprintf("%s in %d columns", name, width), shown(resized(opts, choose, width, 24)), max(width-1, 12))
		}
	}
}

// assertWholeFrame checks that every line of the frame in lines has width
// characters, and that there are at least six of them.
func assertWholeFrame(t *testing.T, name string, lines []string, width int) {
	t.Helper()

	frame := 0

	for _, line := range lines {
		if !strings.HasPrefix(line, " ┌") && !strings.HasPrefix(line, " │") && !strings.HasPrefix(line, " └") {
			continue
		}

		frame++

		if got := utf8.RuneCountInString(line); got != width {
			t.Errorf("%s: the line %q has %d characters, want %d", name, line, got, width)
		}
	}

	if frame < 6 {
		t.Errorf("%s: %d lines of frame, want at least 6", name, frame)
	}
}

func TestRender_CellsWithLettersOfTheLanguageAndEllipsis(t *testing.T) {
	t.Parallel()

	rows := []Row{
		{Cells: cells("ñandú-ñandú-ñandú")},
		{Cells: cells("abc…")},
		{Cells: cells("…")},
		{Cells: cells("short")},
	}

	opts := Options{
		Question:   "Q",
		Rows:       rows,
		Bottom:     func(State) string { return "" },
		Translator: words(t, i18n.English),
	}

	got := shown(resized(opts, choiceOne, 21, 24))

	want := []string{
		" ┌ Q ──────────────┐",
		" │ › ○ ñandú-ñand… │",
		" │   ○ abc…        │",
		" │   ○ …           │",
		" │   ○ short       │",
		" └─────────────────┘",
	}

	if diff := cmp.Diff(want, got[:6]); diff != "" {
		t.Errorf("cells that are cut in a terminal of 21 columns (-want +got):\n%s", diff)
	}
}

func TestRender_RowsAndHeaderWithDifferentNumbersOfCellsShareTheColumns(t *testing.T) {
	t.Parallel()

	opts := Options{
		Question:   "Q",
		Header:     cells("one", "two", "three"),
		Rows:       []Row{{Cells: cells("a")}, {Cells: cells("b", "c", "d", "extra")}, {}},
		Bottom:     func(State) string { return "" },
		Translator: words(t, i18n.English),
	}

	got := shown(resized(opts, choiceOne, 32, 24))

	want := []string{
		" ┌ Q ─────────────────────────┐",
		" │     one  two  three        │",
		" │ › ○ a                      │",
		" │   ○ b    c    d      extra │",
		" │   ○                        │",
		" └────────────────────────────┘",
	}

	if diff := cmp.Diff(want, got[:6]); diff != "" {
		t.Errorf("ragged rows (-want +got):\n%s", diff)
	}
}

func TestRender_TheCursorIsAlwaysOnARowInSight(t *testing.T) {
	t.Parallel()

	opts := phpBox(t)
	opts.Rows = manyRows(30)
	opts.Start = 0

	m := resized(opts, choiceOne, 80, 24)
	play(m, repeat("down", 15)...)

	rows := 0
	cursors := 0

	for _, line := range shown(m) {
		if strings.HasPrefix(line, " │") {
			rows++
		}

		if strings.HasPrefix(line, " │ ›") {
			cursors++
			if !strings.Contains(line, "row 16") {
				t.Errorf("the cursor is on %q, want row 16", line)
			}
		}
	}

	if rows != 12 || cursors != 1 {
		t.Errorf("the box shows %d rows with %d cursors, want 12 rows and 1 cursor", rows, cursors)
	}
}

func TestRender_TheBoxLeavesALineOfTheTerminalAboveIt(t *testing.T) {
	t.Parallel()

	opts := extensionsBox(t)
	opts.Rows = manyRows(30)

	for height := 8; height <= 24; height++ {
		got := len(shown(resized(opts, choiceSeveral, 80, height)))

		want := min(height-1, 5+1+12)

		if got != want {
			t.Errorf("in a terminal %d lines high the box has %d lines, want %d", height, got, want)
		}
	}
}
