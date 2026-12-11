package phpini

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// versionSetting sets memory_limit to value in the layer of minor.
func versionSetting(minor, value string) Change {
	return Change{Version: minor, Edits: []Edit{SetSetting{Directive: "memory_limit", Value: value}}}
}

// watchChecks makes the fake PHP of each of minors note its runs, and
// returns a function that counts, for each of them, the startup checks that
// ran since: the runs of echo 1;, which Writing safely steps 4 and 5 make.
func watchChecks(t *testing.T, h home.Home, minors ...string) func() map[string]int {
	t.Helper()

	logs := map[string]func() []string{}
	for _, minor := range minors {
		logs[minor] = phpexectest.WatchRuns(t, versionFolder(t, h, minor))
	}

	return func() map[string]int {
		counts := map[string]int{}

		for minor, runs := range logs {
			for _, args := range runs() {
				if strings.Contains(args, "echo 1;") {
					counts[minor]++
				}
			}
		}

		return counts
	}
}

// applyChangesOK runs ApplyChanges, and stops the test when it fails.
func applyChangesOK(t *testing.T, s *Service, changes []Change, opts ApplyOptions) ApplyResult {
	t.Helper()

	result, err := s.ApplyChanges(t.Context(), changes, opts)
	if err != nil {
		t.Fatalf("ApplyChanges(%+v) error = %v", changes, err)
	}

	return result
}

// written is the result of the versions of minors, each written once.
func written(minors ...string) ApplyResult {
	var result ApplyResult

	for _, minor := range minors {
		result.Versions = append(result.Versions, VersionResult{Version: minor, Written: true})
	}

	return result
}

func TestApplyChanges_ChecksEachVersionOnceWithEveryLayerEdited(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	checks := watchChecks(t, h, "8.4", "8.5")

	got := applyChangesOK(t, s, []Change{gdOn(), versionSetting("8.5", "512M")}, ApplyOptions{})

	if diff := cmp.Diff(written("8.4", "8.5"), got, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("ApplyChanges(global and 8.5) result, each version once (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff(map[string]int{"8.4": 1, "8.5": 1}, checks()); diff != "" {
		t.Errorf("startup checks of ApplyChanges(global and 8.5) (-want +got):\n%s", diff)
	}

	if layer := string(readFile(t, h.GlobalLayerPath())); layer != "[extensions]\ngd = true\n" {
		t.Errorf("global layer = %q, want gd on", layer)
	}

	if diff := cmp.Diff(Layer{Settings: map[string]string{"memory_limit": "512M"}}, layerOf(t, h, "8.5"), cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("layer of 8.5 (-want +got):\n%s", diff)
	}

	for minor, memory := range map[string]bool{"8.4": false, "8.5": true} {
		text := string(readFile(t, iniPath(t, h, minor)))
		if !strings.Contains(text, "\nextension=gd\n") || strings.Contains(text, "\nmemory_limit = 512M\n") != memory {
			t.Errorf("php.ini of %s = %q, want gd on and memory_limit = 512M only in 8.5", minor, text)
		}
	}
}

func TestApplyChanges_TwoChangesOfOneLayerMakeOneEditInTheirOrder(t *testing.T) {
	t.Parallel()

	changes := []Change{
		{Edits: []Edit{SetSetting{Directive: "memory_limit", Value: "512M"}}},
		gdOn(),
		{Edits: []Edit{SetSetting{Directive: "memory_limit", Value: "1G"}}},
	}

	h, s := newTestService(t)
	checks := watchChecks(t, h, "8.4", "8.5")

	if diff := cmp.Diff(written("8.4", "8.5"), applyChangesOK(t, s, changes, ApplyOptions{}), cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("ApplyChanges(three global changes) result (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff(map[string]int{"8.4": 1, "8.5": 1}, checks()); diff != "" {
		t.Errorf("startup checks of ApplyChanges(three global changes) (-want +got):\n%s", diff)
	}

	// The same edits in one change leave the same text, so the layer was
	// edited once.
	other, otherService := newTestService(t)
	edits := changes[0].Edits
	edits = append(edits, changes[1].Edits...)
	edits = append(edits, changes[2].Edits...)
	applyOK(t, otherService, Change{Edits: edits}, ApplyOptions{})

	if got, want := readFile(t, h.GlobalLayerPath()), readFile(t, other.GlobalLayerPath()); string(got) != string(want) {
		t.Errorf("global layer after three changes = %q, want %q, as one change leaves it", got, want)
	}

	if layer := layerText(t, h); !strings.Contains(layer, `memory_limit = "1G"`) || strings.Contains(layer, "512M") {
		t.Errorf("global layer = %q, want the last value of memory_limit alone", layer)
	}
}

// layerText returns the text of the global layer of h.
func layerText(t *testing.T, h home.Home) string {
	t.Helper()

	return string(readFile(t, h.GlobalLayerPath()))
}

func TestApplyChanges_WritesNothingWhenAnyVersionOrLayerRefuses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		changes []Change
		match   func(err error) bool
	}{
		{
			name: "startup_failure_of_one_version",
			changes: []Change{
				gdOn(),
				{Version: "8.5", Edits: []Edit{SetSetting{Directive: "phpv_test.startup_error", Value: "broken on purpose"}}},
			},
			match: func(err error) bool {
				check, ok := errors.AsType[*CheckError](err)
				return ok && check.Version == "8.5"
			},
		},
		{
			name:    "missing_dll_in_one_versions_layer",
			changes: []Change{gdOn(), {Version: "8.5", Edits: []Edit{SetExtension{Name: "opcache", On: true}}}},
			match: func(err error) bool {
				missing, ok := errors.AsType[*MissingDLLError](err)
				return ok && *missing == MissingDLLError{Version: "8.5", Extension: "opcache"}
			},
		},
		{
			name:    "version_not_installed",
			changes: []Change{gdOn(), versionSetting("8.3", "1G")},
			match: func(err error) bool {
				missing, ok := errors.AsType[*NotInstalledError](err)
				return ok && missing.Version == "8.3"
			},
		},
		{
			name:    "value_with_a_double_quote",
			changes: []Change{gdOn(), versionSetting("8.4", `a"b`)},
			match:   func(err error) bool { return errors.Is(err, ErrDoubleQuote) },
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			applyOK(t, s, memoryLimit(), ApplyOptions{})

			before := snapshot(t, h.Root())

			if _, err := s.ApplyChanges(t.Context(), tc.changes, ApplyOptions{}); !tc.match(err) {
				t.Errorf("ApplyChanges(%+v) error = %v, want the %s error", tc.changes, err, tc.name)
			}

			if diff := cmp.Diff(before, snapshot(t, h.Root())); diff != "" {
				t.Errorf("ApplyChanges(%+v) changed the files (-before +after):\n%s", tc.changes, diff)
			}
		})
	}
}

