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
// layer of version, "" for the global layer.
func nothingToSync(version string) SyncResult {
	return SyncResult{Writing: newWriting(version), BuiltIn: []string{}, NeedsPECL: []NeedsPECL{}, NotLoaded: []NotLoadedExtension{}}
}

func TestSyncExtensions_DropsTheNamesThatEveryTargetVersionBuildsIn(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{"8.4": {dlls: []string{"gd"}}, "8.5": {dlls: []string{"gd"}}})
	before := snapshot(t, h.Root())

	got := syncOK(t, s, SyncRequest{Names: []string{"ctype", "json", "tokenizer"}})

	want := nothingToSync("")
	want.BuiltIn = []string{"ctype", "json", "tokenizer"}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SyncExtensions(ctype json tokenizer) (-want +got):\n%s", diff)
	}

	assertNothingWritten(t, h, before)
}

func TestSyncExtensions_TurnsOnWhatHasADLLInSomeVersionThatDoesNotBuildItIn(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{
		"8.4": {dlls: []string{"gd"}, builtIn: []string{"redis"}},
		"8.5": {dlls: []string{"redis", "gd"}},
	})

	got := syncOK(t, s, SyncRequest{Names: []string{"gd", "redis"}})

	if diff := cmp.Diff([]ChangedName{changedExtension("gd", "on"), changedExtension("redis", "on")}, got.Changed); diff != "" {
		t.Errorf("SyncExtensions(gd redis) changed (-want +got):\n%s", diff)
	}

	if len(got.BuiltIn) != 0 || len(got.NeedsPECL) != 0 {
		t.Errorf("SyncExtensions(gd redis) built in %v and needing PECL %v, want none of either", got.BuiltIn, got.NeedsPECL)
	}

	if layer := string(readFile(t, h.GlobalLayerPath())); layer != "[extensions]\ngd = true\nredis = true\n" {
		t.Errorf("global layer = %q, want gd and redis on", layer)
	}

	if ini := string(readFile(t, iniPath(t, h, "8.5"))); !strings.Contains(ini, "\nextension=php_redis.dll\n") || !strings.Contains(ini, "\nextension=php_gd.dll\n") {
		t.Errorf("php.ini of 8.5 = %q, want redis and gd on", ini)
	}
}

func TestSyncExtensions_NamesTheVersionsThatLackAnExtensionNoBuildHas(t *testing.T) {
	t.Parallel()

	_, s := newSyncService(t, map[string]syncBuild{
		"8.4":  {dlls: []string{"gd", "redis"}},
		"8.5":  {dlls: []string{"gd"}},
		"8.10": {dlls: []string{"gd"}, builtIn: []string{"swoole"}},
	})

	got := syncOK(t, s, SyncRequest{Names: []string{"gd", "redis", "swoole", "xmlrpc"}})

	wantPECL := []NeedsPECL{
		{Name: "redis", Versions: []string{"8.5", "8.10"}},
		{Name: "swoole", Versions: []string{"8.4", "8.5"}},
		{Name: "xmlrpc", Versions: []string{"8.4", "8.5", "8.10"}},
	}
	if diff := cmp.Diff(wantPECL, got.NeedsPECL); diff != "" {
		t.Errorf("SyncExtensions(gd redis swoole xmlrpc) needs PECL (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff([]ChangedName{changedExtension("gd", "on"), changedExtension("redis", "on")}, got.Changed); diff != "" {
		t.Errorf("SyncExtensions(gd redis swoole xmlrpc) changed (-want +got):\n%s", diff)
	}
}

func TestSyncExtensions_ANameThatNoBuildHasTurnsNothingOn(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{"8.4": {dlls: []string{"gd"}}, "8.5": {dlls: []string{"gd"}}})
	before := snapshot(t, h.Root())

	got := syncOK(t, s, SyncRequest{Names: []string{"redis"}})

	want := nothingToSync("")
	want.NeedsPECL = []NeedsPECL{{Name: "redis", Versions: []string{"8.4", "8.5"}}}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SyncExtensions(redis) (-want +got):\n%s", diff)
	}

	assertNothingWritten(t, h, before)
}

