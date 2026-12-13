package platform_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestCreatePrivateFolder_TakesNothingFromAnOpenParent(t *testing.T) {
	t.Parallel()

	open := filepath.Join(t.TempDir(), "abierta")
	platformtest.OpenFolder(t, open)

	// The parent passes Everyone down to the folders between.
	folder := filepath.Join(open, "Usuario ñandú", "phpv")
	if err := platform.CreatePrivateFolder(folder); err != nil {
		t.Fatalf("CreatePrivateFolder(%q) error = %v", folder, err)
	}

	if between := platformtest.AccessList(t, filepath.Dir(folder)); !strings.Contains(between, ";;;WD)") {
		t.Fatalf("the access list of %s = %s, want Everyone passed down, or the test proves nothing", filepath.Dir(folder), between)
	}

	assertPrivate(t, folder)
}

func TestCreatePrivateFolder_LeavesAFolderThatExists(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(t.TempDir(), "phpv")
	platformtest.OpenFolder(t, folder)
	before := platformtest.AccessList(t, folder)

	if err := platform.CreatePrivateFolder(folder); err != nil {
		t.Fatalf("CreatePrivateFolder(%q) of a folder that exists error = %v", folder, err)
	}

	if after := platformtest.AccessList(t, folder); after != before {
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
// write in folder, and that it takes nothing from its parent.
func assertPrivate(t *testing.T, folder string) {
	t.Helper()

	got := platformtest.AccessList(t, folder)
	if !strings.Contains(got, "D:P") || strings.Contains(got, ";;;WD)") || strings.Contains(got, ";;;AU)") {
		t.Errorf("the access list of %s = %s, want a protected one without Everyone or Authenticated Users", folder, got)
	}

	for _, who := range []string{"SY", "BA", platformtest.UserSID(t)} {
		if !strings.Contains(got, "(A;OICI;FA;;;"+who+")") {
			t.Errorf("the access list of %s = %s, want full control for %s, passed down", folder, got, who)
		}
	}
}
