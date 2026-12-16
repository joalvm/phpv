package home

import (
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestWriteFile_KeepsATargetHeldOpenWithoutDeleteSharing(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "php.ini")
	writeTestFile(t, path, "memory_limit = 128M\n")

	// A program that reads php.ini, like PHP at startup, opens it without
	// delete sharing, and Windows refuses to replace a file open that way.
	platformtest.HoldOpen(t, path)

	err := New(t.TempDir(), Options{BusyWait: testBusyWait}).WriteFile(path, []byte("memory_limit = -1\n"))

	if !platform.IsBusy(err) {
		t.Fatalf("WriteFile(%q) while another handle holds it error = %v, want a busy error", path, err)
	}

	assertNamesPath(t, err, path)
	assertContent(t, path, "memory_limit = 128M\n")
	assertEntries(t, dir, "php.ini")
}
