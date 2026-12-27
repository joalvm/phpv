package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/home"
)

// changeOneExtension opens the screen with args on the machine, goes to its
// Extensions tab, and makes one change pending: gd, turned on in every
// version.
func changeOneExtension(t *testing.T, m machine, args ...string) *session {
	t.Helper()

	s := m.openScreen(t, false, args...)
	s.openExtensions()
	s.waitFor("curl")
	s.press("/gd", "\r", "space")
	s.waitFor("ctrl+s save 1")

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

func TestBarePhpv_CtrlSOverAHandEditedPHPIniAsksAndAYesKeepsACopy(t *testing.T) {
	t.Parallel()

	m, edited := handEditedMachine(t)

	s := changeOneExtension(t, m)
	s.press("ctrl+s")
	s.waitFor("The php.ini of PHP 8.4 was edited by hand")
	s.press("y")
	s.waitFor("The old php.ini is saved as")

	got := s.quit()
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	if ini := m.iniOf(t, "8.4"); ini == edited {
		t.Errorf("the php.ini of 8.4 after a yes holds the edit:\n%s", ini)
	}

	kept, err := os.ReadFile(filepath.Join(m.version("8.4"), "php.ini.phpv-bak"))
	if err != nil || string(kept) != edited {
		t.Errorf("the backup of the php.ini of 8.4 = %q, %v, want the edit %q", kept, err, edited)
	}
}

func TestBarePhpv_CtrlSWhileAnotherPhpvHoldsTheLockShowsItsMessageAndWorksOnceItEnds(t *testing.T) {
	t.Parallel()

	m := extMachine(t)

	s := changeOneExtension(t, m)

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
		t.Errorf("phpv = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}
}

// TestConfig_PaintsOnlyWhenStdoutShowsColorAndNothingTurnsItOff paints a
// line that the screen shows green, with color forced on the program, as
// no test has a terminal. It cannot run in parallel: it sets the
// environment of the process, which the program of the screen reads.
func TestBarePhpv_PaintsOnlyWhenStdoutShowsColorAndNothingTurnsItOff(t *testing.T) {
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
		{"stdout_with_color", true, nil, nil, true},
		{"stdout_without_color", false, nil, nil, false},
		{"no_color_flag", true, []string{"--no-color"}, nil, false},
		{"no_color_variable", true, nil, map[string]string{"NO_COLOR": "1"}, false},
		{"empty_no_color_variable", true, nil, map[string]string{"NO_COLOR": ""}, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			m := extMachine(t)
			for name, value := range test.env {
				m = m.withEnv(name, value)
			}

			s := m.openScreen(t, test.color, test.args...)
			s.openExtensions()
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
