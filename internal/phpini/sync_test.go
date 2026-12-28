package phpini

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// syncBuild is a fake build for a test of SyncExtensions: the DLLs of its
// ext folder, those of them that load as Zend extensions, the extensions
// that its PHP fails to load though it has their DLL, and the modules that
// its PHP builds in besides those of PHP 8.5.13, which every fake PHP lists.
type syncBuild struct {
	dlls       []string
	zends      []string
	cannotLoad []string
	builtIn    []string
}

// newSyncService returns a Home in a new temporary folder, and a Service
// on it, with the fake builds installed, each under its minor version.
func newSyncService(t *testing.T, builds map[string]syncBuild) (home.Home, *Service) {
	t.Helper()

	h := home.New(t.TempDir(), home.Options{LockWait: testLockWait})
	fake := phpexectest.Build(t)

	for minor, build := range builds {
		dlls := map[string]platformtest.PE{}
		for _, name := range build.dlls {
			dlls[name] = moduleDLL()
		}

		for _, name := range build.zends {
			dlls[name] = zendDLL()
		}

		dir := versionFolder(t, h, minor)
		writeBuild(t, dir, fake, dlls)

		if len(build.builtIn) > 0 {
			phpexectest.BuildIn(t, dir, build.builtIn...)
		}

		if len(build.cannotLoad) > 0 {
			phpexectest.CannotLoad(t, dir, build.cannotLoad...)
		}
	}

	return h, New(h).WithClock(frozenClock())
}

// syncOK runs SyncExtensions and stops the test when it fails.
func syncOK(t *testing.T, s *Service, req SyncRequest) SyncResult {
	t.Helper()

	got, err := s.SyncExtensions(t.Context(), req)
	if err != nil {
		t.Fatalf("SyncExtensions(%+v) error = %v", req, err)
	}

	return got
}

// nothingToSync is the result of a sync that finds nothing to say about the
// layer of version.
func nothingToSync(version string) SyncResult {
	return SyncResult{Writing: newWriting(version), BuiltIn: []string{}, NeedsPECL: []NeedsPECL{}, NotLoaded: []NotLoadedExtension{}}
}

func TestSyncExtensions_DropsTheNamesThatPHPBuildsIn(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{"8.5": {dlls: []string{"gd"}}})
	before := snapshot(t, h.Root())

	got := syncOK(t, s, SyncRequest{Version: "8.5", Names: []string{"ctype", "json", "tokenizer"}})

	want := nothingToSync("8.5")
	want.BuiltIn = []string{"ctype", "json", "tokenizer"}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SyncExtensions(ctype json tokenizer) (-want +got):\n%s", diff)
	}

	assertNothingWritten(t, h, before)
}

func TestSyncExtensions_TurnsOnWhatHasADLLInTheLayerOfTheVersionAlone(t *testing.T) {
	t.Parallel()

	both := syncBuild{dlls: []string{"redis", "gd"}}
	h, s := newSyncService(t, map[string]syncBuild{"8.4": both, "8.5": both})

	got := syncOK(t, s, SyncRequest{Version: "8.5", Names: []string{"gd", "redis"}})

	want := nothingToSync("8.5")
	want.Changed = []ChangedName{changedExtension("gd", "on"), changedExtension("redis", "on")}
	want.Versions = regenerated("8.5")

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SyncExtensions(8.5: gd redis) (-want +got):\n%s", diff)
	}

	if layer := string(readFile(t, filepath.Join(h.ConfigDir(), "8.5.toml"))); layer != "[extensions]\ngd = true\nredis = true\n" {
		t.Errorf("layer of 8.5 = %q, want gd and redis on", layer)
	}

	if ini := string(readFile(t, iniPath(t, h, "8.5"))); !strings.Contains(ini, "\nextension=php_redis.dll\n") || !strings.Contains(ini, "\nextension=php_gd.dll\n") {
		t.Errorf("php.ini of 8.5 = %q, want redis and gd on", ini)
	}

	for _, path := range []string{h.GlobalLayerPath(), iniPath(t, h, "8.4")} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("stat %s after a sync of 8.5 = %v, want no file", path, err)
		}
	}
}

func TestSyncExtensions_NamesTheExtensionsThatTheVersionLacks(t *testing.T) {
	t.Parallel()

	_, s := newSyncService(t, map[string]syncBuild{
		"8.4": {dlls: []string{"gd", "redis"}},
		"8.5": {dlls: []string{"gd"}},
	})

	got := syncOK(t, s, SyncRequest{Version: "8.5", Names: []string{"gd", "redis", "swoole", "xmlrpc"}})

	wantPECL := []NeedsPECL{
		{Name: "redis", Versions: []string{"8.5"}},
		{Name: "swoole", Versions: []string{"8.5"}},
		{Name: "xmlrpc", Versions: []string{"8.5"}},
	}
	if diff := cmp.Diff(wantPECL, got.NeedsPECL); diff != "" {
		t.Errorf("SyncExtensions(8.5: gd redis swoole xmlrpc) needs PECL (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff([]ChangedName{changedExtension("gd", "on")}, got.Changed); diff != "" {
		t.Errorf("SyncExtensions(8.5: gd redis swoole xmlrpc) changed (-want +got):\n%s", diff)
	}
}

func TestSyncExtensions_ANameThatTheBuildLacksTurnsNothingOn(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{"8.5": {dlls: []string{"gd"}}})
	before := snapshot(t, h.Root())

	got := syncOK(t, s, SyncRequest{Version: "8.5", Names: []string{"redis"}})

	want := nothingToSync("8.5")
	want.NeedsPECL = []NeedsPECL{{Name: "redis", Versions: []string{"8.5"}}}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SyncExtensions(8.5: redis) (-want +got):\n%s", diff)
	}

	assertNothingWritten(t, h, before)
}

