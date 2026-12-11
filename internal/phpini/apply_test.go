package phpini

import (
	"bytes"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// gdOn turns gd on in the global layer.
func gdOn() Change {
	return Change{Edits: []Edit{SetExtension{Name: "gd", On: true}}}
}

// memoryLimit sets memory_limit to 512M in the global layer.
func memoryLimit() Change {
	return Change{Edits: []Edit{SetSetting{Directive: "memory_limit", Value: "512M"}}}
}

// applyOK runs Apply, which is ApplyChanges of one change, and stops the
// test when it fails.
func applyOK(t *testing.T, s *Service, change Change, opts ApplyOptions) ApplyResult {
	t.Helper()

	result, err := s.Apply(t.Context(), change, opts)
	if err != nil {
		t.Fatalf("Apply(%+v) error = %v", change, err)
	}

	return result
}

// isLocked reports whether err says that another writer kept the lock.
func isLocked(err error) bool {
	_, ok := errors.AsType[*home.LockedError](err)

	return ok
}

// iniPath returns the path of the php.ini of minor in h.
func iniPath(t *testing.T, h home.Home, minor string) string {
	t.Helper()

	return filepath.Join(versionFolder(t, h, minor), "php.ini")
}

func TestApply_TurnsAnExtensionOnInEveryVersion(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	got := applyOK(t, s, gdOn(), ApplyOptions{})

	want := ApplyResult{Versions: []VersionResult{{Version: "8.4", Written: true}, {Version: "8.5", Written: true}}}
	if diff := cmp.Diff(want, got, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("Apply(gd on) result (-want +got):\n%s", diff)
	}

	if layer := string(readFile(t, h.GlobalLayerPath())); layer != "[extensions]\ngd = true\n" {
		t.Errorf("global layer = %q, want gd on", layer)
	}

	for _, minor := range []string{"8.4", "8.5"} {
		ini := iniPath(t, h, minor)
		if text := readFile(t, ini); Edited(text) {
			t.Errorf("Edited of the php.ini of %s = true, want false:\n%s", minor, text)
		}

		php := phpexec.New(filepath.Join(versionFolder(t, h, minor), "php.exe"))

		modules, err := php.Modules(t.Context(), ini)
		if err != nil || !slices.Contains(modules, "gd") {
			t.Errorf("modules of %s with its php.ini = %v, %v, want gd among them", minor, modules, err)
		}
	}
}

func TestApply_SkipsAGlobalExtensionAVersionLacks(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	got := applyOK(t, s, Change{Edits: []Edit{SetExtension{Name: "opcache", On: true}}}, ApplyOptions{})

	want := ApplyResult{Versions: []VersionResult{
		{Version: "8.4", Written: true},
		{Version: "8.5", Written: true, Skipped: []SkippedExtension{{Version: "8.5", Extension: "opcache"}}},
	}}
	if diff := cmp.Diff(want, got, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("Apply(opcache on) result (-want +got):\n%s", diff)
	}

	if text := readFile(t, iniPath(t, h, "8.4")); !bytes.Contains(text, []byte("\nzend_extension=opcache\n")) {
		t.Errorf("php.ini of 8.4 = %q, want zend_extension=opcache", text)
	}

	if text := readFile(t, iniPath(t, h, "8.5")); bytes.Contains(text, []byte("opcache")) {
		t.Errorf("php.ini of 8.5 = %q, want no opcache", text)
	}
}

func TestApply_FailedStartupCheckWritesNothing(t *testing.T) {
	t.Parallel()

	broken := SetSetting{Directive: "phpv_test.startup_error", Value: "broken on purpose"}

	tests := []struct {
		name string
		// layer is a layer of 8.5 that its user wrote by hand.
		layer  string
		change Change
	}{
		{
			name:   "global_change_meets_a_broken_version_layer",
			layer:  "[settings]\n\"phpv_test.startup_error\" = \"broken on purpose\"\n",
			change: gdOn(),
		},
		{name: "version_change_breaks_its_version", change: Change{Version: "8.5", Edits: []Edit{broken}}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			applyOK(t, s, memoryLimit(), ApplyOptions{})

			if tc.layer != "" {
				putLayer(t, filepath.Join(h.ConfigDir(), "8.5.toml"), tc.layer)
			}

			before := snapshot(t, h.Root())

			_, err := s.Apply(t.Context(), tc.change, ApplyOptions{})

			checkErr, ok := errors.AsType[*CheckError](err)
			if !ok {
				t.Fatalf("Apply(%+v) error = %v, want a *CheckError", tc.change, err)
			}

			isBroken := func(line string) bool { return strings.Contains(line, "PHP Startup: broken on purpose") }
			if checkErr.Version != "8.5" || !slices.ContainsFunc(checkErr.Err.Lines, isBroken) {
				t.Errorf("Apply(%+v) error = %v, want 8.5 and the line of its startup error", tc.change, err)
			}

			if diff := cmp.Diff(before, snapshot(t, h.Root())); diff != "" {
				t.Errorf("Apply(%+v) changed the files (-before +after):\n%s", tc.change, diff)
			}
		})
	}
}