func TestApplyChanges_StopsOnAHandEditedPHPIniUnlessForced(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	want := editByHand(t, h, map[string]func([]byte) []byte{
		"8.5": func(text []byte) []byte { return append(text, "memory_limit = 1G\n"...) },
	})
	before := snapshot(t, h.Root())
	changes := []Change{gdOn(), versionSetting("8.5", "2G")}

	_, err := s.ApplyChanges(t.Context(), changes, ApplyOptions{})
	if edited, ok := errors.AsType[*EditedError](err); !ok || !cmp.Equal(edited, want) {
		t.Fatalf("ApplyChanges(global and 8.5) error = %v, want %v", err, want)
	}

	if diff := cmp.Diff(before, snapshot(t, h.Root())); diff != "" {
		t.Errorf("ApplyChanges(global and 8.5) changed the files (-before +after):\n%s", diff)
	}

	applyChangesOK(t, s, changes, ApplyOptions{Force: true})

	for _, minor := range []string{"8.4", "8.5"} {
		assertWrittenWithGD(t, iniPath(t, h, minor))
	}

	if text := readFile(t, iniPath(t, h, "8.5")); !strings.Contains(string(text), "\nmemory_limit = 2G\n") {
		t.Errorf("php.ini of 8.5 forced over a hand edit = %q, want memory_limit = 2G from its layer", text)
	}
}

// staleEight4 leaves a php.ini of 8.4 that the layers render differently,
// as a failed rename does, and one of 8.5 that matches them.
func staleEight4(t *testing.T) (home.Home, *Service) {
	t.Helper()

	return afterAFailedRename(t, "8.4")
}

// missingEight5 leaves 8.5 without php.ini, and 8.4 with one that matches.
func missingEight5(t *testing.T) (home.Home, *Service) {
	t.Helper()

	h, s := newTestService(t)
	applyOK(t, s, gdOn(), ApplyOptions{})

	if err := os.Remove(iniPath(t, h, "8.5")); err != nil {
		t.Fatalf("remove the php.ini of 8.5: %v", err)
	}

	return h, s
}

// matching leaves a php.ini of each version that matches the layers.
func matching(t *testing.T) (home.Home, *Service) {
	t.Helper()

	h, s := newTestService(t)
	applyOK(t, s, gdOn(), ApplyOptions{})

	return h, s
}

// editedEight5 leaves a hand-edited php.ini of 8.5, and one of 8.4 that
// matches.
func editedEight5(t *testing.T) (home.Home, *Service) {
	t.Helper()

	h, s := matching(t)
	handEdit(t, h, "8.5", appendLines("; mine\n"))

	return h, s
}

