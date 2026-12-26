package consoletest

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"unicode"
)

// tonesMark is the line between what a screen reads and its tones.
const tonesMark = "--- tones ---"

// elapsed finds how long a step took, which a run measures in seconds or in
// milliseconds.
var elapsed = regexp.MustCompile(`0(,0)? m?s\b`)

// Keyboard returns the stdin of a user who types typed at the questions of a
// command, and what the terminal shows of it, which goes to screen.
func Keyboard(screen io.Writer, typed string) io.Reader {
	return io.TeeReader(iotest.OneByteReader(strings.NewReader(typed)), screen)
}

// Screen compares output, what a command wrote on a terminal with color and
// in Spanish, with the screen that the owner approved,
// docs/specs/screens/<name>.txt. They are equal when every line reads the
// same and has the same tones in the same places. What a run brings may
// differ: a number, how long something took, and so how many dots fill the
// line.
//
// The file holds the command, the screen as it shows, and the tones of the
// same lines, a letter per column, as "Approved screens" of
// docs/specs/terminal.md says.
func Screen(tb testing.TB, name, output string) {
	tb.Helper()

	compare(tb, name, newTerminal(output).lines(), readScreen(tb, name))
}

// Part compares output, the lines that a part of the full screen draws, with
// the lines of the approved screen name from the first one that holds from to
// the last one above the rule of the footer, as Screen compares them.
func Part(tb testing.TB, name, from, output string) {
	tb.Helper()

	screen := readScreen(tb, name)

	start := slices.IndexFunc(screen, func(l screenLine) bool { return strings.Contains(string(l.chars), from) })
	if start < 0 {
		tb.Fatalf("no line of the approved screen %s holds %q", name, from)
	}

	end := slices.IndexFunc(screen[start:], isRule)
	if end < 0 {
		end = len(screen) - start
	}

	compare(tb, name, newTerminal(output).lines(), trimmed(screen[start:start+end]))
}

// isRule reports the rule over the footer of the full screen.
func isRule(l screenLine) bool {
	return strings.HasPrefix(strings.TrimSpace(string(l.chars)), "──")
}

// compare reports the first line of got that differs from want, the lines of
// the approved screen name.
func compare(tb testing.TB, name string, got, want []screenLine) {
	tb.Helper()

	for i := range max(len(got), len(want)) {
		if line(got, i).comparable() != line(want, i).comparable() {
			tb.Errorf("line %d differs from the approved screen %s\ngot:\n%s\nwant:\n%s\n\nthe whole output:\n%s",
				i+1, name, line(got, i), line(want, i), text(got))

			return
		}
	}
}

// Shown returns what a terminal shows after output, without colors and without
// the empty lines at its start and at its end.
func Shown(output string) string {
	return text(newTerminal(output).lines())
}

// screenLine is a line of a screen: what it reads, and the tone of each
// column.
type screenLine struct {
	chars, tones []rune
}

// String returns the line as the file of a screen holds it.
func (l screenLine) String() string {
	return strings.TrimRight(string(l.chars), " ") + "\n" + strings.TrimRight(string(l.tones), " ")
}

// comparable returns the line as one text, with its tones between braces and
// without what a run may change: each number is one 0, and the dots of a leader
// line are one dot.
func (l screenLine) comparable() string {
	var out strings.Builder

	var last, lastTone rune

	for i, char := range l.chars {
		tone := l.tones[i]

		if unicode.IsDigit(char) {
			char = '0'
		}

		if char == last && tone == lastTone && mayRepeat(char, tone) {
			continue
		}

		last = char

		// A space between two words of one tone does not end it.
		if tone != lastTone && (char != ' ' || tone != ' ') {
			out.WriteString("{" + string(tone) + "}")

			lastTone = tone
		}

		out.WriteRune(char)
	}

	return elapsed.ReplaceAllString(strings.TrimRight(out.String(), " "), "0 s")
}

// mayRepeat reports a character that a run prints more or fewer times: a digit
// of a number, or a dot of a leader line.
func mayRepeat(char, tone rune) bool {
	return char == '0' || char == '.' && tone == '.'
}

// lines returns the lines that the terminal shows, from the first one that
// says something to the last one. The tone of a space shows only in a badge.
func (t *terminal) lines() []screenLine {
	var lines []screenLine

	for _, row := range t.rows {
		var l screenLine

		for _, c := range row {
			if c.char == ' ' && !strings.ContainsRune("tidwe", c.tone) {
				c.tone = ' '
			}

			l.chars, l.tones = append(l.chars, c.char), append(l.tones, c.tone)
		}

		lines = append(lines, l)
	}

	return trimmed(lines)
}

// trimmed returns lines without the empty ones at its start and at its end.
func trimmed(lines []screenLine) []screenLine {
	empty := func(l screenLine) bool { return strings.TrimSpace(string(l.chars)) == "" }

	for len(lines) > 0 && empty(lines[0]) {
		lines = lines[1:]
	}

	for len(lines) > 0 && empty(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}

	return lines
}

// line returns the line at i, or an empty one past the last.
func line(lines []screenLine, i int) screenLine {
	if i < len(lines) {
		return lines[i]
	}

	return screenLine{}
}

// text returns what lines read, without their tones.
func text(lines []screenLine) string {
	var out strings.Builder

	for _, l := range lines {
		out.WriteString(strings.TrimRight(string(l.chars), " ") + "\n")
	}

	return out.String()
}

// readScreen returns the lines of the approved screen name.
func readScreen(tb testing.TB, name string) []screenLine {
	tb.Helper()

	path := filepath.Join(repositoryRoot(tb), "docs", "specs", "screens", name+".txt")

	content, err := os.ReadFile(path)
	if err != nil {
		tb.Fatalf("read the approved screen: %v", err)
	}

	reads, tones, found := strings.Cut(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n"+tonesMark+"\n")
	if !found {
		tb.Fatalf("%s has no line %q", path, tonesMark)
	}

	_, reads, _ = strings.Cut(reads, "\n")
	shows, letters := strings.Split(reads, "\n"), strings.Split(tones, "\n")

	lines := make([]screenLine, len(shows))
	for i, show := range shows {
		lines[i] = screenLine{chars: []rune(show), tones: make([]rune, len([]rune(show)))}

		for at := range lines[i].tones {
			lines[i].tones[at] = ' '
			if i < len(letters) && at < len([]rune(letters[i])) {
				lines[i].tones[at] = []rune(letters[i])[at]
			}
		}
	}

	return trimmed(lines)
}

// repositoryRoot returns the folder of go.mod, above the package under test.
func repositoryRoot(tb testing.TB) string {
	tb.Helper()

	dir, err := os.Getwd()
	if err != nil {
		tb.Fatal(err)
	}

	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			tb.Fatal("no go.mod above the package under test")
		}

		dir = parent
	}
}
