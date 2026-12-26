package config

import (
	"fmt"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
)

// settingOf returns the row of directive with the values of versions in their
// order, which nobody set. A nil value is a PHP that does not know it.
func settingOf(directive string, versions []string, values ...*string) phpini.SettingValues {
	row := phpini.SettingValues{
		Directive: directive, Values: map[string]*string{}, SetBy: map[string]string{}, Layers: map[string]*string{},
	}

	for i, version := range versions {
		row.Values[version], row.SetBy[version] = values[i], phpini.SettingFromBase
	}

	return row
}

// drawnSettings returns what phpini reads for the approved screen of Settings:
// the rows that its search finds, and as many more as make its count.
func drawnSettings() phpini.SettingList {
	rows := []struct {
		name     string
		old, new *string
	}{
		{"max_memory_limit", nil, new("-1")},
		{"memory_limit", new("-1"), new("512M")},
		{"mysqlnd.collect_memory_statistics", new("1"), new("1")},
		{"opcache.memory_consumption", new("128"), new("128")},
		{"opcache.preferred_memory_model", new(""), new("")},
		{"opcache.protect_memory", new("0"), new("0")},
	}

	list := phpini.SettingList{Versions: drawnVersions()}
	for _, r := range rows {
		list.Settings = append(list.Settings, settingOf(r.name, drawnVersions(), r.old, r.new))
	}

	limit := &list.Settings[1]
	limit.Global = new("-1")
	limit.SetBy["8.4"], limit.SetBy["8.5"] = phpini.SettingFromGlobal, phpini.SettingFromVersion

	for i := range 251 - len(rows) {
		list.Settings = append(list.Settings, settingOf(fmt.Sprintf("zz.filler_%03d", i), drawnVersions(), new("1"), new("1")))
	}

	return list
}

func TestSettings_DrawsTheApprovedScreen(t *testing.T) {
	t.Parallel()

	m := read(t, newWith(t, "es", true).Resize(79, 40), drawnExtensions(), drawnSettings()).Show(Settings)
	m = press(m, "/", "memory", "enter")

	consoletest.Part(t, "screen-settings", "Alcance", strings.Join(m.View(), "\n"))
}

