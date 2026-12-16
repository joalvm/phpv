package console

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// A megabyte, and a file of 50 of them.
const (
	megabyte = 1 << 20
	fiftyMB  = 50 * megabyte
)

// shown is what the line of progress of 5 megabytes of a file of an unknown
// size prints, which is eight characters wide, and erase is what takes it off
// the screen.
const (
	shown = "\r  5.0 MB"
	erase = "\r        \r"
)

// progressConsole returns a console on two buffers whose stderr is a
// terminal unless opts says otherwise through its other fields.
func progressConsole(opts Options) (*Console, *bytes.Buffer, *bytes.Buffer) {
	var stdout, stderr bytes.Buffer

	opts.Stdout, opts.Stderr = &stdout, &stderr
	if opts.Translator == nil {
		opts.Translator = english()
	}

	return New(opts), &stdout, &stderr
}

// bar returns the line of progress that has full full cells out of 52, and
// after them rest.
func bar(full int, rest string) string {
	return "\r  " + strings.Repeat("█", full) + strings.Repeat("░", 52-full) + rest
}

func TestProgress_DrawsTheBarOfTheBytesReceived(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		texts    fakeTranslator
		received int64
		total    int64
		want     string
	}{
		{name: "nothing", texts: english(), total: fiftyMB, want: bar(0, "  0 %  0.0 of 50.0 MB")},
		{name: "one_percent_has_no_full_cell", texts: english(), received: megabyte / 2, total: fiftyMB, want: bar(0, "  1 %  0.5 of 50.0 MB")},
		{name: "a_part", texts: english(), received: 32 * megabyte, total: fiftyMB, want: bar(33, "  64 %  32.0 of 50.0 MB")},
		{name: "99_9_percent_rounds_down", texts: english(), received: fiftyMB * 999 / 1000, total: fiftyMB, want: bar(51, "  99 %  49.9 of 50.0 MB")},
		{name: "the_whole", texts: english(), received: fiftyMB, total: fiftyMB, want: bar(52, "  100 %  50.0 of 50.0 MB")},
		{name: "more_than_the_total", texts: english(), received: fiftyMB + 5*megabyte, total: fiftyMB, want: bar(52, "  100 %  55.0 of 50.0 MB")},
		{name: "no_total", texts: english(), received: 12 * megabyte, total: -1, want: "\r  12.0 MB"},
		{name: "a_total_of_zero", texts: english(), received: 12 * megabyte, want: "\r  12.0 MB"},
		{name: "nothing_of_no_total", texts: english(), total: -1, want: "\r  0.0 MB"},
		{name: "spanish_a_part", texts: spanish(), received: 32 * megabyte, total: fiftyMB, want: bar(33, "  64 %  32,0 de 50,0 MB")},
		{name: "spanish_no_total", texts: spanish(), received: 12 * megabyte, total: -1, want: "\r  12,0 MB"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, stdout, stderr := progressConsole(Options{StderrIsTerminal: true, Translator: tc.texts})

			c.Progress(tc.received, tc.total)

			if stderr.String() != tc.want || stdout.Len() != 0 {
				t.Errorf("Progress(%d, %d) wrote stderr %q, stdout %q, want stderr %q and no stdout",
					tc.received, tc.total, stderr.String(), stdout.String(), tc.want)
			}
		})
	}
}

func TestProgress_PaintsTheFullCellsInTheAccentToneAndTheRestFaintOnlyOnAColoredStderr(t *testing.T) {
	t.Parallel()

	colored := "\r  \x1b[36m" + strings.Repeat("█", 33) + "\x1b[0m" + "\x1b[90m" + strings.Repeat("░", 19) + "\x1b[0m" +
		"  64 %  " + "\x1b[90m32.0 of 50.0 MB\x1b[0m"

	tests := []struct {
		name string
		opts Options
		want string
	}{
		{name: "stderr_colored", opts: Options{StderrColor: true}, want: colored},
		{name: "only_stdout_colored", opts: Options{Color: true}, want: bar(33, "  64 %  32.0 of 50.0 MB")},
		{name: "no_color", want: bar(33, "  64 %  32.0 of 50.0 MB")},
		{name: "megabytes_without_a_bar", opts: Options{StderrColor: true}, want: "\r  \x1b[90m12.0 MB\x1b[0m"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tc.opts.StderrIsTerminal = true
			c, _, stderr := progressConsole(tc.opts)

			if tc.name == "megabytes_without_a_bar" {
				c.Progress(12*megabyte, -1)
			} else {
				c.Progress(32*megabyte, fiftyMB)
			}

			if stderr.String() != tc.want {
				t.Errorf("Progress() with %+v wrote %q, want %q", tc.opts, stderr.String(), tc.want)
			}
		})
	}
}

func TestProgress_RewritesTheLineAndCoversWhatRemainsOfALongerOne(t *testing.T) {
	t.Parallel()

	// The bar is 77 columns wide, and the line of 1.0 MB is 8.
	long := bar(33, "  64 %  32.0 of 50.0 MB")
	short := "\r  1.0 MB" + strings.Repeat(" ", 69)

	for _, color := range []bool{false, true} {
		c, _, stderr := progressConsole(Options{StderrIsTerminal: true, StderrColor: color})

		c.Progress(32*megabyte, fiftyMB)
		c.Progress(megabyte, -1)

		// With color the escape sequences are in the text and out of the width, so
		// the spaces that cover the rest are the same.
		got := stderr.String()
		if color {
			got = stripSequences(got)
		}

		if want := long + short; got != want {
			t.Errorf("a bar then a line of megabytes with color %v wrote %q, want %q", color, got, want)
		}
	}
}

