package config

import (
	"fmt"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
)

// drawnVersions returns the versions of the approved screens.
func drawnVersions() []string {
	return []string{"8.4", "8.5"}
}

// extensionOf returns the row of the extension name with the states of
// versions in their order, which nobody set.
func extensionOf(name string, versions []string, states ...phpini.LoadState) phpini.LoadedRow {
	row := phpini.LoadedRow{Name: name, States: map[string]phpini.LoadState{}, SetBy: map[string]string{}}

	for i, version := range versions {
		row.States[version], row.SetBy[version] = states[i], phpini.SettingFromBase
	}

	return row
}

// drawnExtensions returns what phpini reads for the approved screen of
// Extensions: its rows, and as many more after them as make its count.
func drawnExtensions() phpini.LoadedExtensions {
	rows := []struct {
		name  string
		state phpini.LoadState
	}{
		{"bcmath", phpini.LoadBuiltIn}, {"bz2", phpini.LoadOff}, {"calendar", phpini.LoadBuiltIn},
		{"com_dotnet", phpini.LoadOff}, {"core", phpini.LoadBuiltIn}, {"ctype", phpini.LoadBuiltIn},
		{"curl", phpini.LoadActive}, {"date", phpini.LoadBuiltIn}, {"dba", phpini.LoadOff},
		{"dom", phpini.LoadBuiltIn}, {"enchant", phpini.LoadOff}, {"exif", phpini.LoadOff},
		{"ffi", phpini.LoadOff}, {"fileinfo", phpini.LoadActive}, {"filter", phpini.LoadBuiltIn},
		{"ftp", phpini.LoadOff}, {"gd", phpini.LoadActive},
	}

	list := phpini.LoadedExtensions{Versions: drawnVersions()}
	for _, r := range rows {
		list.Extensions = append(list.Extensions, extensionOf(r.name, drawnVersions(), r.state, r.state))
	}

	gd := &list.Extensions[len(list.Extensions)-1]
	gd.States["8.4"], gd.SetBy["8.4"] = phpini.LoadOff, phpini.SettingFromVersion
	on := true
	gd.Global = &on

	for i := range 65 - len(rows) {
		list.Extensions = append(list.Extensions, extensionOf(fmt.Sprintf("zz_%02d", i), drawnVersions(), phpini.LoadOff, phpini.LoadOff))
	}

	return list
}

func TestExtensions_DrawsTheApprovedScreen(t *testing.T) {
	t.Parallel()

	m := read(t, newWith(t, "es", true).Resize(79, 23), drawnExtensions(), drawnSettings())

	for range 16 {
		m = press(m, "down")
	}

	consoletest.Part(t, "screen-extensions", "Alcance", strings.Join(m.View(), "\n"))
}

func TestExtensions_ShowWhatEveryVersionWithoutItsOwnSettingUses(t *testing.T) {
	t.Parallel()

	const (
		builtIn = phpini.LoadBuiltIn
		active  = phpini.LoadActive
		off     = phpini.LoadOff
		absent  = phpini.LoadAbsent
		broken  = phpini.LoadNotLoaded
		missing = phpini.LoadMissing
	)

	yes := true

	tests := []struct {
		name   string
		states []phpini.LoadState
		own    []string // versions whose own settings say it
		global *bool
		want   string
	}{
		{
			name: "built_in_where_it_exists", states: []phpini.LoadState{absent, builtIn, builtIn},
			want: "● built_in_where_it_exists built in does not exist in PHP 8.3",
		},
		{
			name: "built_in_in_one", states: []phpini.LoadState{off, off, builtIn},
			want: "□ built_in_in_one off built in in PHP 8.5",
		},
		{
			name: "newest_set_for_itself", states: []phpini.LoadState{active, active, off},
			own: []string{"8.5"}, global: &yes,
			want: "■ newest_set_for_itself active off in PHP 8.5",
		},
		{
			name: "each_set_for_itself_and_on_for_all", states: []phpini.LoadState{off, off, off},
			own: []string{"8.3", "8.4", "8.5"}, global: &yes,
			want: "■ each_set_for_itself_and_on_for_all active off in PHP 8.5, 8.4 and 8.3",
		},
		{
			name: "each_set_for_itself", states: []phpini.LoadState{active, active, active},
			own:  []string{"8.3", "8.4", "8.5"},
			want: "□ each_set_for_itself off active in PHP 8.5, 8.4 and 8.3",
		},
		{
			name: "grouped", states: []phpini.LoadState{missing, off, broken}, own: []string{"8.4"}, global: &yes,
			want: "! grouped does not load off in PHP 8.4, missing in PHP 8.3",
		},
	}

	versions := []string{"8.3", "8.4", "8.5"}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			row := extensionOf(tc.name, versions, tc.states...)
			row.Global = tc.global

			for _, version := range tc.own {
				row.SetBy[version] = phpini.SettingFromVersion
			}

			list := phpini.LoadedExtensions{Versions: versions, Extensions: []phpini.LoadedRow{row}}
			m := read(t, newModel(t, i18n.English).Resize(120, 20), list, phpini.SettingList{Versions: versions})

			if got := rowOf(m, tc.name); got != tc.want {
				t.Errorf("the row is %q, want %q", got, tc.want)
			}
		})
	}
}

func TestExtensions_ShowWhatOneVersionUsesAndWhoSaysIt(t *testing.T) {
	t.Parallel()

	row := extensionOf("gd", drawnVersions(), phpini.LoadMissing, phpini.LoadBuiltIn)
	row.SetBy["8.4"] = phpini.SettingFromVersion

	other := extensionOf("xsl", drawnVersions(), phpini.LoadAbsent, phpini.LoadNotLoaded)
	other.SetBy["8.5"] = phpini.SettingFromGlobal

	list := phpini.LoadedExtensions{Versions: drawnVersions(), Extensions: []phpini.LoadedRow{row, other}}
	m := read(t, newModel(t, i18n.English), list, phpini.SettingList{Versions: drawnVersions()})

	for _, tc := range []struct {
		keys     []string
		gd, xsl  string
		wantHead string
	}{
		{
			keys: []string{"right"}, gd: "! gd missing you, only PHP 8.4", xsl: "□ xsl does not exist PHP",
			wantHead: "extension in PHP 8.4 set by",
		},
		{
			keys: []string{"right", "right"}, gd: "● gd built in PHP", xsl: "! xsl does not load you, every version",
			wantHead: "extension in PHP 8.5 set by",
		},
	} {
		moved := press(m, tc.keys...)

		if got := strings.Join(strings.Fields(shown(moved)[2]), " "); got != tc.wantHead {
			t.Errorf("after %q the header is %q, want %q", tc.keys, got, tc.wantHead)
		}

		if gd, xsl := rowOf(moved, "gd"), rowOf(moved, "xsl"); gd != tc.gd || xsl != tc.xsl {
			t.Errorf("after %q the rows are %q and %q, want %q and %q", tc.keys, gd, xsl, tc.gd, tc.xsl)
		}
	}
}
