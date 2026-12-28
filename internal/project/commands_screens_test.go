package project

import (
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

func TestSync_ShowsTheScreenOfAFolderThatHoldsNoProject(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13"}})

	got := m.run(t, spanish(), t.TempDir(), "sync")

	consoletest.Screen(t, "error-sync", got.shown())

	if got.code != 1 {
		t.Errorf("phpv sync in a folder with no project exit code = %d, want 1", got.code)
	}
}

// builtInAsked returns extensions that PHP builds in, which the projects of the
// approved screens ask for. A screen with no tones counts its dots, so the
// numbers of the header take as many digits as the approved ones do.
func builtInAsked() []string {
	return []string{
		"ctype", "json", "tokenizer", "dom", "filter", "hash", "iconv", "session", "xml", "zlib", "bcmath",
		"calendar", "date", "libxml", "pcre", "pdo", "phar", "simplexml", "spl", "xmlreader", "xmlwriter",
	}
}

func TestSync_ShowsTheScreenOfAProjectThatHasEverythingItAsksFor(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13", dlls: []string{"gd", "intl"}}})
	m.turnOn(t, "gd", "intl")

	asked := append([]string{"gd", "intl"}, builtInAsked()...)
	composerSees(t, m, loadedInPlatform(asked...)...)

	got := m.run(t, spanish(), projectIn(t, "app", composerWith("acme/tienda-api", "^8.3", asked...), ""), "sync", "--yes")

	consoletest.Screen(t, "sync-ready", got.shown())

	if got.code != 0 {
		t.Errorf("phpv sync with everything on exit code = %d, want 0", got.code)
	}
}

func TestSync_ShowsTheScreenOfAnExtensionThatPHPCannotLoad(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", map[string]build{
		"8.5": {patch: "8.5.13", dlls: []string{"gd", "intl", "pdo_firebird"}, cannotLoad: []string{"pdo_firebird"}},
	})

	builtIn := builtInAsked()[:11]
	composerSees(t, m, loadedInPlatform(append([]string{"gd", "intl"}, builtIn...)...)...)

	asked := append([]string{"gd", "intl", "pdo_firebird"}, builtIn...)
	got := m.run(t, spanish(), projectIn(t, "app", composerWith("acme/reportes", "^8.4", asked...), ""), "sync", "--yes")

	consoletest.Screen(t, "sync-does-not-load", got.shown())

	if got.code != 1 {
		t.Errorf("phpv sync with an extension that does not load exit code = %d, want 1", got.code)
	}
}

func TestSync_ShowsTheScreenOfAnOutputThatIsNoTerminal(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13", dlls: []string{"gd", "intl"}}})
	composerSees(t, m, loadedInPlatform(append([]string{"gd", "intl"}, builtInAsked()...)...)...)

	asked := append([]string{"gd", "intl", "redis"}, builtInAsked()...)
	dir := projectIn(t, "app", composerWith("acme/tienda-api", "^8.3", asked...), "")

	got := m.run(t, consoletest.Look{Lang: "es"}, dir, "sync")

	consoletest.Screen(t, "sync-plain", got.shown())

	if got.code != 0 {
		t.Errorf("phpv sync with redis in PECL exit code = %d, want 0", got.code)
	}
}
