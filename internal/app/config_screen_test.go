package app_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/home"
)

// changeOneCell opens the screen with args on the machine, waits for its
// grid, and makes one change pending: the first extension, in the global
// layer, turned off.
func changeOneCell(t *testing.T, m machine, args ...string) *session {
	t.Helper()

	s := m.openScreen(t, false, args...)
	s.waitFor("curl")
	s.press("space")
	s.waitFor("1 change not saved")

	return s
}

// TestSession_WaitForFindsAPhraseWhereverTheFooterWraps checks that a wait
// finds a phrase of the footer whichever word the line of the footer
// breaks after: with a line break, with the cursor moved to the next line
// and nothing between the words, or with the indent of the next line.
func TestSession_WaitForFindsAPhraseWhereverTheFooterWraps(t *testing.T) {
	t.Parallel()

	const phrase = "Wait until it ends, then press ctrl+s"

	words := strings.Fields(phrase)
	for cut := 1; cut < len(words); cut++ {
		first, rest := strings.Join(words[:cut], " "), strings.Join(words[cut:], " ")

		for name, between := range map[string]string{
			"line_break":    "\r\n ",
			"cursor_moved":  "\x1b[24;2H",
			"nothing":       "",
			"two_line_ends": "\n\n",
		} {
			t.Run(fmt.Sprintf("%s_after_%d_words", name, cut), func(t *testing.T) {
				t.Parallel()

				stdout := &syncBuffer{}
				_, _ = stdout.Write([]byte("Another phpv holds the lock C:\\phpv\\.lock. " + first + between + rest + " again.\r\n"))

				(&session{t: t, stdout: stdout, stderr: &syncBuffer{}}).waitFor(phrase)
			})
		}
	}
}

func TestConfig_WithForceCtrlSOverwritesAPHPIniThatSomeoneEditedByHand(t *testing.T) {
	t.Parallel()

	m, edited := handEditedMachine(t)

	s := changeOneCell(t, m, "config", "--force")
	s.press("ctrl+s")
	s.waitFor("Applied. php.ini regenerated: 8.4, 8.5")

	got := s.quit()
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv config --force = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	ini := m.iniOf(t, "8.4")
	if ini == edited || strings.Contains(ini, "php_y.dll") || strings.Contains(ini, "memory_limit = 512M") {
		t.Errorf("the php.ini of 8.4 after ctrl+s with --force still holds the edits of the user:\n%s", ini)
	}
}

func TestConfig_WithoutForceCtrlSKeepsTheEditsAndShowsTheEditedHintOfTheScreen(t *testing.T) {
	t.Parallel()

	m, edited := handEditedMachine(t)

	s := changeOneCell(t, m, "config")
	s.press("ctrl+s")

	// The message is the one that the error table of app gives, and the
	// hint is the one of the screen, which names the two ways out.
	s.waitFor("Someone edited the php.ini of PHP 8.4 by hand")
	s.waitFor("Keep the edits with phpv ini import, or open the screen again with phpv config --force to overwrite them")

	got := s.quit()
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv config = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	if ini := m.iniOf(t, "8.4"); ini != edited {
		t.Errorf("the php.ini of 8.4 after ctrl+s without --force changed:\n%s", ini)
	}
}

func TestConfig_CtrlSWhileAnotherPhpvHoldsTheLockShowsItsMessageAndWorksOnceItEnds(t *testing.T) {
	t.Parallel()

	m := extMachine(t)

	s := changeOneCell(t, m, "config")

	lock, err := home.New(m.root, home.Options{}).Lock(t.Context())
	if err != nil {
		t.Fatalf("take the lock as another phpv: %v", err)
	}

	t.Cleanup(func() { _ = lock.Release() })

	started := time.Now()

	s.press("ctrl+s")

	// The message comes from the error table of app, as no table of the
	// phpini package maps a lock.
	s.waitFor("Another phpv holds the lock")
	s.waitFor("Wait until it ends, then press ctrl+s")

	// The wait is the one that the test sets, and not the 10 seconds of
	// the home package.
	if waited := time.Since(started); waited > 8*time.Second {
		t.Errorf("the screen waited %v for the lock, want the %v that the test set", waited, lockWait)
	}

	if err := lock.Release(); err != nil {
		t.Fatalf("release the lock: %v", err)
	}

	s.press("ctrl+s")
	s.waitFor("Applied. php.ini regenerated: 8.4, 8.5")

	if got := s.quit(); got.code != 0 || got.stderr != "" {
		t.Errorf("phpv config = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}
}

// TestConfig_PaintsOnlyWhenStdoutShowsColorAndNothingTurnsItOff paints a
// line that the screen shows green, with color forced on the program, as
// no test has a terminal. It cannot run in parallel: it sets the
// environment of the process, which the program of the screen reads.
func TestConfig_PaintsOnlyWhenStdoutShowsColorAndNothingTurnsItOff(t *testing.T) {
	t.Setenv("TTY_FORCE", "1")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")

	tests := []struct {
		name    string
		color   bool
		args    []string
		env     map[string]string
		painted bool
	}{
		{"stdout_with_color", true, []string{"config"}, nil, true},
		{"stdout_without_color", false, []string{"config"}, nil, false},
		{"no_color_flag", true, []string{"config", "--no-color"}, nil, false},
		{"no_color_variable", true, []string{"config"}, map[string]string{"NO_COLOR": "1"}, false},
		{"empty_no_color_variable", true, []string{"config"}, map[string]string{"NO_COLOR": ""}, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			m := newMachine(t, nil)
			for name, value := range test.env {
				m = m.withEnv(name, value)
			}

			s := m.openScreen(t, test.color, test.args...)
			s.waitFor("extension")

			// With nothing pending, an apply says so, in green.
			s.press("ctrl+s")
			s.waitFor("Nothing regenerated")

			got := s.quit()
			if got.code != 0 || got.stderr != "" {
				t.Fatalf("phpv %v = exit %d, stderr %q, want exit 0 and nothing on stderr", test.args, got.code, got.stderr)
			}

			if painted(got.stdout) != test.painted {
				t.Errorf("the screen of phpv %v with stdout color %v and env %v painted = %v, want %v:\n%q",
					test.args, test.color, test.env, painted(got.stdout), test.painted, got.stdout)
			}
		})
	}
}
