package phpini

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/joalvm/phpv/internal/home"
)

// versionLayer returns the layer of minor, which must be readable.
func versionLayer(t *testing.T, h home.Home, minor string) Layer {
	t.Helper()

	path, err := h.LayerPath(minor)
	if err != nil {
		t.Fatal(err)
	}

	layer, err := ReadLayer(path)
	if err != nil {
		t.Fatalf("ReadLayer(%s) error = %v", path, err)
	}

	return layer
}

// versionCase is a request of the state of gd in the layer of 8.4, with what
// the global layer and that layer say before it, and what it leaves.
type versionCase struct {
	name        string
	global      string
	version     string
	state       ExtensionState
	wantLayer   map[string]bool
	wantChanged []ChangedName
	wantSame    []string
}

func TestSetExtensions_AVersionLayerKeepsOnlyWhatDiffersFromTheGlobalLayer(t *testing.T) {
	t.Parallel()

	tests := []versionCase{
		{
			name:        "on_where_the_layer_turns_it_off_and_the_global_layer_on",
			global:      "[extensions]\ngd = true\n",
			version:     "[extensions]\ngd = false\n",
			state:       ExtensionOn,
			wantLayer:   map[string]bool{},
			wantChanged: []ChangedName{changedExtension("gd", "on")},
		},
		{
			name:        "on_where_the_global_layer_says_nothing",
			state:       ExtensionOn,
			wantLayer:   map[string]bool{"gd": true},
			wantChanged: []ChangedName{changedExtension("gd", "on")},
		},
		{
			name:        "on_where_the_global_layer_turns_it_off",
			global:      "[extensions]\ngd = false\n",
			state:       ExtensionOn,
			wantLayer:   map[string]bool{"gd": true},
			wantChanged: []ChangedName{changedExtension("gd", "on")},
		},
		{
			name:        "off_where_the_global_layer_turns_it_on",
			global:      "[extensions]\ngd = true\n",
			state:       ExtensionOff,
			wantLayer:   map[string]bool{"gd": false},
			wantChanged: []ChangedName{changedExtension("gd", "off")},
		},
		{
			name:        "off_where_the_layer_turns_it_on_and_the_global_layer_says_nothing",
			version:     "[extensions]\ngd = true\n",
			state:       ExtensionOff,
			wantLayer:   map[string]bool{},
			wantChanged: []ChangedName{changedExtension("gd", "off")},
		},
		{
			name:        "off_where_the_layer_turns_it_on_and_the_global_layer_off",
			global:      "[extensions]\ngd = false\n",
			version:     "[extensions]\ngd = true\n",
			state:       ExtensionOff,
			wantLayer:   map[string]bool{},
			wantChanged: []ChangedName{changedExtension("gd", "off")},
		},
		{
			name:      "on_where_both_layers_turn_it_on",
			global:    "[extensions]\ngd = true\n",
			version:   "[extensions]\ngd = true\n",
			state:     ExtensionOn,
			wantLayer: map[string]bool{"gd": true},
			wantSame:  []string{"gd"},
		},
		{
			name:      "on_where_only_the_global_layer_turns_it_on",
			global:    "[extensions]\ngd = true\n",
			state:     ExtensionOn,
			wantLayer: map[string]bool{},
			wantSame:  []string{"gd"},
		},
		{
			name:      "off_where_the_layer_turns_it_off",
			global:    "[extensions]\ngd = true\n",
			version:   "[extensions]\ngd = false\n",
			state:     ExtensionOff,
			wantLayer: map[string]bool{"gd": false},
			wantSame:  []string{"gd"},
		},
		{
			name:      "off_where_neither_layer_says_anything",
			state:     ExtensionOff,
			wantLayer: map[string]bool{},
			wantSame:  []string{"gd"},
		},
		{
			name:      "off_where_only_the_global_layer_turns_it_off",
			global:    "[extensions]\ngd = false\n",
			state:     ExtensionOff,
			wantLayer: map[string]bool{},
			wantSame:  []string{"gd"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertVersionCase(t, tc)
		})
	}
}

// assertVersionCase sets up the layers of tc, runs its request and checks
// what it reports and what the layer of 8.4 holds after it.
func assertVersionCase(t *testing.T, tc versionCase) {
	t.Helper()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	if tc.global != "" {
		writeLayerFile(t, h, "", tc.global)
	}

	if tc.version != "" {
		writeLayerFile(t, h, "8.4", tc.version)
	}

	// The php.ini match the layers, so there is nothing to finish.
	applyOK(t, s, Change{}, ApplyOptions{})

	before := snapshot(t, h.Root())

	got := setExtensionsOK(t, s, extensionRequest(tc.state, "8.4", "gd"))

	if diff := cmp.Diff(tc.wantChanged, got.Changed, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("SetExtensions(%s gd --php 8.4) changed (-want +got):\n%s", tc.state, diff)
	}

	if diff := cmp.Diff(tc.wantSame, got.Unchanged, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("SetExtensions(%s gd --php 8.4) unchanged (-want +got):\n%s", tc.state, diff)
	}

	if diff := cmp.Diff(tc.wantLayer, versionLayer(t, h, "8.4").Extensions, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("layer of 8.4 after SetExtensions(%s gd --php 8.4) (-want +got):\n%s", tc.state, diff)
	}

	if len(tc.wantChanged) == 0 {
		assertNothingWritten(t, h, before)
	}
}

