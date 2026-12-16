package console

import (
	"bytes"
	"strings"
	"testing"
)

// blocksConsole returns a console that writes on two buffers, with color on
// stdout when color is true, and on stderr when stderrColor is true.
func blocksConsole(opts Options) (*Console, *bytes.Buffer, *bytes.Buffer) {
	var stdout, stderr bytes.Buffer

	opts.Stdout, opts.Stderr = &stdout, &stderr
	if opts.Translator == nil {
		opts.Translator = english()
	}

	return New(opts), &stdout, &stderr
}

// allBlocks prints one block of each kind, in the order of a report that
// uses them all, and returns what the console wrote on stdout.
func allBlocks(t *testing.T, opts Options) string {
	t.Helper()

	c, stdout, _ := blocksConsole(opts)

	steps := []func() error{
		func() error { return c.Topic(BadgePHP, "fake.topic", 3) },
		func() error { return c.Info("fake.running", "8.5.14") },
		func() error {
			return c.Leader(Leader{Label: Value("php-8.5.14-Win32-vs17-x64.zip"), Datum: []Piece{Faint("fake.size", "32.7 MB")}, State: Done()})
		},
		func() error {
			return c.Leader(Leader{Label: Value("SHA-256"), State: Failed()})
		},
		func() error { return c.Section("fake.section") },
		func() error { return c.Leader(Leader{Label: Value("gd"), Datum: []Piece{Plain("fake.size", "on")}}) },
		func() error { return c.Warning("fake.kept", "8.4.28") },
		func() error { return c.Problem("fake.failed", "8.3.30") },
		func() error { return c.Detail("fake.for_everyone") },
		func() error { return c.Detail("fake.for_everyone") },
		func() error { return c.Next("fake.use_it", "8.5") },
		func() error { return c.Next("fake.use_it", "8.4") },
		func() error {
			return c.Table([][]Cell{{{Text: "extension"}, {Text: "all"}, {Text: "8.5"}}, {{Text: "gd"}, {Text: "on", Tone: ToneGood}, {Text: "·", Tone: ToneFaint}}})
		},
		func() error { return c.Done("fake.ready", "8.5.14") },
	}

	for _, step := range steps {
		if err := step(); err != nil {
			t.Fatalf("print a block: %v", err)
		}
	}

	return stdout.String()
}

func TestBlocks_AWholeReportWithoutColor(t *testing.T) {
	t.Parallel()

	assertGolden(t, []byte(allBlocks(t, Options{Translator: blockTexts()})))
}

func TestBlocks_AWholeReportWithColor(t *testing.T) {
	t.Parallel()

	assertGolden(t, []byte(allBlocks(t, Options{Translator: blockTexts(), Color: true})))
}

func TestBlocks_AnEmptyLineGoesBeforeEveryBlockAndNeverBetweenJoinedOnes(t *testing.T) {
	t.Parallel()

	got := allBlocks(t, Options{Translator: blockTexts()})

	// The leader lines, the title with its leader lines, the two details
	// and the two next steps are one block each.
	var blocks int

	for _, block := range strings.Split(got, "\n\n") {
		if strings.TrimSpace(block) != "" {
			blocks++
		}
	}

	if want := 10; blocks != want {
		t.Errorf("a report of 14 calls has %d blocks, want %d, in\n%s", blocks, want, got)
	}

	if !strings.HasPrefix(got, "\n  PHP  ") {
		t.Errorf("the first block starts %q, want an empty line before it", got[:12])
	}
}

func TestBlocks_AWordKeepsItsColumnWithoutColor(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		texts fakeTranslator
		call  func(c *Console) error
		want  string
	}{
		{
			name:  "english_info",
			texts: blockTexts(),
			call:  func(c *Console) error { return c.Info("fake.running", "8.5.14") },
			want:  "\n  INFO  Installing PHP 8.5.14.\n",
		},
		{
			name:  "english_warning",
			texts: blockTexts(),
			call:  func(c *Console) error { return c.Warning("fake.kept", "8.4.28") },
			want:  "\n  WARNING  PHP 8.4.28 was kept.\n",
		},
		{
			name:  "spanish_warning",
			texts: blockTextsInSpanish(),
			call:  func(c *Console) error { return c.Warning("fake.kept", "8.4.28") },
			want:  "\n  AVISO  Se conservó PHP 8.4.28.\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, stdout, _ := blocksConsole(Options{Translator: tc.texts})
			if err := tc.call(c); err != nil {
				t.Fatalf("print the block: %v", err)
			}

			if stdout.String() != tc.want {
				t.Errorf("block = %q, want %q", stdout.String(), tc.want)
			}
		})
	}
}