func TestApply_LeavesALayerTheEditsDoNotChange(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	got := applyOK(t, s, Change{Edits: []Edit{RemoveExtension{Name: "gd"}}}, ApplyOptions{})

	want := ApplyResult{Versions: []VersionResult{{Version: "8.4", Written: true}, {Version: "8.5", Written: true}}}
	if diff := cmp.Diff(want, got, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("Apply(gd removed from no layer) result (-want +got):\n%s", diff)
	}

	if _, err := os.Lstat(h.ConfigDir()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Lstat(%s) after a change that changes no layer error = %v, want no config folder", h.ConfigDir(), err)
	}
}

func TestApply_StopsOnEveryHandEditedPHPIni(t *testing.T) {
	t.Parallel()

	lineAdded := func(text []byte) []byte { return append(text, "memory_limit = 1G\n"...) }
	// The PowerShell phpv wrote php.ini without a phpv-hash line.
	powershell := func([]byte) []byte { return []byte("[PHP]\nextension_dir = \"ext\"\nextension=gd\n") }

	tests := []struct {
		name string
		// edits gives the edit by hand of the php.ini of each version.
		edits map[string]func([]byte) []byte
	}{
		{name: "one_version", edits: map[string]func([]byte) []byte{"8.4": lineAdded}},
		{name: "every_version", edits: map[string]func([]byte) []byte{"8.4": lineAdded, "8.5": powershell}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			applyOK(t, s, memoryLimit(), ApplyOptions{})

			want := editByHand(t, h, tc.edits)
			before := snapshot(t, h.Root())

			_, err := s.Apply(t.Context(), gdOn(), ApplyOptions{})
			if edited, ok := errors.AsType[*EditedError](err); !ok || !cmp.Equal(edited, want) {
				t.Fatalf("Apply(gd on) error = %v, want %v", err, want)
			}

			if diff := cmp.Diff(before, snapshot(t, h.Root())); diff != "" {
				t.Errorf("Apply(gd on) changed the files (-before +after):\n%s", diff)
			}

			applyOK(t, s, gdOn(), ApplyOptions{Force: true})

			for _, file := range want.Files {
				assertWrittenWithGD(t, file.Path)
			}
		})
	}
}

// editByHand rewrites the php.ini of each version of edits in h with its
// edit, as a user would by hand, and returns the *EditedError that names
// them in version order.
func editByHand(t *testing.T, h home.Home, edits map[string]func([]byte) []byte) *EditedError {
	t.Helper()

	want := &EditedError{}

	for _, minor := range slices.SortedFunc(maps.Keys(edits), home.CompareMinor) {
		ini := iniPath(t, h, minor)
		writeFile(t, ini, edits[minor](readFile(t, ini)))
		want.Files = append(want.Files, EditedFile{Version: minor, Path: ini})
	}

	return want
}

// assertWrittenWithGD fails the test unless phpv wrote the php.ini at
// path, with gd on.
func assertWrittenWithGD(t *testing.T, path string) {
	t.Helper()

	if text := readFile(t, path); Edited(text) || !bytes.Contains(text, []byte("\nextension=gd\n")) {
		t.Errorf("php.ini %s = %q, want it written by phpv with gd on", path, text)
	}
}

