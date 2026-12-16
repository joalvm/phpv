package console

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// infoLines prints one Info block with the text of key, in a console that has
// the texts of texts, and returns the lines of the block.
func infoLines(t *testing.T, opts Options, key string, args ...any) []string {
	t.Helper()

	c, stdout, _ := blocksConsole(opts)
	if err := c.Info(key, args...); err != nil {
		t.Fatalf("Info() error = %v", err)
	}

	return strings.Split(strings.TrimSuffix(strings.TrimPrefix(stdout.String(), "\n"), "\n"), "\n")
}

// wrapTexts returns the texts that the wrapping tests print.
func wrapTexts() fakeTranslator {
	texts := english()
	texts["fake.install"] = "Install it with `phpv install %s` and then use it"
	texts["fake.path"] = "The folder %s holds it"
	texts["fake.long"] = "one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen"
	texts["fake.lines"] = "first line\nsecond line"
	texts["fake.verbs"] = "%5d|%-6s|%q|%05.1f"

	return texts
}

func TestMarks_ACommandPrintsWithoutItsBackticksAndInTheAccentTone(t *testing.T) {
	t.Parallel()

	plain := infoLines(t, Options{Translator: wrapTexts()}, "fake.install", "8.5")
	if want := []string{"  INFO  Install it with phpv install 8.5 and then use it"}; strings.Join(plain, "\n") != want[0] {
		t.Errorf("Info() = %q, want %q", plain, want)
	}

	painted := infoLines(t, Options{Translator: wrapTexts(), Color: true}, "fake.install", "8.5")
	want := "  \x1b[1;97;44m INFO \x1b[0m  Install it with \x1b[36mphpv install 8.5\x1b[0m and then use it"

	if painted[0] != want {
		t.Errorf("Info() with color = %q, want %q", painted[0], want)
	}
}

func TestMarks_ABacktickThatAnArgumentBringsMarksNothing(t *testing.T) {
	t.Parallel()

	path := "C:\\tools\\a`b`c"

	tests := []struct {
		name  string
		color bool
		want  string
	}{
		{name: "without_color", want: "  INFO  The folder C:\\tools\\a`b`c holds it"},
		{name: "with_color", color: true, want: "  \x1b[1;97;44m INFO \x1b[0m  The folder C:\\tools\\a`b`c holds it"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := infoLines(t, Options{Translator: wrapTexts(), Color: tc.color}, "fake.path", path)
			if len(got) != 1 || got[0] != tc.want {
				t.Errorf("Info(path with two backticks) = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestMarks_AnArgumentKeepsTheVerbOfItsText(t *testing.T) {
	t.Parallel()

	got := infoLines(t, Options{Translator: wrapTexts()}, "fake.verbs", 42, "ab", "c d", 3.14159)

	want := "  INFO     42|ab    |\"c d\"|003.1"
	if len(got) != 1 || got[0] != want {
		t.Errorf("Info(verbs with flags, width and precision) = %q, want %q", got, want)
	}
}

func TestWrap_BreaksBetweenWordsAndAlignsUnderTheFirstLetter(t *testing.T) {
	t.Parallel()

	got := infoLines(t, Options{Translator: wrapTexts()}, "fake.long")

	want := []string{
		"  INFO  one two three four five six seven eight nine ten eleven twelve thirteen",
		"        fourteen fifteen",
	}

	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("Info(long text) =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestWrap_AWarningAlignsUnderItsOwnWord(t *testing.T) {
	t.Parallel()

	c, stdout, _ := blocksConsole(Options{Translator: wrapTexts()})
	if err := c.Warning("fake.long"); err != nil {
		t.Fatalf("Warning() error = %v", err)
	}

	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")

	if len(lines) != 2 || !strings.HasPrefix(lines[1], strings.Repeat(" ", len("  WARNING  "))+"thirteen") {
		t.Errorf("Warning(long text) = %q, want its second line under the first letter of the text", lines)
	}
}

func TestWrap_APathWithSpacesStaysInOnePiece(t *testing.T) {
	t.Parallel()

	path := "C:\\" + strings.Repeat("some folder\\", 9) + "php.ini"
	if n := utf8.RuneCountInString(path); n < 100 {
		t.Fatalf("the path has %d characters, want 100 or more", n)
	}

	got := infoLines(t, Options{Translator: wrapTexts()}, "fake.path", path)

	want := []string{"  INFO  The folder", "        " + path, "        holds it"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("Info(path of 100 characters with spaces) =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestWrap_ALineThatEndsAtTheLastColumnStaysWhole(t *testing.T) {
	t.Parallel()

	room := lineWidth - len("  INFO  ")

	tests := []struct {
		name  string
		path  string
		lines int
	}{
		{name: "ends_at_column_79", path: strings.Repeat("x", room-len("The folder ")-len(" holds it")), lines: 1},
		{name: "one_past_column_79", path: strings.Repeat("x", room-len("The folder ")-len(" holds it")+1), lines: 2},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := infoLines(t, Options{Translator: wrapTexts()}, "fake.path", tc.path)
			if len(got) != tc.lines {
				t.Errorf("Info(text of %d columns) printed %d lines, want %d: %q", utf8.RuneCountInString(got[0]), len(got), tc.lines, got)
			}

			if tc.lines == 1 && utf8.RuneCountInString(got[0]) != lineWidth {
				t.Errorf("the line is %d columns wide, want %d", utf8.RuneCountInString(got[0]), lineWidth)
			}
		})
	}
}

func TestWrap_ALineBreakStartsAnAlignedLine(t *testing.T) {
	t.Parallel()

	got := infoLines(t, Options{Translator: wrapTexts()}, "fake.lines")

	want := []string{"  INFO  first line", "        second line"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("Info(text with a line break) = %q, want %q", got, want)
	}
}

func TestWrap_ACommandThatWrapsKeepsItsColorOnEachLine(t *testing.T) {
	t.Parallel()

	texts := wrapTexts()
	texts["fake.command"] = "Run `phpv ext enable gd ext enable gd ext enable gd ext enable gd ext enable gd`."

	got := infoLines(t, Options{Translator: texts, Color: true}, "fake.command")
	want := []string{
		"  \x1b[1;97;44m INFO \x1b[0m  Run \x1b[36mphpv ext enable gd ext enable gd ext enable gd ext enable gd ext\x1b[0m",
		"          \x1b[36menable gd\x1b[0m.",
	}

	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("Info(command that wraps) =\n%q\nwant\n%q", got, want)
	}
}

func TestText_HoldsNoMarkInWhatDescribeAndDiagnoseReturn(t *testing.T) {
	t.Parallel()

	err := &UserError{Code: "x", MessageKey: "fake.install", MessageArgs: []any{"8.5 a`b"}, HintKey: "console.usage_hint", HintArgs: []any{"phpv x --help"}}
	c := New(Options{Translator: wrapTexts()})

	message, hint := c.Describe(err, nil)
	if want := "Install it with phpv install 8.5 a`b and then use it"; message != want || hint != "Run phpv x --help" {
		t.Errorf("Describe() = %q, %q, want %q, %q", message, hint, want, "Run phpv x --help")
	}
}