func TestSettings_ShowWhatEveryVersionWithoutItsOwnSettingUses(t *testing.T) {
	t.Parallel()

	versions := []string{"8.3", "8.4", "8.5"}

	tests := []struct {
		name   string
		values []*string
		own    []string
		global *string
		want   string
	}{
		{
			name: "newest_set_for_itself", values: []*string{new("1"), new("2"), new("3")}, own: []string{"8.5"},
			want: "newest_set_for_itself 2 3 in PHP 8.5, 1 in PHP 8.3",
		},
		{
			name: "known_by_one", values: []*string{nil, nil, new("on")},
			want: "known_by_one on does not exist in PHP 8.4 and 8.3",
		},
		{
			name: "each_set_for_itself", values: []*string{new("1"), new("2"), new("3")}, own: versions,
			want: "each_set_for_itself 3 in PHP 8.5, 2 in PHP 8.4, 1 in PHP 8.3",
		},
		{
			name: "each_set_for_itself_and_one_for_all", values: []*string{new("1"), new("128M"), new("3")},
			own: versions, global: new("128M"),
			want: "■ each_set_for_itself_and_one_for_all 128M 3 in PHP 8.5, 1 in PHP 8.3",
		},
		{
			name: "empty", values: []*string{new(""), new(""), new("a")}, own: []string{"8.5"},
			want: `empty "" a in PHP 8.5`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			row := settingOf(tc.name, versions, tc.values...)
			row.Global = tc.global

			for _, version := range tc.own {
				row.SetBy[version] = phpini.SettingFromVersion
			}

			list := phpini.SettingList{Versions: versions, Settings: []phpini.SettingValues{row}}
			m := read(t, newModel(t, i18n.English).Resize(120, 20), phpini.LoadedExtensions{Versions: versions}, list)

			if got := rowOf(m.Show(Settings), tc.name); got != tc.want {
				t.Errorf("the row is %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSettings_ShowWhatOneVersionUsesAndWhoSaysIt(t *testing.T) {
	t.Parallel()

	own := settingOf("own", drawnVersions(), new("1"), nil)
	own.SetBy["8.4"], own.SetBy["8.5"] = phpini.SettingFromGlobal, phpini.SettingFromVersion
	own.Global = new("1")

	list := phpini.SettingList{Versions: drawnVersions(), Settings: []phpini.SettingValues{own}}
	m := read(t, newModel(t, i18n.English), phpini.LoadedExtensions{Versions: drawnVersions()}, list).Show(Settings)

	for keys, want := range map[string]string{
		"1": "■ own 1 you, every version",
		"2": "■ own does not exist you, only PHP 8.5",
	} {
		moved := press(m, "right")
		if keys == "2" {
			moved = press(moved, "right")
		}

		if got := rowOf(moved, "own"); got != want {
			t.Errorf("the row of version %s is %q, want %q", keys, got, want)
		}
	}
}

func TestSettings_AreInTheSectionsOfTheManual(t *testing.T) {
	t.Parallel()

	list := phpini.SettingList{Versions: drawnVersions(), Settings: []phpini.SettingValues{
		settingOf("memory_limit", drawnVersions(), new("1"), new("1")),
		settingOf("no_section_here", drawnVersions(), new("1"), new("1")),
	}}
	m := read(t, newModel(t, "es"), phpini.LoadedExtensions{Versions: drawnVersions()}, list).Show(Settings)

	got := strings.Join(shown(m)[3:7], "\n")
	want := "    Límite de recursos\n  › " + "  memory_limit"

	if !strings.HasPrefix(got, "    Límite de recursos\n  ›   memory_limit") ||
		!strings.Contains(got, "    Otras directivas\n      no_section_here") {
		t.Errorf("the sections are\n%s\nwant it to start with %q", got, want)
	}

	text := "  memory_limit: Esta opción determina la memoria límite, en bytes, que un"
	if lines := shown(m); !strings.Contains(strings.Join(lines, "\n"), "\n\n"+text) {
		t.Errorf("the text of the row is missing:\n%s", strings.Join(lines, "\n"))
	}
}

func TestSettings_GiveAWayTheValueBeforeTheName(t *testing.T) {
	t.Parallel()

	name := "opcache.a_directive_with_a_long_name_x"
	long := strings.Repeat("x", 300)
	list := phpini.SettingList{Versions: drawnVersions(), Settings: []phpini.SettingValues{
		settingOf(name, drawnVersions(), &long, &long),
	}}
	m := read(t, newModel(t, i18n.English), phpini.LoadedExtensions{Versions: drawnVersions()}, list).Show(Settings)

	for _, keys := range [][]string{nil, {"right"}} {
		if got := rowOf(press(m, keys...), name); !strings.Contains(got, name+" x") || !strings.Contains(got, "x…") {
			t.Errorf("after %q the row is %q, want the whole name and a cut value", keys, got)
		}
	}
}

func TestSettings_ShowAValueWithoutWhatATerminalTakesAsAnOrder(t *testing.T) {
	t.Parallel()

	value := "\x1b[31mred\x1b[0m\tand\r\nmore\a\x1b]0;title\a"
	list := phpini.SettingList{Versions: drawnVersions(), Settings: []phpini.SettingValues{
		settingOf("error_log", drawnVersions(), &value, &value),
	}}
	m := read(t, newModel(t, i18n.English), phpini.LoadedExtensions{Versions: drawnVersions()}, list).Show(Settings)

	if lines := strings.Join(m.View(), "\n"); strings.ContainsAny(lines, "\x1b\a\r\t") {
		t.Errorf("the view holds control characters: %q", lines)
	}

	if got, want := rowOf(m, "error_log"), "error_log red and more"; got != want {
		t.Errorf("the row is %q, want %q", got, want)
	}
}
