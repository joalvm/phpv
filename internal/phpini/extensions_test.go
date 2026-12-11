package phpini

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
)

// extensionRequest asks for state of names in the layer of version, or in
// the global layer when version is "".
func extensionRequest(state ExtensionState, version string, names ...string) ExtensionRequest {
	return ExtensionRequest{Version: version, Names: names, State: state}
}

// setExtensionsOK runs SetExtensions and stops the test when it fails.
func setExtensionsOK(t *testing.T, s *Service, req ExtensionRequest) Writing {
	t.Helper()

	got, err := s.SetExtensions(t.Context(), req)
	if err != nil {
		t.Fatalf("SetExtensions(%+v) error = %v", req, err)
	}

	return got
}

// regenerated returns the entry of Writing.Versions of each of minors,
// written and with nothing skipped.
func regenerated(minors ...string) []RegeneratedVersion {
	versions := []RegeneratedVersion{}

	for _, minor := range minors {
		versions = append(versions, RegeneratedVersion{Version: minor, Written: true, Skipped: []string{}})
	}

	return versions
}

// changedExtension is the entry of Writing.Changed of an extension that
// now has value: on, off or inherit.
func changedExtension(name, value string) ChangedName {
	return ChangedName{Kind: KindExtension, Name: name, Value: new(value)}
}

// assertNothingWritten fails the test when the files under h differ from
// before, a snapshot.
func assertNothingWritten(t *testing.T, h home.Home, before map[string]string) {
	t.Helper()

	if diff := cmp.Diff(before, snapshot(t, h.Root())); diff != "" {
		t.Errorf("the files changed (-before +after):\n%s", diff)
	}
}

func TestSetExtensions_EnableTurnsAnExtensionOnInEveryVersionThatHasIt(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	got := setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "gd"))

	want := Writing{
		Layer:     "global",
		Changed:   []ChangedName{changedExtension("gd", "on")},
		Unchanged: []string{},
		Versions:  regenerated("8.4", "8.5"),
		Notices:   []Notice{},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SetExtensions(enable gd) document (-want +got):\n%s", diff)
	}

	if layer := string(readFile(t, h.GlobalLayerPath())); layer != "[extensions]\ngd = true\n" {
		t.Errorf("global layer = %q, want gd on", layer)
	}

	for _, minor := range []string{"8.4", "8.5"} {
		assertWrittenWithGD(t, iniPath(t, h, minor))
	}
}

func TestSetExtensions_ReadsNamesInLowercaseOnceEach(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	got := setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "GD", "xdebug", "gd", "XDebug"))

	wantChanged := []ChangedName{changedExtension("gd", "on"), changedExtension("xdebug", "on")}
	if diff := cmp.Diff(wantChanged, got.Changed); diff != "" {
		t.Errorf("SetExtensions(enable GD xdebug gd XDebug) changed (-want +got):\n%s", diff)
	}

	want := Layer{Extensions: map[string]bool{"gd": true, "xdebug": true}}

	layer, err := ReadLayer(h.GlobalLayerPath())
	if diff := cmp.Diff(want, layer); err != nil || diff != "" {
		t.Errorf("global layer = %v, %v, want gd and xdebug on once each (-want +got):\n%s", layer, err, diff)
	}
}

func TestSetExtensions_RefusesANameOutsideTheNameRuleBeforeAnyWrite(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"g d", "gd=1", "", "gd;", "gd\n", "ñ", "gdK"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			before := snapshot(t, h.Root())

			_, err := s.SetExtensions(t.Context(), extensionRequest(ExtensionOn, "", "gd", name))

			if invalid, ok := errors.AsType[*NameError](err); !ok || invalid.Name != name {
				t.Errorf("SetExtensions(enable gd %q) error = %v, want a *NameError for the name", name, err)
			}

			assertNothingWritten(t, h, before)
		})
	}
}

