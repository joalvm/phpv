package console

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// linesOf returns the lines that rows take as a table, with or without color.
func linesOf(rows [][]Cell, color bool) []string {
	return New(Options{Color: color}).tableLines(rows)
}

func plain(text string) Cell { return Cell{Text: text} }

func TestTableLines_CountsTheColumnsOfATerminal(t *testing.T) {
	t.Parallel()

	rows := [][]Cell{
		{plain("path"), plain("note")},
		{plain(`C:\Users\José`), plain("accent")},
		{plain(`C:\Users\Jose`), plain("ascii")},
		{plain("日本語"), plain("wide")},
	}

	want := []string{"path            note", `C:\Users\José   accent`, `C:\Users\Jose   ascii`, "日本語          wide"}

	if got := linesOf(rows, false); !slices.Equal(got, want) {
		t.Errorf("tableLines(rows with letters beyond ASCII) = %q, want %q", got, want)
	}
}

func TestTableLines_PaintsEachToneAndKeepsThePaddingOutside(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		tone Tone
		want string
	}{
		{name: "plain", tone: TonePlain, want: "ab            x"},
		{name: "strong", tone: ToneStrong, want: "\x1b[1mab\x1b[0m            x"},
		{name: "good", tone: ToneGood, want: "\x1b[32mab\x1b[0m            x"},
		{name: "bad", tone: ToneBad, want: "\x1b[91mab\x1b[0m            x"},
		{name: "warning", tone: ToneWarning, want: "\x1b[33mab\x1b[0m            x"},
		{name: "faint", tone: ToneFaint, want: "\x1b[90mab\x1b[0m            x"},
		{name: "accent", tone: ToneAccent, want: "\x1b[36mab\x1b[0m            x"},
		{name: "a_tone_that_is_none", tone: Tone(99), want: "ab            x"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rows := [][]Cell{
				{{Text: "ab", Tone: tc.tone}, plain("x")},
				{plain("abcdefghijk"), plain("y")},
			}

			if got := linesOf(rows, true)[0]; got != tc.want {
				t.Errorf("tableLines(row with tone %s) = %q, want %q", tc.name, got, tc.want)
			}
		})
	}
}

func TestTableLines_KeepsTheColumnsAlignedByWhatShowsWithColorOn(t *testing.T) {
	t.Parallel()

	rows := [][]Cell{
		{{Text: "extension", Tone: ToneStrong}, {Text: "global", Tone: ToneStrong}, {Text: "8.5", Tone: ToneStrong}},
		{plain("gd"), {Text: "on", Tone: ToneGood}, {Text: "missing", Tone: ToneWarning}},
		{plain("intl"), {Text: "off", Tone: ToneBad}, {Text: "·", Tone: ToneFaint}},
	}

	var shown []string

	for _, line := range linesOf(rows, true) {
		shown = append(shown, stripSequences(line))
	}

	want := []string{"extension     global   8.5", "gd            on       missing", "intl          off      ·"}
	for i := range want {
		if shown[i] != want[i] {
			t.Errorf("line %d of tableLines(rows) with color on shows %q, want %q", i, shown[i], want[i])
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

func TestTableLines_EndsNoLineInASpace(t *testing.T) {
	t.Parallel()

	rows := [][]Cell{
		{plain("name"), plain("value"), plain("last")},
		{plain("a"), plain("longer value"), plain("")},
		{plain("b"), plain(""), plain("")},
		{plain("c")},
	}

	for _, color := range []bool{false, true} {
		for _, line := range linesOf(rows, color) {
			if strings.HasSuffix(line, " ") {
				t.Errorf("tableLines(rows) with color %t has the line %q, want no line to end in a space", color, line)
			}
		}
	}
}

// markedRows is a table with a cell of two tones, as phpv ini list draws a
// value that the user set.
func markedRows() [][]Cell {
	return [][]Cell{
		{plain("directive"), plain("8.4"), plain("8.5")},
		{plain("memory_limit"), {Text: "■", Tone: ToneAccent, Rest: []Toned{{Text: " "}, {Text: "-1", Tone: ToneStrong}}}, plain("128M")},
		{plain("precision"), plain("14"), plain("14")},
	}
}

func TestTable_PaintsEachPartOfACellAndMeasuresThemAll(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	c := New(Options{Stdout: &out, Color: true})
	if err := c.Table(markedRows()); err != nil {
		t.Fatalf("Table() error = %v", err)
	}

	assertGolden(t, out.Bytes())
}
