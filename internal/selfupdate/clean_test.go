package selfupdate

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestClean(t *testing.T) {
	t.Parallel()

	t.Run("deletes_the_old_phpv_and_nothing_else", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		exe := writeFile(t, filepath.Join(dir, "phpv.exe"), newPhpv(t))
		writeFile(t, oldPath(exe), oldPhpv)
		writeFile(t, filepath.Join(dir, "phpv.exe.keep"), "another file")

		if err := Clean(exe); err != nil {
			t.Fatalf("Clean(%s) = %v, want nil", exe, err)
		}

		assertEntries(t, dir, "phpv.exe", "phpv.exe.keep")
		assertContent(t, exe, newPhpv(t))
	})

	t.Run("deletes_what_a_killed_update_left_and_not_what_a_running_one_writes", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		exe := writeFile(t, filepath.Join(dir, "phpv.exe"), newPhpv(t))
		hourAgo := time.Now().Add(-time.Hour)

		for _, name := range []string{".tmp-phpv.exe-LEFT.zip", ".tmp-phpv.exe-LEFT", ".tmp-another.exe-LEFT"} {
			path := writeFile(t, filepath.Join(dir, name), "half of it")
			if err := os.Chtimes(path, hourAgo, hourAgo); err != nil {
				t.Fatal(err)
			}
		}

		writeFile(t, filepath.Join(dir, ".tmp-phpv.exe-RUNNING.zip"), "half of it")

		if err := Clean(exe); err != nil {
			t.Fatalf("Clean(%s) = %v, want nil", exe, err)
		}

		assertEntries(t, dir, ".tmp-another.exe-LEFT", ".tmp-phpv.exe-RUNNING.zip", "phpv.exe")
	})

	t.Run("does_nothing_without_an_old_phpv", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		exe := writeFile(t, filepath.Join(dir, "phpv.exe"), newPhpv(t))

		if err := Clean(exe); err != nil {
			t.Errorf("Clean(%s) without an old phpv = %v, want nil", exe, err)
		}

		assertEntries(t, dir, "phpv.exe")
	})

	t.Run("does_nothing_without_an_executable", func(t *testing.T) {
		t.Parallel()

		if err := Clean(""); err != nil {
			t.Errorf("Clean(%q) = %v, want nil", "", err)
		}
	})

	t.Run("reports_a_file_it_cannot_delete", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		exe := filepath.Join(dir, "phpv.exe")

		// A folder that holds a file cannot be removed like a file, on any
		// system, and stands for the old phpv that cannot be deleted.
		makeDirs(t, dir, "phpv.exe.old")
		writeFile(t, filepath.Join(dir, "phpv.exe.old", "inside"), "a file")

		if err := Clean(exe); err == nil {
			t.Error("Clean of an old phpv that cannot be deleted = nil, want an error")
		}

		assertEntries(t, dir, "phpv.exe.old")
	})
}