func TestBlocks_JSONWritesNoBlockAndOneDocument(t *testing.T) {
	t.Parallel()

	c, stdout, stderr := blocksConsole(Options{Translator: blockTexts(), JSON: true})

	steps := []func() error{
		func() error { return c.Topic(BadgePHP, "fake.topic", 3) },
		func() error { return c.Info("fake.running", "8.5.14") },
		func() error { return c.Leader(Leader{Label: Value("gd")}) },
		func() error { return c.Section("fake.section") },
		func() error { return c.Warning("fake.kept", "8.4.28") },
		func() error { return c.Problem("fake.failed", "8.3.30") },
		func() error { return c.Detail("fake.for_everyone") },
		func() error { return c.Next("fake.use_it", "8.5") },
		func() error { return c.Table([][]Cell{{{Text: "extension"}}, {{Text: "gd"}}}) },
		func() error { return c.Done("fake.ready", "8.5.14") },
	}

	for _, step := range steps {
		if err := step(); err != nil {
			t.Fatalf("print a block: %v", err)
		}
	}

	if stdout.Len() != 0 || stderr.Len() != 0 {
		t.Fatalf("blocks with --json wrote stdout %q and stderr %q, want nothing", stdout.String(), stderr.String())
	}

	if err := c.Document(result{Version: "8.5.14", Active: true}); err != nil {
		t.Fatalf("Document() error = %v", err)
	}

	assertGolden(t, stdout.Bytes())
}

func TestDocument_WritesNothingWithoutJSON(t *testing.T) {
	t.Parallel()

	c, stdout, stderr := blocksConsole(Options{})

	if err := c.Document(result{Version: "8.5.14"}); err != nil || stdout.Len() != 0 || stderr.Len() != 0 {
		t.Errorf("Document() without --json = %v, wrote %q and %q, want nothing", err, stdout.String(), stderr.String())
	}
}

func TestBlocks_StdoutAndStderrDecideTheirColorApart(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		opts       Options
		wantStdout bool
		wantStderr bool
	}{
		{name: "stdout_a_terminal_stderr_a_file", opts: Options{Color: true}, wantStdout: true},
		{name: "stdout_a_file_stderr_a_terminal", opts: Options{StderrColor: true}, wantStderr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tc.opts.Translator = english()
			c, stdout, stderr := blocksConsole(tc.opts)

			if err := c.Done("fake.ready", "8.5.14"); err != nil {
				t.Fatalf("Done() error = %v", err)
			}

			c.Report(errNotInstalled, testTable())

			if got := strings.Contains(stdout.String(), "\x1b"); got != tc.wantStdout {
				t.Errorf("stdout %q has an escape sequence = %v, want %v", stdout.String(), got, tc.wantStdout)
			}

			if got := strings.Contains(stderr.String(), "\x1b"); got != tc.wantStderr {
				t.Errorf("stderr %q has an escape sequence = %v, want %v", stderr.String(), got, tc.wantStderr)
			}
		})
	}
}

func TestBlocks_ReturnAFailedWrite(t *testing.T) {
	t.Parallel()

	c := New(Options{Stdout: failingWriter{}, Stderr: failingWriter{}, Translator: blockTexts()})

	if err := c.Info("fake.running", "8.5.14"); err == nil {
		t.Error("Info() on a failing stdout error = nil, want an error")
	}

	if err := c.Document(result{}); err != nil {
		t.Errorf("Document() without --json error = %v, want nil", err)
	}
}

// blockTexts returns the texts of english and those of the blocks that the
// tests print.
func blockTexts() fakeTranslator {
	texts := english()
	texts["fake.topic"] = "%d versions are installed."
	texts["fake.running"] = "Installing PHP %s."
	texts["fake.size"] = "%s"
	texts["fake.section"] = "Terminal"
	texts["fake.kept"] = "PHP %s was kept."
	texts["fake.failed"] = "PHP %s could not be updated."
	texts["fake.for_everyone"] = "`phpv use` changes it for every terminal."
	texts["fake.use_it"] = "Use it with `phpv use %s`"
	texts["fake.ready"] = "PHP %s is ready."

	return texts
}

// blockTextsInSpanish returns the texts of spanish and those of the blocks
// that the tests print.
func blockTextsInSpanish() fakeTranslator {
	texts := spanish()
	texts["fake.kept"] = "Se conservó PHP %s."

	return texts
}

func TestBlocks_ARunOfSpacesKeepsItsWidthUnlessTheLineBreaksThere(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("x", 72)

	tests := []struct {
		name string
		text string
		want string
	}{
		{name: "fits", text: "Change: one   On a screen: two", want: "\n  Change: one   On a screen: two\n"},
		{name: "breaks_there", text: long + "   tail", want: "\n  " + long + "\n  tail\n"},
		{name: "starts_with_spaces", text: "  one", want: "\n  one\n"},
		{name: "ends_with_spaces", text: "one   ", want: "\n  one\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			texts := english()
			texts["fake.spaced"] = tc.text

			c, stdout, _ := blocksConsole(Options{Translator: texts})
			if err := c.Detail("fake.spaced"); err != nil {
				t.Fatalf("print the detail: %v", err)
			}

			if stdout.String() != tc.want {
				t.Errorf("detail of %q = %q, want %q", tc.text, stdout.String(), tc.want)
			}
		})
	}
}

func TestBlocks_AListBreaksAfterItsCommasAndNeverInsideAName(t *testing.T) {
	t.Parallel()

	texts := english()
	texts["fake.list"] = "Off: %s"

	c, stdout, _ := blocksConsole(Options{Translator: texts})

	names := List{"alpha", "bravo charlie", "delta", "echo", strings.Repeat("f", 40), "golf"}
	if err := c.Detail("fake.list", names); err != nil {
		t.Fatalf("print the detail: %v", err)
	}

	want := "\n  Off: alpha, bravo charlie, delta, echo,\n  " + strings.Repeat("f", 40) + ", golf\n"
	if stdout.String() != want {
		t.Errorf("detail of a list = %q, want %q", stdout.String(), want)
	}
}
