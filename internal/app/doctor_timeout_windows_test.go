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

	got := m.run("doctor")
	if got.code != 1 || got.stderr != "" {
		t.Fatalf("phpv doctor = exit %d, stderr %q, want exit 1 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, m.withoutTemp(got.stdout))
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
