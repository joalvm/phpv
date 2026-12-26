package consoletest_test

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

// codes returns the SGR codes that paint each tone of an approved screen.
func codes() map[rune]string {
	return map[rune]string{
		'S': "1", 'g': "32", 'G': "1;32", 'r': "91", 'R': "1;91", 'y': "33", 'Y': "1;33", 'c': "36", 'C': "1;36", 'f': "90", 'F': "1;90", '.': "2;90",
		't': "1;97;48;5;24", 'i': "1;97;44", 'd': "1;38;5;16;42", 'w': "1;38;5;16;43", 'e': "1;97;41",
	}
}

// printedAs returns what a command that prints the approved screen name writes
// on a terminal with color.
func printedAs(t *testing.T, name string) string {
	t.Helper()

	content, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "specs", "screens", name+".txt"))
	if err != nil {
		t.Fatal(err)
	}

	reads, tones, _ := strings.Cut(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n--- tones ---\n")
	letters, paint := strings.Split(tones, "\n"), codes()

	var out strings.Builder

	for i, line := range strings.Split(reads, "\n")[1:] {
		row := []rune(letters[i])

		for at, char := range []rune(line) {
			if at < len(row) && row[at] != ' ' {
				fmt.Fprintf(&out, "\x1b[%sm%c\x1b[0m", paint[row[at]], char)
			} else {
				out.WriteRune(char)
			}
		}

		out.WriteString("\n")
	}

	return out.String()
}

// failures is a test that keeps what it reports.
type failures struct {
	testing.TB

	reported []string
}

func (f *failures) Errorf(format string, args ...any) {
	f.reported = append(f.reported, fmt.Sprintf(format, args...))
}

func TestScreen_AcceptsEveryApprovedScreenPrintedAsItIs(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob(filepath.Join("..", "..", "..", "docs", "specs", "screens", "*.txt"))
	if err != nil || len(files) == 0 {
		t.Fatalf("the approved screens: %d files, %v", len(files), err)
	}

	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".txt")
		consoletest.Screen(t, name, printedAs(t, name))
	}
}

func TestScreen_FailsOnAnythingTheOwnerDidNotApprove(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		old, new string
	}{
		{name: "another_word", old: "V", new: "P"},
		{name: "another_tone", old: "\x1b[1;38;5;16;42mL", new: "\x1b[1;97;44mL"},
		{name: "no_tone", old: "\x1b[1;38;5;16;42mL\x1b[0m", new: "L"},
		{name: "a_line_more", old: "", new: "one line more\n"},
		{name: "an_empty_line_less", old: "\n\n", new: "\n"},
		{name: "another_indent", old: "  \x1b[90mV", new: "   \x1b[90mV"},
	}

	approved := strings.TrimLeft(printedAs(t, "use"), "\n")

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			changed := strings.Replace(approved, tc.old, tc.new, 1)
			if changed == approved {
				t.Fatalf("the screen use has no %q to change", tc.old)
			}

			got := &failures{TB: t}
			consoletest.Screen(got, "use", changed)

			if len(got.reported) != 1 || !strings.Contains(got.reported[0], "differs from the approved screen use") {
				t.Errorf("Screen() of a changed screen reported %q, want one difference", got.reported)
			}
		})
	}
}

func TestPart_ComparesTheLinesFromOneToTheRuleOfTheFooter(t *testing.T) {
	t.Parallel()

	lines := strings.SplitAfter(printedAs(t, "screen-extensions"), "\n")
	holding := func(text string) int {
		return slices.IndexFunc(lines, func(line string) bool { return strings.Contains(consoletest.Shown(line), text) })
	}
	start, end := holding("Alcance"), holding("──")

	if start < 0 || end < start {
		t.Fatalf("the screen screen-extensions has no line Alcance over its rule")
	}

	got := &failures{TB: t}
	consoletest.Part(got, "screen-extensions", "Alcance", strings.Join(lines[start:end], ""))

	if len(got.reported) != 0 {
		t.Errorf("Part() of the lines of the screen reported %q, want nothing", got.reported)
	}

	// The two lines over the rule are the text of the row of the cursor and the
	// blank under it.
	consoletest.Part(got, "screen-extensions", "Alcance", strings.Join(lines[start:end-2], ""))

	if len(got.reported) != 1 {
		t.Errorf("Part() without the text of the row reported %q, want one difference", got.reported)
	}
}

func TestScreen_AcceptsTheNumbersAndTheTimesOfEachRun(t *testing.T) {
	t.Parallel()

	got := &failures{TB: t}
	consoletest.Screen(got, "install", repainted(t, map[string]string{"32,7 MB": "9,1 MB", "2,4 s": "85 ms"}))

	if len(got.reported) != 0 {
		t.Errorf("Screen() with another size and another time reported %q, want nothing", got.reported)
	}
}

func TestScreen_ReadsNormalIntensityAsTheEndOfBold(t *testing.T) {
	t.Parallel()

	// A box that moves its cursor ends the bold of a name and paints the next
	// cell in one sequence, without a reset between them.
	screen := printedAs(t, "sync")
	drawn := "\x1b[1md\x1b[0m" + strings.Repeat(" ", 12) + "\x1b[90mp"

	if !strings.Contains(screen, drawn) {
		t.Fatalf("the screen sync has no gd followed by 12 columns and a faint p")
	}

	got := &failures{TB: t}
	consoletest.Screen(got, "sync", strings.Replace(screen, drawn, "\x1b[1md\x1b[12C\x1b[22;90mp", 1))

	if len(got.reported) != 0 {
		t.Errorf("Screen() of a box that ends bold with 22 reported %q, want nothing", got.reported)
	}
}

// repainted returns the approved screen install with each text of changes,
// which is faint, in the place of the one it names.
func repainted(t *testing.T, changes map[string]string) string {
	t.Helper()

	faint := func(text string) string {
		var out strings.Builder

		for _, char := range text {
			if char == ' ' {
				out.WriteRune(char)
			} else {
				fmt.Fprintf(&out, "\x1b[90m%c\x1b[0m", char)
			}
		}

		return out.String()
	}

	screen := printedAs(t, "install")

	for from, to := range changes {
		if !strings.Contains(screen, faint(from)) {
			t.Fatalf("the screen install has no faint %q", from)
		}

		screen = strings.Replace(screen, faint(from), faint(to), 1)
	}

	return screen
}

func TestKeyboard_ShowsWhatTheUserTypes(t *testing.T) {
	t.Parallel()

	var screen strings.Builder

	read, err := io.ReadAll(consoletest.Keyboard(&screen, "sí\n"))
	if err != nil || string(read) != "sí\n" || screen.String() != "sí\n" {
		t.Errorf("Keyboard(sí) read %q, %v and showed %q, want sí and a line break in both", read, err, screen.String())
	}
}

func TestShown_FollowsABoxThatMovesTheCursorInsteadOfDrawingAgain(t *testing.T) {
	t.Parallel()

	// A box hides the cursor while it runs, and then a line feed only goes
	// down, so the cursor moves where the next text goes.
	output := "one\n\x1b[?25lab\r\ncd\x1b[1A\x1b[3DXY\r\n\x1b[4CZ\x1b[?25h\nend and more\x1b[8D\x1b[K\n"

	if got, want := consoletest.Shown(output), "one\nXY\ncd  Z\nend\n"; got != want {
		t.Errorf("Shown(%q) = %q, want %q", output, got, want)
	}
}
