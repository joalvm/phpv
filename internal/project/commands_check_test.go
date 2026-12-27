package project

import (
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
)

// askedByPackages is an extension that the composer.lock of a screen asks for:
// the package that names it first, and how many more ask for it.
type askedByPackages struct {
	name, first string
	more        int
}

// lockOf returns a composer.lock whose packages ask for the extensions of asked,
// with the simulated platform of overrides.
func lockOf(t *testing.T, overrides map[string]string, asked ...askedByPackages) string {
	t.Helper()

	requires := map[string]map[string]string{}
	require := func(pkg, extension string) {
		if requires[pkg] == nil {
			requires[pkg] = map[string]string{}
		}

		requires[pkg]["ext-"+extension] = "*"
	}

	for _, a := range asked {
		require(a.first, a.name)

		// These packages sort after every first one, so none takes its place.
		for i := range a.more {
			require("symfony/p"+strconv.Itoa(i+1), a.name)
		}
	}

	packages := []map[string]any{}
	for name, require := range requires {
		packages = append(packages, map[string]any{"name": name, "require": require})
	}

	text, err := json.Marshal(map[string]any{"packages": packages, "platform-overrides": overrides})
	if err != nil {
		t.Fatal(err)
	}

	return string(text)
}

// tienda is the machine of the approved screen sync-check and the folder of its
// project: of the 24 extensions that it asks for, gd and intl are off and redis
// is missing. Each of turnedOn is on too.
func tienda(t *testing.T, turnedOn ...string) (machine, string) {
	t.Helper()

	on := []string{"fileinfo", "mbstring", "openssl", "sodium", "zip"}
	builtIn := []string{
		"ctype", "dom", "filter", "hash", "iconv", "json", "libxml", "pcre", "pdo", "session", "simplexml", "spl",
		"tokenizer", "xml", "xmlreader", "xmlwriter",
	}
	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13", dlls: []string{"fileinfo", "gd", "intl", "mbstring", "openssl", "sodium", "zip"}}})
	on = append(on, turnedOn...)
	m.turnOn(t, on...)
	composerSees(t, m, loadedInPlatform(append(on, builtIn...)...)...)

	const laravel, office = "laravel/framework", "phpoffice/phpspreadsheet"

	lock := lockOf(t, nil,
		askedByPackages{"gd", office, 1}, askedByPackages{"fileinfo", "league/flysystem-local", 2},
		askedByPackages{"mbstring", laravel, 6}, askedByPackages{"openssl", laravel, 1},
		askedByPackages{"sodium", "lcobucci/jwt", 0}, askedByPackages{"zip", office, 0},
		askedByPackages{"ctype", laravel, 3}, askedByPackages{"dom", office, 2}, askedByPackages{"filter", laravel, 1},
		askedByPackages{"hash", laravel, 0}, askedByPackages{"iconv", office, 0}, askedByPackages{"json", laravel, 9},
		askedByPackages{"libxml", office, 0}, askedByPackages{"pcre", laravel, 4}, askedByPackages{"pdo", laravel, 1},
		askedByPackages{"session", laravel, 0}, askedByPackages{"simplexml", office, 0},
		askedByPackages{"spl", laravel, 2}, askedByPackages{"tokenizer", laravel, 1}, askedByPackages{"xml", office, 1},
		askedByPackages{"xmlreader", office, 0}, askedByPackages{"xmlwriter", office, 0},
	)
	dir := projectIn(t, "app", composerWith("acme/tienda-api", "^8.3", "intl", "redis"), lock)

	return m, dir
}

// loadedInPlatform returns the lines of composerSees for PHP 8.5.13 and the
// extensions that it loads.
func loadedInPlatform(extensions ...string) []string {
	seen := []string{"php 8.5.13"}
	for _, extension := range extensions {
		seen = append(seen, "ext-"+extension+" 8.5.13")
	}

	return seen
}

func TestSyncCheck_ShowsTheScreenOfAProjectThatLacksExtensions(t *testing.T) {
	t.Parallel()

	m, dir := tienda(t)

	got := m.run(t, spanish(), dir, "sync", "--check")

	consoletest.Screen(t, "sync-check", got.shown())

	if got.code != 1 {
		t.Errorf("phpv sync --check with extensions lacking exit code = %d, want 1", got.code)
	}
}

