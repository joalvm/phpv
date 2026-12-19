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
// of phpv and the one of the global commands, and nothing else of the old
// phpv.
func inPhpvFolder(t *testing.T) powerShell {
	t.Helper()

	m := powerShellMachine(t)

	writeOldScriptAt(t, m.root, filepath.Join(m.root, "bin"))

	m.key.Set("Path", filepath.Join(m.root, "bin")+";"+m.current()+";"+m.composerBin()+`;C:\Windows`)

	return m
}

func TestSetup_AnOldScriptInThePhpvFolderIsNamedByItsTwoFilesInEachLanguage(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"en": "The old PowerShell phpv shares its folder with this phpv. phpv no longer uses its script and its command, " +
			"and you can delete only these two files: <root>/phpv.ps1 and <root>/bin/phpv.cmd.",
		"es": "El phpv de PowerShell comparte su carpeta con este phpv. phpv ya no usa su script ni su comando, " +
			"y puedes borrar solo estos dos archivos: <root>/phpv.ps1 y <root>/bin/phpv.cmd.",
	}

	for lang, line := range tests {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()

			m := inPhpvFolder(t)
			m.machine = m.in(lang)

			got := m.run("setup")
			got.stdout = m.withoutTemp(got.stdout)

			assertShowsWithStderr(t, []string{"setup"}, got, run{}, line)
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
