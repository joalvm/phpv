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

func TestSync_ShowsTheScreenOfAProjectThatHasEverythingItAsksFor(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13", dlls: []string{"gd", "intl"}}})
	m.turnOn(t, "gd", "intl")

	dir := projectIn(t, "app", composerWith("acme/tienda-api", "^8.3", "gd", "intl", "ctype", "json", "tokenizer", "dom"), "")

	got := m.run(t, spanish(), dir, "sync")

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

	dir := projectIn(t, "app", composerWith("acme/reportes", "^8.4", "gd", "intl", "pdo_firebird", "ctype", "json", "tokenizer"), "")

	got := m.run(t, spanish(), dir, "sync", "--yes")

	consoletest.Screen(t, "sync-does-not-load", got.shown())

	if got.code != 1 {
		t.Errorf("phpv sync with an extension that does not load exit code = %d, want 1", got.code)
	}
}

func TestSync_ShowsTheScreenOfAnOutputThatIsNoTerminal(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13", dlls: []string{"gd", "intl"}}})

	// A screen with no tones counts its dots, so the numbers of the header
	// take as many digits as the approved ones do.
	dir := projectIn(t, "app", composerWith("acme/tienda-api", "^8.3", "gd", "intl", "redis", "ctype", "json", "tokenizer", "dom", "filter", "hash", "iconv", "session", "xml", "zlib"), "")

	got := m.run(t, consoletest.Look{Lang: "es"}, dir, "sync")

	consoletest.Screen(t, "sync-plain", got.shown())

	if got.code != 0 {
		t.Errorf("phpv sync with redis in PECL exit code = %d, want 0", got.code)
	}
}

// theProjectOfTheBox is a machine where gd and intl are pending, five
// extensions are on and redis has no DLL, and the project that asks for them,
// as the screens of the box show them.
func theProjectOfTheBox(t *testing.T) (machine, string) {
	t.Helper()

	dlls := []string{"gd", "intl", "fileinfo", "mbstring", "openssl", "sodium", "zip"}
	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13", dlls: dlls}})
	m.turnOn(t, "fileinfo", "mbstring", "openssl", "sodium", "zip")

	asked := append([]string{"redis", "ctype", "json", "tokenizer", "dom", "filter", "hash", "iconv", "session", "xml", "zlib"}, dlls...)

	return m, projectIn(t, "app", composerWith("acme/tienda-api", "^8.3", asked...), "")
}

func TestSync_ShowsTheScreenOfAUserWhoLeavesTheBox(t *testing.T) {
	t.Parallel()

	m, dir := theProjectOfTheBox(t)
	user := m.sit(t, spanish(), dir, "sync")

	user.waitFor("¿Qué extensiones activo?")
	user.press(keyEsc)

	got := user.finish()

	consoletest.Screen(t, "sync-left", got.stdout)

	if got.code != 0 {
		t.Errorf("phpv sync left with esc exit code = %d, want 0", got.code)
	}
}

func TestSync_ShowsTheScreenOfAUserWhoTurnsOnWhatTheBoxMarked(t *testing.T) {
	t.Parallel()

	m, dir := theProjectOfTheBox(t)
	user := m.sit(t, spanish(), dir, "sync")

	user.waitFor("¿Qué extensiones activo?")
	user.press(keyEnter)

	got := user.finish()

	consoletest.Screen(t, "sync-applied", got.stdout)

	if got.code != 0 {
		t.Errorf("phpv sync with enter exit code = %d, want 0", got.code)
	}
}
