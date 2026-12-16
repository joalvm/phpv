package phpini

import (
	"testing"

	"github.com/joalvm/phpv/internal/home"
)

// englishCases runs assertEnglish for each case: the commands that run first
// on the scene, and the command that the golden file shows.
func englishCases(t *testing.T, cases map[string][][]string) {
	t.Helper()

	for name, commands := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			before, args := commands[:len(commands)-1], commands[len(commands)-1]

			assertEnglish(t, func(t *testing.T) scene {
				t.Helper()

				return steppedScene(t, before...)
			}, args...)
		})
	}
}

func TestIniSet_ShowsTheValueTheLayerHadAndTheValueItHasNow(t *testing.T) {
	t.Parallel()

	assertLooks(t, func(t *testing.T) scene {
		t.Helper()

		return steppedScene(t, []string{"ini", "set", "nosuch.directive", "1"})
	}, "ini", "set", "nosuch.directive", "2")
}

func TestIniSet_English(t *testing.T) {
	t.Parallel()

	long := "C:\\Users\\someone\\AppData\\Local\\Temp\\a-folder-with-a-long-name\\and-another-one\\php_errors.log"

	englishCases(t, map[string][][]string{
		"over_a_value":        {{"ini", "set", "memory_limit", "256M"}, {"ini", "set", "memory_limit", "512M"}},
		"over_none":           {{"ini", "set", "memory_limit", "512M"}},
		"the_same_value":      {{"ini", "set", "memory_limit", "512M"}, {"ini", "set", "memory_limit", "512M"}},
		"one_php":             {{"ini", "set", "memory_limit", "1G", "--php", "8.5"}},
		"a_value_with_spaces": {{"ini", "set", "error_reporting", "E_ALL & ~E_NOTICE"}},
		"an_empty_value":      {{"ini", "set", "error_log", "a.log"}, {"ini", "set", "error_log", ""}},
		"a_value_longer_than_the_line": {
			{"ini", "set", "error_log", "a.log"},
			{"ini", "set", "error_log", long},
		},
	})
}

func TestIniSet_WithNoVersionInstalledTheFirstGlobalLayerAppears(t *testing.T) {
	t.Parallel()

	assertEnglish(t, func(t *testing.T) scene {
		t.Helper()

		h := home.New(t.TempDir(), home.Options{LockWait: testLockWait, BusyWait: testBusyWait})

		return scene{service: New(h).WithClock(steppingClock()), names: map[string]string{h.Root(): "<home>"}}
	}, "ini", "set", "memory_limit", "512M")
}

func TestIniUnset_ShowsTheValueTheLayerHadAndThatItInheritsNow(t *testing.T) {
	t.Parallel()

	assertLooks(t, func(t *testing.T) scene {
		t.Helper()

		return steppedScene(t, []string{"ini", "set", "memory_limit", "256M"})
	}, "ini", "unset", "memory_limit")
}

func TestIniUnset_English(t *testing.T) {
	t.Parallel()

	englishCases(t, map[string][][]string{
		"what_the_layer_lacks": {{"ini", "unset", "memory_limit"}},
		"one_php":              {{"ini", "set", "memory_limit", "1G", "--php", "8.5"}, {"ini", "unset", "memory_limit", "--php", "8.5"}},
	})
}

func TestIniGet_NamesWhereTheValueComesFrom(t *testing.T) {
	t.Parallel()

	assertLooks(t, func(t *testing.T) scene {
		t.Helper()

		return steppedScene(t, []string{"ini", "set", "nosuch.directive", "1", "--php", "8.5"})
	}, "ini", "get", "nosuch.directive", "--php", "8.5")
}

func TestIniGet_English(t *testing.T) {
	t.Parallel()

	englishCases(t, map[string][][]string{
		"the_global_layer": {{"ini", "set", "memory_limit", "512M"}, {"ini", "get", "memory_limit", "--php", "8.5"}},
		"the_base":         {{"ini", "get", "memory_limit", "--php", "8.5"}},
		"an_empty_value":   {{"ini", "get", "error_log", "--php", "8.5"}},
		"the_version_layer": {
			{"ini", "set", "post_max_size", "30M", "--php", "8.5"},
			{"ini", "get", "post_max_size", "--php", "8.5"},
		},
	})

}
