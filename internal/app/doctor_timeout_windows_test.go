package app_test

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// hangingDoctor is a healthy machine whose PHP never ends, with a wait of
// 300 milliseconds for the PHP that the doctor starts.
func hangingDoctor(t *testing.T) machine {
	t.Helper()

	m := healthyDoctor(t)
	phpexectest.Hang(t, filepath.Join(m.root, "versions", "8.5"))

	m.phpWait = 300 * time.Millisecond

	return m
}

func TestDoctor_APHPThatNeverEndsIsACheckThatCouldNotRunAndTheOthersGoOn(t *testing.T) {
	t.Parallel()

	m := hangingDoctor(t)
	php := filepath.Join(m.current(), "php.exe")
	composer := filepath.Join(m.root, "bin", "composer.exe")

	want := run{code: 1, stdout: "ok       PHP runs from " + php + ".\n" +
		"ok       Composer runs from " + composer + ".\n" +
		"ok       The Composer launcher is the one of phpv v0.2.0.\n" +
		"ok       The Visual C++ Redistributable 14.44 serves every installed PHP.\n" +
		"problem  " + php + " did not end within 0.3 seconds.\n" +
		"         Turn off what holds PHP, like a debugger that starts with every request, then run the command again.\n" +
		"ok       No php.ini was edited by hand.\n" +
		"skipped  The working folder has neither composer.json nor composer.lock.\n" +
		"ok       No other account can change what the phpv folder holds.\n"}

	assertOutput(t, []string{"doctor"}, m.run("doctor"), want)
}

func TestDoctor_APHPThatNeverEndsHasTheTimeoutOfItsCheckInTheDocument(t *testing.T) {
	t.Parallel()

	m := hangingDoctor(t)
	php := filepath.Join(m.current(), "php.exe")

	got := m.run("doctor", "--json")

	var document struct {
		Checks []struct {
			ID      string `json:"id"`
			Status  string `json:"status"`
			Message string `json:"message"`
			Hint    string `json:"hint"`
		} `json:"checks"`
		Problems int `json:"problems"`
	}

	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
		t.Fatalf("phpv doctor --json printed %q: %v", got.stdout, err)
	}

	type check struct{ Status, Message, Hint string }

	checks := map[string]check{}
	for _, c := range document.Checks {
		checks[c.ID] = check{c.Status, c.Message, c.Hint}
	}

	want := map[string]check{
		"php_in_path": {"ok", "PHP runs from " + php, ""},
		"php_ini_read": {
			"problem", php + " did not end within 0.3 seconds",
			"Turn off what holds PHP, like a debugger that starts with every request, then run the command again",
		},
	}

	for id, wantCheck := range want {
		if diff := cmp.Diff(wantCheck, checks[id]); diff != "" {
			t.Errorf("the check %s of phpv doctor --json (-want +got):\n%s", id, diff)
		}
	}

	if got.code != 1 || got.stderr != "" || document.Problems != 1 {
		t.Errorf("phpv doctor --json = exit %d, stderr %q, %d problems, want exit 1, nothing on stderr and 1 problem", got.code, got.stderr, document.Problems)
	}
}
