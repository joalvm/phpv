package platform_test

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// fullControl is FILE_ALL_ACCESS, what SDDL writes FA.
const fullControl windows.ACCESS_MASK = 0x1f01ff

func TestCreatePrivateFolder_TakesNothingFromAnOpenParent(t *testing.T) {
	t.Parallel()

	open := filepath.Join(t.TempDir(), "abierta")
	platformtest.OpenFolder(t, open)

	// A folder that anything else creates there lets Everyone in.
	plain := filepath.Join(open, "plain")
	if err := os.Mkdir(plain, 0o750); err != nil {
		t.Fatal(err)
	}

	if got := platformtest.ReadAccess(t, plain); got.Allowed[platformtest.Everyone] == 0 {
		t.Fatalf("the access list of %s = %s, want Everyone passed down, or the test proves nothing", plain, got.SDDL)
	}

	folder := filepath.Join(open, "herramientas", "Usuario ñandú", "phpv")
	if err := platform.CreatePrivateFolder(folder); err != nil {
		t.Fatalf("CreatePrivateFolder(%q) error = %v", folder, err)
	}

	// Whoever can rename a folder above can put their own phpv in its place.
	for path := folder; path != open; path = filepath.Dir(path) {
		assertPrivate(t, path)
	}
}

func TestCreatePrivateFolder_LeavesAFolderThatExists(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(t.TempDir(), "phpv")
	platformtest.OpenFolder(t, folder)
	before := platformtest.ReadAccess(t, folder).SDDL

	if err := platform.CreatePrivateFolder(folder); err != nil {
		t.Fatalf("CreatePrivateFolder(%q) of a folder that exists error = %v", folder, err)
	}

	if after := platformtest.ReadAccess(t, folder).SDDL; after != before {
		t.Errorf("the access list of %s = %s, want it kept as %s", folder, after, before)
	}

	file := filepath.Join(t.TempDir(), "phpv")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := platform.CreatePrivateFolder(file); err == nil {
		t.Errorf("CreatePrivateFolder(%q) of a file = nil, want an error", file)
	}
}

// assertPrivate checks that only the user, SYSTEM and Administrators can
// open folder, with full control, and that it takes nothing from its
// parent.
func assertPrivate(t *testing.T, folder string) {
	t.Helper()

	got := platformtest.ReadAccess(t, folder)
	want := map[string]windows.ACCESS_MASK{
		"S-1-5-18":              fullControl,
		"S-1-5-32-544":          fullControl,
		platformtest.UserSID(t): fullControl,
	}

	if !got.Protected || !maps.Equal(got.Allowed, want) {
		t.Errorf("the access list of %s = %s, want a protected one with full control for SYSTEM, Administrators and the user alone", folder, got.SDDL)
	}
}
