package home

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestHome_CleanKeepsASetAsideFolderUntilItsProgramEnds(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	aside := filepath.Join(h.VersionsDir(), ".old-8.5-K3LQ7A")
	makeFolders(t, aside, "ext")
	makeFolders(t, h.VersionsDir(), "8.5", ".tmp-8.4")
	writeTestFile(t, filepath.Join(aside, "ext", "php_curl.dll"), "curl")

	php := filepath.Join(aside, "php.exe")
	copyProgram(t, php)
	helper := startHelper(t, php, h.Root())

	inUse, err := h.Clean()
	if diff := cmp.Diff([]string{aside}, inUse); err != nil || diff != "" {
		t.Fatalf("Clean() while a php.exe runs from %s error = %v, folders in use (-want +got):\n%s", aside, err, diff)
	}

	assertEntries(t, h.VersionsDir(), ".old-8.5-K3LQ7A", "8.5")
	assertEntries(t, aside, "ext", "php.exe")

	stopHelper(helper)
	waitForClean(t, h)

	assertEntries(t, h.VersionsDir(), "8.5")
}

// waitForClean calls Clean until it reports no folder in use: Windows may
// hold the program of a process for a moment after the process ends.
func waitForClean(t *testing.T, h Home) {
	t.Helper()

	// The deadline only ends the test when the folder is never freed.
	deadline := time.Now().Add(5 * time.Second)

	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()

	for {
		inUse, err := h.Clean()
		if err != nil {
			t.Fatalf("Clean() of %s error = %v", h.Root(), err)
		}

		if len(inUse) == 0 {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("Clean() of %s = %q after their programs ended, want no folder in use", h.Root(), inUse)
		}

		<-ticker.C
	}
}
