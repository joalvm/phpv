package phpini

import (
	"testing"

	"github.com/joalvm/phpv/internal/home"
)

// serviceScene returns the scene of the service that a test built.
func serviceScene(h home.Home, s *Service) scene {
	return scene{service: s, names: map[string]string{h.Root(): "<home>"}}
}

// extensionsOf returns a scene with the builds that sync tests use: each
// minor of builds has the DLL of each name that it maps to.
func extensionsOf(t *testing.T, builds map[string][]string) scene {
	t.Helper()

	named := map[string]syncBuild{}
	for minor, dlls := range builds {
		named[minor] = syncBuild{dlls: dlls}
	}

	return serviceScene(newSyncService(t, named))
}

// extensionScene is the scene of listService: a layer that turns gd on and
// another that turns it off.
func extensionScene(t *testing.T) scene {
	t.Helper()

	return scene{service: listService(t)}
}

// settingScene is the scene of listedSettings.
func settingScene(t *testing.T) scene {
	t.Helper()

	return scene{service: listedSettings(t)}
}

func TestExtList_ShowsTheExtensionsThatALayerNamesAndTheOnesOffEverywhere(t *testing.T) {
	t.Parallel()

	assertLooks(t, extensionScene, "ext", "list")
}

func TestExtList_English(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(t *testing.T) scene
		args  []string
	}{
		{
			name:  "one_php",
			setup: extensionScene,
			args:  []string{"ext", "list", "--php", "8.4"},
		},
		{
			name: "what_a_layer_says_and_what_a_version_lacks",
			setup: func(t *testing.T) scene {
				t.Helper()

				h, s := newTestService(t)
				// 8.5 has no DLL of opcache, and no version has one of legacy or nothing.
				writeLayerFile(t, h, "8.5", "[extensions]\nopcache = false\nlegacy = false\nnothing = true\n")

				return serviceScene(h, s)
			},
			args: []string{"ext", "list"},
		},
		{
			name: "every_extension_off",
			setup: func(t *testing.T) scene {
				t.Helper()

				return serviceScene(newTestService(t))
			},
			args: []string{"ext", "list"},
		},
		{
			name: "more_names_than_a_line_holds",
			setup: func(t *testing.T) scene {
				t.Helper()

				return extensionsOf(t, map[string][]string{"8.4": {
					"bcmath", "bz2", "calendar", "curl", "dba", "exif", "ffi", "fileinfo", "gettext", "gmp", "iconv", "imap",
					"intl", "ldap", "mbstring", "mysqli", "odbc", "openssl", "pdo_mysql", "pdo_pgsql", "pdo_sqlite", "pgsql",
					"shmop", "snmp", "soap", "sockets", "sodium", "sqlite3", "tidy", "xsl", "zip",
				}})
			},
			args: []string{"ext", "list"},
		},
		{
			name: "one_version_installed",
			setup: func(t *testing.T) scene {
				t.Helper()

				return extensionsOf(t, map[string][]string{"8.4": {"gd", "intl"}})
			},
			args: []string{"ext", "list"},
		},
		{
			name: "no_version_installed",
			setup: func(t *testing.T) scene {
				t.Helper()

				return extensionsOf(t, map[string][]string{})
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

func TestIniList_ShowsTheDirectivesALayerSetsAndTheValuePHPUses(t *testing.T) {
	t.Parallel()

	assertLooks(t, settingScene, "ini", "list", "--changed")
}

func TestIniList_English(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(t *testing.T) scene
		args  []string
	}{
		{
			name:  "a_filter_in_any_case",
			setup: settingScene,
			args:  []string{"ini", "list", "MEMORY"},
		},
		{
			name:  "no_directive_matches",
			setup: settingScene,
			args:  []string{"ini", "list", "--changed", "zzz"},
		},
		{
			name:  "one_php",
			setup: settingScene,
			args:  []string{"ini", "list", "--changed", "--php", "8.4"},
		},
		{
			name: "no_active_version",
			setup: func(t *testing.T) scene {
				t.Helper()

				_, s := newTestService(t)
				setOK(t, s, directive("", "memory_limit", "512M"))

				return scene{service: s}
			},
			args: []string{"ini", "list", "--changed"},
		},
		{
			name: "no_version_installed",
			setup: func(t *testing.T) scene {
				t.Helper()

				h := home.New(t.TempDir(), home.Options{LockWait: testLockWait, BusyWait: testBusyWait})

				return serviceScene(h, New(h).WithClock(frozenClock()))
			},
			args: []string{"ini", "list"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertEnglish(t, tc.setup, tc.args...)
		})
	}
}
