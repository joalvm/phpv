package phpini

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// writeLayerFile writes text as the layer file of minor, or the global
// layer when minor is "".
func writeLayerFile(t *testing.T, h home.Home, minor, text string) {
	t.Helper()

	path := h.GlobalLayerPath()

	if minor != "" {
		var err error
		if path, err = h.LayerPath(minor); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}

	writeFile(t, path, []byte(text))
}

// row returns the row of the matrix named name, and stops the test when
// there is none.
func row(t *testing.T, matrix ExtensionMatrix, name string) ExtensionRow {
	t.Helper()

	for _, r := range matrix.Extensions {
		if r.Name == name {
			return r
		}
	}

	t.Fatalf("the matrix has no row %q, it has %+v", name, matrix.Extensions)

	return ExtensionRow{}
}

func TestExtensionMatrix_ListsEachDLLOnceInOrderWithItsLayers(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	writeLayerFile(t, h, "", "[extensions]\ngd = true\nxdebug = false\n")
	writeLayerFile(t, h, "8.4", "[extensions]\ngd = false\nopcache = true\n")

	got, err := s.ExtensionMatrix("")
	if err != nil {
		t.Fatalf("ExtensionMatrix(all) error = %v", err)
	}

	want := ExtensionMatrix{
		Versions: []string{"8.4", "8.5"},
		Extensions: []ExtensionRow{
			{
				Name: "gd", Global: ExtensionOn,
				Layers:    map[string]ExtensionState{"8.4": ExtensionOff, "8.5": ExtensionInherit},
				Effective: map[string]EffectiveState{"8.4": EffectiveOff, "8.5": EffectiveOn},
			},
			{
				// Only the build of 8.4 has opcache.
				Name: "opcache", Global: ExtensionInherit,
				Layers:    map[string]ExtensionState{"8.4": ExtensionOn, "8.5": ExtensionInherit},
				Effective: map[string]EffectiveState{"8.4": EffectiveOn, "8.5": EffectiveMissing},
			},
			{
				Name: "xdebug", Global: ExtensionOff,
				Layers:    map[string]ExtensionState{"8.4": ExtensionInherit, "8.5": ExtensionInherit},
				Effective: map[string]EffectiveState{"8.4": EffectiveOff, "8.5": EffectiveOff},
			},
		},
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("ExtensionMatrix(all) (-want +got):\n%s", diff)
	}
}

