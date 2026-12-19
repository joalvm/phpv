package phpini

import (
	"testing"

	"github.com/joalvm/phpv/internal/home"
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
