package phpini

import (
	"bytes"
	"flag"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// testLockWait bounds a wait for the lock that a test expects to end
// early: it runs out only when the lock is never released, which fails
// the test.
const testLockWait = 5 * time.Second

func TestMain(m *testing.M) {
	// The fake editor of the tests of Edit is this binary, started again.
	platformtest.RunIfFakeEditor()

	flag.Bool("update", false, "rewrite the golden files of the tests")
	m.Run()
}

// newTestService returns a Home in a new temporary folder, and a Service
// on it, with two fake builds installed. Both have gd and a Zend xdebug;
// only 8.4 has a Zend opcache, as on 2026-12-09 only the real 8.4 build
// did. Neither builds opcache in, so it is an extension that 8.5 lacks; the
// tests of a built-in extension build it in themselves.
func newTestService(t *testing.T) (home.Home, *Service) {
	t.Helper()

	h := home.New(t.TempDir(), home.Options{LockWait: testLockWait})
	fake := phpexectest.Build(t)

	builds := map[string]map[string]platformtest.PE{
		"8.4": {"gd": moduleDLL(), "opcache": zendDLL(), "xdebug": zendDLL()},
		"8.5": {"gd": moduleDLL(), "xdebug": zendDLL()},
	}

	for minor, dlls := range builds {
		writeBuild(t, versionFolder(t, h, minor), fake, dlls)
		phpexectest.LeaveOut(t, versionFolder(t, h, minor), "Zend OPcache")
	}

	return h, New(h).WithClock(frozenClock())
}

// frozenClock returns a clock that never moves, so the time that PHP takes
// to start with a php.ini is zero.
func frozenClock() func() time.Time {
	at := time.Date(2026, time.December, 16, 9, 0, 0, 0, time.UTC)

	return func() time.Time { return at }
}

// steppingClock returns a clock that moves 100 ms each time it is read, so
// each php.ini that a Service writes took 100 ms to start with. It is not
// safe for two goroutines: a test gives each Service its own.
func steppingClock() func() time.Time {
	at := time.Date(2026, time.December, 16, 9, 0, 0, 0, time.UTC)

	return func() time.Time {
		at = at.Add(100 * time.Millisecond)

		return at
	}
}

// moduleDLL returns the DLL of an extension that PHP loads with extension=.
func moduleDLL() platformtest.PE {
	return platformtest.PE{Exports: []string{"get_module"}}
}

// zendDLL returns the DLL of an extension that PHP loads with
// zend_extension=.
func zendDLL() platformtest.PE {
	return platformtest.PE{Exports: []string{"zend_extension_entry"}}
}

// assertNoTempFiles fails the test when dir holds a temporary file, one
// whose name starts with .tmp-.
func assertNoTempFiles(t *testing.T, dir string) {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("list %s: %v", dir, err)
	}

	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".tmp-") {
			t.Errorf("%s holds %s, want no temporary file left", dir, entry.Name())
		}
	}
}

// writeBuild writes a fake build into dir: fake as php.exe, the base of
// testdata/render as php.ini-development, and in ext the DLL of each name
// of dlls, as php_<name>.dll.
func writeBuild(t *testing.T, dir, fake string, dlls map[string]platformtest.PE) {
	t.Helper()

	if err := os.MkdirAll(filepath.Join(dir, "ext"), 0o750); err != nil {
		t.Fatalf("create the folders of %s: %v", dir, err)
	}

	linkFakePHP(t, fake, filepath.Join(dir, "php.exe"))
	writeFile(t, filepath.Join(dir, "php.ini-development"), readBase(t))

	for name, dll := range dlls {
		platformtest.WritePE(t, filepath.Join(dir, "ext", "php_"+name+".dll"), dll)
	}
}

