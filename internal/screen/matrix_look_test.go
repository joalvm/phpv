package screen

import (
	"slices"
	"strings"
	"testing"
)

// cellsOf returns the fields of the first row of m that starts with name, the
// mark of the cursor aside.
func cellsOf(t *testing.T, m Model, name string) []string {
	t.Helper()

	for _, line := range shown(m) {
		cells := strings.Fields(strings.Replace(line, "›", " ", 1))
		if len(cells) > 0 && cells[0] == name {
			return cells[1:]
		}
	}

	t.Fatalf("the screen has no row of %s:\n%s", name, text(m))

	return nil
}

func TestExtensions_TheGridSaysWhatEachVersionDoesWithEachExtension(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, extensionsScene()).opened(t, 80, 30)

	for name, want := range map[string][]string{
		"curl":      {"on", "·", "·"},
		"gd":        {"on", "off", "·"},
		"pdo_mysql": {"·", "·", "·"},
	} {
		if got := cellsOf(t, m, name); !slices.Equal(got, want) {
			t.Errorf("the row of %s = %q, want %q", name, got, want)
		}
	}

	before := cellsOf(t, m, "gd")

	changed := pressed(t, m, "down", "down", "space")
	mustSay(t, changed, "1 cambio sin guardar")

	if after := cellsOf(t, changed, "gd"); slices.Equal(before, after) {
		t.Errorf("space on gd leaves its row at %q, want the change in it", after)
	}
}

func TestSettings_TheGridKeepsTheOrderOfTheFileAndTheValueThatApplies(t *testing.T) {
	t.Parallel()

	got := text(settingsOpen(t, newMachine(t, spanish, extensionsScene()), 80, 24))

	last := -1

	for _, directive := range []string{"memory_limit", "max_execution_time", "post_max_size", "upload_max_filesize", "date.timezone"} {
		at := strings.Index(got, directive)
		if at <= last {
			t.Errorf("%s is out of the order of the file:\n%s", directive, got)
		}

		last = at
	}

	if !strings.Contains(got, "512M") {
		t.Errorf("the grid has no 512M, the memory_limit that 8.5 sets:\n%s", got)
	}
}
