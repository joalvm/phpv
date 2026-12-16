package console

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// shown is a line of progress of five characters, and erase is what takes
// it off the screen.
const (
	shown = "abcde"
	erase = "\r     \r"
)

// progressConsole returns a console on two buffers whose stderr is a
// terminal unless opts says otherwise through its other fields.
func progressConsole(opts Options) (*Console, *bytes.Buffer, *bytes.Buffer) {
	var stdout, stderr bytes.Buffer

	opts.Stdout, opts.Stderr, opts.Translator = &stdout, &stderr, english()

	return New(opts), &stdout, &stderr
}

func TestProgress_RewritesTheLineAndCoversTheRestOfALongerOne(t *testing.T) {
	t.Parallel()

	c, stdout, stderr := progressConsole(Options{StderrIsTerminal: true})

	c.Progress("12.4 of 35.0 MB (35%)")
	c.Progress("1.0 of 35.0 MB (2%)")
	c.Progress("1.1 of 35.0 MB (3%)")

	want := "\r12.4 of 35.0 MB (35%)" + "\r1.0 of 35.0 MB (2%)" + "  " + "\r1.1 of 35.0 MB (3%)"
	if stderr.String() != want || stdout.Len() != 0 {
		t.Errorf("three calls of Progress wrote stderr %q, stdout %q, want stderr %q and no stdout", stderr.String(), stdout.String(), want)
	}
}

func TestClearProgress_ErasesTheLineOnceAndThenWritesNothing(t *testing.T) {
	t.Parallel()

	c, _, stderr := progressConsole(Options{StderrIsTerminal: true})

	c.ClearProgress()

	if stderr.Len() != 0 {
		t.Fatalf("ClearProgress() with no line wrote %q, want nothing", stderr.String())
	}

	c.Progress(shown)
	c.ClearProgress()
	c.ClearProgress()

	if want := "\r" + shown + erase; stderr.String() != want {
		t.Errorf("Progress() then ClearProgress() twice wrote %q, want %q", stderr.String(), want)
	}
}

func TestProgress_CountsCharactersAndNotBytes(t *testing.T) {
	t.Parallel()

	c, _, stderr := progressConsole(Options{StderrIsTerminal: true})

	c.Progress("ñandú 12,4")
	c.Progress("ñu")
	c.ClearProgress()

	want := "\rñandú 12,4" + "\rñu" + strings.Repeat(" ", 8) + "\r" + "  " + "\r"
	if stderr.String() != want {
		t.Errorf("Progress() of ten characters, then two, then ClearProgress() wrote %q, want %q", stderr.String(), want)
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

			c.Progress(shown)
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
			call:       func(c *Console) error { _, err := c.Ask("Install it?"); return err },
			wantStderr: erase + "Install it? [Y/n] ",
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

			c.Progress(shown)

			if err := tc.call(c); err != nil {
				t.Fatalf("%s error = %v", tc.name, err)
			}

			if want := "\r" + shown + tc.wantStderr; stderr.String() != want || stdout.String() != tc.wantStdout {
				t.Errorf("%s after a line of progress wrote stderr %q, stdout %q, want stderr %q, stdout %q", tc.name, stderr.String(), stdout.String(), want, tc.wantStdout)
			}
		})
	}
}

func TestProgress_AfterAnotherOutputStartsOnAFreshLine(t *testing.T) {
	t.Parallel()

	c, _, stderr := progressConsole(Options{StderrIsTerminal: true})

	c.Progress(shown)

	if err := c.Warn("careful"); err != nil {
		t.Fatalf("Warn() error = %v", err)
	}

	c.Progress("ab")

	// The warning erased the line, so the short text that follows covers
	// nothing: it is not a rewrite of the five characters.
	if want := "\r" + shown + erase + "careful\n" + "\rab"; stderr.String() != want {
		t.Errorf("Progress(), Warn(), Progress() wrote %q, want %q", stderr.String(), want)
	}
}
