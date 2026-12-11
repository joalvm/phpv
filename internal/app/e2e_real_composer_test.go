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
