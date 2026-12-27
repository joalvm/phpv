package screen

import (
	"slices"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/phpmanual"
	"github.com/joalvm/phpv/internal/screen/config"
	"github.com/joalvm/phpv/internal/screen/config/configtest"
)

// drawnConfig returns the screen as the approved screens of Extensions and
// Settings draw it: in 80 columns and height rows, with color, on the machine
// of the approved scene, with what phpini read as loaded says, after keys.
func drawnConfig(t *testing.T, height int, loaded config.LoadedMsg, keys ...string) string {
	t.Helper()

	m := newMachine(t, spanish, approvedScene())
	m.options.Color = true

	manual, err := phpmanual.Open(string(spanish))
	if err != nil {
		t.Fatalf("phpmanual.Open() error = %v", err)
	}

	loaded.Manual = manual

	return pressed(t, updated(m.opened(t, 80, height), loaded), keys...).View().Content
}

// typedKeys returns the keys that type text, one for each letter.
func typedKeys(text string) []string {
	keys := make([]string, 0, len(text))
	for _, letter := range text {
		keys = append(keys, string(letter))
	}

	return keys
}

// drawnRead returns what phpini reads on the machine of the approved screens.
func drawnRead() config.LoadedMsg {
	return config.LoadedMsg{Extensions: configtest.Extensions(), Settings: configtest.Settings()}
}

func TestConfig_PrintsTheApprovedScreenOfExtensions(t *testing.T) {
	t.Parallel()

	keys := slices.Concat([]string{"2"}, slices.Repeat([]string{"down"}, 16))

	consoletest.Screen(t, "screen-extensions", drawnConfig(t, 29, drawnRead(), keys...))
}

func TestConfig_PrintsTheApprovedScreenOfTheChangesOfExtensions(t *testing.T) {
	t.Parallel()

	read := drawnRead()
	read.Extensions = configtest.SQLExtensions()
	keys := slices.Concat([]string{"2", "right", "/"}, typedKeys("sql"),
		[]string{"enter", "down", "down", "space", "down", "space"})

	consoletest.Screen(t, "screen-extensions-changed", drawnConfig(t, 19, read, keys...))
}

func TestConfig_PrintsTheApprovedScreenOfSettings(t *testing.T) {
	t.Parallel()

	keys := slices.Concat([]string{"3", "/"}, typedKeys("memory"), []string{"enter"})

	consoletest.Screen(t, "screen-settings", drawnConfig(t, 22, drawnRead(), keys...))
}

func TestConfig_PrintsTheApprovedScreenOfTheChangesOfSettings(t *testing.T) {
	t.Parallel()

	read := drawnRead()
	read.Settings = configtest.LimitSettings()
	keys := slices.Concat([]string{"3", "right", "right", "/"}, typedKeys("limit"),
		[]string{"enter", "delete", "down", "down", "enter"},
		slices.Repeat([]string{"backspace"}, 7), typedKeys("5000000"), []string{"enter"})

	consoletest.Screen(t, "screen-settings-changed", drawnConfig(t, 20, read, keys...))
}

func TestConfig_PrintsTheApprovedScreenOfTheEditorOfAValue(t *testing.T) {
	t.Parallel()

	read := drawnRead()
	read.Settings = configtest.UploadSettings()
	keys := slices.Concat([]string{"3", "right", "right", "/"}, typedKeys("max_file"),
		[]string{"enter", "enter", "backspace", "backspace"}, typedKeys("64M"))

	consoletest.Screen(t, "screen-settings-edit", drawnConfig(t, 17, read, keys...))
}