func TestSyncExtensions_ASecondRunHasNothingLeftToChange(t *testing.T) {
	t.Parallel()

	_, s := newSyncService(t, map[string]syncBuild{"8.5": {dlls: []string{"gd", "redis"}}})
	req := SyncRequest{Version: "8.5", Names: []string{"gd", "redis"}}
	syncOK(t, s, req)

	got := syncOK(t, s, req)

	want := nothingToSync("8.5")
	want.Unchanged = []string{"gd", "redis"}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SyncExtensions(gd redis) again (-want +got):\n%s", diff)
	}
}

func TestSyncExtensions_ReadsTheBuiltInModulesOfPHPWithNoPHPIni(t *testing.T) {
	t.Parallel()

	_, s := newSyncService(t, map[string]syncBuild{"8.5": {dlls: []string{"gd"}}})
	setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "gd"))

	// PHP lists gd with the php.ini that loads it, and not with none.
	got := syncOK(t, s, SyncRequest{Version: "8.5", Names: []string{"gd"}})

	want := nothingToSync("8.5")
	want.Unchanged = []string{"gd"}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SyncExtensions(gd) once a php.ini loads it (-want +got):\n%s", diff)
	}
}

func TestSyncExtensions_ReadsZendOPcacheAsTheOpcacheOfItsDLL(t *testing.T) {
	t.Parallel()

	_, s := newSyncService(t, map[string]syncBuild{"8.5": {}})

	// The fake PHP lists "Zend OPcache" among its modules, as PHP 8.5 does.
	got := syncOK(t, s, SyncRequest{Version: "8.5", Names: []string{"opcache"}})

	want := nothingToSync("8.5")
	want.BuiltIn = []string{"opcache"}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SyncExtensions(opcache) on a PHP that builds Zend OPcache in (-want +got):\n%s", diff)
	}
}

func TestSyncExtensions_ReadsNamesInLowercaseOnceEach(t *testing.T) {
	t.Parallel()

	_, s := newSyncService(t, map[string]syncBuild{"8.5": {dlls: []string{"gd"}}})

	got := syncOK(t, s, SyncRequest{Version: "8.5", Names: []string{"GD", "gd", "JSON"}})

	if diff := cmp.Diff([]ChangedName{changedExtension("gd", "on")}, got.Changed); diff != "" || !cmp.Equal(got.BuiltIn, []string{"json"}) {
		t.Errorf("SyncExtensions(GD gd JSON) changed %v, built in %v, want gd on once and json built in (-want +got):\n%s",
			got.Changed, got.BuiltIn, diff)
	}
}

func TestSyncExtensions_AHandEditedPHPIniStopsItUnlessForced(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{"8.5": {dlls: []string{"gd", "redis"}}})
	setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "gd"))

	wantErr := editByHand(t, h, map[string]func([]byte) []byte{
		"8.5": func(text []byte) []byte { return append(text, "\n; edited by hand\n"...) },
	})
	before := snapshot(t, h.Root())

	req := SyncRequest{Version: "8.5", Names: []string{"gd", "redis"}}

	_, err := s.SyncExtensions(t.Context(), req)
	if edited, ok := errors.AsType[*EditedError](err); !ok || !cmp.Equal(edited, wantErr) {
		t.Fatalf("SyncExtensions(gd redis) with a php.ini edited by hand error = %v, want %v", err, wantErr)
	}

	assertNothingWritten(t, h, before)

	req.Force = true

	if got := syncOK(t, s, req); len(got.Versions) != 1 {
		t.Errorf("SyncExtensions(gd redis, force) versions = %v, want 8.5 regenerated", got.Versions)
	}
}

// TestSyncExtensions_NamesAlreadyOnLeaveAHandEditedPHPIni turns on nothing,
// so the php.ini that someone edited holds no run up.
func TestSyncExtensions_NamesAlreadyOnLeaveAHandEditedPHPIni(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{"8.5": {dlls: []string{"gd"}}})
	setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "gd"))

	_ = editByHand(t, h, map[string]func([]byte) []byte{
		"8.5": func(text []byte) []byte { return append(text, "\n; edited by hand\n"...) },
	})
	before := snapshot(t, h.Root())

	syncOK(t, s, SyncRequest{Version: "8.5", Names: []string{"gd"}})

	assertNothingWritten(t, h, before)
}

