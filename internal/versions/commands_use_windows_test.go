package versions

import (
	"fmt"
	"os"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/i18n"
)

func TestCommands_UseAsJSONKeepsTheWarningInTheResult(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": "8.5.13"})
	other := phpFolder(t)

	cases := []struct {
		path string
		want map[string]any
	}{
		{path: "", want: map[string]any{"minor": "8.5", "patch": "8.5.13", "path_warning": "php_not_in_path", "other_php": ""}},
		{path: other, want: map[string]any{"minor": "8.5", "patch": "8.5.13", "path_warning": "other_php_first", "other_php": other}},
	}

	for _, tc := range cases {
		service := serviceOf(h, Options{ProductVersion: readPatch, Getenv: pathOf(tc.path)})

		got := runCommand(t, i18n.English, service, "use", "8.5", "--json")
		if diff := cmp.Diff(tc.want, decodeJSON(t, got)); diff != "" || got.stderr != "" || got.code != 0 {
			t.Errorf("phpv use 8.5 --json with PATH %q = exit %d, stderr %q, (-want +got):\n%s", tc.path, got.code, got.stderr, diff)
		}
	}
}

func TestCommands_UsePrintsTheActivePatchAndWarnsAboutThePathOnStderr(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	activate(t, h, "8.4")
	other := phpFolder(t)
	sep := string(os.PathListSeparator)

	cases := []struct {
		name   string
		lang   i18n.Lang
		path   string
		stdout string
		stderr string
	}{
		{name: "current_first", lang: i18n.English, path: h.CurrentPath() + sep + other, stdout: "Using PHP 8.5 (8.5.13).\n"},
		{name: "spanish", lang: "es", path: h.CurrentPath(), stdout: "Usando PHP 8.5 (8.5.13).\n"},
		{name: "no_php", lang: i18n.English, path: "", stdout: "Using PHP 8.5 (8.5.13).\n",
			stderr: "No php is in the PATH. Run phpv setup, then open a new terminal.\n"},
		{name: "another_first", lang: "es", path: other + sep + h.CurrentPath(), stdout: "Usando PHP 8.5 (8.5.13).\n",
			stderr: "El primer php del PATH no es el de la versión activa: está en " + other + ".\n"},
	}

	for _, tc := range cases {
		service := serviceOf(h, Options{ProductVersion: readPatch, Getenv: pathOf(tc.path)})

		want := commandRun{stdout: tc.stdout, stderr: tc.stderr}
		if got := runCommand(t, tc.lang, service, "use", "8.5"); got != want {
			t.Errorf("%s: phpv use 8.5 = %+v, want %+v", tc.name, got, want)
		}
	}
}

func TestCommands_UseOfAVersionWithoutAPatchNamesItsMinorVersionOnce(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": "8.5.13"})
	noVersionResource := func(path string) (string, error) {
		return "", fmt.Errorf("read the product version of %s: no version resource", path)
	}
	service := serviceOf(h, Options{ProductVersion: noVersionResource, Getenv: pathOf(h.CurrentPath())})

	assertRun(t, runCommand(t, i18n.English, service, "use", "8.5"), "Using PHP 8.5.\n")
	assertRun(t, runCommand(t, "es", service, "use", "8.5"), "Usando PHP 8.5.\n")

	want := map[string]any{"minor": "8.5", "patch": "", "path_warning": "", "other_php": ""}
	if diff := cmp.Diff(want, decodeJSON(t, runCommand(t, i18n.English, service, "use", "8.5", "--json"))); diff != "" {
		t.Errorf("phpv use 8.5 --json of a php.exe without a version resource (-want +got):\n%s", diff)
	}
}