func TestApply_RemovesWhatAnInterruptedRunLeft(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	temp := filepath.Join(versionFolder(t, h, "8.4"), ".tmp-php.ini-1234")
	aside := filepath.Join(h.VersionsDir(), ".old-8.4-ABC")

	writeFile(t, temp, []byte("[PHP]\n"))
	writeBuild(t, aside, phpexectest.Build(t), map[string]platformtest.PE{"gd": moduleDLL()})

	applyOK(t, s, gdOn(), ApplyOptions{})

	for _, path := range []string{temp, aside} {
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Lstat(%s) after Apply error = %v, want it removed", path, err)
		}
	}
}

func TestApply_VersionLayerTouchesOnlyThatVersion(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, gdOn(), ApplyOptions{})

	before := snapshot(t, h.Root())

	change := Change{Version: "8.5", Edits: []Edit{SetSetting{Directive: "memory_limit", Value: "512M"}}}
	got := applyOK(t, s, change, ApplyOptions{})

	want := ApplyResult{Versions: []VersionResult{{Version: "8.5", Written: true}}}
	if diff := cmp.Diff(want, got, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("Apply(%+v) result (-want +got):\n%s", change, diff)
	}

	after := snapshot(t, h.Root())

	if diff := cmp.Diff([]string{"config/8.5.toml", "versions/8.5/php.ini"}, changedFiles(before, after)); diff != "" {
		t.Errorf("Apply(%+v) changed files (-want +got):\n%s", change, diff)
	}

	if !strings.Contains(after["versions/8.5/php.ini"], "\nmemory_limit = 512M\n") {
		t.Errorf("php.ini of 8.5 = %q, want memory_limit = 512M", after["versions/8.5/php.ini"])
	}
}

func TestApply_RemovedExtensionInheritsAgain(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, gdOn(), ApplyOptions{})

	applyOK(t, s, Change{Version: "8.5", Edits: []Edit{SetExtension{Name: "gd", On: false}}}, ApplyOptions{})

	ini := iniPath(t, h, "8.5")
	if text := readFile(t, ini); bytes.Contains(text, []byte("\nextension=gd\n")) {
		t.Fatalf("php.ini of 8.5 with gd off in its layer = %q, want no gd", text)
	}

	applyOK(t, s, Change{Version: "8.5", Edits: []Edit{RemoveExtension{Name: "gd"}}}, ApplyOptions{})

	if layer := string(readFile(t, filepath.Join(h.ConfigDir(), "8.5.toml"))); layer != "[extensions]\n" {
		t.Errorf("layer of 8.5 = %q, want its extensions table empty", layer)
	}

	assertWrittenWithGD(t, ini)
}

// removeFromBuild returns a setup that removes the file name from the
// folder of minor.
func removeFromBuild(minor, name string) func(*testing.T, home.Home) {
	return func(t *testing.T, h home.Home) {
		t.Helper()

		path := filepath.Join(versionFolder(t, h, minor), name)
		if err := os.Remove(path); err != nil {
			t.Fatalf("remove %s: %v", path, err)
		}
	}
}

