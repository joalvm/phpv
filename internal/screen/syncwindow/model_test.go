package syncwindow

import (
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/phpmanual"
	"github.com/joalvm/phpv/internal/screen/config"
	"github.com/joalvm/phpv/internal/screen/config/configtest"
)

func TestModel_ShowsTheScreenOfAProjectThatLacksExtensions(t *testing.T) {
	t.Parallel()

	got := open(t, shop(t, "gd", "intl"), spanish(27))

	consoletest.Screen(t, "sync", shown(got))
}

func TestModel_ShowsTheScreenOfRequirementsThatThePHPDoesNotMeet(t *testing.T) {
	t.Parallel()

	got := open(t, refused(), spanish(27))

	consoletest.Screen(t, "sync-not-met", shown(got))
}

func TestModel_ShowsTheScreenOfTheSettingsOfTheProject(t *testing.T) {
	t.Parallel()

	// Without the DLLs of gd and intl nothing is proposed, as the screen shows.
	ini, report := shop(t).build(t)

	manual, err := phpmanual.Open("es")
	if err != nil {
		t.Fatalf("phpmanual.Open() error = %v", err)
	}

	got := unread(t, ini, report, spanish(26))
	got = send(got, config.LoadedMsg{Extensions: configtest.Extensions(), Settings: memorySettings(), Manual: manual})

	consoletest.Screen(t, "sync-settings", shown(press(got, "2", "/", "memory", "enter")))
}

// memorySettings returns what phpini reads for the approved screen of the
// settings of a project: the ones that its search finds, and the others up to
// the count that it says.
func memorySettings() phpini.SettingList {
	versions := configtest.Versions()
	list := phpini.SettingList{Versions: versions}

	add := func(name, value string, setBy string) {
		row := configtest.Setting(name, versions, new(value), new(value))
		row.SetBy["8.5"] = setBy
		list.Settings = append(list.Settings, row)
	}

	add("max_memory_limit", "-1", phpini.SettingFromBase)
	add("memory_limit", "512M", phpini.SettingFromVersion)
	add("mysqlnd.collect_memory_statistics", "1", phpini.SettingFromBase)
	add("opcache.memory_consumption", "256", phpini.SettingFromGlobal)
	add("opcache.preferred_memory_model", "", phpini.SettingFromBase)
	add("opcache.protect_memory", "0", phpini.SettingFromBase)

	for i := len(list.Settings); i < 251; i++ {
		add("zz.filler_"+string(rune('a'+i%26))+string(rune('a'+i/26)), "1", phpini.SettingFromBase)
	}

	return list
}
