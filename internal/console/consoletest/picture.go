package consoletest

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The sizes of a picture, in its units. A column is 0.6 of the size of the
// font, the advance of the usual fonts of fixed width, and every character is
// placed at its own column, so any of them draws the same shape.
const (
	columnWidth = 9
	rowHeight   = 20
	fontSize    = 15
	baseline    = 15
	margin      = 18
	titleBar    = 32
	// narrowest is the fewest columns of a picture, so its title bar fits.
	narrowest = 20
)

// The colors of the window that a picture draws, and its fonts, all of them of
// the system of who looks at it.
const (
	background = "#0d1117"
	foreground = "#e6edf3"
	fonts      = "ui-monospace, SFMono-Regular, Menlo, Consolas, 'Liberation Mono', 'DejaVu Sans Mono', monospace"
)

// paint is how a picture draws a tone: the color of its characters, the color
// behind them when it is a badge, and whether they are bold.
type paint struct {
	fill, back string
	bold       bool
}

// paints returns how a picture draws each tone, by the letter that an approved
// screen gives it. Every color of a character reads on what is behind it with
// a contrast of at least 4.5 to 1.
func paints() map[rune]paint {
	const (
		white, black        = "#ffffff", "#000000"
		green, red, yellow  = "#3fb950", "#ff7b72", "#d29922"
		cyan, faint, rule   = "#39c5cf", "#8b949e", "#7d8590"
		title, info, broken = "#005f87", "#1f6feb", "#b62324"
	)

	return map[rune]paint{
		' ': {fill: foreground}, 'S': {fill: white, bold: true},
		'g': {fill: green}, 'G': {fill: green, bold: true},
		'r': {fill: red}, 'R': {fill: red, bold: true},
		'y': {fill: yellow}, 'Y': {fill: yellow, bold: true},
		'c': {fill: cyan}, 'C': {fill: cyan, bold: true},
		'f': {fill: faint}, 'F': {fill: faint, bold: true}, '.': {fill: rule},
		't': {fill: white, back: title, bold: true}, 'i': {fill: white, back: info, bold: true},
		'd': {fill: black, back: green, bold: true}, 'w': {fill: black, back: yellow, bold: true},
		'e': {fill: white, back: broken, bold: true},
	}
}

// Picture compares docs/assets/<name>.svg, a picture of a terminal that the
// documentation shows, with what output leaves on a terminal, or rewrites it
// when the tests run with -update. The title of the picture is what its first
// two lines read.
func Picture(tb testing.TB, name, output string) {
	tb.Helper()

	got, err := drawing(output)
	if err != nil {
		tb.Fatalf("draw the picture %s: %v", name, err)
	}

	path := filepath.Join(repositoryRoot(tb), "docs", "assets", name+".svg")
	if updating(tb) {
		if err := os.WriteFile(path, got, 0o600); err != nil {
			tb.Fatalf("write %s: %v", path, err)
		}
	}

	want, err := os.ReadFile(path)
	if err != nil {
		tb.Fatalf("read the picture: %v", err)
	}

	if !bytes.Equal(got, want) {
		tb.Errorf("%s is not what phpv prints now: run this test with -update and look at the picture", path)
	}
}

// drawing returns the SVG of a terminal window that shows what output leaves
// on a terminal. It fails on a color that no tone of phpv has.
func drawing(output string) ([]byte, error) {
	lines := newTerminal(output).lines()

	columns := narrowest
	for _, l := range lines {
		columns = max(columns, len(l.chars))
	}

	width, height := 2*margin+columns*columnWidth, titleBar+len(lines)*rowHeight+margin

	var out bytes.Buffer

	fmt.Fprintf(&out, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" role="img">`+"\n", width, height, width, height)
	fmt.Fprintf(&out, "<title>%s</title>\n", escaped(titleOf(lines)))
	fmt.Fprintf(&out, `<rect width="%d" height="%d" rx="8" fill="%s"/>`+"\n", width, height, background)

	for i, color := range []string{"#ff5f57", "#febc2e", "#28c840"} {
		fmt.Fprintf(&out, `<circle cx="%d" cy="%d" r="6" fill="%s"/>`+"\n", margin+6+i*20, titleBar/2, color)
	}

	fmt.Fprintf(&out, `<g font-family="%s" font-size="%d">`+"\n", fonts, fontSize)

	for row, l := range lines {
		if err := drawLine(&out, l, titleBar+row*rowHeight); err != nil {
			return nil, fmt.Errorf("line %d: %w", row+1, err)
		}
	}

	out.WriteString("</g>\n</svg>\n")

	return out.Bytes(), nil
}

// titleOf returns what the first two lines that say something read.
func titleOf(lines []screenLine) string {
	var said []string

	for _, l := range lines {
		if words := Collapsed(string(l.chars)); words != "" && len(said) < 2 {
			said = append(said, words)
		}
	}

	if len(said) == 0 {
		return "An empty terminal"
	}

	return strings.Join(said, ", ")
}

// stretch is a run of columns of a line that one element draws: characters of
// one tone, side by side. The lines of a box go apart from the rest.
type stretch struct {
	column int
	tone   rune
	ruled  bool
	text   []rune
}

// stretches returns the runs of l. A space shows only in a badge.
func stretches(l screenLine) []stretch {
	var runs []stretch

	for column, char := range l.chars {
		tone := l.tones[column]
		if char == ' ' && tone == ' ' {
			continue
		}

		ruled := strings.ContainsRune("─═", char)

		if n := len(runs) - 1; n >= 0 && runs[n].tone == tone && runs[n].ruled == ruled && runs[n].column+len(runs[n].text) == column {
			runs[n].text = append(runs[n].text, char)
			continue
		}

		runs = append(runs, stretch{column: column, tone: tone, ruled: ruled, text: []rune{char}})
	}

	return runs
}

// drawLine writes the elements of l, whose row starts at top.
func drawLine(out *bytes.Buffer, l screenLine, top int) error {
	all := paints()

	for _, run := range stretches(l) {
		look, ok := all[run.tone]
		if !ok {
			return fmt.Errorf("%q has a color that no tone of phpv has", string(run.text))
		}

		if look.back != "" {
			fmt.Fprintf(out, `<rect x="%d" y="%d" width="%d" height="%d" fill="%s"/>`+"\n",
				margin+run.column*columnWidth, top, len(run.text)*columnWidth, rowHeight, look.back)
		}

		drawText(out, run, look, top+baseline)
	}

	return nil
}

// drawText writes the characters of run at y. Each one has its own column.
// The lines of a box stretch over theirs, so they join in any font.
func drawText(out *bytes.Buffer, run stretch, look paint, y int) {
	weight := ""
	if look.bold {
		weight = ` font-weight="bold"`
	}

	columns := make([]string, len(run.text))
	for i := range columns {
		columns[i] = fmt.Sprint(margin + (run.column+i)*columnWidth)
	}

	place := fmt.Sprintf(`x="%s"`, strings.Join(columns, " "))
	if run.ruled {
		place = fmt.Sprintf(`x="%s" textLength="%d" lengthAdjust="spacingAndGlyphs"`, columns[0], len(run.text)*columnWidth)
	}

	fmt.Fprintf(out, `<text %s y="%d" fill="%s"%s>%s</text>`+"\n", place, y, look.fill, weight, escaped(strings.ReplaceAll(string(run.text), " ", "\u00a0")))
}

// escaped returns text as the content of an element of XML.
func escaped(text string) string {
	var out strings.Builder

	// A strings.Builder takes every write.
	_ = xml.EscapeText(&out, []byte(text))

	return out.String()
}
