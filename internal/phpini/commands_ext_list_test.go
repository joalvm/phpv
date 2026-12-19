package phpini

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// sixScene is the scene of sixStates.
func sixScene(t *testing.T) scene {
	t.Helper()

	return serviceScene(sixStates(t))
}

// threeVersions returns a service of PHP 8.3, 8.4 and 8.5, whose global layer
// turns pdo_firebird on, and none of them can load its DLL.
func threeVersions(t *testing.T) *Service {
	t.Helper()

	build := syncBuild{dlls: []string{"pdo_firebird"}}
	h, s := newSyncService(t, map[string]syncBuild{"8.3": build, "8.4": build, "8.5": build})

	writeLayerFile(t, h, "", "[extensions]\npdo_firebird = true\n")

	if _, err := s.refresh(t.Context(), "", false); err != nil {
		t.Fatalf("refresh error = %v", err)
	}

	for _, minor := range []string{"8.3", "8.4", "8.5"} {
		phpexectest.CannotLoad(t, versionFolder(t, h, minor), "pdo_firebird")
	}

	return s
}

func TestExtList_English(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(t *testing.T) scene
		args  []string
	}{
		{
			name:  "two_versions",
			setup: sixScene,
			args:  []string{"ext", "list"},
		},
		{
			name:  "a_text_that_some_names_hold",
			setup: sixScene,
			args:  []string{"ext", "list", "pdo"},
		},
		{
			name:  "a_text_that_no_name_holds",
			setup: sixScene,
			args:  []string{"ext", "list", "zzz"},
		},
		{
			name:  "json_with_a_text",
			setup: sixScene,
			args:  []string{"ext", "list", "--json", "pdo"},
		},
		{
			name: "no_version_installed",
			setup: func(t *testing.T) scene {
				t.Helper()

				h := home.New(t.TempDir(), home.Options{LockWait: testLockWait})

				return serviceScene(h, New(h).WithClock(frozenClock()))
			},
			args: []string{"ext", "list"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertEnglish(t, tc.setup, tc.args...)
		})
	}
}

func TestExtList_ATextInAnyCaseFindsTheSameRows(t *testing.T) {
	t.Parallel()

	_, s := sixStates(t)

	lower := listedDocument(t, s, "pdo")
	upper := listedDocument(t, s, "PDO")

	if diff := cmp.Diff([]string{"pdo", "pdo_firebird"}, rowNames(lower)); diff != "" {
		t.Errorf("the rows of pdo (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff(lower, upper); diff != "" {
		t.Errorf("the document of PDO (-pdo +PDO):\n%s", diff)
	}

	// The topic says the text as it was typed.
	got := runCommand(t, "en", s, "ext", "list", "PDO")
	if want := `2 of 35 with "PDO" in the name`; !strings.Contains(got.stdout, want) {
		t.Errorf("phpv ext list PDO = %q, want it to hold %q", got.stdout, want)
	}
}

func TestExtList_WithAPHPGivesOneColumnAndOneCount(t *testing.T) {
	t.Parallel()

	_, s := sixStates(t)

	got := runCommand(t, "en", s, "ext", "list", "--php", "8.5")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv ext list --php 8.5 = %+v, want exit 0 and nothing on stderr", got)
	}

	if strings.Contains(got.stdout, "8.4") {
		t.Errorf("phpv ext list --php 8.5 = %q, want nothing of 8.4", got.stdout)
	}

	if want := ", 34 active in PHP 8.5\n"; !strings.Contains(got.stdout, want) {
		t.Errorf("phpv ext list --php 8.5 = %q, want it to hold %q", got.stdout, want)
	}

	header := slices.IndexFunc(strings.Split(got.stdout, "\n"), func(line string) bool { return strings.HasPrefix(line, "  extension") })
	if header < 0 {
		t.Fatalf("phpv ext list --php 8.5 = %q, want a header of the table", got.stdout)
	}

	if diff := cmp.Diff([]string{"extension", "8.5"}, strings.Fields(strings.Split(got.stdout, "\n")[header])); diff != "" {
		t.Errorf("the header of phpv ext list --php 8.5 (-want +got):\n%s", diff)
	}
}

