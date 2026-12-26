package config

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
)

// uploadSettings returns what phpini reads for the approved screen of an edit
// of Settings: the ones its search finds, and as many more as make its count.
func uploadSettings() phpini.SettingList {
	list := limitSettings()
	for i, name := range []string{"upload_max_filesize", "max_file_uploads", "opcache.max_file_size"} {
		value := []string{"2M", "20", "0"}[i]
		list.Settings[i] = settingOf(name, drawnVersions(), new(value), new(value))
	}

	return list
}

func TestEdit_DrawsTheApprovedScreen(t *testing.T) {
	t.Parallel()

	m := read(t, newWith(t, "es", true).Resize(79, 40), sqlExtensions(), uploadSettings()).Show(Settings)
	m = press(m, "right", "right", "/", "max_file", "enter", "enter", "backspace", "backspace", "64M")

	consoletest.Part(t, "screen-settings-edit", "Alcance", strings.Join(m.View(), "\n"))

	if got, want := hints(m), "enter conserva  esc descarta"; got != want || !m.Typing() {
		t.Errorf("the footer is %q and Typing() = %t, want %q and true", got, m.Typing(), want)
	}
}

// editing returns the tabs on Settings, with the editor open over the value of
// upload_max_filesize, which is 2M.
func editing(t *testing.T) Model {
	t.Helper()

	m := read(t, newModel(t, i18n.English), sqlExtensions(), uploadSettings()).Show(Settings)

	return press(m, "/", "upload", "enter", "enter")
}

// emptied returns m with the two characters of the editor deleted.
func emptied(m Model) Model {
	return press(m, "backspace", "backspace")
}

func TestEdit_KeepsOrDropsWhatTheUserTypes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		keys  []string
		want  string
		waits int
	}{
		{name: "accents", keys: []string{"á ñ", "enter"}, want: "■ upload_max_filesize á ñ not saved", waits: 1},
		{name: "empty", keys: []string{"enter"}, want: `■ upload_max_filesize "" not saved`, waits: 1},
		{name: "dropped", keys: []string{"64M", "esc"}, want: "upload_max_filesize 2M"},
		// The user never set 2M, which PHP says, so keeping it sets it.
		{name: "what_php_says", keys: []string{"2M", "enter"}, want: "■ upload_max_filesize 2M not saved", waits: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := press(emptied(editing(t)), tc.keys...)
			if got := rowOf(m, "upload_max_filesize"); got != tc.want || m.Pending() != tc.waits {
				t.Errorf("the row is %q with %d changes, want %q with %d", got, m.Pending(), tc.want, tc.waits)
			}
		})
	}
}

func TestEdit_KeepsTheChangeThatItOpensOver(t *testing.T) {
	t.Parallel()

	changed := press(emptied(editing(t)), "64M", "enter")

	if again := press(changed, "enter", "enter"); again.Pending() != 1 {
		t.Errorf("keeping the change leaves %d, want 1", again.Pending())
	}

	back := press(changed, "enter", "backspace", "backspace", "backspace", "2M", "enter")
	if back.Pending() != 1 {
		t.Errorf("keeping 2M in every version, which the user never set, leaves %d changes, want 1", back.Pending())
	}

	all := read(t, newModel(t, i18n.English), sqlExtensions(), limitSettings()).Show(Settings)
	all = press(all, "/", "memory_limit", "enter", "enter", "backspace", "backspace", "9", "enter")

	restored := press(all, "enter", "backspace", "-1", "enter")
	if restored.Pending() != 0 {
		t.Errorf("keeping the saved value leaves %d changes", restored.Pending())
	}
}

func TestEdit_RefusesWhatALayerCannotHold(t *testing.T) {
	t.Parallel()

	m := editing(t)

	if got, want := told(t, press(m, `"`), "enter"), "A value cannot hold a double quote."; got != want {
		t.Errorf("a double quote says %q, want %q", got, want)
	}

	pasted, cmd := m.Update(tea.PasteMsg{Content: "1\n2"})
	if cmd == nil || rowOf(pasted, "upload_max_filesize") != "upload_max_filesize 2M_" {
		t.Errorf("a paste of two lines gives %q", rowOf(pasted, "upload_max_filesize"))
	}

	if !press(m, `"`, "enter").Typing() {
		t.Error("a refused value closes the editor")
	}

	list := phpini.SettingList{Versions: drawnVersions(), Settings: []phpini.SettingValues{
		settingOf("extension_dir", drawnVersions(), new("ext"), new("ext")),
	}}
	dir := press(read(t, newModel(t, i18n.English), sqlExtensions(), list).Show(Settings), "enter")

	want := "phpv sets extension_dir itself, so no layer can change it."
	if got := told(t, dir, "enter"); got != want {
		t.Errorf("extension_dir says %q, want %q", got, want)
	}
}

func TestEdit_ShowsTheEndOfALongValueOverTwoColumns(t *testing.T) {
	t.Parallel()

	m := press(editing(t), strings.Repeat("x", 100), "tail")
	line := ""

	for _, shownLine := range shown(m) {
		if strings.Contains(shownLine, "upload_max_filesize ") {
			line = shownLine

			break
		}
	}

	if !strings.Contains(line, "…") || !strings.HasSuffix(line, "xtail_") || console.Width(line) > 79 {
		t.Errorf("the row of a long value is %q", line)
	}
}

func TestEdit_StaysOpenThroughARead(t *testing.T) {
	t.Parallel()

	m := press(editing(t), "64")
	again := read(t, m, sqlExtensions(), uploadSettings())

	if got := rowOf(again, "upload_max_filesize"); got != "upload_max_filesize 2M64_" || !again.Typing() {
		t.Errorf("after a read the row is %q", got)
	}

	other := uploadSettings()
	other.Settings = slices.DeleteFunc(other.Settings, func(s phpini.SettingValues) bool {
		return s.Directive == "upload_max_filesize"
	})

	if read(t, m, sqlExtensions(), other).Typing() {
		t.Error("the editor stays over a directive that is gone")
	}
}

func TestEdit_ShowsAValueSetInAVersionWithoutTheDirective(t *testing.T) {
	t.Parallel()

	m := read(t, newModel(t, i18n.English), sqlExtensions(), limitSettings()).Show(Settings)
	m = press(m, "right", "/", "max_memory", "enter", "enter", "1", "enter")

	if got, want := rowOf(m, "max_memory_limit"), "■ max_memory_limit 1 not saved"; got != want {
		t.Errorf("8.4 shows %q, want %q", got, want)
	}
}
