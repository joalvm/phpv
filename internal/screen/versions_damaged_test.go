package screen

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// damagedMachine is the approved machine with 8.4 without its php.exe, and
// with a zip of 8.4 that installs.
func damagedMachine(t *testing.T) machine {
	t.Helper()

	// 8.5 is behind, so u names the rows that it changes.
	s := approvedScene()
	s.installed = map[string]string{"8.5": "8.5.12", "8.4": "8.4.28"}
	s.published[2].zip = true

	m := newMachine(t, spanish, s)
	unpack(t, m, "8.4")

	return m
}

func TestVersions_ADamagedVersionSaysWhatItLacksAndOffersToRepairIt(t *testing.T) {
	t.Parallel()

	m := damagedMachine(t)
	onIt := pressed(t, versionsOpen(t, m, 80, 24), "down", "down")

	mustSay(t, onIt, "› ! 8.4", "PROBLEMA", "A PHP 8.4 le falta php.exe. Enter la repara.", "enter repara")
}

func TestVersions_EnterRepairsTheDamagedVersion(t *testing.T) {
	t.Parallel()

	m := damagedMachine(t)
	after := changed(t, m, []string{"down", "down", "enter"})

	installed, active := installedOf(t, m)
	if !slices.Contains(installed, "8.4") || active != "8.5" {
		t.Errorf("installed = %v and active = %q, want 8.4 repaired and 8.5 still active", installed, active)
	}

	mustSay(t, after, "› ● 8.4", "instalada")
}

func TestVersions_UUpdatesAndRepairsTheDamagedVersion(t *testing.T) {
	t.Parallel()

	m := damagedMachine(t)
	rows := versionsOpen(t, m, 80, 24).updating()

	if !slices.Contains(rows, "8.4") {
		t.Errorf("updating() = %v, want the damaged 8.4 among them", rows)
	}
}

func TestVersions_XRemovesTheDamagedVersion(t *testing.T) {
	t.Parallel()

	m := damagedMachine(t)
	changed(t, m, []string{"down", "down", "x"}, "s")

	if _, err := os.Stat(filepath.Join(m.home.VersionsDir(), "8.4")); !os.IsNotExist(err) {
		t.Errorf("the folder of 8.4 after x = %v, want it removed", err)
	}
}
