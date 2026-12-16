package versions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestUpdate_KeepsTheVersionThatATerminalHoldsAndUpdatesTheOthers(t *testing.T) {
	t.Parallel()

	h, s, _ := outdatedFolder(t, latestBuilds(t)...)
	openTerminal(t, filepath.Join(h.VersionsDir(), "8.5"))

	got := updateOK(t, s, updateOptions{})
	assertResult(t, got, updateResult{Versions: []versionUpdate{
		{Minor: "8.4", From: "8.4.15", To: "8.4.16", Status: statusUpdated},
		{Minor: "8.5", From: "8.5.12", To: "8.5.13", Status: statusKept, Reason: reasonVersionInUse, heldFolder: filepath.Join(h.VersionsDir(), "8.5")},
	}})

	assertPatch(t, h, "8.4", "8.4.16")
	assertPatch(t, h, "8.5", "8.5.12")
	assertCurrent(t, h, "8.5")
	assertNothingLeft(t, h)
}

func TestUpdate_LeavesTheOldFolderToTheProgramThatRunsFromIt(t *testing.T) {
	t.Parallel()

	h, s, _ := outdatedFolder(t, latestBuilds(t)...)
	runFrom(t, filepath.Join(h.VersionsDir(), "8.4", "php.exe"))

	got := updateOK(t, s, updateOptions{minor: "8.4"})
	if len(got.Versions) != 1 || got.Versions[0].Status != statusUpdated {
		t.Fatalf("update(8.4) while its php.exe runs = %+v, want 8.4 updated", got)
	}

	aside := got.Versions[0].AsideLater
	if !strings.HasPrefix(filepath.Base(aside), ".prev-8.4-") {
		t.Fatalf("update(8.4) while its php.exe runs leaves %q, want its set-aside folder", aside)
	}

	if _, err := os.Stat(filepath.Join(aside, "php.exe")); err != nil {
		t.Errorf("the php.exe that runs from %s is gone: %v", aside, err)
	}

	assertPatch(t, h, "8.4", "8.4.16")
}

func TestCommands_UpdateUpdatesAVersionWhoseDLLAProgramLoadedAndTheNextCommandStillRuns(t *testing.T) {
	t.Parallel()

	h, _, server := outdatedFolder(t, latestBuilds(t)...)

	// A web server that runs PHP inside itself loads php8ts.dll and runs no
	// php.exe.
	platformtest.LoadDLL(t, filepath.Join(h.VersionsDir(), "8.4", "php8ts.dll"))

	got := runCommand(t, i18n.English, installService(h, server), "update")
	if line := "DONE 2 updates installed."; got.code != 0 || !strings.Contains(collapsed(got.stdout), line) || !strings.Contains(got.stdout, ".prev-8.4-") {
		t.Errorf("phpv update while a program uses the php8ts.dll of 8.4 = %+v, want exit 0, %q and a note of its old folder", got, line)
	}

	again := runCommand(t, i18n.English, installService(h, server), "uninstall", "8.4")
	if again.code != 0 || again.stdout != consoletest.Done("PHP 8.4 removed.") {
		t.Errorf("phpv uninstall 8.4 after that update = %+v, want 8.4 removed: the old folder is no error of it", again)
	}
}

func TestUpdate_PutsTheOldPatchBackWhenTheNewOneCannotTakeItsPlace(t *testing.T) {
	t.Parallel()

	h, s, _ := outdatedFolder(t, latestBuilds(t)...)

	// A terminal opens in the staging folder while the build downloads, so
	// the staging folder cannot be renamed into place.
	_, err := s.update(t.Context(), updateOptions{minor: "8.5", steps: hearing(func(string, string) error {
		openTerminal(t, filepath.Join(h.VersionsDir(), ".tmp-8.5"))

		return nil
	})})
	if err == nil {
		t.Fatal("update(8.5) whose staging folder a terminal holds = nil, want an error")
	}

	assertPatch(t, h, "8.5", "8.5.12")
	assertCurrent(t, h, "8.5")

	entries, err := os.ReadDir(h.VersionsDir())
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".prev-") {
			t.Errorf("update(8.5) left the old patch aside in %s", entry.Name())
		}
	}
}

