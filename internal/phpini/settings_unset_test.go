package phpini

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
)

// unsetOK runs UnsetDirective, and stops the test when it fails.
func unsetOK(t *testing.T, s *Service, req DirectiveRequest) Writing {
	t.Helper()

	got, err := s.UnsetDirective(t.Context(), req)
	if err != nil {
		t.Fatalf("UnsetDirective(%+v) error = %v", req, err)
	}

	return got
}

func TestUnsetDirective_TakesTheDirectiveOutOfItsLayerAndRegenerates(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	writeLayerFile(t, h, "", "# kept\n[settings]\nmemory_limit = \"512M\"\npost_max_size = \"20M\"\n")
	setOK(t, s, directive("", "upload_max_filesize", "30M"))

	got := unsetOK(t, s, DirectiveRequest{Directive: "memory_limit"})

	want := Writing{
		Layer:     "global",
		Changed:   []ChangedName{changedFrom("memory_limit", new("512M"), nil)},
		Unchanged: []string{},
		Versions:  regenerated("8.4", "8.5"),
		Notices:   []Notice{},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("UnsetDirective(memory_limit) (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff(map[string]string{"post_max_size": "20M", "upload_max_filesize": "30M"}, layerSettings(t, h, "")); diff != "" {
		t.Errorf("global layer after UnsetDirective(memory_limit) (-want +got):\n%s", diff)
	}

	wantText := "# kept\n[settings]\npost_max_size = \"20M\"\nupload_max_filesize = \"30M\"\n"
	if text := string(readFile(t, h.GlobalLayerPath())); text != wantText {
		t.Errorf("global layer after UnsetDirective(memory_limit) = %q, want %q", text, wantText)
	}
}

func TestUnsetDirective_ADirectiveTheLayerLacksLeavesEveryFileAsItWas(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	setOK(t, s, directive("", "memory_limit", "512M"))
	setOK(t, s, directive("8.5", "post_max_size", "20M"))

	before := snapshot(t, h.Root())

	tests := []struct {
		name    string
		version string
	}{
		{name: "in_the_global_layer"},
		{name: "in_the_layer_of_a_version", version: "8.4"},
	}

	for _, tc := range tests {
		got := unsetOK(t, s, DirectiveRequest{Version: tc.version, Directive: "upload_max_filesize"})

		if len(got.Changed) != 0 || len(got.Versions) != 0 || !cmp.Equal(got.Unchanged, []string{"upload_max_filesize"}) {
			t.Errorf("UnsetDirective(%s upload_max_filesize) = %+v, want it unchanged and nothing regenerated", tc.name, got)
		}

		assertNothingWritten(t, h, before)
	}
}

func TestUnsetDirective_APresentDirectiveOfAnotherLayerIsNotTouched(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	setOK(t, s, directive("", "memory_limit", "512M"))

	got := unsetOK(t, s, DirectiveRequest{Version: "8.5", Directive: "memory_limit"})
	if len(got.Changed) != 0 || len(got.Versions) != 0 {
		t.Errorf("UnsetDirective(8.5 memory_limit) = %+v, want it unchanged, as the layer of 8.5 lacks it", got)
	}

	if diff := cmp.Diff(map[string]string{"memory_limit": "512M"}, layerSettings(t, h, "")); diff != "" {
		t.Errorf("global layer after UnsetDirective(8.5 memory_limit) (-want +got):\n%s", diff)
	}
}

func TestUnsetDirective_RefusesANameThatBreaksTheRuleAndAVersionThatIsNotInstalled(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	before := snapshot(t, h.Root())

	if _, err := s.UnsetDirective(t.Context(), DirectiveRequest{Directive: "memory limit"}); err == nil || err.Error() != (&NameError{Name: "memory limit"}).Error() {
		t.Errorf("UnsetDirective(\"memory limit\") error = %v, want a *NameError", err)
	}

	if _, err := s.UnsetDirective(t.Context(), DirectiveRequest{Version: "8.3", Directive: "memory_limit"}); err == nil || err.Error() != (&NotInstalledError{Version: "8.3"}).Error() {
		t.Errorf("UnsetDirective(8.3 memory_limit) error = %v, want a *NotInstalledError", err)
	}

	assertNothingWritten(t, h, before)
}

func TestUnsetDirective_StartsFromTheFirstGlobalLayerWhenNoVersionIsInstalled(t *testing.T) {
	t.Parallel()

	h := home.New(t.TempDir(), home.Options{LockWait: testLockWait, BusyWait: testBusyWait})
	s := New(h).WithClock(frozenClock())

	got := unsetOK(t, s, DirectiveRequest{Directive: "memory_limit"})

	if len(got.Changed) != 1 || got.Changed[0].Name != "memory_limit" || got.Changed[0].Value != nil || len(got.Versions) != 0 {
		t.Errorf("UnsetDirective(memory_limit) with no version installed = %+v, want it changed to nothing in the first global layer", got)
	}

	if _, ok := layerSettings(t, h, "")["memory_limit"]; ok {
		t.Errorf("global layer = %v, want memory_limit out of the first global layer", layerSettings(t, h, ""))
	}
}
