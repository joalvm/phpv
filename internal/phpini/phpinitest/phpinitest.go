// Package phpinitest builds the folder that the tests of the screens read: a
// phpv folder with two fake builds of PHP installed, over which a phpini
// Service runs.
package phpinitest

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// LockWait is how long the folders that a test builds wait for their lock: as
// long as a slow machine may need.
const LockWait = 10 * time.Second

// baseINI is the php.ini-development of the fake builds: a few directives
// and two extensions that it leaves off.
const baseINI = "[PHP]\n\nengine = On\nmemory_limit = 128M\nerror_reporting = E_ALL\n\n;extension=curl\n;extension=gd\n"

// NewHome returns an empty phpv folder in a temporary one.
func NewHome(tb testing.TB) home.Home {
	tb.Helper()

	return home.New(tb.TempDir(), home.Options{LockWait: LockWait})
}

// NewService returns a Service over a new phpv folder with two fake builds
// installed, 8.4 and 8.5, of which 8.5 is the active one. Both have gd and a
// Zend xdebug; only 8.4 has a Zend opcache.
func NewService(tb testing.TB) (home.Home, *phpini.Service) {
	tb.Helper()

	h := NewHome(tb)
	fake := phpexectest.Build(tb)

	builds := map[string]map[string]platformtest.PE{
		"8.4": {"gd": moduleDLL(), "opcache": zendDLL(), "xdebug": zendDLL()},
		"8.5": {"gd": moduleDLL(), "xdebug": zendDLL()},
	}

	for minor, dlls := range builds {
		writeBuild(tb, VersionFolder(tb, h, minor), fake, dlls)
	}

	if err := platform.SetJunction(h.CurrentPath(), VersionFolder(tb, h, "8.5")); err != nil {
		tb.Fatalf("make 8.5 the active version: %v", err)
	}

	return h, phpini.New(h)
}

// VersionFolder returns the folder of minor in h.
func VersionFolder(tb testing.TB, h home.Home, minor string) string {
	tb.Helper()

	dir, err := h.VersionPath(minor)
	if err != nil {
		tb.Fatalf("VersionPath(%q) error = %v", minor, err)
	}

	return dir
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

// writeBuild writes a fake build into dir: the fake PHP as php.exe, a
// stand-in php.ini-development, and in ext the DLL of each name of dlls.
func writeBuild(tb testing.TB, dir, fake string, dlls map[string]platformtest.PE) {
	tb.Helper()

	if err := os.MkdirAll(filepath.Join(dir, "ext"), 0o750); err != nil {
		tb.Fatalf("create the folders of %s: %v", dir, err)
	}

	if err := os.Link(fake, filepath.Join(dir, "php.exe")); err != nil {
		data, readErr := os.ReadFile(fake)
		if readErr != nil {
			tb.Fatalf("read the fake PHP %s: %v", fake, readErr)
		}

		if err := os.WriteFile(filepath.Join(dir, "php.exe"), data, 0o700); err != nil {
			tb.Fatalf("copy the fake PHP into %s: %v", dir, err)
		}
	}

	if err := os.WriteFile(filepath.Join(dir, "php.ini-development"), []byte(baseINI), 0o600); err != nil {
		tb.Fatalf("write the base of %s: %v", dir, err)
	}

	for name, dll := range dlls {
		platformtest.WritePE(tb, filepath.Join(dir, "ext", "php_"+name+".dll"), dll)
	}
}
