package phpini

import (
	"testing"
)

func TestExtEnable_ShowsEachNameThenEachPHPIni(t *testing.T) {
	t.Parallel()

	assertLooks(t, func(t *testing.T) scene {
		t.Helper()

		return steppedScene(t, []string{"ext", "enable", "gd"})
	}, "ext", "enable", "gd", "xdebug", "opcache")
}

func TestExtEnable_OnePHPChangesOnlyItsOwnLayer(t *testing.T) {
	t.Parallel()

	assertEnglish(t, func(t *testing.T) scene {
		t.Helper()

		return steppedScene(t)
	}, "ext", "enable", "gd", "--php", "8.5")
}

func TestExtDisable_English(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		before [][]string
		args   []string
	}{
		{name: "in_one_version", args: []string{"ext", "disable", "gd", "--php", "8.5"}},
		{name: "what_the_version_lacks", args: []string{"ext", "disable", "opcache", "--php", "8.5"}},
		{name: "what_is_already_off", before: [][]string{{"ext", "disable", "gd"}}, args: []string{"ext", "disable", "gd"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertEnglish(t, func(t *testing.T) scene {
				t.Helper()

				return steppedScene(t, tc.before...)
			}, tc.args...)
		})
	}
}

func TestExtReset_English(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		before [][]string
		args   []string
	}{
		{name: "what_a_layer_names", before: [][]string{{"ext", "enable", "gd"}}, args: []string{"ext", "reset", "GD"}},
		{name: "what_the_layer_lacks", before: [][]string{{"ini", "set", "memory_limit", "512M"}}, args: []string{"ext", "reset", "gd"}},
		{name: "with_no_php_ini_yet", args: []string{"ext", "reset", "gd"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertEnglish(t, func(t *testing.T) scene {
				t.Helper()

				return steppedScene(t, tc.before...)
			}, tc.args...)
		})
	}
}
