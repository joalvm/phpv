package versions

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// damageEmpty gives h the folder of each minor version of minors with no
// php.exe.
func damageEmpty(t *testing.T, h home.Home, minors ...string) {
	t.Helper()

	for _, minor := range minors {
		if err := os.MkdirAll(filepath.Join(h.VersionsDir(), minor), 0o750); err != nil {
			t.Fatal(err)
		}
	}
}

// drawnDamagedList returns the setup of the screen list-damaged: 8.5 and 8.3
// installed with 8.5 active, and 8.4 damaged.
func drawnDamagedList(t *testing.T) scene {
	t.Helper()

	installed := map[string]string{"8.3": "8.3.30", "8.5": "8.5.13"}
	h := newFolder(t, installed)
	activate(t, h, "8.5")
	damageEmpty(t, h, "8.4")
	withExtensions(t, h, "8.5", "curl")
	writeGlobalLayer(t, h, "[extensions]\ncurl = true\n")
	generated(t, h, installed)

	return scene{service: serviceOf(h, Options{ProductVersion: readPatch})}
}

func TestScreens_ListDamaged(t *testing.T) {
	t.Parallel()

	assertScreen(t, "list-damaged", drawnDamagedList, "list")
}

// listed runs phpv list in English over h and returns its words with one
// space between them.
func listed(t *testing.T, h home.Home, args ...string) string {
	t.Helper()

	got := runCommand(t, i18n.English, serviceOf(h, Options{ProductVersion: readPatch}), append([]string{"list"}, args...)...)
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv list = %+v", got)
	}

	return collapsed(got.stdout)
}

// assertHolds fails unless got has every one of want and none of without.
func assertHolds(t *testing.T, got string, want, without []string) {
	t.Helper()

	for _, text := range want {
		if !strings.Contains(got, text) {
			t.Errorf("phpv list = %q, want %q", got, text)
		}
	}

	for _, text := range without {
		if strings.Contains(got, text) {
			t.Errorf("phpv list = %q, want no %q", got, text)
		}
	}
}

func TestCommands_ListOfDamagedVersions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		damaged []string
		healthy map[string]string
		active  string
		want    []string
		without []string
	}{
		{
			name: "only damaged ones", damaged: []string{"8.3", "8.4"},
			want:    []string{"0 versions installed", "Repair PHP 8.4 with phpv install 8.4", "Repair PHP 8.3 with phpv install 8.3", "PROBLEM"},
			without: []string{"No version is installed", "Switch:"},
		},
		{
			name: "the active one damaged", damaged: []string{"8.5"}, healthy: map[string]string{"8.4": "8.4.28"}, active: "8.5",
			want:    []string{"1 version installed", "is missing php.exe PROBLEM", "Switch: phpv use 8.4"},
			without: []string{"ACTIVE"},
		},
		{
			name: "no other healthy one to switch to", damaged: []string{"8.4"}, healthy: map[string]string{"8.5": "8.5.13"}, active: "8.5",
			want:    []string{"See the published ones"},
			without: []string{"Switch:"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			h := newFolder(t, test.healthy)
			damageEmpty(t, h, test.damaged...)

			if test.active != "" {
				activate(t, h, test.active)
			}

			assertHolds(t, listed(t, h), test.want, test.without)
		})
	}
}

func TestCommands_ListOfADamagedVersionFitsTheWindow(t *testing.T) {
	t.Parallel()

	for _, columns := range []int{50, 80, 160} {
		t.Run(strconv.Itoa(columns), func(t *testing.T) {
			t.Parallel()

			var screen bytes.Buffer

			execute(t, "es", console.Options{
				Stdout: &screen, Stderr: &screen, Width: func() int { return columns },
			}, drawnDamagedList(t).service, "list")

			got := consoletest.Shown(screen.String())
			for _, line := range strings.Split(got, "\n") {
				if utf8.RuneCountInString(line) > columns {
					t.Errorf("phpv list in %d columns printed a line of %d: %q", columns, utf8.RuneCountInString(line), line)
				}
			}

			for _, want := range []string{"le falta php.exe PROBLEMA", "phpv install 8.4"} {
				if !strings.Contains(collapsed(got), want) {
					t.Errorf("phpv list in %d columns = %q, want %q", columns, got, want)
				}
			}
		})
	}
}

func TestCommands_ListAsJSONMarksTheDamagedVersions(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": "8.5.13"})
	damageEmpty(t, h, "8.4")
	activate(t, h, "8.4")
	service := serviceOf(h, Options{ProductVersion: readPatch})

	want := map[string]any{"versions": []any{
		map[string]any{"minor": "8.4", "patch": "", "active": true, "damaged": true},
		map[string]any{"minor": "8.5", "patch": "8.5.13", "active": false, "damaged": false},
	}}

	got := runCommand(t, i18n.English, service, "list", "--json")
	if diff := cmp.Diff(want, decodeJSON(t, got)); diff != "" || got.stderr != "" {
		t.Errorf("phpv list --json = stderr %q, (-want +got):\n%s", got.stderr, diff)
	}
}

func TestCommands_ListRemoteMarksTheDamagedVersions(t *testing.T) {
	t.Parallel()

	// 8.1 has no support: a damaged folder of it still has a line.
	h := newFolder(t, nil)
	damageEmpty(t, h, "8.1", "8.4")
	activate(t, h, "8.4")
	server := phpbuildtest.NewServer(t, publishedUpTo86()...)
	server.SetSupport(t, supportedUpTo82())
	service := remoteServiceOf(h, sourcesOf(server))

	got := runCommand(t, i18n.English, service, "list", "--remote")
	text := collapsed(got.stdout)
	for _, want := range []string{"full support is missing php.exe PROBLEM", "no support is missing php.exe PROBLEM"} {
		if !strings.Contains(text, want) {
			t.Errorf("phpv list --remote = %q, want %q", text, want)
		}
	}

	fields, _ := decodeJSON(t, runCommand(t, i18n.English, service, "list", "--remote", "--json")).(map[string]any)
	versions, _ := fields["versions"].([]any)

	for _, entry := range versions {
		version, _ := entry.(map[string]any)
		damaged := version["minor"] == "8.4" || version["minor"] == "8.1"
		if version["damaged"] != damaged || damaged && version["installed_patch"] != "" {
			t.Errorf("phpv list --remote --json of %v = %v, want damaged %t with no installed patch", version["minor"], version, damaged)
		}
	}
}