func TestClearProgress_ErasesTheLineOnceAndThenWritesNothing(t *testing.T) {
	t.Parallel()

	c, _, stderr := progressConsole(Options{StderrIsTerminal: true})

	c.ClearProgress()

	if stderr.Len() != 0 {
		t.Fatalf("ClearProgress() with no line wrote %q, want nothing", stderr.String())
	}

	c.Progress(5*megabyte, -1)
	c.ClearProgress()
	c.ClearProgress()

	if want := shown + erase; stderr.String() != want {
		t.Errorf("Progress() then ClearProgress() twice wrote %q, want %q", stderr.String(), want)
	}
}

func TestClearProgress_CountsTheColumnsThatShowAndNotTheBytesOfColor(t *testing.T) {
	t.Parallel()

	c, _, stderr := progressConsole(Options{StderrIsTerminal: true, StderrColor: true})

	c.Progress(32*megabyte, fiftyMB)
	before := stderr.Len()

	c.ClearProgress()

	if want := "\r" + strings.Repeat(" ", 77) + "\r"; stderr.String()[before:] != want {
		t.Errorf("ClearProgress() after a bar of 77 columns on a colored stderr wrote %q, want %q", stderr.String()[before:], want)
	}
}

func TestProgress_WritesNothingWithoutATerminalOnStderrOrWithJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		opts Options
	}{
		{name: "stderr_is_no_terminal", opts: Options{}},
		{name: "json_on_a_terminal", opts: Options{StderrIsTerminal: true, JSON: true}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, stdout, stderr := progressConsole(tc.opts)

			c.Progress(5*megabyte, -1)
			c.ClearProgress()

			if stdout.Len() != 0 || stderr.Len() != 0 {
				t.Errorf("Progress() and ClearProgress() wrote stdout %q, stderr %q, want nothing", stdout.String(), stderr.String())
			}
		})
	}
}

func TestEveryOutput_ErasesTheLineBeforeItsFirstByte(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		opts       Options
		call       func(c *Console) error
		wantStdout string
		wantStderr string
	}{
		{
			name:       "print",
			call:       func(c *Console) error { return c.Print("done", nil) },
			wantStdout: "done\n",
			wantStderr: erase,
		},
		{
			name:       "warn",
			call:       func(c *Console) error { return c.Warn("careful") },
			wantStderr: erase + "careful\n",
		},
		{
			name:       "ask",
			opts:       Options{StdinIsTerminal: true, Stdin: strings.NewReader("y\n")},
			call:       func(c *Console) error { _, err := c.Ask("fake.install_it"); return err },
			wantStderr: erase + englishQuestion + waiting,
		},
		{
			name:       "report_an_error",
			call:       func(c *Console) error { c.Report(errors.New("boom"), nil); return nil },
			wantStderr: erase + errorBlock("something unexpected happened", "Report it"),
		},
		{
			name:       "report_an_incomplete_command",
			call:       func(c *Console) error { c.Report(ErrIncomplete, nil); return nil },
			wantStderr: erase,
		},
		{
			name:       "report_success",
			call:       func(c *Console) error { c.Report(nil, nil); return nil },
			wantStderr: erase,
		},
		{
			name:       "explain",
			call:       func(c *Console) error { return c.Explain(errors.New("boom"), nil) },
			wantStderr: erase + "\n  ERROR  something unexpected happened.\n",
		},
		{
			name:       "trace",
			opts:       Options{Verbose: true},
			call:       func(c *Console) error { c.Trace("took %d", 3); return nil },
			wantStderr: erase + "\n  took 3\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tc.opts.StderrIsTerminal = true
			c, stdout, stderr := progressConsole(tc.opts)

			c.Progress(5*megabyte, -1)

			if err := tc.call(c); err != nil {
				t.Fatalf("%s error = %v", tc.name, err)
			}

			if want := shown + tc.wantStderr; stderr.String() != want || stdout.String() != tc.wantStdout {
				t.Errorf("%s after a line of progress wrote stderr %q, stdout %q, want stderr %q, stdout %q", tc.name, stderr.String(), stdout.String(), want, tc.wantStdout)
			}
		})
	}
}

func TestProgress_AfterAnotherOutputStartsOnAFreshLine(t *testing.T) {
	t.Parallel()

	c, _, stderr := progressConsole(Options{StderrIsTerminal: true})

	c.Progress(5*megabyte, -1)

	if err := c.Warn("careful"); err != nil {
		t.Fatalf("Warn() error = %v", err)
	}

	c.Progress(megabyte, -1)

	// The warning erased the line, so the shorter one that follows covers
	// nothing: it is not a rewrite of the eight columns.
	if want := shown + erase + "careful\n" + "\r  1.0 MB"; stderr.String() != want {
		t.Errorf("Progress(), Warn(), Progress() wrote %q, want %q", stderr.String(), want)
	}
}
