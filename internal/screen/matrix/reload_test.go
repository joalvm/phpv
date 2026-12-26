package matrix

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/phpini/phpinitest"
)

// pendingOn returns a matrix over the two fake versions, with a change that
// waits for ctrl+s in each of layers.
func pendingOn(t *testing.T, layers ...string) Model {
	t.Helper()

	_, service := phpinitest.NewService(t)
	m := New(t.Context(), options(t, service, i18n.English))

	for _, layer := range layers {
		m.pending[cellKey{face: Extensions, layer: layer, name: "gd"}] = pendingCell{state: phpini.ExtensionOn}
	}

	return m
}

// layersOf returns the layers that hold a change that waits, sorted.
func layersOf(m Model) []string {
	var layers []string
	for key := range m.pending {
		layers = append(layers, key.layer)
	}

	slices.Sort(layers)

	return layers
}

func TestReload_ReadsTheLayersAndKeepsTheChangesOfTheVersionsThatAreStillInstalled(t *testing.T) {
	t.Parallel()

	m := pendingOn(t, "global", "8.3", "8.4")

	next, _ := m.Update(m.Reload()())
	if !next.loaded {
		t.Fatal("the matrix is not loaded after the read that Reload returns")
	}

	if diff := cmp.Diff([]string{"8.4", "global"}, layersOf(next)); diff != "" {
		t.Errorf("layers with changes after Reload (-want +got):\n%s", diff)
	}
}

func TestReload_AFailedReadKeepsTheChangesThatWait(t *testing.T) {
	t.Parallel()

	h, service := phpinitest.NewService(t)
	m := New(t.Context(), options(t, service, i18n.English))

	m, _ = m.Update(m.load(false)())
	m.pending[cellKey{face: Extensions, layer: "global", name: "gd"}] = pendingCell{state: phpini.ExtensionOn}

	if err := os.MkdirAll(filepath.Dir(h.GlobalLayerPath()), 0o750); err != nil {
		t.Fatalf("create the folder of the layers: %v", err)
	}

	if err := os.WriteFile(h.GlobalLayerPath(), []byte("[extensions\n"), 0o600); err != nil {
		t.Fatalf("break the global layer: %v", err)
	}

	next, cmd := m.Update(m.Reload()())

	if diff := cmp.Diff([]string{"global"}, layersOf(next)); diff != "" {
		t.Errorf("layers with changes after a read that failed (-want +got):\n%s", diff)
	}

	if len(noticesOf(cmd)) != 1 {
		t.Errorf("the read that failed told the screen %d things, want why it failed", len(noticesOf(cmd)))
	}
}

func TestReload_AnApplyThatBeganMeanwhileGoesOn(t *testing.T) {
	t.Parallel()

	m := pendingOn(t, "global")
	m, _ = m.Update(m.load(true)())
	m, _ = m.startApply(false)

	if next, _ := m.Update(m.Reload()()); !next.Busy() || next.Pending() != 1 {
		t.Errorf("after the read, applying = %v and pending = %d, want the apply going with its change", next.Busy(), next.Pending())
	}
}

func TestReload_ClosesTheCellOfAVersionThatIsGone(t *testing.T) {
	t.Parallel()

	for layer, open := range map[string]bool{"8.3": false, "8.4": true, "global": true} {
		m := pendingOn(t)
		m.edit = m.edit.begin(phpini.SettingRow{Directive: "memory_limit"}, layer, "1G")

		if next, _ := m.Update(m.Reload()()); next.Typing() != open {
			t.Errorf("after the read, the cell of %s is open = %v, want %v", layer, next.Typing(), open)
		}
	}
}

func TestReload_TheCursorStaysOnItsExtensionAndItsVersion(t *testing.T) {
	t.Parallel()

	m := play(t, screenOf(t, english(t), twoVersions(), 80, 14), "down", "right")
	if got, want := m.places()[Extensions], (place{row: "gd", layer: "8.4"}); got != want {
		t.Fatalf("the cursor is on %+v, want %+v", got, want)
	}

	// 8.3 is installed, with a DLL that no other version has.
	more := twoVersions()
	more.Versions = append([]string{"8.3"}, more.Versions...)
	more.Extensions = append([]phpini.ExtensionRow{extRow("amqp", phpini.ExtensionInherit, nil)}, more.Extensions...)

	next, _ := m.Update(loadedMsg{extensions: more, settings: phpini.SettingMatrix{Versions: more.Versions}, keep: true})
	if got, want := next.places()[Extensions], (place{row: "gd", layer: "8.4"}); got != want {
		t.Errorf("after 8.3 is installed the cursor is on %+v, want %+v", got, want)
	}
}

func TestReload_DropsTheChangesThatTheLayersAlreadyHave(t *testing.T) {
	t.Parallel()

	setting := func(directive, value string) pendingCell {
		return pendingCell{value: &value}
	}

	m := screenOf(t, english(t), twoVersions(), 80, 14)

	// The global layer has gd on already, and memory_limit in 1G.
	m.pending[cellKey{face: Extensions, layer: "global", name: "gd"}] = pendingCell{state: phpini.ExtensionOn}
	m.pending[cellKey{face: Extensions, layer: "8.4", name: "gd"}] = pendingCell{state: phpini.ExtensionOn}
	m.pending[cellKey{face: Settings, layer: "global", name: "memory_limit"}] = setting("memory_limit", "1G")
	m.pending[cellKey{face: Settings, layer: "8.5", name: "memory_limit"}] = setting("memory_limit", "2G")

	limit := "1G"
	settings := phpini.SettingMatrix{
		Versions: []string{"8.4", "8.5"},
		Settings: []phpini.SettingRow{{Directive: "memory_limit", Global: &limit}},
	}

	next, _ := m.Update(loadedMsg{extensions: twoVersions(), settings: settings, keep: true})

	if diff := cmp.Diff([]string{"8.4", "8.5"}, layersOf(next)); diff != "" {
		t.Errorf("layers with changes after the read (-want +got):\n%s", diff)
	}
}