func TestSetExtensions_DisableAndResetChangeTheLayer(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "gd"))

	off := setExtensionsOK(t, s, extensionRequest(ExtensionOff, "", "gd"))
	if diff := cmp.Diff([]ChangedName{changedExtension("gd", "off")}, off.Changed); diff != "" {
		t.Errorf("SetExtensions(disable gd) changed (-want +got):\n%s", diff)
	}

	if layer := string(readFile(t, h.GlobalLayerPath())); layer != "[extensions]\ngd = false\n" {
		t.Errorf("global layer after disable = %q, want gd off", layer)
	}

	reset := setExtensionsOK(t, s, extensionRequest(ExtensionInherit, "", "gd"))
	if diff := cmp.Diff([]ChangedName{changedExtension("gd", "inherit")}, reset.Changed); diff != "" {
		t.Errorf("SetExtensions(reset gd) changed (-want +got):\n%s", diff)
	}

	if layer := string(readFile(t, h.GlobalLayerPath())); layer != "[extensions]\n" {
		t.Errorf("global layer after reset = %q, want no gd", layer)
	}
}

func TestSetExtensions_AnUnchangedNameWritesNothing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		layer   string
		request ExtensionRequest
	}{
		{name: "already_on", layer: "[extensions]\ngd = true\n", request: extensionRequest(ExtensionOn, "", "gd")},
		{name: "already_off", layer: "[extensions]\ngd = false\n", request: extensionRequest(ExtensionOff, "", "gd")},
		{name: "absent_name_reset", request: extensionRequest(ExtensionInherit, "", "gd")},
		{name: "absent_name_reset_in_a_version", request: extensionRequest(ExtensionInherit, "8.5", "gd")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			applyOK(t, s, memoryLimit(), ApplyOptions{})

			if tc.layer != "" {
				putLayer(t, h.GlobalLayerPath(), tc.layer)
			}

			before := snapshot(t, h.Root())

			got := setExtensionsOK(t, s, tc.request)

			layer := "global"
			if tc.request.Version != "" {
				layer = tc.request.Version
			}

			want := Writing{
				Layer: layer, Changed: []ChangedName{}, Unchanged: []string{"gd"}, Versions: []RegeneratedVersion{}, Notices: []Notice{},
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("SetExtensions(%+v) document (-want +got):\n%s", tc.request, diff)
			}

			assertNothingWritten(t, h, before)
		})
	}
}

func TestSetExtensions_AChangeAndAnUnchangedNameShareOneCommand(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	putLayer(t, h.GlobalLayerPath(), "[extensions]\ngd = true\n")

	got := setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "gd", "xdebug"))

	if diff := cmp.Diff([]ChangedName{changedExtension("xdebug", "on")}, got.Changed); diff != "" {
		t.Errorf("SetExtensions(enable gd xdebug) changed (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff([]string{"gd"}, got.Unchanged); diff != "" {
		t.Errorf("SetExtensions(enable gd xdebug) unchanged (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff(regenerated("8.4", "8.5"), got.Versions); diff != "" {
		t.Errorf("SetExtensions(enable gd xdebug) versions (-want +got):\n%s", diff)
	}
}

func TestSetExtensions_AVersionLayerTouchesOnlyItsVersion(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "gd"))

	before := snapshot(t, h.Root())

	got := setExtensionsOK(t, s, extensionRequest(ExtensionOff, "8.5", "gd"))

	want := Writing{
		Layer:     "8.5",
		Changed:   []ChangedName{changedExtension("gd", "off")},
		Unchanged: []string{},
		Versions:  regenerated("8.5"),
		Notices:   []Notice{},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SetExtensions(disable gd --php 8.5) document (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff([]string{"config/8.5.toml", "versions/8.5/php.ini"}, changedFiles(before, snapshot(t, h.Root()))); diff != "" {
		t.Errorf("SetExtensions(disable gd --php 8.5) changed files (-want +got):\n%s", diff)
	}
}

func TestSetExtensions_ADisabledExtensionThatItsVersionLacksGetsANotice(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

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

func TestSetExtensions_AZendExtensionLoadsWithZendExtensionAndASkipIsReported(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	got := setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "opcache"))

	want := []RegeneratedVersion{
		{Version: "8.4", Written: true, Skipped: []string{}},
		{Version: "8.5", Written: true, Skipped: []string{"opcache"}},
	}
	if diff := cmp.Diff(want, got.Versions); diff != "" {
		t.Errorf("SetExtensions(enable opcache) versions (-want +got):\n%s", diff)
	}

	if text := string(readFile(t, iniPath(t, h, "8.4"))); !strings.Contains(text, "\nzend_extension=opcache\n") {
		t.Errorf("php.ini of 8.4 = %q, want zend_extension=opcache", text)
	}
}

