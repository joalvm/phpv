package phpini

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// listedSettings returns a service whose global layer sets error_log, to a
// path with a letter beyond ASCII, memory_limit and nosuch.directive, which
// no PHP knows, and whose layer of 8.5 sets error_log to the empty value.
// Version 8.5 is the active one.
func listedSettings(t *testing.T) *Service {
	t.Helper()

	h, s := newTestService(t)
	setOK(t, s, directive("", "error_log", `C:\José\php.log`))
	setOK(t, s, directive("", "memory_limit", "512M"))
	setOK(t, s, directive("", "nosuch.directive", "1"))
	setOK(t, s, directive("8.5", "error_log", ""))
	activate(t, h, "8.5")

	return s
}

func TestIniCommands_ListWithoutChangedAddsTheDirectivesThatPHPKnows(t *testing.T) {
	t.Parallel()

	got := runCommand(t, "en", listedSettings(t), "ini", "list")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv ini list = %+v, want exit 0 and nothing on stderr", got)
	}

	rows := map[string][]string{}

	for _, line := range strings.Split(strings.TrimSuffix(got.stdout, "\n"), "\n") {
		if fields := strings.Fields(line); len(fields) > 0 {
			rows[fields[0]] = fields[1:]
		}
	}

	want := map[string][]string{
		"upload_max_filesize": {"·", "·", "·", "2M"},
		"nosuch.directive":    {"1", "·", "·", "·"},
		"memory_limit":        {"512M", "·", "·", "512M"},
	}

	for name, cells := range want {
		if diff := cmp.Diff(cells, rows[name]); diff != "" {
			t.Errorf("phpv ini list, the cells of %s (-want +got):\n%s", name, diff)
		}
	}

	if len(rows) < 20 {
		t.Errorf("phpv ini list printed %d rows, want the header and a row for each directive that PHP knows", len(rows))
	}
}

func TestIniCommands_ListPrintsTheMatrixAsTheDocument(t *testing.T) {
	t.Parallel()

	got := runCommand(t, "en", listedSettings(t), "ini", "list", "--changed", "--json", "MEMORY")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv ini list --json = %+v, want exit 0 and nothing on stderr", got)
	}

	var document map[string]any
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
		t.Fatalf("phpv ini list --json printed %q: %v", got.stdout, err)
	}

	want := map[string]any{
		"versions":          []any{"8.4", "8.5"},
		"effective_version": "8.5",
		"settings": []any{map[string]any{
			"directive": "memory_limit",
			"global":    "512M",
			"layers":    map[string]any{"8.4": nil, "8.5": nil},
			"effective": "512M",
		}},
		"notices": []any{},
	}

	if diff := cmp.Diff(want, document); diff != "" {
		t.Errorf("phpv ini list --json (-want +got):\n%s", diff)
	}
}

func TestIniCommands_ListReportsItsUsageAndItsErrors(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	breakPHP(t, h, "8.5")

	tests := []struct {
		name string
		args []string
		exit int
		text string
	}{
		{name: "two_arguments", args: []string{"ini", "list", "a", "b"}, exit: 2, text: `The number of arguments of "phpv ini list" must be at most 1.`},
		{name: "not_installed", args: []string{"ini", "list", "--php", "8.3"}, exit: 1, text: "PHP 8.3 is not installed."},
		{name: "php_failed", args: []string{"ini", "list", "--changed"}, exit: 1, text: "PHP 8.5 did not run to read its modules and settings."},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := runCommand(t, "en", s, tc.args...)
			if got.code != tc.exit || got.stdout != "" || !strings.Contains(got.stderr, tc.text) {
				t.Errorf("phpv %v = exit %d, stdout %q, stderr %q, want exit %d and %q on stderr", tc.args, got.code, got.stdout, got.stderr, tc.exit, tc.text)
			}
		})
	}
}

func TestIniCommands_ListIsInTheHelpOfIni(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)

	group := runCommand(t, "en", s, "ini", "--help")
	if !strings.Contains(group.stdout, "Print the matrix of settings") {
		t.Errorf("phpv ini --help = %q, want it to list ini list", group.stdout)
	}

	command := runCommand(t, "es", s, "ini", "list", "--help")
	for _, want := range []string{"--changed", "Solo las directivas que fija una capa", "phpv ini list [text]"} {
		if !strings.Contains(command.stdout, want) {
			t.Errorf("phpv ini list --help = %q, want it to hold %q", command.stdout, want)
		}
	}
}
