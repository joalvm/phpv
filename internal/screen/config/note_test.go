package config

import (
	"testing"

	"github.com/joalvm/phpv/internal/screen/config/configtest"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
)

func TestNote_SaysInSpanishWhatOtherVersionsGive(t *testing.T) {
	t.Parallel()

	versions := []string{"8.3", "8.4", "8.5"}
	row := configtest.Setting("short_open_tag", versions, nil, new("1"), new(""))
	row.SetBy["8.5"] = phpini.SettingFromVersion

	list := phpini.SettingList{Versions: versions, Settings: []phpini.SettingValues{row}}
	m := read(t, newModel(t, i18n.Lang("es")), phpini.LoadedExtensions{Versions: versions}, list).Show(Settings)

	want := `short_open_tag 1 "" en PHP 8.5, no existe en PHP 8.3`
	if got := rowOf(m, "short_open_tag"); got != want {
		t.Errorf("the row is %q, want %q", got, want)
	}
}