func TestSyncExtensions_WithAVersionLooksOnlyAtItsBuildAndItsLayer(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{
		"8.4": {dlls: []string{"gd", "redis"}},
		"8.5": {dlls: []string{"gd"}},
	})

	got := syncOK(t, s, SyncRequest{Version: "8.5", Names: []string{"gd", "redis"}})

	want := nothingToSync("8.5")
	want.Changed = []ChangedName{changedExtension("gd", "on")}
	want.Versions = regenerated("8.5")
	want.NeedsPECL = []NeedsPECL{{Name: "redis", Versions: []string{"8.5"}}}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SyncExtensions(8.5: gd redis) (-want +got):\n%s", diff)
	}

	if layer := string(readFile(t, filepath.Join(h.Root(), "config", "8.5.toml"))); layer != "[extensions]\ngd = true\n" {
		t.Errorf("layer of 8.5 = %q, want gd on", layer)
	}

	if _, err := os.Stat(h.GlobalLayerPath()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the global layer after a sync for 8.5 = %v, want it untouched, with no file", err)
	}
}

func TestSyncExtensions_DryRunWritesNothingAndSaysWhatWouldChange(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{
		"8.4": {dlls: []string{"gd", "redis"}},
		"8.5": {dlls: []string{"gd", "redis"}},
	})
	setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "gd"))

	before := snapshot(t, h.Root())

	got := syncOK(t, s, SyncRequest{Names: []string{"gd", "redis", "swoole"}, DryRun: true})

	want := nothingToSync("")
	want.DryRun = true
	want.Changed = []ChangedName{changedExtension("redis", "on")}
	want.Unchanged = []string{"gd"}
	want.NeedsPECL = []NeedsPECL{{Name: "swoole", Versions: []string{"8.4", "8.5"}}}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SyncExtensions(gd redis swoole, dry run) (-want +got):\n%s", diff)
	}

	assertNothingWritten(t, h, before)
}

func TestSyncExtensions_DryRunOfAFirstSyncCreatesNoLayer(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{"8.5": {dlls: []string{"gd"}}})
	before := snapshot(t, h.Root())

	got := syncOK(t, s, SyncRequest{Version: "8.5", Names: []string{"gd"}, DryRun: true})

	if diff := cmp.Diff([]ChangedName{changedExtension("gd", "on")}, got.Changed); diff != "" || len(got.Versions) != 0 {
		t.Errorf("SyncExtensions(8.5: gd, dry run) changed %v, versions %v, want gd on and no version (-want +got):\n%s",
			got.Changed, got.Versions, diff)
	}

	assertNothingWritten(t, h, before)
}

func TestSyncExtensions_ASecondRunHasNothingLeftToChange(t *testing.T) {
	t.Parallel()

	_, s := newSyncService(t, map[string]syncBuild{"8.4": {dlls: []string{"gd", "redis"}}, "8.5": {dlls: []string{"gd", "redis"}}})
	req := SyncRequest{Names: []string{"gd", "redis"}}
	syncOK(t, s, req)

	got := syncOK(t, s, req)

	want := nothingToSync("")
	want.Unchanged = []string{"gd", "redis"}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SyncExtensions(gd redis) again (-want +got):\n%s", diff)
	}
}

func TestSyncExtensions_ReadsTheBuiltInModulesOfPHPWithNoPHPIni(t *testing.T) {
	t.Parallel()

	_, s := newSyncService(t, map[string]syncBuild{"8.4": {dlls: []string{"gd"}}, "8.5": {dlls: []string{"gd"}}})
	setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "gd"))

	// PHP lists gd with the php.ini that loads it, and not with none.
	got := syncOK(t, s, SyncRequest{Names: []string{"gd"}})

	want := nothingToSync("")
	want.Unchanged = []string{"gd"}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SyncExtensions(gd) once a php.ini loads it (-want +got):\n%s", diff)
	}
}

func TestSyncExtensions_ReadsZendOPcacheAsTheOpcacheOfItsDLL(t *testing.T) {
	t.Parallel()

	_, s := newSyncService(t, map[string]syncBuild{"8.5": {}})

	// The fake PHP lists "Zend OPcache" among its modules, as PHP 8.5 does.
	got := syncOK(t, s, SyncRequest{Names: []string{"opcache"}})

	want := nothingToSync("")
	want.BuiltIn = []string{"opcache"}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SyncExtensions(opcache) on a PHP that builds Zend OPcache in (-want +got):\n%s", diff)
	}
}