func TestExtensionMatrix_ANameOnlyALayerHasIsMissingInEveryVersion(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	writeLayerFile(t, h, "", "[extensions]\nghost = true\n")
	writeLayerFile(t, h, "8.5", "[extensions]\nspecter = true\n")

	got, err := s.ExtensionMatrix("")
	if err != nil {
		t.Fatalf("ExtensionMatrix(all) error = %v", err)
	}

	ghost := ExtensionRow{
		Name: "ghost", Global: ExtensionOn,
		Layers:    map[string]ExtensionState{"8.4": ExtensionInherit, "8.5": ExtensionInherit},
		Effective: map[string]EffectiveState{"8.4": EffectiveMissing, "8.5": EffectiveMissing},
	}

	specter := ExtensionRow{
		Name: "specter", Global: ExtensionInherit,
		Layers:    map[string]ExtensionState{"8.4": ExtensionInherit, "8.5": ExtensionOn},
		Effective: map[string]EffectiveState{"8.4": EffectiveMissing, "8.5": EffectiveMissing},
	}

	if diff := cmp.Diff(ghost, row(t, got, "ghost")); diff != "" {
		t.Errorf("row ghost (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff(specter, row(t, got, "specter")); diff != "" {
		t.Errorf("row specter (-want +got):\n%s", diff)
	}
}

func TestExtensionMatrix_ADLLWithNeitherExportIsNoRow(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	writeBuild(t, versionFolder(t, h, "8.6"), phpexectest.Build(t), map[string]platformtest.PE{"gd": moduleDLL(), "plain": {}})

	got, err := s.ExtensionMatrix("8.6")
	if err != nil {
		t.Fatalf("ExtensionMatrix(8.6) error = %v", err)
	}

	for _, r := range got.Extensions {
		if r.Name == "plain" {
			t.Errorf("ExtensionMatrix(8.6) has the row %+v for a DLL that exports neither get_module nor zend_extension_entry, want none", r)
		}
	}

	if len(got.Extensions) != 1 || got.Extensions[0].Name != "gd" {
		t.Errorf("ExtensionMatrix(8.6) rows = %+v, want gd alone", got.Extensions)
	}
}

func TestExtensionMatrix_AFolderWithoutExtHasNoDLL(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	if err := os.RemoveAll(filepath.Join(versionFolder(t, h, "8.5"), "ext")); err != nil {
		t.Fatal(err)
	}

	got, err := s.ExtensionMatrix("")
	if err != nil {
		t.Fatalf("ExtensionMatrix(all) error = %v", err)
	}

	gd := row(t, got, "gd")
	if diff := cmp.Diff(map[string]EffectiveState{"8.4": EffectiveOff, "8.5": EffectiveMissing}, gd.Effective); diff != "" {
		t.Errorf("effective gd with no ext folder in 8.5 (-want +got):\n%s", diff)
	}
}

func TestExtensionMatrix_ASingleVersionKeepsItsOwnColumnAndTheGlobalLayer(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	writeLayerFile(t, h, "", "[extensions]\ngd = true\n")
	writeLayerFile(t, h, "8.4", "[extensions]\ngd = false\n")

	got, err := s.ExtensionMatrix("8.5")
	if err != nil {
		t.Fatalf("ExtensionMatrix(8.5) error = %v", err)
	}

	if diff := cmp.Diff([]string{"8.5"}, got.Versions); diff != "" {
		t.Errorf("ExtensionMatrix(8.5).Versions (-want +got):\n%s", diff)
	}

	want := ExtensionRow{
		Name: "gd", Global: ExtensionOn,
		Layers:    map[string]ExtensionState{"8.5": ExtensionInherit},
		Effective: map[string]EffectiveState{"8.5": EffectiveOn},
	}
	if diff := cmp.Diff(want, row(t, got, "gd")); diff != "" {
		t.Errorf("row gd of 8.5 (-want +got):\n%s", diff)
	}

	if opcache := row(t, mustMatrix(t, s, ""), "opcache"); len(opcache.Layers) != 2 {
		t.Errorf("row opcache of every version = %+v, want a layer of each of the two versions", opcache)
	}
}

// mustMatrix returns ExtensionMatrix(version) and stops the test on error.
func mustMatrix(t *testing.T, s *Service, version string) ExtensionMatrix {
	t.Helper()

	got, err := s.ExtensionMatrix(version)
	if err != nil {
		t.Fatalf("ExtensionMatrix(%q) error = %v", version, err)
	}

	return got
}

func TestExtensionMatrix_SortsVersionsAsNumbers(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	writeBuild(t, versionFolder(t, h, "8.10"), phpexectest.Build(t), map[string]platformtest.PE{"gd": moduleDLL()})

	if diff := cmp.Diff([]string{"8.4", "8.5", "8.10"}, mustMatrix(t, s, "").Versions); diff != "" {
		t.Errorf("ExtensionMatrix(all).Versions (-want +got):\n%s", diff)
	}
}

func TestExtensionMatrix_WithNoVersionInstalledHasTheNamesOfTheGlobalLayer(t *testing.T) {
	t.Parallel()

	h := home.New(t.TempDir(), home.Options{})
	s := New(h).WithClock(frozenClock())

	empty := mustMatrix(t, s, "")
	if diff := cmp.Diff(ExtensionMatrix{Versions: []string{}, Extensions: []ExtensionRow{}}, empty); diff != "" {
		t.Errorf("ExtensionMatrix(all) with nothing installed (-want +got):\n%s", diff)
	}

	writeLayerFile(t, h, "", "[extensions]\ngd = true\n")

	want := ExtensionMatrix{
		Versions: []string{},
		Extensions: []ExtensionRow{
			{Name: "gd", Global: ExtensionOn, Layers: map[string]ExtensionState{}, Effective: map[string]EffectiveState{}},
		},
	}
	if diff := cmp.Diff(want, mustMatrix(t, s, "")); diff != "" {
		t.Errorf("ExtensionMatrix(all) with gd in the global layer (-want +got):\n%s", diff)
	}
}

func TestExtensionMatrix_MarshalsToTheDocumentOfExtList(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	writeLayerFile(t, h, "", "[extensions]\ngd = true\n")
	writeLayerFile(t, h, "8.4", "[extensions]\ngd = false\n")

	text, err := json.Marshal(mustMatrix(t, s, "8.4"))
	if err != nil {
		t.Fatalf("json.Marshal(matrix) error = %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(text, &got); err != nil {
		t.Fatalf("decode %s: %v", text, err)
	}

	gd := map[string]any{
		"name": "gd", "global": "on",
		"layers": map[string]any{"8.4": "off"}, "effective": map[string]any{"8.4": "off"},
	}
	opcache := map[string]any{
		"name": "opcache", "global": "inherit",
		"layers": map[string]any{"8.4": "inherit"}, "effective": map[string]any{"8.4": "off"},
	}
	xdebug := map[string]any{
		"name": "xdebug", "global": "inherit",
		"layers": map[string]any{"8.4": "inherit"}, "effective": map[string]any{"8.4": "off"},
	}

	want := map[string]any{"versions": []any{"8.4"}, "extensions": []any{gd, opcache, xdebug}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("document of ExtensionMatrix(8.4) (-want +got):\n%s", diff)
	}
}

func TestExtensionMatrix_ReportsAVersionThatIsNotInstalledOrNotAVersion(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)

	if _, err := s.ExtensionMatrix("8.3"); !errors.As(err, new(*NotInstalledError)) {
		t.Errorf("ExtensionMatrix(8.3) error = %v, want a *NotInstalledError", err)
	}

	if _, err := s.ExtensionMatrix("8"); !errors.As(err, new(*home.VersionError)) {
		t.Errorf("ExtensionMatrix(8) error = %v, want a *home.VersionError", err)
	}
}

func TestExtensionMatrix_ReportsABrokenLayer(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	writeLayerFile(t, h, "8.5", "[extensions]\ngd = \"yes\"\n")

	if _, err := s.ExtensionMatrix(""); !errors.As(err, new(*LayerError)) {
		t.Errorf("ExtensionMatrix(all) with a broken layer error = %v, want a *LayerError", err)
	}

	writeLayerFile(t, h, "8.5", "")
	writeLayerFile(t, h, "", "[extensions]\ngd = \"yes\"\n")

	if _, err := s.ExtensionMatrix(""); !errors.As(err, new(*LayerError)) {
		t.Errorf("ExtensionMatrix(all) with a broken global layer error = %v, want a *LayerError", err)
	}
}

func TestExtensionMatrix_ALayerThatTurnsOffWhatTheVersionLacksSaysOffAndOneThatTurnsItOnReadsMissing(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	// 8.5 has no DLL of opcache, and no version has one of legacy or
	// nothing. A layer that turns an extension off says off even then; a
	// layer that turns on what is not there, as when a DLL goes after the
	// layer was written, and a layer that says nothing, read missing.
	writeLayerFile(t, h, "8.5", "[extensions]\nopcache = false\nlegacy = false\nnothing = true\n")

	// The document keeps saying what each layer says and what each version
	// does with it: the version has no DLL whatever the layer says.
	matrix, err := s.ExtensionMatrix("8.5")
	if err != nil {
		t.Fatal(err)
	}

	got := map[string][2]string{}
	for _, row := range matrix.Extensions {
		got[row.Name] = [2]string{string(row.Layers["8.5"]), string(row.Effective["8.5"])}
	}

	want := map[string][2]string{
		"gd":      {"inherit", "off"},
		"legacy":  {"off", "missing"},
		"nothing": {"on", "missing"},
		"opcache": {"off", "missing"},
		"xdebug":  {"inherit", "off"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("ExtensionMatrix(8.5) layers and effective states (-want +got):\n%s", diff)
	}
}
