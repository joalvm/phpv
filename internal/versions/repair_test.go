package versions

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// damagedFolder returns a phpv folder where 8.5.12 is installed and active
// and the folder of 8.4 lacks its php.exe and holds files, by the path below
// it, and the Service of that folder, which installs from server.
func damagedFolder(t *testing.T, server *phpbuildtest.Server, files map[string]string) (home.Home, *Service) {
	t.Helper()

	h := newFolder(t, map[string]string{"8.5": "8.5.12"})
	activate(t, h, "8.5")
	writeGlobalLayer(t, h, "[extensions]\ncurl = true\n")
	damage(t, h, files)

	return h, installer(h, server)
}

// damage gives h a folder of 8.4 without php.exe that holds files.
func damage(t *testing.T, h home.Home, files map[string]string) {
	t.Helper()

	dir := filepath.Join(h.VersionsDir(), "8.4")
	if err := os.MkdirAll(filepath.Join(dir, "ext"), 0o750); err != nil {
		t.Fatal(err)
	}

	for name, content := range files {
		writeFile(t, filepath.Join(dir, name), content)
	}
}

func keepRuntime(_ context.Context, vc vcRuntimeResult) (vcRuntimeResult, error) { return vc, nil }

func repair84(t *testing.T, s *Service) installResult {
	t.Helper()

	got, err := s.install(t.Context(), "8.4", quiet{}, keepRuntime)
	if err != nil {
		t.Fatalf("install 8.4 over a damaged folder: %v", err)
	}

	return got
}

// assertContent compares the files below dir with want, by path. An empty
// content wants no file.
func assertContent(t *testing.T, dir string, want map[string]string) {
	t.Helper()

	for name, content := range want {
		got, err := os.ReadFile(filepath.Join(dir, name))

		switch {
		case content == "" && !errors.Is(err, fs.ErrNotExist):
			t.Errorf("%s is there, want no such file (read error %v)", name, err)
		case content != "" && string(got) != content:
			t.Errorf("%s = %q (read error %v), want %q", name, got, err, content)
		}
	}
}

func assertNoLeftovers(t *testing.T, h home.Home) {
	t.Helper()

	entries, err := os.ReadDir(h.VersionsDir())
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			t.Errorf("versions holds %s, want no leftover", entry.Name())
		}
	}
}

func TestInstall_RepairsADamagedVersionWithWhatItHad(t *testing.T) {
	t.Parallel()

	const edited = "memory_limit = 1G\n"

	tests := []struct {
		name  string
		files map[string]string
		// backup is the file that has to keep the php.ini, and want the files
		// of the repaired folder.
		backup string
		want   map[string]string
	}{
		{name: "an empty folder", want: map[string]string{"php.ini.phpv-bak": ""}},
		{
			name: "an added DLL and two backups",
			files: map[string]string{
				"ext/php_xdebug.dll": "added", "ext/php_curl.dll": "old",
				"php.ini.phpv-bak": "one", "php.ini.phpv-bak.2": "two",
			},
			want: map[string]string{"ext/php_xdebug.dll": "added", "php.ini.phpv-bak": "one", "php.ini.phpv-bak.2": "two", "php.ini.phpv-bak.3": ""},
		},
		{
			name:   "a php.ini that phpv did not write",
			files:  map[string]string{"php.ini": edited, "php.ini.phpv-bak": "one"},
			backup: "php.ini.phpv-bak.2",
			want:   map[string]string{"php.ini.phpv-bak": "one", "php.ini.phpv-bak.2": edited},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			server := phpbuildtest.NewServer(t, latestBuilds(t)...)
			h, s := damagedFolder(t, server, test.files)
			dir := filepath.Join(h.VersionsDir(), "8.4")

			got := repair84(t, s)

			var backup *string
			if test.backup != "" {
				path := filepath.Join(dir, test.backup)
				backup = &path
			}

			if !got.Repaired || got.AlreadyInstalled || got.Activated || got.offerUse || got.Patch != "8.4.16" {
				t.Errorf("install 8.4 = %+v, want a repair to 8.4.16 that leaves 8.5 active and asks nothing", got)
			}

			if diff := cmp.Diff(backup, got.Backup); diff != "" {
				t.Errorf("the backup of the php.ini (-want +got):\n%s", diff)
			}

			assertContent(t, dir, test.want)
			assertContent(t, dir, map[string]string{"php.exe": string(readBytes(t, filepath.Join(h.VersionsDir(), "8.5", "php.exe")))})
			assertNoLeftovers(t, h)
		})
	}
}

func readBytes(t *testing.T, path string) []byte {
	t.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return content
}

