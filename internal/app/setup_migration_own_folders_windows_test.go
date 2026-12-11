package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// inPhpvFolder is a PowerShell machine whose old script lives in the phpv
// folder, with phpv.ps1 in it and phpv.cmd in its bin folder, which is the
// folder that phpv puts on the user PATH. The PATH already holds both folders
// of phpv, and nothing else of the old phpv.
func inPhpvFolder(t *testing.T) powerShell {
	t.Helper()

	m := powerShellMachine(t)

	for path, text := range map[string]string{
		filepath.Join(m.root, "phpv.ps1"):        "# the old script\n",
		filepath.Join(m.root, "bin", "phpv.cmd"): "@echo off\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	m.key.Set("Path", filepath.Join(m.root, "bin")+";"+m.current()+`;C:\Windows`)

	return m
}

func TestSetup_AnOldScriptInThePhpvFolderIsNamedByItsTwoFilesInEachLanguage(t *testing.T) {
	t.Parallel()

	for _, lang := range []string{"en", "es"} {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()

			m := inPhpvFolder(t)
			m.machine = m.in(lang)

			got := m.run("setup")
			if got.code != 0 || got.stderr != "" {
				t.Fatalf("phpv setup = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
			}

			assertGolden(t, m.withoutTemp(got.stdout))
		})
	}
}

func TestSetup_AnOldScriptInThePhpvFolderLeavesBinOnThePathAndTheSecondRunRecognizesNothing(t *testing.T) {
	t.Parallel()

	m := inPhpvFolder(t)
	original, _ := m.key.Value("Path")

	first := m.run("setup", "--json")
	if first.code != 0 || first.stderr != "" || !strings.Contains(first.stdout, `"old_script": null`) {
		t.Fatalf("phpv setup --json = exit %d, stderr %q, stdout %q, want exit 0 and old_script null, as the phpv folder is no folder to delete", first.code, first.stderr, first.stdout)
	}

	second := m.run("setup", "--json")
	if second.code != 0 || second.stderr != "" || !strings.Contains(second.stdout, `"migration": null`) {
		t.Errorf("second phpv setup --json = exit %d, stderr %q, stdout %q, want it to recognize nothing", second.code, second.stderr, second.stdout)
	}

	if path, _ := m.key.Value("Path"); path != original || !strings.HasPrefix(path, filepath.Join(m.root, "bin")+";") {
		t.Errorf("the user PATH after two runs of phpv setup = %q, want %q, with bin first", path, original)
	}

	assertFilesRemain(t, filepath.Join(m.root, "phpv.ps1"), filepath.Join(m.root, "bin", "phpv.cmd"))
}

// assertFilesRemain fails the test for each of paths that is no file now.
func assertFilesRemain(t *testing.T, paths ...string) {
	t.Helper()

	for _, path := range paths {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s after phpv setup: %v, want the old file untouched", path, err)
		}
	}
}

func TestSetup_AnOldScriptInThePhpvFolderListsItsTwoFilesInTheDocumentInEachLanguage(t *testing.T) {
	t.Parallel()

	for _, lang := range []string{"en", "es"} {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()

			m := inPhpvFolder(t)
			m.machine = m.in(lang)

			got := m.run("setup", "--json")
			if got.code != 0 || got.stderr != "" {
				t.Fatalf("phpv setup --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
			}

			assertGolden(t, m.withoutTemp(got.stdout))
		})
	}
}
