package phpini

import (
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestSetExtensions_ADisabledExtensionThatItsVersionLacksGetsANotice(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	// A version layer keeps a name off only where the global layer gives it on.
	setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "opcache", "gd"))

	got := setExtensionsOK(t, s, extensionRequest(ExtensionOff, "8.5", "opcache", "gd"))

	wantNotices := []Notice{{Code: NoticeDLLMissing, Name: "opcache", Version: "8.5"}}
	if diff := cmp.Diff(wantNotices, got.Notices); diff != "" {
		t.Errorf("SetExtensions(disable opcache gd --php 8.5) notices (-want +got):\n%s", diff)
	}

	layer, err := ReadLayer(filepath.Join(h.ConfigDir(), "8.5.toml"))
	if want := (Layer{Extensions: map[string]bool{"opcache": false, "gd": false}}); err != nil || !cmp.Equal(want, layer) {
		t.Errorf("layer of 8.5 = %v, %v, want opcache and gd off", layer, err)
	}

	global := setExtensionsOK(t, s, extensionRequest(ExtensionOff, "", "opcache"))
	if len(global.Notices) != 0 {
		t.Errorf("SetExtensions(disable opcache) notices = %v, want none for the global layer", global.Notices)
	}
}

func TestSetExtensions_AGlobalDisableWritesFalseWithNoNoticeForAnExtensionNoVersionHas(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	// No version has php_nothing.dll, so 8.4, the first one, lacks it too:
	// only a disable for one version tells that its DLL is missing.
	got := setExtensionsOK(t, s, extensionRequest(ExtensionOff, "", "nothing"))

	want := Writing{
		Layer:     "global",
		Changed:   []ChangedName{changedExtension("nothing", "off")},
		Unchanged: []string{},
		Versions:  regenerated("8.4", "8.5"),
		Notices:   []Notice{},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SetExtensions(disable nothing) document (-want +got):\n%s", diff)
	}

	global, err := ReadLayer(h.GlobalLayerPath())
	if err != nil || global.Extensions["nothing"] || !hasKey(global.Extensions, "nothing") {
		t.Errorf("global layer = %v, %v, want nothing off", global, err)
	}
}

// hasKey reports whether m holds key.
func hasKey(m map[string]bool, key string) bool {
	_, ok := m[key]

	return ok
}