// listedDocument runs phpv ext list --json with args, and returns the document
// that it prints.
func listedDocument(t *testing.T, s *Service, args ...string) LoadedExtensions {
	t.Helper()

	got := runCommand(t, "en", s, append([]string{"ext", "list", "--json"}, args...)...)
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv ext list --json %v = %+v, want exit 0 and nothing on stderr", args, got)
	}

	var doc LoadedExtensions
	if err := json.Unmarshal([]byte(got.stdout), &doc); err != nil {
		t.Fatalf("phpv ext list --json %v printed %q, which is no document: %v", args, got.stdout, err)
	}

	return doc
}

func TestExtList_TheDocumentOfATextKeepsWhatEveryVersionLoads(t *testing.T) {
	t.Parallel()

	_, s := sixStates(t)

	whole := listedDocument(t, s)
	some := listedDocument(t, s, "pdo")

	if diff := cmp.Diff(whole.Loaded, some.Loaded); diff != "" {
		t.Errorf("loaded of a text (-whole +text):\n%s", diff)
	}

	if diff := cmp.Diff([]string{"pdo", "pdo_firebird"}, rowNames(some)); diff != "" {
		t.Errorf("the rows of a text (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff(whole.Extensions[slices.IndexFunc(whole.Extensions, func(r LoadedRow) bool { return r.Name == "pdo" })], some.Extensions[0]); diff != "" {
		t.Errorf("the row of pdo with a text (-whole +text):\n%s", diff)
	}
}

func TestExtList_ThreeVersionsJoinAsTheLanguageSaysThem(t *testing.T) {
	t.Parallel()

	s := threeVersions(t)

	tests := []struct {
		lang i18n.Lang
		want []string
	}{
		{lang: "en", want: []string{
			"31, 30 active in PHP 8.5, 30 in PHP 8.4 and 30 in PHP 8.3\n",
			"PHP 8.3, 8.4 and 8.5 do not load pdo_firebird",
		}},
		{lang: "es", want: []string{
			"31, 30 activas en PHP 8.5, 30 en PHP 8.4 y 30 en PHP 8.3\n",
			"PHP 8.3, 8.4 y 8.5 no cargan pdo_firebird",
		}},
	}

	for _, tc := range tests {
		got := runCommand(t, tc.lang, s, "ext", "list")
		if got.code != 0 || got.stderr != "" {
			t.Fatalf("phpv ext list in %s = %+v, want exit 0 and nothing on stderr", tc.lang, got)
		}

		for _, want := range tc.want {
			if !strings.Contains(got.stdout, want) {
				t.Errorf("phpv ext list in %s = %q, want it to hold %q", tc.lang, got.stdout, want)
			}
		}
	}
}

func TestExtList_ReportsItsUsageAndItsErrorsBeforeAnyLine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(t *testing.T, h home.Home)
		args  []string
		exit  int
		text  string
	}{
		{name: "two_arguments", args: []string{"ext", "list", "pdo", "gd"}, exit: 2, text: "phpv ext list"},
		{name: "not_installed", args: []string{"ext", "list", "--php", "8.3"}, exit: 1, text: "PHP 8.3 is not installed"},
		{
			name: "a_php_that_does_not_start",
			setup: func(t *testing.T, h home.Home) {
				t.Helper()

				phpexectest.Refuse(t, versionFolder(t, h, "8.5"), 3, "php.exe: the code execution cannot proceed")
			},
			args: []string{"ext", "list"},
			exit: 1,
			text: "PHP 8.5 did not run to read its modules and settings",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := sixStates(t)
			if tc.setup != nil {
				tc.setup(t, h)
			}

			got := runCommand(t, "en", s, tc.args...)
			if got.code != tc.exit || got.stdout != "" || !strings.Contains(got.stderr, tc.text) {
				t.Errorf("phpv %v = exit %d, stdout %q, stderr %q, want exit %d, nothing on stdout and %q on stderr", tc.args, got.code, got.stdout, got.stderr, tc.exit, tc.text)
			}
		})
	}
}
