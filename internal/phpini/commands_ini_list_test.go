package phpini

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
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

func TestIniCommands_ListPrintsTheRowsThatHoldTheTextAsTheDocument(t *testing.T) {
	t.Parallel()

	got := runCommand(t, "en", listedSettings(t), "ini", "list", "--json", "ERROR_LOG")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv ini list --json = %+v, want exit 0 and nothing on stderr", got)
	}

	var document map[string]any
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
		t.Fatalf("phpv ini list --json printed %q: %v", got.stdout, err)
	}

	want := map[string]any{
		"versions": []any{"8.4", "8.5"},
		"settings": []any{map[string]any{
			"directive": "error_log",
			"values":    map[string]any{"8.4": `C:\José\php.log`, "8.5": ""},
			"set_by":    map[string]any{"8.4": "global", "8.5": "version"},
			"global":    `C:\José\php.log`,
		}},
		"notices": []any{},
	}

	if diff := cmp.Diff(want, document); diff != "" {
		t.Errorf("phpv ini list --json (-want +got):\n%s", diff)
	}
}

func TestIniCommands_ListDocumentHasNullWhereAPHPLacksTheDirectiveAndBaseWhereNobodySetIt(t *testing.T) {
	t.Parallel()

	got := runCommand(t, "en", listedSettings(t), "ini", "list", "--json", "nosuch")

	var document SettingList
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil || got.code != 0 {
		t.Fatalf("phpv ini list --json = %+v: %v", got, err)
	}

	want := []SettingValues{{
		Directive: "nosuch.directive",
		Values:    map[string]*string{"8.4": nil, "8.5": nil},
		SetBy:     map[string]string{"8.4": SettingFromGlobal, "8.5": SettingFromGlobal},
		Global:    new("1"),
	}}
	if diff := cmp.Diff(want, document.Settings); diff != "" {
		t.Errorf("settings of nosuch (-want +got):\n%s", diff)
	}

	none := runCommand(t, "en", listedSettings(t), "ini", "list", "--json", "precision")
	if !strings.Contains(strings.Join(strings.Fields(none.stdout), ""), `"set_by":{"8.4":"base","8.5":"base"}`) {
		t.Errorf("phpv ini list --json precision = %q, want base in both versions", none.stdout)
	}
}

func TestIniCommands_ListWithNoVersionInstalledPrintsEmptyLists(t *testing.T) {
	t.Parallel()

	h := home.New(t.TempDir(), home.Options{LockWait: testLockWait})

	got := runCommand(t, "en", New(h), "ini", "list", "--json")
	if want := `{"versions":[],"settings":[],"notices":[]}`; got.code != 0 || strings.Join(strings.Fields(got.stdout), "") != want {
		t.Errorf("phpv ini list --json = %+v, want %s", got, want)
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
		{name: "php_failed", args: []string{"ini", "list"}, exit: 1, text: "PHP 8.5 did not run to read its modules and settings."},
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
	if !strings.Contains(group.stdout, "Every directive, with its value in each version") {
		t.Errorf("phpv ini --help = %q, want it to list ini list", group.stdout)
	}

	command := runCommand(t, "es", s, "ini", "list", "--help")
	for _, want := range []string{"marcado con ■ donde lo fijaste tú", "phpv ini list [text]"} {
		if !strings.Contains(command.stdout, want) {
			t.Errorf("phpv ini list --help = %q, want it to hold %q", command.stdout, want)
		}
	}
}
