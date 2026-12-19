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

func TestExtEnable_English(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		before [][]string
		args   []string
	}{
		{name: "in_one_version", args: []string{"ext", "enable", "gd", "--php", "8.5"}},
		{
			name:   "where_a_version_turned_it_off",
			before: [][]string{{"ext", "enable", "gd"}, {"ext", "disable", "gd", "--php", "8.5"}},
			args:   []string{"ext", "enable", "gd", "--php", "8.5"},
		},
		{
			name:   "what_the_global_layer_already_turns_on",
			before: [][]string{{"ext", "enable", "gd"}},
			args:   []string{"ext", "enable", "gd", "--php", "8.5"},
		},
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

func TestExtDisable_English(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		before [][]string
		args   []string
	}{
		{
			name:   "in_one_version",
			before: [][]string{{"ext", "enable", "gd"}},
			args:   []string{"ext", "disable", "gd", "--php", "8.5"},
		},
		{
			name:   "what_the_version_lacks",
			before: [][]string{{"ext", "enable", "opcache"}},
			args:   []string{"ext", "disable", "opcache", "--php", "8.5"},
		},
		{name: "what_is_already_off", before: [][]string{{"ext", "disable", "gd"}}, args: []string{"ext", "disable", "gd"}},
		{name: "what_the_global_layer_already_turns_off", args: []string{"ext", "disable", "gd", "--php", "8.5"}},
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
