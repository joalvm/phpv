package phpini

import (
	"bytes"
	"strconv"
	"testing"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
)

// serviceScene returns the scene of the service that a test built.
func serviceScene(h home.Home, s *Service) scene {
	return scene{service: s, names: map[string]string{h.Root(): "<home>"}}
}

// settingScene is the scene of listedSettings.
func settingScene(t *testing.T) scene {
	t.Helper()

	return scene{service: listedSettings(t)}
}

func TestIniList_ShowsWhatEachPHPUses(t *testing.T) {
	t.Parallel()

	assertLooks(t, settingScene, "ini", "list")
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
			args:  []string{"ini", "list", "zzz"},
		},
		{
			name:  "one_directive_matches_and_no_mark_shows",
			setup: settingScene,
			args:  []string{"ini", "list", "upload_max"},
		},
		{
			name:  "one_php",
			setup: settingScene,
			args:  []string{"ini", "list", "error", "--php", "8.5"},
		},
		{
			name:  "a_directive_that_one_php_does_not_know",
			setup: settingScene,
			args:  []string{"ini", "list", "nosuch"},
		},
		{
			name: "a_late_php_ini",
			setup: func(t *testing.T) scene {
				t.Helper()

				h, s := newTestService(t)
				setOK(t, s, directive("", "memory_limit", "512M"))
				// The settings move on, and no php.ini was written since.
				writeLayerFile(t, h, "", "[settings]\nmemory_limit = \"2G\"\n")

				return serviceScene(h, s)
			},
			args: []string{"ini", "list", "memory"},
		},
		{
			name: "no_version_installed",
			setup: func(t *testing.T) scene {
				t.Helper()

				h := home.New(t.TempDir(), home.Options{LockWait: testLockWait})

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

func TestIniList_FitsWindowsOfEachWidth(t *testing.T) {
	t.Parallel()

	for _, columns := range []int{50, 80, 160} {
		t.Run(strconv.Itoa(columns), func(t *testing.T) {
			t.Parallel()

			var stdout bytes.Buffer

			translator, err := i18n.New("es")
			if err != nil {
				t.Fatal(err)
			}

			out := console.New(console.Options{Stdout: &stdout, Translator: translator, Width: func() int { return columns }})
			cmd := Commands(translator, out, func() (*Service, error) { return listedSettings(t), nil })[1]
			cmd.SetArgs([]string{"list", "memory"})

			if err := cmd.Execute(); err != nil {
				t.Fatalf("phpv ini list memory error = %v", err)
			}

			assertGolden(t, stdout.Bytes())
		})
	}
}
