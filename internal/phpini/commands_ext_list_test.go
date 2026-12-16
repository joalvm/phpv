package phpini

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// listService returns a service whose global layer turns gd on and whose
// layer of 8.5 turns it off, and the opcache that only 8.4 has stays as it
// is.
func listService(t *testing.T) *Service {
	t.Helper()

	h, s := newTestService(t)
	writeLayerFile(t, h, "", "[extensions]\ngd = true\n")
	writeLayerFile(t, h, "8.5", "[extensions]\ngd = false\n")

	return s
}

func TestExtCommands_ListShowsWhatALayerSaysUnlessItTurnsOnWhatTheVersionLacks(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	// 8.5 has no DLL of opcache, and no version has one of legacy or
	// nothing. A layer that turns an extension off says off even then; a
	// layer that turns on what is not there, as when a DLL goes after the
	// layer was written, and a layer that says nothing, read missing.
	writeLayerFile(t, h, "8.5", "[extensions]\nopcache = false\nlegacy = false\nnothing = true\n")

	// The document keeps saying what each layer says and what each version
	// does with it: the version has no DLL whatever the layer says.
	matrix, err := s.ExtensionMatrix("8.5")
	if err != nil {
		t.Fatal(err)
	}

	got := map[string][2]string{}
	for _, row := range matrix.Extensions {
		got[row.Name] = [2]string{string(row.Layers["8.5"]), string(row.Effective["8.5"])}
	}

	want := map[string][2]string{
		"gd":      {"inherit", "off"},
		"legacy":  {"off", "missing"},
		"nothing": {"on", "missing"},
		"opcache": {"off", "missing"},
		"xdebug":  {"inherit", "off"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("ExtensionMatrix(8.5) layers and effective states (-want +got):\n%s", diff)
	}
}

func TestExtCommands_ListPrintsTheMatrixAsTheDocument(t *testing.T) {
	t.Parallel()

	s := listService(t)

	got := runCommand(t, "en", s, "ext", "list", "--json", "--php", "8.5")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv ext list --json --php 8.5 = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	for _, want := range []string{`"versions": [`, `"name": "gd"`, `"global": "on"`, `"8.5": "off"`, `"name": "xdebug"`} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("phpv ext list --json --php 8.5 = %q, want it to hold %q", got.stdout, want)
		}
	}

	if strings.Contains(got.stdout, "8.4") {
		t.Errorf("phpv ext list --json --php 8.5 = %q, want no column of 8.4", got.stdout)
	}
}

// The exit code of a --php that is no minor version belongs to the error
// table of versions, which phpini cannot import: the tests of app cover
// it.
func TestExtCommands_ListReportsItsUsageAndItsErrors(t *testing.T) {
	t.Parallel()

	s := listService(t)

	tests := []struct {
		name string
		args []string
		exit int
		text string
	}{
		{name: "an_argument", args: []string{"ext", "list", "gd"}, exit: 2, text: "phpv ext list"},
		{name: "not_installed", args: []string{"ext", "list", "--php", "8.3"}, exit: 1, text: "PHP 8.3 is not installed"},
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