// layersAsTheyWere is a state of the php.ini files, and what ApplyChanges
// does over it when the changes leave every layer as it is.
type layersAsTheyWere struct {
	name string
	// set leaves the state, with gd on in the global layer.
	set   func(*testing.T) (home.Home, *Service)
	force bool
	// want is the result, and checks the startup checks of each version.
	want   ApplyResult
	checks map[string]int
}

// assertLeftAsItWas runs ApplyChanges with changes over the state, and
// fails the test unless it regenerated what want says and no more: no
// other php.ini written, no other PHP started.
func assertLeftAsItWas(t *testing.T, state layersAsTheyWere, changes []Change) {
	t.Helper()

	h, s := state.set(t)
	checks := watchChecks(t, h, "8.4", "8.5")
	before := snapshot(t, h.Root())

	got := applyChangesOK(t, s, changes, ApplyOptions{Force: state.force})

	if diff := cmp.Diff(state.want, got, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("ApplyChanges(%+v) result (-want +got):\n%s", changes, diff)
	}

	if diff := cmp.Diff(state.checks, checks(), cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("startup checks of ApplyChanges(%+v) (-want +got):\n%s", changes, diff)
	}

	wantFiles := make([]string, 0, len(state.want.Versions))
	for _, version := range state.want.Versions {
		wantFiles = append(wantFiles, "versions/"+version.Version+"/php.ini")
	}

	if diff := cmp.Diff(wantFiles, changedFiles(before, snapshot(t, h.Root())), cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("ApplyChanges(%+v) changed these files (-want +got):\n%s", changes, diff)
	}
}

func TestApplyChanges_ChangesThatLeaveEveryLayerAsItWasRegenerateWhatAnUnchangedRunDoes(t *testing.T) {
	t.Parallel()

	states := []layersAsTheyWere{
		{name: "a_stale_php_ini", set: staleEight4, want: written("8.4"), checks: map[string]int{"8.4": 1}},
		{name: "a_missing_php_ini", set: missingEight5, want: written("8.5"), checks: map[string]int{"8.5": 1}},
		{name: "matching_php_inis", set: matching, want: ApplyResult{}, checks: map[string]int{}},
		{name: "a_hand_edited_php_ini", set: editedEight5, want: ApplyResult{}, checks: map[string]int{}},
		{name: "a_hand_edited_php_ini_with_force", set: editedEight5, force: true, want: written("8.5"), checks: map[string]int{"8.5": 1}},
	}

	// gd is already on in the global layer of each state.
	inputs := map[string][]Change{"empty_list": nil, "layers_left_as_they_were": {gdOn()}}

	for input, changes := range inputs {
		for _, state := range states {
			t.Run(input+"_over_"+state.name, func(t *testing.T) {
				t.Parallel()

				assertLeftAsItWas(t, state, changes)
			})
		}
	}
}

func TestApplyChanges_ChangesOfOneVersionsLayerReachThatVersionAlone(t *testing.T) {
	t.Parallel()

	// 8.4 is stale, but the change names the layer of 8.5, which gd leaves
	// as it is: only 8.5 is refreshed, and it matches.
	h, s := staleEight4(t)
	before := snapshot(t, h.Root())

	got := applyChangesOK(t, s, []Change{{Version: "8.5", Edits: []Edit{RemoveExtension{Name: "gd"}}}}, ApplyOptions{})

	if len(got.Versions) != 0 {
		t.Errorf("ApplyChanges(8.5 left as it was) result = %+v, want no version", got)
	}

	if diff := cmp.Diff(before, snapshot(t, h.Root())); diff != "" {
		t.Errorf("ApplyChanges(8.5 left as it was) changed the files (-before +after):\n%s", diff)
	}
}

func TestApplyChanges_ApplyIsOneChange(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	other, otherService := newTestService(t)

	if _, err := s.Apply(t.Context(), gdOn(), ApplyOptions{}); err != nil {
		t.Fatalf("Apply(gd on) error = %v", err)
	}

	applyChangesOK(t, otherService, []Change{gdOn()}, ApplyOptions{})

	for _, minor := range []string{"8.4", "8.5"} {
		got, want := readFile(t, iniPath(t, h, minor)), readFile(t, iniPath(t, other, minor))
		if string(got) != string(want) {
			t.Errorf("php.ini of %s after Apply = %q, want %q, as ApplyChanges of one change leaves it", minor, got, want)
		}
	}

	if got, want := filepath.Base(h.GlobalLayerPath()), filepath.Base(other.GlobalLayerPath()); got != want {
		t.Errorf("global layer file = %s, want %s", got, want)
	}
}