func TestSetExtensions_EnableRefusesWhatNoInstalledVersionHas(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	before := snapshot(t, h.Root())

	_, err := s.SetExtensions(t.Context(), extensionRequest(ExtensionOn, "", "gd", "nosuch"))

	if unknown, ok := errors.AsType[*UnknownExtensionError](err); !ok || unknown.Name != "nosuch" {
		t.Errorf("SetExtensions(enable gd nosuch) error = %v, want a *UnknownExtensionError for nosuch", err)
	}

	assertNothingWritten(t, h, before)

	setExtensionsOK(t, s, extensionRequest(ExtensionOff, "", "nosuch"))
	setExtensionsOK(t, s, extensionRequest(ExtensionInherit, "", "nosuch"))
}

func TestSetExtensions_WithNoVersionInstalledAnyNameIsWritten(t *testing.T) {
	t.Parallel()

	h := home.New(t.TempDir(), home.Options{LockWait: testLockWait})
	s := New(h)

	got := setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "nosuch", "curl"))

	want := Writing{
		Layer:     "global",
		Changed:   []ChangedName{changedExtension("nosuch", "on")},
		Unchanged: []string{"curl"},
		Versions:  []RegeneratedVersion{},
		Notices:   []Notice{},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SetExtensions(enable nosuch curl) with no version installed (-want +got):\n%s", diff)
	}

	layer, err := ReadLayer(h.GlobalLayerPath())

	wantLayer := Layer{
		Extensions: map[string]bool{
			"curl": true, "fileinfo": true, "intl": true, "mbstring": true, "openssl": true, "sodium": true, "zip": true, "nosuch": true,
		},
		Settings: map[string]string{"memory_limit": "-1"},
	}
	if diff := cmp.Diff(wantLayer, layer); err != nil || diff != "" {
		t.Errorf("global layer = %v, %v, want the first global layer and nosuch (-want +got):\n%s", layer, err, diff)
	}
}

func TestSetExtensions_TheFirstGlobalLayerOnlyAppearsWhenSomethingChanges(t *testing.T) {
	t.Parallel()

	h := home.New(t.TempDir(), home.Options{LockWait: testLockWait})
	s := New(h)

	for _, req := range []ExtensionRequest{
		extensionRequest(ExtensionOn, "", "curl"),
		extensionRequest(ExtensionInherit, "", "gd"),
	} {
		setExtensionsOK(t, s, req)

		if files := snapshot(t, h.Root()); len(files) != 0 {
			t.Errorf("SetExtensions(%+v) with nothing to change wrote %v, want no file", req, files)
		}
	}
}

func TestSetExtensions_WithAVersionInstalledTheGlobalLayerStartsEmpty(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "gd"))

	layer, err := ReadLayer(h.GlobalLayerPath())
	if want := (Layer{Extensions: map[string]bool{"gd": true}}); err != nil || !cmp.Equal(want, layer) {
		t.Errorf("global layer = %v, %v, want gd alone", layer, err)
	}
}

func TestSetExtensions_RefusesTheVersionsItCannotChange(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		request ExtensionRequest
		match   func(err error) bool
	}{
		{
			name:    "version_not_installed",
			request: extensionRequest(ExtensionOn, "8.3", "gd"),
			match: func(err error) bool {
				notInstalled, ok := errors.AsType[*NotInstalledError](err)
				return ok && notInstalled.Version == "8.3"
			},
		},
		{
			name:    "not_a_version",
			request: extensionRequest(ExtensionOn, "8", "gd"),
			match: func(err error) bool {
				_, ok := errors.AsType[*home.VersionError](err)
				return ok
			},
		},
		{
			name:    "version_that_lacks_the_dll",
			request: extensionRequest(ExtensionOn, "8.5", "opcache"),
			match: func(err error) bool {
				missing, ok := errors.AsType[*MissingDLLError](err)
				return ok && *missing == MissingDLLError{Version: "8.5", Extension: "opcache"}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			before := snapshot(t, h.Root())

			if _, err := s.SetExtensions(t.Context(), tc.request); !tc.match(err) {
				t.Errorf("SetExtensions(%+v) error = %v, want the %s error", tc.request, err, tc.name)
			}

			assertNothingWritten(t, h, before)
		})
	}
}

