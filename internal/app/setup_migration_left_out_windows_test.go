package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// appendToIni adds text at the end of the php.ini of minor.
func (p powerShell) appendToIni(t *testing.T, minor, text string) {
	t.Helper()

	file, err := os.OpenFile(filepath.Join(p.version(minor), "php.ini"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := file.WriteString(text); err != nil {
		t.Fatal(err)
	}

	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestSetup_NamesEachEntryThatTheImportLeftOutButExtensionDirInEachLanguage(t *testing.T) {
	t.Parallel()

	for _, lang := range []string{"en", "es"} {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()

			m := powerShellMachine(t)
			m.machine = m.in(lang)

			// A section that only some paths read, and an extension that the
			// build has no DLL for, which no layer can hold.
			m.appendToIni(t, "8.4", "\n[PATH=C:/www/site]\nmemory_limit = 256M\n")
			m.appendToIni(t, "8.5", "\nextension=missing\n")

			got := m.run("setup")
			if got.code != 0 || got.stderr != "" {
				t.Fatalf("phpv setup = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
			}

			if strings.Contains(got.stdout, "extension_dir") {
				t.Errorf("phpv setup stdout = %q, want no line about extension_dir, which phpv owns", got.stdout)
			}

			assertGolden(t, m.withoutTemp(got.stdout))
		})
	}
}