func TestSyncExtensions_ReadsNamesInLowercaseOnceEach(t *testing.T) {
	t.Parallel()

	_, s := newSyncService(t, map[string]syncBuild{"8.5": {dlls: []string{"gd"}}})

	got := syncOK(t, s, SyncRequest{Names: []string{"GD", "gd", "JSON"}})

	if diff := cmp.Diff([]ChangedName{changedExtension("gd", "on")}, got.Changed); diff != "" || !cmp.Equal(got.BuiltIn, []string{"json"}) {
		t.Errorf("SyncExtensions(GD gd JSON) changed %v, built in %v, want gd on once and json built in (-want +got):\n%s",
			got.Changed, got.BuiltIn, diff)
	}
}

func TestSyncExtensions_AHandEditedPHPIniStopsItUnlessForced(t *testing.T) {
	t.Parallel()

	both := syncBuild{dlls: []string{"gd", "redis"}}
	h, s := newSyncService(t, map[string]syncBuild{"8.4": both, "8.5": both})
	setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "gd"))

	wantErr := editByHand(t, h, map[string]func([]byte) []byte{
		"8.4": func(text []byte) []byte { return append(text, "\n; edited by hand\n"...) },
	})
	before := snapshot(t, h.Root())

	req := SyncRequest{Names: []string{"gd", "redis"}}

	_, err := s.SyncExtensions(t.Context(), req)
	if edited, ok := errors.AsType[*EditedError](err); !ok || !cmp.Equal(edited, wantErr) {
		t.Fatalf("SyncExtensions(gd redis) with a php.ini edited by hand error = %v, want %v", err, wantErr)
	}

	assertNothingWritten(t, h, before)

	req.Force = true

	if got := syncOK(t, s, req); len(got.Versions) != 2 {
		t.Errorf("SyncExtensions(gd redis, force) versions = %v, want both regenerated", got.Versions)
	}
}

func TestSyncExtensions_DryRunStopsAtAHandEditedPHPIniUnlessForced(t *testing.T) {
	t.Parallel()

	both := syncBuild{dlls: []string{"gd", "redis"}}
	h, s := newSyncService(t, map[string]syncBuild{"8.4": both, "8.5": both})
	setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "gd"))

	wantErr := editByHand(t, h, map[string]func([]byte) []byte{
		"8.4": func(text []byte) []byte { return append(text, "\n; edited by hand\n"...) },
	})
	before := snapshot(t, h.Root())

	req := SyncRequest{Names: []string{"gd", "redis"}, DryRun: true}

	_, err := s.SyncExtensions(t.Context(), req)
	if edited, ok := errors.AsType[*EditedError](err); !ok || !cmp.Equal(edited, wantErr) {
		t.Fatalf("SyncExtensions(gd redis, dry run) with a php.ini edited by hand error = %v, want %v", err, wantErr)
	}

	assertNothingWritten(t, h, before)

	req.Force = true

	got := syncOK(t, s, req)

	want := nothingToSync("")
	want.DryRun = true
	want.Changed = []ChangedName{changedExtension("redis", "on")}
	want.Unchanged = []string{"gd"}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SyncExtensions(gd redis, dry run, force) with a php.ini edited by hand (-want +got):\n%s", diff)
	}

	assertNothingWritten(t, h, before)
}

func TestSyncExtensions_LeavesAsItIsWhatTheRequestLeaves(t *testing.T) {
	t.Parallel()

	both := syncBuild{dlls: []string{"gd", "intl", "zip"}}
	h, s := newSyncService(t, map[string]syncBuild{"8.4": both, "8.5": both})
	putLayer(t, h.GlobalLayerPath(), "[extensions]\nzip = true\n")

	req := SyncRequest{Names: []string{"gd", "intl", "redis", "zip"}, Leave: []string{"intl", "redis", "zip"}}

	want := nothingToSync("")
	want.Changed, want.Unchanged = []ChangedName{changedExtension("gd", "on")}, []string{"zip"}
	want.NeedsPECL = []NeedsPECL{{Name: "redis", Versions: []string{"8.4", "8.5"}}}
	want.Versions = regenerated("8.4", "8.5")

	if diff := cmp.Diff(want, syncOK(t, s, req)); diff != "" {
		t.Errorf("SyncExtensions(%+v) (-want +got):\n%s", req, diff)
	}

	// A run that turns on nothing still finishes what the layers say.
	putLayer(t, h.GlobalLayerPath(), "[extensions]\nzip = true\n")

	if got := syncOK(t, s, SyncRequest{Names: []string{"gd"}, Leave: []string{"gd"}}); !cmp.Equal(got.Versions, want.Versions) || len(got.Changed) > 0 {
		t.Errorf("SyncExtensions(gd, left as it is) = %+v, want both php.ini regenerated and nothing changed", got)
	}
}