func TestCommands_UpdateAsJSONNamesTheFolderLeftToARunningProgram(t *testing.T) {
	t.Parallel()

	h, _, server := outdatedFolder(t, latestBuilds(t)...)
	runFrom(t, filepath.Join(h.VersionsDir(), "8.4", "php.exe"))

	got := runCommand(t, i18n.English, installService(h, server), "update", "8.4", "--json")

	document, _ := decodeJSON(t, got).(map[string]any)
	versions, _ := document["versions"].([]any)
	first, _ := versions[0].(map[string]any)
	aside, _ := first["aside_later"].(string)

	if got.code != 0 || got.stderr != "" || len(versions) != 1 || !strings.HasPrefix(aside, filepath.Join(h.VersionsDir(), ".prev-8.4-")) {
		t.Errorf("phpv update 8.4 --json while its php.exe runs = %+v, want exit 0 and its set-aside folder as aside_later", got)
	}
}

func TestCommands_UpdateEndsWithOneWhenAVersionKeepsItsPatch(t *testing.T) {
	t.Parallel()

	h, _, server := outdatedFolder(t, latestBuilds(t)...)
	openTerminal(t, filepath.Join(h.VersionsDir(), "8.5"))

	got := runCommand(t, i18n.English, installService(h, server), "update", "--json")

	document, ok := decodeJSON(t, got).(map[string]any)
	if !ok || got.code != 1 || got.stderr != "" {
		t.Fatalf("phpv update --json with 8.5 held = %+v, want exit 1 and one document", got)
	}

	versions, _ := document["versions"].([]any)
	if len(versions) != 2 || !strings.Contains(got.stdout, `"status": "kept"`) {
		t.Errorf("phpv update --json with 8.5 held printed %s, want 8.5 kept", got.stdout)
	}

	got = runCommand(t, i18n.English, installService(h, server), "update", "8.5")
	line := "WARNING PHP 8.5 keeps 8.5.12, because a terminal or a program works in " + filepath.Join(h.VersionsDir(), "8.5") + "."
	if got.code != 1 || !strings.Contains(collapsed(got.stdout), line) {
		t.Errorf("phpv update 8.5 with 8.5 held = %+v, want exit 1 and %q", got, line)
	}
}

func TestCommands_UpdateReportsAVersionThatIsKeptAndOneThatFailed(t *testing.T) {
	t.Parallel()

	u := outdatedThree(t, "")
	u.server.Fail(u.builds[1].Path(), phpbuildtest.ServerError)
	openTerminal(t, filepath.Join(u.home.VersionsDir(), "8.3"))

	got := runCommand(t, i18n.English, u.service(), "update", "--json")
	document, _ := decodeJSON(t, got).(map[string]any)
	versions, _ := document["versions"].([]any)

	if got.code != 1 || got.stderr != "" || len(versions) != 3 {
		t.Fatalf("phpv update --json with 8.3 held and 8.4 failing = %+v, want exit 1 and three versions", got)
	}

	for i, want := range []struct{ status, reason string }{{"kept", "version_in_use"}, {"failed", "download_failed"}, {"updated", ""}} {
		version, _ := versions[i].(map[string]any)
		if version["status"] != want.status || version["reason"] != want.reason {
			t.Errorf("version %d of phpv update --json = %+v, want status %q and reason %q", i, version, want.status, want.reason)
		}
	}

	assertTextOfKeptAndFailed(t, u)
}

// assertTextOfKeptAndFailed fails unless phpv update on u, after a run that
// updated 8.5, prints the version that a terminal holds, the one whose
// download failed and 8.5 up to date, and ends with no DONE: nothing was
// installed, and two versions are left.
func assertTextOfKeptAndFailed(t *testing.T, u threeOutdated) {
	t.Helper()

	text := runCommand(t, i18n.English, u.service(), "update")
	out := collapsed(text.stdout)
	message, _ := u.failedDownload(1)

	for _, line := range []string{
		"WARNING PHP 8.3 keeps 8.3.20, because a terminal or a program works in " + filepath.Join(u.home.VersionsDir(), "8.3") + ".",
		"ERROR " + message + ".",
		"8.5.13 UP TO DATE",
	} {
		if !strings.Contains(out, line) {
			t.Errorf("phpv update with 8.3 held and 8.4 failing printed %q, want %q", text.stdout, line)
		}
	}

	if text.code != 1 || strings.Contains(text.stdout, "DONE") {
		t.Errorf("phpv update with 8.3 held and 8.4 failing = exit %d, stdout %q, want exit 1 and no DONE", text.code, text.stdout)
	}
}
