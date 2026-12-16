package app_test

import (
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

func TestDoctor_PrintsItsHelpInEnglish(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, nil, "doctor", "--help")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv doctor --help = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestDoctor_PrintsItsHelpInSpanish(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, spanish(), "doctor", "--help")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv doctor --help = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestDoctor_BadUsageExitsTwo(t *testing.T) {
	t.Parallel()

	m := newMachine(t, nil)

	cases := []struct {
		args   []string
		stderr string
	}{
		{args: []string{"doctor", "now"}, stderr: consoletest.ErrorBlock("The number of arguments of \"phpv doctor\" must be 0", "Run phpv doctor --help")},
		{args: []string{"doctor", "--fix"}, stderr: consoletest.ErrorBlock("Unknown flag \"--fix\"", "Run phpv doctor --help")},
	}

	for _, tc := range cases {
		assertOutput(t, tc.args, m.run(tc.args...), failed(2, tc.stderr))

		if got := m.in("es").run(tc.args...); got.code != 2 || got.stdout != "" || got.stderr == tc.stderr {
			t.Errorf("phpv %v in Spanish = %+v, want exit 2, nothing on stdout and the error in Spanish", tc.args, got)
		}
	}
}

func TestDoctor_WithoutAPhpvFolderSaysWhatToSet(t *testing.T) {
	t.Parallel()

	// Neither PHPV_HOME nor LOCALAPPDATA is set.
	var nowhere machine

	message := "Neither PHPV_HOME nor LOCALAPPDATA is set"
	hint := "Set PHPV_HOME to the folder where phpv keeps its PHP versions"

	args := []string{"doctor"}
	assertOutput(t, args, nowhere.run(args...), failed(1, consoletest.ErrorBlock(message, hint)))
	assertJSON(t, nowhere, args, 1, errorJSON("no_home", message, hint))
}