func TestSetExtensions_AnExtensionFollowsTheGlobalLayerAgainWithTheCommandThatTurnedItOn(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	on := setExtensionsOK(t, s, extensionRequest(ExtensionOn, "8.4", "xdebug"))
	if diff := cmp.Diff([]ChangedName{changedExtension("xdebug", "on")}, on.Changed); diff != "" {
		t.Errorf("SetExtensions(enable xdebug --php 8.4) changed (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff(map[string]bool{"xdebug": true}, versionLayer(t, h, "8.4").Extensions); diff != "" {
		t.Errorf("layer of 8.4 after enable (-want +got):\n%s", diff)
	}

	off := setExtensionsOK(t, s, extensionRequest(ExtensionOff, "8.4", "xdebug"))
	if diff := cmp.Diff([]ChangedName{changedExtension("xdebug", "off")}, off.Changed); diff != "" {
		t.Errorf("SetExtensions(disable xdebug --php 8.4) changed (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff(map[string]bool{}, versionLayer(t, h, "8.4").Extensions, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("layer of 8.4 after disable (-want +got):\n%s", diff)
	}
}

func TestSetExtensions_AVersionLayerWithTheOtherNamesKeepsThem(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	writeLayerFile(t, h, "", "[extensions]\ngd = true\n")
	writeLayerFile(t, h, "8.4", "[extensions]\ngd = false\nxdebug = true\n")

	got := setExtensionsOK(t, s, extensionRequest(ExtensionOn, "8.4", "gd", "xdebug", "opcache"))

	wantChanged := []ChangedName{changedExtension("gd", "on"), changedExtension("opcache", "on")}
	if diff := cmp.Diff(wantChanged, got.Changed); diff != "" {
		t.Errorf("SetExtensions(enable gd xdebug opcache --php 8.4) changed (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff([]string{"xdebug"}, got.Unchanged); diff != "" {
		t.Errorf("SetExtensions(enable gd xdebug opcache --php 8.4) unchanged (-want +got):\n%s", diff)
	}

	want := map[string]bool{"xdebug": true, "opcache": true}
	if diff := cmp.Diff(want, versionLayer(t, h, "8.4").Extensions); diff != "" {
		t.Errorf("layer of 8.4 (-want +got):\n%s", diff)
	}
}

func TestSetExtensions_AVersionThatLacksTheDLLRefusesToTurnItOnWhateverTheLayersSay(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		global  string
		version string
	}{
		{name: "no_layer_says_anything"},
		{name: "the_global_layer_turns_it_off", global: "[extensions]\nopcache = false\n"},
		{name: "the_layer_turns_it_off_and_the_global_layer_on", global: "[extensions]\nopcache = true\n", version: "[extensions]\nopcache = false\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)

			if tc.global != "" {
				writeLayerFile(t, h, "", tc.global)
			}

			if tc.version != "" {
				writeLayerFile(t, h, "8.5", tc.version)
			}

			before := snapshot(t, h.Root())

			_, err := s.SetExtensions(t.Context(), extensionRequest(ExtensionOn, "8.5", "opcache"))

			missing, ok := errors.AsType[*MissingDLLError](err)
			if !ok || *missing != (MissingDLLError{Version: "8.5", Extension: "opcache"}) {
				t.Errorf("SetExtensions(enable opcache --php 8.5) error = %v, want a *MissingDLLError for 8.5 and opcache", err)
			}

			assertNothingWritten(t, h, before)
		})
	}
}

func TestSetExtensions_TurningOffWhatAVersionLacksStillWritesWithANotice(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	writeLayerFile(t, h, "", "[extensions]\nopcache = true\n")

	got := setExtensionsOK(t, s, extensionRequest(ExtensionOff, "8.5", "opcache"))

	wantNotices := []Notice{{Code: NoticeDLLMissing, Name: "opcache", Version: "8.5"}}
	if diff := cmp.Diff(wantNotices, got.Notices); diff != "" {
		t.Errorf("SetExtensions(disable opcache --php 8.5) notices (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff(map[string]bool{"opcache": false}, versionLayer(t, h, "8.5").Extensions); diff != "" {
		t.Errorf("layer of 8.5 (-want +got):\n%s", diff)
	}
}

func TestSyncExtensions_ForOneVersionWritesOnlyWhatTheGlobalLayerDoesNotGive(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{
		"8.4": {dlls: []string{"gd", "redis"}},
		"8.5": {dlls: []string{"gd", "redis"}},
	})
	setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "gd"))

	req := SyncRequest{Version: "8.4", Names: []string{"gd", "redis"}}

	dry := req
	dry.DryRun = true

	planned := syncOK(t, s, dry)
	done := syncOK(t, s, req)

	want := []ChangedName{changedExtension("redis", "on")}
	for name, got := range map[string]SyncResult{"dry run": planned, "run": done} {
		if diff := cmp.Diff(want, got.Changed); diff != "" {
			t.Errorf("SyncExtensions(8.4: gd redis, %s) changed (-want +got):\n%s", name, diff)
		}

		if diff := cmp.Diff([]string{"gd"}, got.Unchanged); diff != "" {
			t.Errorf("SyncExtensions(8.4: gd redis, %s) unchanged (-want +got):\n%s", name, diff)
		}
	}

	if diff := cmp.Diff(map[string]bool{"redis": true}, versionLayer(t, h, "8.4").Extensions); diff != "" {
		t.Errorf("layer of 8.4 after the sync (-want +got):\n%s", diff)
	}
}
