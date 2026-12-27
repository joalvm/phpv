package config

import (
	"testing"

	"github.com/joalvm/phpv/internal/screen/config/configtest"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
)

func TestHints_AreTheKeysThatWorkNow(t *testing.T) {
	t.Parallel()

	empty := newModel(t, i18n.English)
	m := read(t, empty, configtest.Extensions(), configtest.Settings())

	tests := []struct {
		name string
		m    Model
		want string
	}{
		{name: "not_read", m: empty, want: ""},
		{name: "no_version", m: read(t, empty, phpini.LoadedExtensions{}, phpini.SettingList{}), want: ""},
		{name: "extensions", m: m, want: "space mark  ←→ scope  ctrl+s save"},
		{name: "settings", m: m.Show(Settings), want: "enter edit  delete remove  ctrl+s save  ←→ scope"},
		{name: "search", m: press(m, "/"), want: "enter keep  esc clear"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := hints(tc.m); got != tc.want {
				t.Errorf("Hints() = %q, want %q", got, tc.want)
			}
		})
	}
}
