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

// opening is what a colored stderr gets before the first line of progress of
// a.zip.
const opening = "\n  Downloading a.zip\n"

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
		{name: "a_cell_fills_from_half_of_it", texts: english(), received: megabyte / 2, total: fiftyMB, want: bar(1, "  1 %  0.5 of 50.0 MB")},
		{name: "less_than_half_a_cell_stays_empty", texts: english(), received: megabyte / 4, total: fiftyMB, want: bar(0, "  0 %  0.2 of 50.0 MB")},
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

			c.Progress("a.zip", tc.received, tc.total)

			if stderr.String() != tc.want || stdout.Len() != 0 {
				t.Errorf("Progress(%d, %d) wrote stderr %q, stdout %q, want stderr %q and no stdout",
					tc.received, tc.total, stderr.String(), stdout.String(), tc.want)
			}
		})
	}
}

func TestProgress_NamesTheFileAndPaintsTheBarOnlyOnAColoredStderr(t *testing.T) {
	t.Parallel()

	colored := "\r  \x1b[36m" + strings.Repeat("█", 33) + "\x1b[0m" + "\x1b[2;90m" + strings.Repeat("░", 19) + "\x1b[0m" +
		"  64 %  " + "\x1b[90m32.0 of 50.0 MB\x1b[0m"

	tests := []struct {
		name string
		opts Options
		want string
	}{
		{name: "stderr_colored", opts: Options{StderrColor: true}, want: opening + colored},
		{name: "only_stdout_colored", opts: Options{Color: true}, want: bar(33, "  64 %  32.0 of 50.0 MB")},
		{name: "no_color", want: bar(33, "  64 %  32.0 of 50.0 MB")},
		{name: "megabytes_without_a_bar", opts: Options{StderrColor: true}, want: opening + "\r  \x1b[90m12.0 MB\x1b[0m"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tc.opts.StderrIsTerminal = true
			c, _, stderr := progressConsole(tc.opts)

			if tc.name == "megabytes_without_a_bar" {
				c.Progress("a.zip", 12*megabyte, -1)
			} else {
				c.Progress("a.zip", 32*megabyte, fiftyMB)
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

		c.Progress("a.zip", 32*megabyte, fiftyMB)
		c.Progress("a.zip", megabyte, -1)

		// With color the escape sequences are in the text and out of the width, so
		// the spaces that cover the rest are the same, and the name of the file
		// shows once.
		got, want := stderr.String(), long+short
		if color {
			got, want = stripSequences(got), opening+want
		}

		if got != want {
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

	c.Progress("a.zip", 5*megabyte, -1)
	c.ClearProgress()
	c.ClearProgress()

	if want := shown + erase; stderr.String() != want {
		t.Errorf("Progress() then ClearProgress() twice wrote %q, want %q", stderr.String(), want)
	}
}

func TestClearProgress_GoesBackToTheLineWhereTheBlockStartedOnAColoredStderr(t *testing.T) {
	t.Parallel()

	c, _, stderr := progressConsole(Options{StderrIsTerminal: true, StderrColor: true})

	c.Progress("a.zip", 32*megabyte, fiftyMB)
	before := stderr.Len()

	c.ClearProgress()

	// The bar is two lines below the empty one that opens the block.
	if want := "\r\x1b[2A\x1b[J"; stderr.String()[before:] != want {
		t.Errorf("ClearProgress() on a colored stderr wrote %q, want %q", stderr.String()[before:], want)
	}

	c.Progress("b.zip", 5*megabyte, -1)

	if want := "\n  Downloading b.zip\n"; !strings.Contains(stderr.String()[before:], want) {
		t.Errorf("Progress() of another file wrote %q, want it to name the file as %q", stderr.String()[before:], want)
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

			c.Progress("a.zip", 5*megabyte, -1)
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

			c.Progress("a.zip", 5*megabyte, -1)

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

	c.Progress("a.zip", 5*megabyte, -1)

	if err := c.Explain(errors.New("careful"), nil); err != nil {
		t.Fatalf("Explain() error = %v", err)
	}

	c.Progress("a.zip", megabyte, -1)

	// The error erased the line, so the shorter one that follows covers
	// nothing: it is not a rewrite of the eight columns.
	if want := shown + erase + "\n  ERROR  something unexpected happened.\n" + "\r  1.0 MB"; stderr.String() != want {
		t.Errorf("Progress(), Explain(), Progress() wrote %q, want %q", stderr.String(), want)
	}
}