func TestInstall_RepairKeepsAGeneratedPHPIniOnlyWhenItIsReadOnly(t *testing.T) {
	t.Parallel()

	for name, readOnly := range map[string]bool{"writable": false, "read-only": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := phpbuildtest.NewServer(t, latestBuilds(t)...)
			h := newFolder(t, map[string]string{"8.5": "8.5.12"})
			s := installer(h, server)
			repair84(t, s) // a first install, which generates the php.ini

			dir := filepath.Join(h.VersionsDir(), "8.4")
			generated := string(readBytes(t, filepath.Join(dir, "php.ini")))

			if err := os.Remove(filepath.Join(dir, "php.exe")); err != nil {
				t.Fatal(err)
			}

			want := map[string]string{"php.ini.phpv-bak": ""}
			if readOnly {
				want["php.ini.phpv-bak"] = generated

				if err := os.Chmod(filepath.Join(dir, "php.ini"), 0o400); err != nil {
					t.Fatal(err)
				}
			}

			if got := repair84(t, s); got.Backup != nil != readOnly {
				t.Errorf("repair with a %s generated php.ini = %+v", name, got)
			}

			assertContent(t, dir, want)
			assertNoLeftovers(t, h)
		})
	}
}

func TestInstall_RepairWritesTheLayerOfTheVersion(t *testing.T) {
	t.Parallel()

	server := phpbuildtest.NewServer(t, latestBuilds(t)...)
	h, s := damagedFolder(t, server, nil)
	writeFile(t, filepath.Join(h.ConfigDir(), "8.4.toml"), "[settings]\nmemory_limit = \"777M\"\n")

	repair84(t, s)

	ini := string(readBytes(t, filepath.Join(h.VersionsDir(), "8.4", "php.ini")))
	if !strings.Contains(ini, "777M") {
		t.Errorf("the php.ini of the repaired 8.4 lacks its own layer:\n%s", ini)
	}
}

func TestInstall_RepairMakesTheVersionActiveWhenNoneIs(t *testing.T) {
	t.Parallel()

	for name, current := range map[string]string{"no current": "", "current at the damaged one": "8.4"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := phpbuildtest.NewServer(t, latestBuilds(t)...)
			h := newFolder(t, nil)
			damage(t, h, nil)

			if current != "" {
				activate(t, h, current)
			}

			got := repair84(t, installer(h, server))
			if !got.Active || got.Activated != (current == "") || got.offerUse {
				t.Errorf("install 8.4 = %+v, want it active without a question", got)
			}
		})
	}
}

func TestInstall_StillSaysThatAHealthyVersionIsThere(t *testing.T) {
	t.Parallel()

	server := phpbuildtest.NewServer(t, latestBuilds(t)...)
	h := newFolder(t, map[string]string{"8.4": "8.4.15"})

	if got := repair84(t, installer(h, server)); !got.AlreadyInstalled || got.Repaired {
		t.Errorf("install of a healthy 8.4 = %+v, want already installed", got)
	}
}

// cutting removes the staging folder once its php.ini is written, so the
// folder that would take the place of the damaged one cannot be renamed.
type cutting struct {
	quiet

	staging string
}

func (c cutting) written(time.Duration) error { return os.RemoveAll(c.staging) }

func TestInstall_ARepairThatFailsLeavesTheDamagedFolderAsItWas(t *testing.T) {
	t.Parallel()

	files := map[string]string{"ext/php_xdebug.dll": "added", "php.ini": "mine"}

	t.Run("the last rename fails", func(t *testing.T) {
		t.Parallel()

		h, s := damagedFolder(t, phpbuildtest.NewServer(t, latestBuilds(t)...), files)
		st := cutting{staging: filepath.Join(h.VersionsDir(), ".tmp-8.4")}

		if _, err := s.install(t.Context(), "8.4", st, keepRuntime); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("install error = %v, want the one of the rename", err)
		}

		assertContent(t, filepath.Join(h.VersionsDir(), "8.4"), files)
		assertNoLeftovers(t, h)
	})

	t.Run("no build is published", func(t *testing.T) {
		t.Parallel()

		h, s := damagedFolder(t, phpbuildtest.NewServer(t, latestBuilds(t)[1]), files)

		var missing *notPublishedError
		if _, err := s.install(t.Context(), "8.4", quiet{}, keepRuntime); !errors.As(err, &missing) {
			t.Errorf("install error = %v, want build not found", err)
		}

		assertContent(t, filepath.Join(h.VersionsDir(), "8.4"), files)
		assertNoLeftovers(t, h)
	})

	t.Run("Windows lacks the runtime", func(t *testing.T) {
		t.Parallel()

		old := outdatedOnOldRuntime(t, latestBuilds(t)...)
		if err := os.Remove(filepath.Join(old.home.VersionsDir(), "8.4", "php.exe")); err != nil {
			t.Fatal(err)
		}

		writeFile(t, filepath.Join(old.home.VersionsDir(), "8.4", "php.ini"), "mine")

		var lacking *vcRuntimeError
		if _, err := New(old.home, old.opts).install(t.Context(), "8.4", quiet{}, keepRuntime); !errors.As(err, &lacking) {
			t.Errorf("install error = %v, want the missing runtime", err)
		}

		assertContent(t, filepath.Join(old.home.VersionsDir(), "8.4"), map[string]string{"php.ini": "mine", "php.ini.phpv-bak": ""})
		assertNoLeftovers(t, old.home)
	})
}

