package screen

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/phpini/phpinitest"
)

// extensionsScene is a machine of the tab Extensions: 8.5 active and 8.4
// installed, ten extensions that both have a DLL of but for xdebug, which only
// 8.5 has and turns on in its layer, and six on in the global layer, of which 8.4
// turns gd off.
func extensionsScene() scene {
	s := approvedScene()
	s.dlls = []string{"curl", "fileinfo", "gd", "intl", "mbstring", "pdo_mysql", "pdo_pgsql", "soap", "xdebug", "zip"}
	s.global = []string{"curl", "fileinfo", "gd", "intl", "mbstring", "zip"}
	s.offIn = map[string][]string{"8.4": {"gd"}}
	s.onIn = map[string][]string{"8.5": {"xdebug"}}
	s.lacking = map[string][]string{"8.4": {"xdebug"}}

	return s
}

// opener returns the screen of m on one tab, in a terminal of width by height.
type opener func(t *testing.T, m machine, width, height int) Model

// extensionsOpen returns the screen of m on the tab Extensions.
func extensionsOpen(t *testing.T, m machine, width, height int) Model {
	t.Helper()

	return m.opened(t, width, height)
}

// settingsOfTheStore is the text of a global layer of the tab Settings.
const settingsOfTheStore = `[settings]
memory_limit = "-1"
max_execution_time = "120"
post_max_size = "64M"
upload_max_filesize = "64M"
"date.timezone" = "America/Lima"
`

// settingsOpen returns the screen of m on the tab Settings, in a terminal of
// width by height, with the directives of settingsOfTheStore in the global layer
// and the memory_limit of 512M in the layer of 8.5.
func settingsOpen(t *testing.T, m machine, width, height int) Model {
	t.Helper()

	return settingsOpenWith(t, m, width, height, layers{global: settingsOfTheStore, versions: map[string]string{"8.5": "[settings]\nmemory_limit = \"512M\"\n"}})
}

// layers is the text of the files of the layers that a test writes: the global one
// and the one of each version that it names.
type layers struct {
	global   string
	versions map[string]string
}

// settingsOpenWith is settingsOpen with the layers that it is given.
func settingsOpenWith(t *testing.T, m machine, width, height int, text layers) Model {
	t.Helper()

	writeLayer(t, m.home.GlobalLayerPath(), text.global)

	for minor, body := range text.versions {
		path, err := m.home.LayerPath(minor)
		if err != nil {
			t.Fatalf("the path of the layer of %s: %v", minor, err)
		}

		writeLayer(t, path, body)
	}

	// The php.ini of each version is what PHP reads, and so what the column of the
	// value that applies shows: it is made again from the layers that were written.
	for minor := range m.scene.installed {
		if _, err := m.options.Service.Generate(t.Context(), minor, phpinitest.VersionFolder(t, m.home, minor)); err != nil {
			t.Fatalf("write the php.ini of %s: %v", minor, err)
		}
	}

	m.openOn = Settings

	return m.opened(t, width, height)
}

// writeLayer writes the file of a layer, and the folder that holds it.
func writeLayer(t *testing.T, path, text string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("create the folder of %s: %v", path, err)
	}

	writeText(t, path, text)
}