func TestApply_WritesNothingWhenItRefusesTheChange(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		setup  func(*testing.T, home.Home)
		change Change
		match  func(err error) bool
	}{
		{
			name:   "version_not_installed",
			change: Change{Version: "8.3", Edits: gdOn().Edits},
			match: func(err error) bool {
				notInstalled, ok := errors.AsType[*NotInstalledError](err)
				return ok && notInstalled.Version == "8.3"
			},
		},
		{
			name:   "not_a_version",
			change: Change{Version: "8", Edits: gdOn().Edits},
			match: func(err error) bool {
				_, ok := errors.AsType[*home.VersionError](err)
				return ok
			},
		},
		{
			name:   "version_extension_its_version_lacks",
			change: Change{Version: "8.5", Edits: []Edit{SetExtension{Name: "opcache", On: true}}},
			match: func(err error) bool {
				missing, ok := errors.AsType[*MissingDLLError](err)
				return ok && *missing == MissingDLLError{Version: "8.5", Extension: "opcache"}
			},
		},
		{
			name:   "value_with_a_double_quote",
			change: Change{Edits: []Edit{SetSetting{Directive: "error_log", Value: `C:\"php"\error.log`}}},
			match:  func(err error) bool { return errors.Is(err, ErrDoubleQuote) },
		},
		{
			name:   "global_layer_that_is_not_toml",
			setup:  brokenLayer("global.toml"),
			change: Change{Version: "8.5", Edits: []Edit{RemoveSetting{Directive: "memory_limit"}}},
			match:  func(err error) bool { return errors.Is(err, ErrSyntax) },
		},
		{
			// 8.4 is staged before 8.5 fails, so its temporary file goes too.
			name:   "version_layer_that_is_not_toml",
			setup:  brokenLayer("8.5.toml"),
			change: gdOn(),
			match:  func(err error) bool { return errors.Is(err, ErrSyntax) },
		},
		{
			name:   "version_without_its_base",
			setup:  removeFromBuild("8.5", "php.ini-development"),
			change: gdOn(),
			match:  func(err error) bool { return errors.Is(err, fs.ErrNotExist) },
		},
		{
			// A PHP that does not run checks nothing, so nothing is written.
			name:   "version_without_its_php",
			setup:  removeFromBuild("8.5", "php.exe"),
			change: gdOn(),
			match: func(err error) bool {
				_, complained := errors.AsType[*CheckError](err)
				return errors.Is(err, fs.ErrNotExist) && !complained
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)

			if tc.setup != nil {
				tc.setup(t, h)
			}

			before := snapshot(t, h.Root())

			if _, err := s.Apply(t.Context(), tc.change, ApplyOptions{}); !tc.match(err) {
				t.Errorf("Apply(%+v) error = %v, want the %s error", tc.change, err, tc.name)
			}

			if diff := cmp.Diff(before, snapshot(t, h.Root())); diff != "" {
				t.Errorf("Apply(%+v) changed the files (-before +after):\n%s", tc.change, diff)
			}
		})
	}
}

func TestApply_WaitsWhileAnotherWriterHoldsTheLock(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	holder, err := h.Lock(t.Context())
	if err != nil {
		t.Fatalf("Lock error = %v", err)
	}

	released := make(chan struct{})
	releaseErr := make(chan error, 1)

	time.AfterFunc(20*time.Millisecond, func() {
		close(released)
		releaseErr <- holder.Release()
	})

	applyOK(t, s, gdOn(), ApplyOptions{})

	select {
	case <-released:
	default:
		t.Errorf("Apply ran while another writer held the lock of %s", h.Root())
	}

	if err := <-releaseErr; err != nil {
		t.Errorf("Release of the other writer's lock error = %v", err)
	}
}

func TestApply_WritesNothingWhileTheLockStaysTaken(t *testing.T) {
	t.Parallel()

	h, _ := newTestService(t)

	holder, err := h.Lock(t.Context())
	if err != nil {
		t.Fatalf("Lock error = %v", err)
	}

	t.Cleanup(func() { _ = holder.Release() })

	s := New(home.New(h.Root(), home.Options{LockWait: 10 * time.Millisecond}))
	before := snapshot(t, h.Root())

	if _, err := s.Apply(t.Context(), gdOn(), ApplyOptions{}); !isLocked(err) {
		t.Errorf("Apply while another writer holds the lock error = %v, want a *home.LockedError", err)
	}

	if diff := cmp.Diff(before, snapshot(t, h.Root())); diff != "" {
		t.Errorf("Apply changed the files without the lock (-before +after):\n%s", diff)
	}
}

func TestApply_TwoWritersAtOnceKeepBothChanges(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	changes := []Change{gdOn(), memoryLimit()}
	errs := make([]error, len(changes))

	var wg sync.WaitGroup

	for i, change := range changes {
		wg.Go(func() { _, errs[i] = s.Apply(t.Context(), change, ApplyOptions{}) })
	}

	wg.Wait()

	if err := errors.Join(errs...); err != nil {
		t.Fatalf("Apply of two changes at once error = %v", err)
	}

	got, err := ReadLayer(h.GlobalLayerPath())
	if err != nil {
		t.Fatalf("ReadLayer of the global layer error = %v", err)
	}

	want := Layer{Extensions: map[string]bool{"gd": true}, Settings: map[string]string{"memory_limit": "512M"}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("global layer after two changes at once (-want +got):\n%s", diff)
	}

	for _, minor := range []string{"8.4", "8.5"} {
		text := string(readFile(t, iniPath(t, h, minor)))
		if !strings.Contains(text, "\nextension=gd\n") || !strings.Contains(text, "\nmemory_limit = 512M\n") {
			t.Errorf("php.ini of %s = %q, want both changes", minor, text)
		}
	}
}
