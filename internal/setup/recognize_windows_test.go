package setup

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestRecognize_ExpandsTheVariablesOfPATHEntries(t *testing.T) {
	t.Parallel()

	f := newFixture(t, "")
	script, command := oldScript(t)

	f.env["OLD_PHPV"] = script

	// PHPV_HOME is not set in the process, as in a terminal that was open
	// before the old setup saved it: its entry still names the phpv folder.
	entries := []string{`%OLD_PHPV%\bin`, `%PHPV_HOME%\composer`, `%UNKNOWN%\bin`}

	got, err := f.service().recognize(entries)
	if err != nil {
		t.Fatalf("recognize() error = %v", err)
	}

	want := artifacts{
		commandEntries:  []string{`%OLD_PHPV%\bin`},
		script:          script,
		composerEntries: []string{`%PHPV_HOME%\composer`},
	}
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(artifacts{})); diff != "" {
		t.Errorf("recognize(%q) over the command folder %s (-want +got):\n%s", entries, command, diff)
	}
}