func TestSetExtensions_StopsOnAHandEditedPHPIniUnlessForced(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	lineAdded := func(text []byte) []byte { return append(text, "memory_limit = 1G\n"...) }
	want := editByHand(t, h, map[string]func([]byte) []byte{"8.4": lineAdded})
	before := snapshot(t, h.Root())

	_, err := s.SetExtensions(t.Context(), extensionRequest(ExtensionOn, "", "gd"))
	if edited, ok := errors.AsType[*EditedError](err); !ok || !cmp.Equal(edited, want) {
		t.Fatalf("SetExtensions(enable gd) error = %v, want %v", err, want)
	}

	assertNothingWritten(t, h, before)

	forced := extensionRequest(ExtensionOn, "", "gd")
	forced.Force = true
	setExtensionsOK(t, s, forced)

	assertWrittenWithGD(t, iniPath(t, h, "8.4"))
}

func TestSetExtensions_AFailedStartupCheckLeavesTheLayerAndEveryPHPIni(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})
	putLayer(t, filepath.Join(h.ConfigDir(), "8.5.toml"), "[settings]\n\"phpv_test.startup_error\" = \"broken on purpose\"\n")

	before := snapshot(t, h.Root())

	_, err := s.SetExtensions(t.Context(), extensionRequest(ExtensionOn, "", "gd"))
	if check, ok := errors.AsType[*CheckError](err); !ok || check.Version != "8.5" {
		t.Errorf("SetExtensions(enable gd) error = %v, want a *CheckError of 8.5", err)
	}

	assertNothingWritten(t, h, before)
}

func TestSetExtensions_ALayerThatBreaksTheFormatStopsTheCommand(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	brokenLayer("global.toml")(t, h)

	before := snapshot(t, h.Root())

	_, err := s.SetExtensions(t.Context(), extensionRequest(ExtensionOn, "", "gd"))
	if !errors.Is(err, ErrSyntax) {
		t.Errorf("SetExtensions(enable gd) with a global layer that is not TOML error = %v, want ErrSyntax", err)
	}

	assertNothingWritten(t, h, before)
}

func TestSetExtensions_StopsWhileAnotherWriterKeepsTheLock(t *testing.T) {
	t.Parallel()

	h, _ := newTestService(t)

	holder, err := h.Lock(t.Context())
	if err != nil {
		t.Fatalf("Lock error = %v", err)
	}

	t.Cleanup(func() { _ = holder.Release() })

	s := New(home.New(h.Root(), home.Options{LockWait: 10 * time.Millisecond}))
	before := snapshot(t, h.Root())

	_, err = s.SetExtensions(t.Context(), extensionRequest(ExtensionOn, "", "gd"))
	if !isLocked(err) {
		t.Errorf("SetExtensions(enable gd) while another writer holds the lock error = %v, want a *home.LockedError", err)
	}

	assertNothingWritten(t, h, before)
}

func TestSetExtensions_TwoWritersAtOnceKeepBothChanges(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	requests := []ExtensionRequest{extensionRequest(ExtensionOn, "", "gd"), extensionRequest(ExtensionOn, "", "xdebug")}
	errs := make([]error, len(requests))

	var wg sync.WaitGroup

	for i, req := range requests {
		wg.Go(func() { _, errs[i] = s.SetExtensions(t.Context(), req) })
	}

	wg.Wait()

	if err := errors.Join(errs...); err != nil {
		t.Fatalf("SetExtensions of two changes at once error = %v", err)
	}

	layer, err := ReadLayer(h.GlobalLayerPath())
	if want := (Layer{Extensions: map[string]bool{"gd": true, "xdebug": true}}); err != nil || !cmp.Equal(want, layer) {
		t.Errorf("global layer after two changes at once = %v, %v, want gd and xdebug on", layer, err)
	}
}
