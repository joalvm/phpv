package console

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func TestBox_RunsTheBoxOnStderrAndInputBelowAnEmptyLine(t *testing.T) {
	t.Parallel()

	out, stdout, stderr := blocksConsole(Options{Stdin: strings.NewReader("keys"), StderrColor: true})

	err := out.Box(func(terminal Terminal) (bool, error) {
		typed, readErr := io.ReadAll(terminal.In)
		if readErr != nil || string(typed) != "keys" || !terminal.Color {
			t.Errorf("the terminal reads %q, %v with color %t, want the keys of stdin, with the color of stderr", typed, readErr, terminal.Color)
		}

		_, writeErr := io.WriteString(terminal.Out, "the box\n")

		return true, writeErr
	})
	if err != nil {
		t.Fatalf("Box() error = %v", err)
	}

	if got := stderr.String(); got != "\nthe box\n" || stdout.Len() != 0 {
		t.Errorf("Box() wrote %q on stderr and %q on stdout, want an empty line and the box on stderr", got, stdout.String())
	}
}

func TestBox_ABoxThatOpensWhereAnotherOneWentAwayTakesItsEmptyLine(t *testing.T) {
	t.Parallel()

	out, _, stderr := blocksConsole(Options{})

	for _, draw := range []func(Terminal) (bool, error){
		func(Terminal) (bool, error) { return false, nil },
		func(terminal Terminal) (bool, error) {
			_, err := io.WriteString(terminal.Out, "the second box\n")

			return true, err
		},
	} {
		if err := out.Box(draw); err != nil {
			t.Fatalf("Box() error = %v", err)
		}
	}

	if got, want := stderr.String(), "\nthe second box\n"; got != want {
		t.Errorf("two boxes, the first one gone, wrote %q on stderr, want %q: one empty line", got, want)
	}
}

func TestBox_TheBlockThatFollowsStartsWhereTheBoxLeftTheScreen(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		draw func(Terminal) (bool, error)
		want string
	}{
		{"a box that kept its lines leaves the empty line to the block", func(Terminal) (bool, error) { return true, nil }, "\n  INFO  PHP 8.5 is ready.\n"},
		{"a box that went away leaves the empty line above it", func(Terminal) (bool, error) { return false, nil }, "  INFO  PHP 8.5 is ready.\n"},
		{"a box that failed leaves nothing", func(Terminal) (bool, error) { return true, errors.New("no keys") }, "  INFO  PHP 8.5 is ready.\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			out, stdout, _ := blocksConsole(Options{Translator: blockTexts(), Width: func() int { return 80 }})
			_ = out.Box(tc.draw)

			if err := out.Info("fake.ready", "8.5"); err != nil {
				t.Fatalf("Info() error = %v", err)
			}

			if got := stdout.String(); got != tc.want {
				t.Errorf("the block after the box is %q, want %q", got, tc.want)
			}
		})
	}
}

func TestBox_OneBlockTakesTheEmptyLineThatABoxLeft(t *testing.T) {
	t.Parallel()

	info := func(c *Console) error { return c.Info("fake.ready", "8.5") }
	trace := func(c *Console) error { c.Trace("read %s", "php.ini"); return nil }
	box := func(c *Console) error { return c.Box(func(Terminal) (bool, error) { return true, nil }) }
	ask := func(c *Console) error { _, err := c.Ask("fake.ready", "8.5"); return err }

	const (
		ready    = "  INFO  PHP 8.5 is ready.\n"
		traced   = "  read php.ini\n"
		question = "  PHP 8.5 is ready. [yes/no]\n  › "
	)

	tests := []struct {
		name   string
		width  int
		first  func(*Console) error
		second func(*Console) error
		stdout string
		stderr string
	}{
		{"a_line_of_stderr_after_a_block", 80, info, trace, ready, "\n\n" + traced},
		{"a_block_after_a_line_of_stderr", 80, trace, info, "\n" + ready, "\n" + traced},
		{"a_box_after_a_block", 80, info, box, ready, "\n\n"},
		{"a_question_in_its_place", 80, ask, info, "\n" + ready, "\n" + question},
		{"a_block_in_a_file_takes_none", 0, info, trace, "\n" + ready, "\n" + traced},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			out, stdout, stderr := blocksConsole(Options{
				Translator:       blockTexts(),
				Verbose:          true,
				Stdin:            strings.NewReader("y\n"),
				StdinIsTerminal:  true,
				StderrIsTerminal: true,
				Width:            func() int { return tc.width },
			})

			gone := func(c *Console) error { return c.Box(func(Terminal) (bool, error) { return false, nil }) }
			for _, print := range []func(*Console) error{gone, tc.first, tc.second} {
				if err := print(out); err != nil {
					t.Fatalf("print after the box: %v", err)
				}
			}

			if stdout.String() != tc.stdout || stderr.String() != tc.stderr {
				t.Errorf("after a box that went away, stdout is %q and stderr %q, want %q and %q", stdout.String(), stderr.String(), tc.stdout, tc.stderr)
			}
		})
	}
}
