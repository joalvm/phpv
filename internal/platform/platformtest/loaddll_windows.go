package platformtest

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"golang.org/x/sys/windows"
)

// LoadDLL puts a DLL at path and loads it into the process of the test, as
// a web server loads the DLL of PHP, until the test ends or the function it
// returns is called. Windows lets the folder of a loaded DLL be renamed, and
// refuses to delete the DLL. The DLL is a copy of version.dll, and no code
// of it runs.
func LoadDLL(tb testing.TB, path string) (release func()) {
	tb.Helper()

	system, err := windows.GetSystemDirectory()
	if err != nil {
		tb.Fatalf("find the system folder: %v", err)
	}

	content, err := os.ReadFile(filepath.Join(system, "version.dll"))
	if err != nil {
		tb.Fatalf("read a DLL of Windows: %v", err)
	}

	if err := os.WriteFile(path, content, 0o600); err != nil {
		tb.Fatalf("write the DLL %s: %v", path, err)
	}

	module, err := windows.LoadLibraryEx(path, 0, windows.DONT_RESOLVE_DLL_REFERENCES)
	if err != nil {
		tb.Fatalf("load the DLL %s: %v", path, err)
	}

	release = sync.OnceFunc(func() {
		if err := windows.FreeLibrary(module); err != nil {
			tb.Errorf("let go of the DLL %s: %v", path, err)
		}
	})
	tb.Cleanup(release)

	return release
}