func TestSyncCheck_ShowsTheScreenOfRequirementsThatThePHPDoesNotMeet(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13", dlls: []string{"mbstring"}}})
	m.turnOn(t, "mbstring")
	composerSees(t, m, loadedInPlatform("json", "mbstring", "ctype")...)

	manifest := `{"name": "acme/facturas", "require": {"php": "^7.4", "ext-pcntl": "*", "ext-redis": "*"},
		"config": {"platform": {"php": "7.4.33"}}}`
	lock := `{"platform-overrides": {"php": "7.4.33"}, "packages": [
		{"name": "acme/firma", "require": {"ext-json": "^7.4"}},
		{"name": "laravel/framework", "require": {"ext-mbstring": "*", "ext-ctype": "*"}},
		{"name": "symfony/p1", "require": {"ext-mbstring": "*", "ext-ctype": "*"}},
		{"name": "symfony/p2", "require": {"ext-mbstring": "*", "ext-ctype": "*"}},
		{"name": "symfony/p3", "require": {"ext-mbstring": "*", "ext-ctype": "*"}},
		{"name": "symfony/p4", "require": {"ext-mbstring": "*"}},
		{"name": "symfony/p5", "require": {"ext-mbstring": "*"}},
		{"name": "symfony/p6", "require": {"ext-mbstring": "*"}}]}`

	got := m.run(t, spanish(), projectIn(t, "app", manifest, lock), "sync", "--check")

	consoletest.Screen(t, "sync-check-refused", got.shown())

	if got.code != 1 {
		t.Errorf("phpv sync --check of a PHP that does not meet the project exit code = %d, want 1", got.code)
	}
}

func TestSyncCheck_IsBadUsageWithAFlagOfARunThatWrites(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13"}})

	got := m.run(t, english(), projectIn(t, "app", composerWith("acme/app", "^8.3"), ""), "sync", "--check", "--force")

	if want := "--check cannot be used with --force"; got.code != 2 || !strings.Contains(consoletest.Collapsed(got.shown()), want) {
		t.Errorf("phpv sync --check --force = exit %d, %q, want exit 2 and %q", got.code, got.shown(), want)
	}
}

// filesOf returns what each file under root holds, by its path, but for the one
// at lockFile: no other handle reads a locked file on Windows.
func filesOf(t *testing.T, root, lockFile string) map[string]string {
	t.Helper()

	found := map[string]string{}

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walked error) error {
		if walked != nil || !entry.Type().IsRegular() || path == lockFile {
			found[path] = ""

			return walked
		}

		content, err := os.ReadFile(path)
		found[path] = string(content)

		return err
	})
	if err != nil {
		t.Fatalf("read the files of %s: %v", root, err)
	}

	return found
}

func TestSyncCheck_WritesNothingAndTakesNoLock(t *testing.T) {
	t.Parallel()

	m := checkMachine(t)
	dir := projectIn(t, "app", composerWith("acme/app", "^8.3", "gd", "intl", "redis"), "")

	lock, err := m.home.Lock(t.Context())
	if err != nil {
		t.Fatalf("Lock() error = %v", err)
	}

	defer func() {
		if err := lock.Release(); err != nil {
			t.Errorf("Release() error = %v", err)
		}
	}()

	root := filepath.Dir(m.home.VersionsDir())
	before := filesOf(t, root, m.home.LockPath())

	got := m.run(t, english(), dir, "sync", "--check", "--yes")

	if said := consoletest.Collapsed(got.shown()); got.code != 1 || !strings.Contains(said, "The project lacks 2 extensions") {
		t.Errorf("phpv sync --check with the lock taken = exit %d, %q, want exit 1 and the report", got.code, said)
	}

	if diff := cmp.Diff(before, filesOf(t, root, m.home.LockPath())); diff != "" {
		t.Errorf("phpv sync --check changed the phpv folder (-before +after):\n%s", diff)
	}
}

func TestSyncCheck_NeedsAPHPAsSyncDoes(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "", map[string]build{"8.5": {patch: "8.5.13"}})

	got := m.run(t, english(), projectIn(t, "app", composerWith("acme/app", "^8.3"), ""), "sync", "--check", "--yes")

	if said := consoletest.Collapsed(got.shown()); got.code != 1 || !strings.Contains(said, "ERROR") {
		t.Errorf("phpv sync --check with no active PHP = exit %d, %q, want exit 1 and an error", got.code, said)
	}
}

func TestSyncCheck_FitsTheWindow(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("^7.4 || ", 8) + "^7.3"
	manifest := `{"name": "acme/app", "require": {"ext-json": "` + long + `", "ext-pcntl": "*"}}`

	for _, width := range []int{50, 80, 160} {
		m := checkMachine(t)
		dir := projectIn(t, "app", manifest, "")

		var printed strings.Builder

		args := []string{"sync", "--check"}
		out, translator := newConsole(t, english(), console.Options{
			Stdout: &printed, Stderr: io.Discard, Stdin: strings.NewReader(""), Width: func() int { return width },
		}, args)
		m.execute(translator, out, dir, args)

		for line := range strings.Lines(printed.String()) {
			// A name goes whole on a line of its own when it is wider than it,
			// as every sentence of phpv does, so it can be copied.
			line = strings.TrimRight(line, "\n")
			if console.Width(line) >= width && !strings.HasPrefix(strings.TrimSpace(line), "json "+long) {
				t.Errorf("phpv sync --check at %d columns printed the line %q, %d wide", width, line, console.Width(line))
			}
		}
	}
}
