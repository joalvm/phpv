package console

import (
	"strings"
	"testing"
)

// gridOf prints rows in a console with or without color.
func gridOf(rows [][]Cell, color bool) string {
	return New(Options{Color: color}).Grid(rows)
}

func plain(text string) Cell { return Cell{Text: text} }

func TestGrid_AlignsEachColumnToItsWidestCell(t *testing.T) {
	t.Parallel()

	rows := [][]Cell{
		{plain("extension"), plain("global"), plain("8.5")},
		{plain("gd"), plain("on"), plain("·")},
		{plain("opcache"), plain("·"), plain("missing")},
	}

	want := "extension  global  8.5\n" +
		"gd         on      ·\n" +
		"opcache    ·       missing"

	if got := gridOf(rows, false); got != want {
		t.Errorf("Grid(rows) = %q, want %q", got, want)
	}
}

func TestGrid_CountsTheColumnsOfATerminal(t *testing.T) {
	t.Parallel()

	rows := [][]Cell{
		{plain("path"), plain("note")},
		{plain(`C:\Users\José`), plain("accent")},
		{plain(`C:\Users\Jose`), plain("ascii")},
		{plain("日本語"), plain("wide")},
	}

	want := "path           note\n" +
		`C:\Users\José  accent` + "\n" +
		`C:\Users\Jose  ascii` + "\n" +
		"日本語         wide"

	if got := gridOf(rows, false); got != want {
		t.Errorf("Grid(rows with letters beyond ASCII) = %q, want %q", got, want)
	}
}

func TestGrid_WritesNoEscapeByteWithColorOff(t *testing.T) {
	t.Parallel()

	rows := [][]Cell{
		{{Text: "extension", Tone: ToneStrong}, {Text: "global", Tone: ToneStrong}},
		{plain("gd"), {Text: "on", Tone: ToneGood}},
		{plain("intl"), {Text: "off", Tone: ToneBad}},
		{plain("xdebug"), {Text: "missing", Tone: ToneWarning}},
		{plain("curl"), {Text: "·", Tone: ToneFaint}},
	}

	got := gridOf(rows, false)
	if strings.Contains(got, "\x1b") {
		t.Errorf("Grid(rows) with color off = %q, want no escape byte", got)
	}

	want := "extension  global\ngd         on\nintl       off\nxdebug     missing\ncurl       ·"
	if got != want {
		t.Errorf("Grid(rows) with color off = %q, want %q", got, want)
	}
}

func TestGrid_PaintsEachToneAndKeepsThePaddingOutside(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		tone Tone
		want string
	}{
		{name: "plain", tone: TonePlain, want: "ab    x"},
		{name: "strong", tone: ToneStrong, want: "\x1b[1mab\x1b[0m    x"},
		{name: "good", tone: ToneGood, want: "\x1b[32mab\x1b[0m    x"},
		{name: "bad", tone: ToneBad, want: "\x1b[91mab\x1b[0m    x"},
		{name: "warning", tone: ToneWarning, want: "\x1b[33mab\x1b[0m    x"},
		{name: "faint", tone: ToneFaint, want: "\x1b[90mab\x1b[0m    x"},
		{name: "accent", tone: ToneAccent, want: "\x1b[36mab\x1b[0m    x"},
		{name: "a_tone_that_is_none", tone: Tone(99), want: "ab    x"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rows := [][]Cell{
				{{Text: "ab", Tone: tc.tone}, plain("x")},
				{plain("abcd"), plain("y")},
			}

			got, _, _ := strings.Cut(gridOf(rows, true), "\n")
			if got != tc.want {
				t.Errorf("Grid(row with tone %s) = %q, want %q", tc.name, got, tc.want)
			}
		})
	}
}

func TestGrid_KeepsTheColumnsAlignedByWhatShowsWithColorOn(t *testing.T) {
	t.Parallel()

	rows := [][]Cell{
		{{Text: "extension", Tone: ToneStrong}, {Text: "global", Tone: ToneStrong}, {Text: "8.5", Tone: ToneStrong}},
		{plain("gd"), {Text: "on", Tone: ToneGood}, {Text: "missing", Tone: ToneWarning}},
		{plain("intl"), {Text: "off", Tone: ToneBad}, {Text: "·", Tone: ToneFaint}},
	}

	var shown []string

	for line := range strings.SplitSeq(gridOf(rows, true), "\n") {
		shown = append(shown, stripSequences(line))
	}

	want := []string{"extension  global  8.5", "gd         on      missing", "intl       off     ·"}
	for i := range want {
		if shown[i] != want[i] {
			t.Errorf("line %d of Grid(rows) with color on shows %q, want %q", i, shown[i], want[i])
		}
	}
}

// stripSequences returns line without its SGR sequences.
func stripSequences(line string) string {
	var text strings.Builder

	for rest := line; rest != ""; {
		before, after, found := strings.Cut(rest, "\x1b[")
		text.WriteString(before)

		if !found {
			break
		}

		_, rest, _ = strings.Cut(after, "m")
	}

	return text.String()
}

func TestGrid_EndsNoLineInASpace(t *testing.T) {
	t.Parallel()

	rows := [][]Cell{
		{plain("name"), plain("value"), plain("last")},
		{plain("a"), plain("longer value"), plain("")},
		{plain("b"), plain(""), plain("")},
		{plain("c")},
	}

	for _, color := range []bool{false, true} {
		for line := range strings.SplitSeq(gridOf(rows, color), "\n") {
			if strings.HasSuffix(line, " ") {
				t.Errorf("Grid(rows) with color %t has the line %q, want no line to end in a space", color, line)
			}
		}
	}
}

func TestGrid_PrintsNothingForNoRowAndOneColumnForOne(t *testing.T) {
	t.Parallel()

	if got := gridOf(nil, true); got != "" {
		t.Errorf("Grid(no rows) = %q, want an empty text", got)
	}

	rows := [][]Cell{{{Text: "extension", Tone: ToneStrong}}, {plain("gd")}, {plain("opcache")}}

	want := "\x1b[1mextension\x1b[0m\ngd\nopcache"
	if got := gridOf(rows, true); got != want {
		t.Errorf("Grid(one column) = %q, want %q", got, want)
	}
}
