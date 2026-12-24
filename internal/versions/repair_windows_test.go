package versions

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

func TestInstall_RepairLeavesAFolderThatAProgramHolds(t *testing.T) {
	t.Parallel()

	h, s := damagedFolder(t, phpbuildtest.NewServer(t, latestBuilds(t)...), map[string]string{"php.ini": "mine"})
	dir := filepath.Join(h.VersionsDir(), "8.4")
	openTerminal(t, dir)

	var held *home.InUseError
	if _, err := s.install(t.Context(), "8.4", quiet{}, keepRuntime); !errors.As(err, &held) || held.Path != dir {
		t.Errorf("install error = %v, want %s in use", err, dir)
	}

	got, err := s.update(t.Context(), updateOptions{minor: "8.4", steps: quiet{}, offerRuntime: keepRuntime})
	if err != nil || got.Versions[0].Status != statusKept || got.Versions[0].Reason != reasonVersionInUse {
		t.Errorf("update 8.4 = %+v, %v, want it kept as in use", got.Versions, err)
	}

	assertContent(t, dir, map[string]string{"php.ini": "mine", "php.exe": ""})
	assertNoLeftovers(t, h)
}

func TestInstall_RepairsAVersionWhoseOnlyFolderAProgramHolds(t *testing.T) {
	t.Parallel()

	server := phpbuildtest.NewServer(t, latestBuilds(t)...)
	h := newFolder(t, map[string]string{"8.4": "8.4.15"})
	dir := filepath.Join(h.VersionsDir(), "8.4")
	previous := filepath.Join(h.VersionsDir(), ".prev-8.4-AAAA")

	if err := os.MkdirAll(filepath.Join(dir, "ext"), 0o750); err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(dir, "ext", "php_xdebug.dll"), "added")

	if err := os.Rename(dir, previous); err != nil {
		t.Fatal(err)
	}

	openTerminal(t, previous)

	if got := repair84(t, installer(h, server)); !got.Repaired {
		t.Errorf("install 8.4 = %+v, want a repair", got)
	}

	assertContent(t, dir, map[string]string{"ext/php_xdebug.dll": "added"})
	assertContent(t, previous, map[string]string{"ext/php_xdebug.dll": "added"})
}