// linkFakePHP puts the fake PHP at path: as a hard link, which copies
// nothing, or else as a copy.
func linkFakePHP(t *testing.T, fake, path string) {
	t.Helper()

	if err := os.Link(fake, path); err == nil {
		return
	}

	data, err := os.ReadFile(fake)
	if err != nil {
		t.Fatalf("read the fake PHP %s: %v", fake, err)
	}

	if err := platform.CreateFile(path, 0o700, bytes.NewReader(data)); err != nil {
		t.Fatalf("copy the fake PHP to %s: %v", path, err)
	}
}

// versionFolder returns the folder of minor in h.
func versionFolder(t *testing.T, h home.Home, minor string) string {
	t.Helper()

	dir, err := h.VersionPath(minor)
	if err != nil {
		t.Fatalf("VersionPath(%q) error = %v", minor, err)
	}

	return dir
}

// writeFile writes data at path, and stops the test when it cannot.
func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()

	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// putLayer writes text as the layer file at path, and creates its folder
// when it is missing.
func putLayer(t *testing.T, path, text string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("create the folder of %s: %v", path, err)
	}

	writeFile(t, path, []byte(text))
}

// brokenLayer returns a setup that writes text that is not TOML as the
// layer file name of the config folder, like global.toml.
func brokenLayer(name string) func(*testing.T, home.Home) {
	return func(t *testing.T, h home.Home) {
		t.Helper()

		putLayer(t, filepath.Join(h.ConfigDir(), name), "[settings\n")
	}
}

// readFile returns the content of path, and stops the test when it
// cannot read it.
func readFile(t *testing.T, path string) []byte {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	return data
}

// snapshot returns each file under root by its path from root, with its
// content, so a test sees what a call changed, added or left behind. The
// fake PHP and the DLLs, which no call writes, stand by their names alone,
// and the lock file, which the lock of every call creates, is left out.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()

	files := map[string]string{}

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || entry.Name() == ".lock" || entry.Name() == phpexectest.RunLog {
			return err
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}

		if entry.Name() == "php.exe" || filepath.Ext(path) == ".dll" {
			files[filepath.ToSlash(rel)] = ""

			return nil
		}

		data, err := os.ReadFile(path)
		files[filepath.ToSlash(rel)] = string(data)

		return err
	})
	if err != nil {
		t.Fatalf("read the files under %s: %v", root, err)
	}

	return files
}

// changedFiles returns the paths that before and after, two snapshots,
// hold with different contents or only one of them holds, sorted.
func changedFiles(before, after map[string]string) []string {
	var changed []string

	for path := range maps.Keys(after) {
		if content, found := before[path]; !found || content != after[path] {
			changed = append(changed, path)
		}
	}

	for path := range maps.Keys(before) {
		if _, found := after[path]; !found {
			changed = append(changed, path)
		}
	}

	slices.Sort(changed)

	return changed
}

// assertGolden compares got with testdata/<TestName>.golden, byte for
// byte, and rewrites the file instead when the tests run with -update. A
// subtest's golden file sits in a folder named after its test.
func assertGolden(t *testing.T, got []byte) {
	t.Helper()

	name := filepath.Join("testdata", filepath.FromSlash(t.Name())+".golden")

	if flag.Lookup("update").Value.String() == "true" {
		if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
			t.Fatalf("create the folder of %s: %v", name, err)
		}

		if err := os.WriteFile(name, got, 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	want, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}

	if !bytes.Equal(got, want) {
		t.Errorf("output differs from %s (-want +got):\n%s", name, cmp.Diff(string(want), string(got)))
	}
}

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

// breakPHP makes the php.exe of minor start and fail, as a PHP does when a
// DLL that it needs is missing. It does not make the file a text that
// Windows cannot start: starting such files at once in several tests
// makes kernel32 fail on Windows Server 2025.
func breakPHP(t *testing.T, h home.Home, minor string) {
	t.Helper()

	phpexectest.Refuse(t, versionFolder(t, h, minor), 1, "PHP Warning:  PHP Startup: Unable to load dynamic library 'php_gone.dll'")
}