func TestSyncExtensions_DryRunStopsAtTheLayerOfAnotherVersionAsTheRealRunDoes(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"a_layer_that_is_not_toml":                 "[extensions\n",
		"an_extension_whose_dll_the_version_lacks": "[extensions]\nimagick = true\n",
	}

	for name, layer := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			both := syncBuild{dlls: []string{"gd"}}
			h, s := newSyncService(t, map[string]syncBuild{"8.4": both, "8.5": both})
			putLayer(t, filepath.Join(h.ConfigDir(), "8.4.toml"), layer)
			before := snapshot(t, h.Root())

			_, dryErr := s.SyncExtensions(t.Context(), SyncRequest{Names: []string{"gd"}, DryRun: true})
			assertNothingWritten(t, h, before)

			_, realErr := s.SyncExtensions(t.Context(), SyncRequest{Names: []string{"gd"}})
			if realErr == nil || dryErr == nil || dryErr.Error() != realErr.Error() {
				t.Errorf("SyncExtensions(gd, dry run) error = %v, want the one of the real run: %v", dryErr, realErr)
			}
		})
	}
}

func TestSyncExtensions_DryRunOfNamesAlreadyOnIgnoresAHandEditedPHPIniAsTheRealRunDoes(t *testing.T) {
	t.Parallel()

	both := syncBuild{dlls: []string{"gd"}}
	h, s := newSyncService(t, map[string]syncBuild{"8.4": both, "8.5": both})
	setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "gd"))

	_ = editByHand(t, h, map[string]func([]byte) []byte{
		"8.4": func(text []byte) []byte { return append(text, "\n; edited by hand\n"...) },
	})
	before := snapshot(t, h.Root())

	got := syncOK(t, s, SyncRequest{Names: []string{"gd"}, DryRun: true})

	if len(got.Changed) != 0 || !cmp.Equal(got.Unchanged, []string{"gd"}) {
		t.Errorf("SyncExtensions(gd, dry run) with gd on and a php.ini edited by hand changed %v, left %v, want gd left", got.Changed, got.Unchanged)
	}

	assertNothingWritten(t, h, before)

	// The real run leaves that php.ini as it is, with no error.
	syncOK(t, s, SyncRequest{Names: []string{"gd"}})
	assertNothingWritten(t, h, before)
}

func TestSyncExtensions_WithNoVersionInstalledIsAnErrorThatWritesNothing(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, nil)
	before := snapshot(t, h.Root())

	_, err := s.SyncExtensions(t.Context(), SyncRequest{Names: []string{"gd"}})
	if _, ok := errors.AsType[*NoVersionsError](err); !ok {
		t.Errorf("SyncExtensions(gd) with no version installed error = %v, want a *NoVersionsError", err)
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

	got := syncOK(t, s, SyncRequest{})

	if diff := cmp.Diff(nothingToSync(""), got); diff != "" {
		t.Errorf("SyncExtensions() with no name (-want +got):\n%s", diff)
	}

	assertNothingWritten(t, h, before)
}

func TestSyncExtensions_APHPThatDoesNotRunIsAnErrorThatWritesNothing(t *testing.T) {
	t.Parallel()

	h, s := newSyncService(t, map[string]syncBuild{"8.4": {dlls: []string{"gd"}}, "8.5": {dlls: []string{"gd"}}})

	if err := os.Remove(filepath.Join(versionFolder(t, h, "8.5"), "php.exe")); err != nil {
		t.Fatal(err)
	}

	before := snapshot(t, h.Root())

	_, err := s.SyncExtensions(t.Context(), SyncRequest{Names: []string{"gd"}})
	if failed, ok := errors.AsType[*PHPError](err); !ok || failed.Version != "8.5" {
		t.Errorf("SyncExtensions(gd) with no php.exe in 8.5 error = %v, want a *PHPError for 8.5", err)
	}

	assertNothingWritten(t, h, before)
}