// TestSyncExtensions_NoOtherVersionStopsIt syncs 8.5 next to a PHP whose
// settings cannot be read, whose php.ini someone edited and that is damaged.
func TestSyncExtensions_NoOtherVersionStopsIt(t *testing.T) {
	t.Parallel()

	both := syncBuild{dlls: []string{"gd"}}
	h, s := newSyncService(t, map[string]syncBuild{"8.3": both, "8.4": both, "8.5": both})
	setExtensionsOK(t, s, extensionRequest(ExtensionOn, "8.4", "gd"))

	_ = editByHand(t, h, map[string]func([]byte) []byte{
		"8.4": func(text []byte) []byte { return append(text, "\n; edited by hand\n"...) },
	})
	putLayer(t, filepath.Join(h.ConfigDir(), "8.4.toml"), "[extensions\n")
	damage(t, h, "8.3")

	edited := readFile(t, iniPath(t, h, "8.4"))

	got := syncOK(t, s, SyncRequest{Version: "8.5", Names: []string{"gd"}})

	want := nothingToSync("8.5")
	want.Changed = []ChangedName{changedExtension("gd", "on")}
	want.Versions = regenerated("8.5")

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SyncExtensions(8.5: gd) (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff(string(edited), string(readFile(t, iniPath(t, h, "8.4")))); diff != "" {
		t.Errorf("php.ini of 8.4 after a sync of 8.5 (-before +after):\n%s", diff)
	}
}

func TestSyncExtensions_LeavesAsItIsWhatTheRequestLeaves(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{"8.5": {dlls: []string{"gd", "intl", "zip"}}})
	layer := filepath.Join(h.ConfigDir(), "8.5.toml")
	putLayer(t, layer, "[extensions]\nzip = true\n")

	req := SyncRequest{Version: "8.5", Names: []string{"gd", "intl", "redis", "zip"}, Leave: []string{"intl", "redis", "zip"}}

	want := nothingToSync("8.5")
	want.Changed, want.Unchanged = []ChangedName{changedExtension("gd", "on")}, []string{"zip"}
	want.NeedsPECL = []NeedsPECL{{Name: "redis", Versions: []string{"8.5"}}}
	want.Versions = regenerated("8.5")

	if diff := cmp.Diff(want, syncOK(t, s, req)); diff != "" {
		t.Errorf("SyncExtensions(%+v) (-want +got):\n%s", req, diff)
	}

	// A run that turns on nothing still finishes what the layers say.
	putLayer(t, layer, "[extensions]\nzip = true\n")

	got := syncOK(t, s, SyncRequest{Version: "8.5", Names: []string{"gd"}, Leave: []string{"gd"}})
	if !cmp.Equal(got.Versions, want.Versions) || len(got.Changed) > 0 {
		t.Errorf("SyncExtensions(gd, left as it is) = %+v, want the php.ini regenerated and nothing changed", got)
	}
}

func TestSyncExtensions_ARequestWithoutAVersionWritesNothing(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{"8.5": {dlls: []string{"gd"}}})
	before := snapshot(t, h.Root())

	if _, err := s.SyncExtensions(t.Context(), SyncRequest{Names: []string{"gd"}}); err == nil {
		t.Errorf("SyncExtensions(gd) without a version error = nil, want one")
	}

	assertNothingWritten(t, h, before)
}

func TestSyncExtensions_AVersionThatIsNotInstalledIsNotInstalled(t *testing.T) {
	t.Parallel()

	_, s := newSyncService(t, map[string]syncBuild{"8.5": {dlls: []string{"gd"}}})

	_, err := s.SyncExtensions(t.Context(), SyncRequest{Version: "8.4", Names: []string{"gd"}})
	if notInstalled, ok := errors.AsType[*NotInstalledError](err); !ok || notInstalled.Version != "8.4" {
		t.Errorf("SyncExtensions(8.4: gd) error = %v, want a *NotInstalledError for 8.4", err)
	}
}

func TestSyncExtensions_AProjectWithNoExtensionsDoesNothing(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{"8.4": {dlls: []string{"gd"}}, "8.5": {dlls: []string{"gd"}}})
	before := snapshot(t, h.Root())

	got := syncOK(t, s, SyncRequest{Version: "8.5"})

	if diff := cmp.Diff(nothingToSync("8.5"), got); diff != "" {
		t.Errorf("SyncExtensions() with no name (-want +got):\n%s", diff)
	}

	assertNothingWritten(t, h, before)
}

func TestSyncExtensions_APHPThatDoesNotRunIsAnErrorThatWritesNothing(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{"8.4": {dlls: []string{"gd"}}, "8.5": {dlls: []string{"gd"}}})

	phpexectest.Refuse(t, versionFolder(t, h, "8.5"), 1)

	before := snapshot(t, h.Root())

	_, err := s.SyncExtensions(t.Context(), SyncRequest{Version: "8.5", Names: []string{"gd"}})
	if failed, ok := errors.AsType[*PHPError](err); !ok || failed.Version != "8.5" {
		t.Errorf("SyncExtensions(gd) with a PHP of 8.5 that does not start error = %v, want a *PHPError for 8.5", err)
	}

	assertNothingWritten(t, h, before)
}
