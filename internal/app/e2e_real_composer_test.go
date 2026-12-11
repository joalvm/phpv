//go:build e2e && windows

// The real end-to-end tests of Composer run phpv against getcomposer.org,
// like those of e2e_real_test.go run it against downloads.php.net, and run
// in e2e-real.yml with them:
//
//	go test -tags e2e -count=1 -run '^TestRealPHP_Composer' ./internal/app

package app_test

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/app"
)

// minPharSize is the least size of a composer.phar, which weighs about
// 3 MiB: a file below it is no Composer.
const minPharSize = 1 << 20

func TestRealPHP_ComposerInstallWritesComposerPharAndReportsItPresentAfterwards(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "phpv ñandú")
	phar := filepath.Join(root, "composer", "composer.phar")
	phpv := realPHPV(t, root, "")

	first := runJSON(t, phpv, "composer", "install")

	version, _ := first["version"].(string)
	if !regexp.MustCompile(`^2\.[0-9]+\.[0-9]+$`).MatchString(version) {
		t.Fatalf("phpv composer install --json installed version %q, want a stable release of Composer 2, like 2.11.4", version)
	}

	t.Logf("phpv composer install installed Composer %s", version)

	want := map[string]any{"version": version, "path": phar, "already_installed": false}
	if diff := cmp.Diff(want, first); diff != "" {
		t.Errorf("phpv composer install --json (-want +got):\n%s", diff)
	}

	written := readPhar(t, phar)

	second := runJSON(t, phpv, "composer", "install")
	want = map[string]any{"version": "", "path": phar, "already_installed": true}

	if diff := cmp.Diff(want, second); diff != "" {
		t.Errorf("a second phpv composer install --json (-want +got):\n%s", diff)
	}

	if !bytes.Equal(readPhar(t, phar), written) {
		t.Errorf("composer.phar changed by the second phpv composer install, want it as the first one wrote it")
	}

	text := phpv("composer", "install")
	if text.code != 0 || text.stderr != "" || !strings.Contains(text.stdout, "already installed in "+phar) {
		t.Errorf("phpv composer install = exit %d, stdout %q, stderr %q, want exit 0, nothing on stderr, and the path of composer.phar", text.code, text.stdout, text.stderr)
	}
}

// TestRealPHP_ComposerUpdateReadsTheVersionFromTheRealComposerWithTheRealPHP
// does not call t.Parallel: it installs a real PHP, so it shares the folder
// of cached zips with the other real tests, and two of them cannot fill or
// tidy it at once.
func TestRealPHP_ComposerUpdateReadsTheVersionFromTheRealComposerWithTheRealPHP(t *testing.T) {
	root := filepath.Join(t.TempDir(), "phpv ñandú")
	phar := filepath.Join(root, "composer", "composer.phar")
	writeRealLayer(t, root)

	phpv := realPHPV(t, root, startZipCache(t))
	patch := installReal(t, phpv, root, "8.5", true)

	installed := runJSON(t, phpv, "composer", "install")
	version, _ := installed["version"].(string)

	if version == "" {
		t.Fatalf("phpv composer install --json = %v, want the version it installed", installed)
	}

	written := readPhar(t, phar)

	// phpv reads the version from the real Composer, which the real PHP
	// runs: it finds the Composer that it just installed up to date.
	updated := runJSON(t, phpv, "composer", "update")
	t.Logf("phpv composer update, with PHP %s, read Composer %v", patch, updated["from"])

	want := map[string]any{"from": version, "to": version, "updated": false, "path": phar}
	if diff := cmp.Diff(want, updated); diff != "" {
		t.Errorf("phpv composer update --json (-want +got):\n%s", diff)
	}

	if !bytes.Equal(readPhar(t, phar), written) {
		t.Errorf("composer.phar changed by phpv composer update, want it as phpv composer install wrote it")
	}
}

// TestRealPHP_ComposerRunsWithTheActivePHPEvenWithAnotherPHPFirstInThePath
// does not call t.Parallel, for the reason of the test above. It sets PATH,
// which only a test that runs alone may do.
func TestRealPHP_ComposerRunsWithTheActivePHPEvenWithAnotherPHPFirstInThePath(t *testing.T) {
	root := filepath.Join(t.TempDir(), "phpv ñandú")
	writeRealLayer(t, root)

	phpv := realPHPV(t, root, startZipCache(t))
	newer := installReal(t, phpv, root, "8.5", true)
	older := installReal(t, phpv, root, "8.4", false)

	runJSON(t, phpv, "composer", "install")

	// The php.exe of 8.4 comes first in the PATH of every program that
	// runs here, Composer's PHP included: the launcher must not look for
	// PHP there.
	t.Setenv("PATH", filepath.Join(root, "versions", "8.4")+string(os.PathListSeparator)+os.Getenv("PATH"))

	composer := realComposer(root)

	assertComposerRunsWith(t, composer, newer)

	assertDocument(t, phpv, []string{"use", "8.4"}, map[string]any{"minor": "8.4", "patch": older, "path_warning": "", "other_php": ""})
	assertComposerRunsWith(t, composer, older)
}

// realComposer returns a run of the launcher in-process: phpv started as
// composer.exe from the bin folder of the phpv folder root, with the real
// environment of this machine for PHP, and no terminal.
func realComposer(root string) func(args ...string) run {
	env := map[string]string{"PHPV_HOME": root, "PHPV_LANG": "en"}

	return func(args ...string) run {
		return runDeps(app.Deps{
			Args:       args,
			Executable: filepath.Join(root, "bin", "composer.exe"),
			Stdin:      strings.NewReader(""),
			Getenv:     func(name string) string { return env[name] },
		})
	}
}

// assertComposerRunsWith fails unless composer --version, through the
// launcher, exits with 0 and prints Composer's version on stdout and, on
// stderr, the patch of the PHP that runs it, which is the active one.
// --no-ansi keeps Composer from coloring the words that the test reads.
func assertComposerRunsWith(t *testing.T, composer func(args ...string) run, patch string) {
	t.Helper()

	got := composer("--version", "--no-ansi")

	if got.code != 0 || !strings.Contains(got.stdout, "Composer version") || !strings.Contains(got.stderr, "PHP version "+patch) {
		t.Errorf("composer --version = exit %d, stdout %q, stderr %q; want exit 0, \"Composer version\" on stdout and \"PHP version %s\" on stderr: the active PHP runs it",
			got.code, got.stdout, got.stderr, patch)
	}
}

// readPhar returns the content of the composer.phar at path, which must be
// a Composer: a PHP script that is big enough.
func readPhar(t *testing.T, path string) []byte {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	if len(data) < minPharSize || !bytes.HasPrefix(data, []byte("#!/usr/bin/env php")) {
		t.Fatalf("%s holds %d bytes that start with %q, want a composer.phar of %d bytes or more that starts with a PHP shebang",
			path, len(data), data[:min(len(data), 20)], minPharSize)
	}

	return data
}
