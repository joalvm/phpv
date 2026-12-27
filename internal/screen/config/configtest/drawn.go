// Package configtest builds what phpini reads for the approved screens of the
// tabs Extensions and Settings, for the tests of the tabs and of the screen.
package configtest

import (
	"fmt"

	"github.com/joalvm/phpv/internal/phpini"
)

// extensionCount and settingCount are the rows that the approved screens
// count, of which each builder names the ones in sight.
const (
	extensionCount = 65
	settingCount   = 251
)

// Versions returns the versions of the approved screens.
func Versions() []string {
	return []string{"8.4", "8.5"}
}

// Extension returns the row of the extension name with the states of versions
// in their order, which nobody set.
func Extension(name string, versions []string, states ...phpini.LoadState) phpini.LoadedRow {
	row := phpini.LoadedRow{Name: name, States: map[string]phpini.LoadState{}, SetBy: map[string]string{}}

	for i, version := range versions {
		row.States[version], row.SetBy[version] = states[i], phpini.SettingFromBase
	}

	return row
}

// Setting returns the row of directive with the values of versions in their
// order, which nobody set. A nil value is a PHP that does not know it.
func Setting(directive string, versions []string, values ...*string) phpini.SettingValues {
	row := phpini.SettingValues{
		Directive: directive, Values: map[string]*string{}, SetBy: map[string]string{}, Layers: map[string]*string{},
	}

	for i, version := range versions {
		row.Values[version], row.SetBy[version] = values[i], phpini.SettingFromBase
	}

	return row
}

// Extensions returns what phpini reads for the approved screen of Extensions.
func Extensions() phpini.LoadedExtensions {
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

	list := phpini.LoadedExtensions{Versions: Versions()}
	for _, r := range rows {
		list.Extensions = append(list.Extensions, Extension(r.name, Versions(), r.state, r.state))
	}

	gd := &list.Extensions[len(list.Extensions)-1]
	gd.States["8.4"], gd.SetBy["8.4"] = phpini.LoadOff, phpini.SettingFromVersion
	on := true
	gd.Global = &on

	return filledExtensions(list)
}

// SQLExtensions returns what phpini reads for the approved screen of
// Extensions with changes: the ones its search finds.
func SQLExtensions() phpini.LoadedExtensions {
	list := phpini.LoadedExtensions{Versions: Versions()}

	for _, name := range []string{"mysqli", "mysqlnd", "pdo_mysql", "pdo_pgsql", "pdo_sqlite", "pgsql", "sqlite3"} {
		state := phpini.LoadOff
		if name == "mysqlnd" {
			state = phpini.LoadBuiltIn
		}

		list.Extensions = append(list.Extensions, Extension(name, Versions(), state, state))
	}

	return filledExtensions(list)
}

// filledExtensions returns list with the rows that no screen shows, up to the
// count that they say.
func filledExtensions(list phpini.LoadedExtensions) phpini.LoadedExtensions {
	for i := range extensionCount - len(list.Extensions) {
		name := fmt.Sprintf("zz_%02d", i)
		list.Extensions = append(list.Extensions, Extension(name, Versions(), phpini.LoadOff, phpini.LoadOff))
	}

	return list
}

// directive is a setting of an approved screen, with the value that each of
// its versions uses.
type directive struct {
	name     string
	old, new *string
}

// Settings returns what phpini reads for the approved screen of Settings: the
// rows that its search finds.
func Settings() phpini.SettingList {
	list := settingList([]directive{
		{"max_memory_limit", nil, new("-1")},
		{"memory_limit", new("-1"), new("512M")},
		{"mysqlnd.collect_memory_statistics", new("1"), new("1")},
		{"opcache.memory_consumption", new("128"), new("128")},
		{"opcache.preferred_memory_model", new(""), new("")},
		{"opcache.protect_memory", new("0"), new("0")},
	})

	limit := &list.Settings[1]
	limit.Global = new("-1")
	limit.SetBy["8.4"], limit.SetBy["8.5"] = phpini.SettingFromGlobal, phpini.SettingFromVersion

	return list
}

// LimitSettings returns what phpini reads for the approved screen of Settings
// with changes: the ones its search finds.
func LimitSettings() phpini.SettingList {
	list := settingList([]directive{
		{"max_memory_limit", nil, new("-1")},
		{"memory_limit", new("-1"), new("512M")},
		{"pcre.backtrack_limit", new("1000000"), new("1000000")},
		{"pcre.recursion_limit", new("100000"), new("100000")},
		{"soap.wsdl_cache_limit", new("5"), new("5")},
	})

	limit := &list.Settings[1]
	limit.Global = new("-1")
	limit.SetBy["8.4"], limit.SetBy["8.5"] = phpini.SettingFromGlobal, phpini.SettingFromVersion
	limit.Layers["8.5"] = new("512M")

	return list
}

// UploadSettings returns what phpini reads for the approved screen of an edit
// of Settings: the ones its search finds.
func UploadSettings() phpini.SettingList {
	list := LimitSettings()
	for i, name := range []string{"upload_max_filesize", "max_file_uploads", "opcache.max_file_size"} {
		value := []string{"2M", "20", "0"}[i]
		list.Settings[i] = Setting(name, Versions(), new(value), new(value))
	}

	return list
}

// settingList returns the list of rows, and after them the ones that no screen
// shows, up to the count that the screens say.
func settingList(rows []directive) phpini.SettingList {
	list := phpini.SettingList{Versions: Versions()}
	for _, r := range rows {
		list.Settings = append(list.Settings, Setting(r.name, Versions(), r.old, r.new))
	}

	for i := range settingCount - len(rows) {
		name := fmt.Sprintf("zz.filler_%03d", i)
		list.Settings = append(list.Settings, Setting(name, Versions(), new("1"), new("1")))
	}

	return list
}