// healthyAndDamaged returns a phpv folder where 8.5.12 is installed and
// active and 8.4 is damaged with a php.ini of its own, and its Service.
func healthyAndDamaged(t *testing.T, builds ...phpbuildtest.Build) (home.Home, *Service, *phpbuildtest.Server) {
	t.Helper()

	server := phpbuildtest.NewServer(t, builds...)
	h, s := damagedFolder(t, server, map[string]string{"php.ini": "mine"})

	return h, s, server
}

func TestUpdate_RepairsTheDamagedVersionsToo(t *testing.T) {
	t.Parallel()

	builds := latestBuilds(t)

	for _, minor := range []string{"", "8.4"} {
		t.Run("update "+minor, func(t *testing.T) {
			t.Parallel()

			h, s, server := healthyAndDamaged(t, builds...)

			got, err := s.update(t.Context(), updateOptions{minor: minor, steps: quiet{}, offerRuntime: keepRuntime})
			if err != nil {
				t.Fatalf("update %s: %v", minor, err)
			}

			backup := filepath.Join(h.VersionsDir(), "8.4", "php.ini.phpv-bak")
			want := versionUpdate{Minor: "8.4", To: "8.4.16", Status: statusUpdated, Repaired: true, Backup: &backup, Notices: []notice{}, Source: server.URL + builds[0].Path()}

			if diff := cmp.Diff(want, got.Versions[0], cmp.AllowUnexported(versionUpdate{}, vcRuntimeResult{})); diff != "" {
				t.Errorf("update %s of the damaged 8.4 (-want +got):\n%s", minor, diff)
			}

			if len(got.Versions) != map[string]int{"": 2, "8.4": 1}[minor] {
				t.Errorf("update %s looked at %d versions", minor, len(got.Versions))
			}

			assertContent(t, filepath.Join(h.VersionsDir(), "8.4"), map[string]string{"php.ini.phpv-bak": "mine"})
			assertNoLeftovers(t, h)
		})
	}
}

func TestUpdate_CountsADamagedVersionWithoutABuildAsFailed(t *testing.T) {
	t.Parallel()

	h, s, _ := healthyAndDamaged(t, latestBuilds(t)[1])

	got, err := s.update(t.Context(), updateOptions{steps: quiet{}, offerRuntime: keepRuntime})
	if err != nil {
		t.Fatalf("update: %v", err)
	}

	var missing *notPublishedError
	if got.Versions[0].Status != statusFailed || !errors.As(got.Versions[0].err, &missing) || got.Versions[1].Status != statusUpdated {
		t.Errorf("update = %+v, want 8.4 failed without a build and 8.5 updated", got.Versions)
	}

	if _, err := s.update(t.Context(), updateOptions{minor: "8.4", steps: quiet{}, offerRuntime: keepRuntime}); !errors.As(err, &missing) {
		t.Errorf("update 8.4 error = %v, want build not found", err)
	}

	assertContent(t, filepath.Join(h.VersionsDir(), "8.4"), map[string]string{"php.ini": "mine"})
}

func TestCommands_ARepairSaysWhereThePHPIniWent(t *testing.T) {
	t.Parallel()

	for _, command := range []string{"install", "update"} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()

			h, _, server := healthyAndDamaged(t, latestBuilds(t)...)
			backup := filepath.Join(h.VersionsDir(), "8.4", "php.ini.phpv-bak")

			got := runCommand(t, i18n.English, installService(h, server), command, "8.4")
			done := map[string]string{"install": "PHP 8.4.16 installed.", "update": "8.4.16 INSTALLED"}[command]

			for _, want := range []string{done, "Your previous php.ini is in " + backup + "."} {
				// A long path wraps, so the words are compared without breaks.
				if got.code != 0 || !strings.Contains(joined(got.stdout), joined(want)) {
					t.Errorf("phpv %s 8.4 over a damaged folder = %+v, want %q", command, got, want)
				}
			}
		})
	}
}

// joined returns text without its spaces and line breaks.
func joined(text string) string {
	return strings.Join(strings.Fields(text), "")
}

// repairFields returns the fields that the --json output of command says
// of the repair of 8.4.
func repairFields(t *testing.T, got commandRun, command string) map[string]any {
	t.Helper()

	fields, _ := decodeJSON(t, got).(map[string]any)
	if command == "update" {
		versions, _ := fields["versions"].([]any)
		fields, _ = versions[0].(map[string]any)
	}

	return fields
}

func TestCommands_ARepairAsJSONNamesTheCopy(t *testing.T) {
	t.Parallel()

	builds := latestBuilds(t)

	for command, want := range map[string]map[string]any{
		"install": {"repaired": true, "already_installed": false},
		"update":  {"repaired": true, "from": "", "status": "updated"},
	} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()

			h, _, server := healthyAndDamaged(t, builds...)
			want["backup"] = filepath.Join(h.VersionsDir(), "8.4", "php.ini.phpv-bak")

			fields := repairFields(t, runCommand(t, i18n.English, installService(h, server), command, "8.4", "--json"), command)
			for name, value := range want {
				if fields[name] != value {
					t.Errorf("phpv %s 8.4 --json: %s = %v, want %v", command, name, fields[name], value)
				}
			}
		})
	}
}
