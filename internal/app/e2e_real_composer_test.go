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
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/app"
	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec"
)

// minPharSize is the least size of a composer.phar, which weighs about
// 3 MiB: a file below it is no Composer.
const minPharSize = 1 << 20

func TestRealPHP_ComposerInstallWritesComposerPharAndReportsItPresentAfterwards(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "phpv ñandú")
	phar := filepath.Join(root, "composer", "composer.phar")
	phpv := realPHPV(t, root, "")

	first := runJSON(t, phpv, "install", "composer")

	version, _ := first["version"].(string)
	if !regexp.MustCompile(`^2\.[0-9]+\.[0-9]+$`).MatchString(version) {
		t.Fatalf("phpv install composer --json installed version %q, want a stable release of Composer 2, like 2.11.4", version)
	}

	t.Logf("phpv install composer installed Composer %s", version)

	want := map[string]any{"version": version, "path": phar, "already_installed": false}
	if diff := cmp.Diff(want, first); diff != "" {
		t.Errorf("phpv install composer --json (-want +got):\n%s", diff)
	}

	written := readPhar(t, phar)

	second := runJSON(t, phpv, "install", "composer")
	want = map[string]any{"version": "", "path": phar, "already_installed": true}

	if diff := cmp.Diff(want, second); diff != "" {
		t.Errorf("a second phpv install composer --json (-want +got):\n%s", diff)
	}

	if !bytes.Equal(readPhar(t, phar), written) {
		t.Errorf("composer.phar changed by the second phpv install composer, want it as the first one wrote it")
	}

	text := phpv("install", "composer")
	if text.code != 0 || text.stderr != "" || !strings.Contains(text.stdout, "Composer is already installed.") {
		t.Errorf("phpv install composer = exit %d, stdout %q, stderr %q, want exit 0, nothing on stderr, and that it is there", text.code, text.stdout, text.stderr)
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

	installed := runJSON(t, phpv, "install", "composer")
	version, _ := installed["version"].(string)

	if version == "" {
		t.Fatalf("phpv install composer --json = %v, want the version it installed", installed)
	}

	written := readPhar(t, phar)

	// phpv reads the version from the real Composer, which the real PHP
	// runs: it finds the Composer that it just installed up to date.
	updated := runJSON(t, phpv, "update")
	t.Logf("phpv update, with PHP %s, read Composer %v", patch, updated["composer"])

	want := map[string]any{"outcome": "up_to_date", "from": version, "to": version}
	if diff := cmp.Diff(want, updated["composer"]); diff != "" {
		t.Errorf("phpv update --json composer (-want +got):\n%s", diff)
	}

	if !bytes.Equal(readPhar(t, phar), written) {
		t.Errorf("composer.phar changed by phpv update, want it as phpv install composer wrote it")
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

	runJSON(t, phpv, "install", "composer")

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

// TestRealPHP_ComposerListsThePlatformOfAVersionAndNoProject does not call
// t.Parallel, for the reason of the tests above. A composer.json above the
// phpv folder simulates another PHP, and use-parent-dir makes Composer look
// for it: the list must be the one of the real PHP all the same.
func TestRealPHP_ComposerListsThePlatformOfAVersionAndNoProject(t *testing.T) {
	above := t.TempDir()
	root := filepath.Join(above, "phpv ñandú")
	writeRealLayer(t, root)

	phpv := realPHPV(t, root, startZipCache(t))
	patch := installReal(t, phpv, root, "8.5", true)
	installed, _ := runJSON(t, phpv, "install", "composer")["version"].(string)

	writeFile(t, filepath.Join(above, "composer.json"), `{"config": {"platform": {"php": "5.0.0"}}}`)
	writeFile(t, filepath.Join(root, "composer", "config.json"), `{"config": {"use-parent-dir": true}}`)

	h := home.New(root, home.Options{})

	got, err := composer.New(h, download.New(download.Options{}), "").Platform(t.Context(), "8.5")
	if err != nil {
		t.Fatalf("Platform(8.5) error = %v, want none", err)
	}

	versions := map[string]string{}

	// The layer does not turn gd on, so PHP does not load it.
	for _, name := range []string{"composer", "php", "php-64bit", "ext-gd", "ext-openssl"} {
		if v, ok := got.Version(name); ok {
			versions[name] = v.String()
		}
	}

	want := map[string]string{"composer": installed, "php": patch, "php-64bit": patch, "ext-openssl": patch}
	if diff := cmp.Diff(want, versions); diff != "" || got.Composer != installed {
		t.Errorf("Platform(8.5) Composer = %q, want %q; versions (-want +got):\n%s", got.Composer, installed, diff)
	}
}

// writeFile writes content to the file at path.
func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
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

// laravelProject are the files of a project like a Laravel one: ctype, json
// and tokenizer, which every PHP builds in; fileinfo, mbstring and openssl,
// which the builds have as DLLs; and redis, which no official build has.
func laravelProject() map[string]string {
	return map[string]string{
		"composer.json": `{"name": "acme/app", "require": {"php": "^8.2", "ext-mbstring": "*", "ext-openssl": "*"}}`,
		"composer.lock": `{
    "packages": [{"name": "laravel/framework", "version": "v12.0.0", "require": {"php": "^8.2", "ext-ctype": "*", "ext-json": "*", "ext-tokenizer": "*"}}],
    "packages-dev": [{"name": "predis/predis", "version": "v3.0.0", "require": {"ext-redis": "*"}}],
    "platform": {"php": "^8.2", "ext-fileinfo": "*"},
    "platform-dev": []
}`,
	}
}

// laravelFolders returns a phpv folder whose global layer turns on only curl,
// which leaves fileinfo, mbstring and openssl for the sync, and the folder of
// the project of laravelProject.
func laravelFolders(t *testing.T) (string, string) {
	t.Helper()

	root := filepath.Join(t.TempDir(), "phpv ñandú")
	project := t.TempDir()

	if err := os.MkdirAll(filepath.Join(root, "config"), 0o750); err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(root, "config", "global.toml"), "[extensions]\ncurl = true\n")

	for name, content := range laravelProject() {
		writeFile(t, filepath.Join(project, name), content)
	}

	return root, project
}

// TestRealPHP_SyncInALaravelProjectTurnsOnEveryExtensionThatNeedsADLL
// does not call t.Parallel: it shares the folder of cached zips with the
// other real tests, and two of them cannot fill or tidy it at once.
func TestRealPHP_SyncInALaravelProjectTurnsOnEveryExtensionThatNeedsADLL(t *testing.T) {
	root, project := laravelFolders(t)
	phpv := realPHPVIn(t, root, startZipCache(t), project)
	patch := installReal(t, phpv, root, "8.4", true)
	installReal(t, phpv, root, "8.5", false)

	needing := []string{"fileinfo", "mbstring", "openssl"}
	assertListed(t, root, nil, needing)

	// A check says that the project cannot run, and writes nothing.
	if got := phpv("sync", "--check", "--json"); got.code != 1 {
		t.Errorf("phpv sync --check --json = exit %d, stderr %q, want exit 1", got.code, got.stderr)
	}

	assertListed(t, root, nil, needing)

	// The sync writes the settings of the active PHP, and of no other one.
	assertDocument(t, phpv, []string{"sync"}, syncDocument(patch, syncOutcome{state: "pending", changed: needing, written: []string{"8.4"}}))
	assertListedIn(t, root, "8.4", needing, nil)
	assertListedIn(t, root, "8.5", nil, needing)

	// The second run has nothing left to change, and writes no php.ini.
	assertDocument(t, phpv, []string{"sync"}, syncDocument(patch, syncOutcome{state: "active", unchanged: needing}))
}

// syncOutcome is what a run of phpv sync did in the project of laravelProject:
// where the extensions that need a DLL stood before it, the names that it
// turned on, those that stayed as they were, and the versions whose php.ini it
// wrote.
type syncOutcome struct {
	state     string
	changed   []string
	unchanged []string
	written   []string
}

// syncDocument returns the document of phpv sync in the project of
// laravelProject, with PHP 8.4, which is patch and active, and 8.5 installed,
// for what the run did. Of the names that the project requires, three are
// built in, and redis is in no build.
func syncDocument(patch string, did syncOutcome) map[string]any {
	asked := func(name, state, by string) any {
		return map[string]any{"name": name, "state": state, "required_by": []any{by}}
	}

	state := did.state

	changes := []any{}
	for _, name := range did.changed {
		changes = append(changes, map[string]any{"kind": "extension", "name": name, "value": "on"})
	}

	versions := []any{}
	for _, minor := range did.written {
		versions = append(versions, map[string]any{"version": minor, "written": true, "skipped": []any{}, "backup": nil, "error": nil})
	}

	return map[string]any{
		"project": "acme/app",
		"php":     map[string]any{"requires": "^8.2", "platform": "", "version": patch, "meets": true, "refused_by": []any{}},
		"extensions": []any{
			asked("ctype", "built_in", "laravel/framework"), asked("fileinfo", state, "composer.lock"),
			asked("json", "built_in", "laravel/framework"), asked("mbstring", state, "composer.json"),
			asked("openssl", state, "composer.json"), asked("redis", "missing", "predis/predis"),
			asked("tokenizer", "built_in", "laravel/framework"),
		},
		"layer": "8.4", "changed": changes, "unchanged": toAny(did.unchanged), "versions": versions, "notices": []any{},
		"built_in": []any{"ctype", "json", "tokenizer"},
		"needs_pecl": []any{map[string]any{
			"name": "redis", "source": "pecl", "url": "https://downloads.php.net/~windows/pecl/releases/redis/",
			"versions": []any{"8.4"},
		}},
		"not_loaded": []any{},
		// The test installs no Composer, so none says the version of an
		// extension.
		"composer": "",
		"requirements": []any{
			requirement("ext-ctype", "*", "", true, "laravel/framework"),
			requirement("ext-fileinfo", "*", "", true, "composer.lock"),
			requirement("ext-json", "*", "", true, "laravel/framework"),
			requirement("ext-mbstring", "*", "", true, "composer.json"),
			requirement("ext-openssl", "*", "", true, "composer.json"),
			requirement("ext-redis", "*", "", false, "predis/predis"),
			requirement("ext-tokenizer", "*", "", true, "laravel/framework"),
			requirement("php", "^8.2", patch, true, "composer.json", "laravel/framework"),
		},
	}
}

// requirement returns one of the requirements of the document of phpv sync, in
// a project that simulates no platform: the package, its constraint, the
// version that PHP has, whether it is met, and who asks.
func requirement(pkg, constraint, version string, met any, by ...string) any {
	return map[string]any{
		"package": pkg, "constraint": constraint, "conflicts": false, "required_by": toAny(by),
		"version": version, "simulated": "", "hidden": false, "install": met, "run": met,
	}
}

// toAny returns values as the []any that a JSON document decodes to.
func toAny(values []string) []any {
	out := make([]any, 0, len(values))
	for _, value := range values {
		out = append(out, value)
	}

	return out
}

// assertListed fails the test unless php -m of each PHP in root, with its
// php.ini, lists each of listed and none of absent.
func assertListed(t *testing.T, root string, listed, absent []string) {
	t.Helper()

	for _, minor := range []string{"8.4", "8.5"} {
		assertListedIn(t, root, minor, listed, absent)
	}
}

// assertListedIn is assertListed for the PHP of minor alone.
func assertListedIn(t *testing.T, root, minor string, listed, absent []string) {
	t.Helper()

	folder := filepath.Join(root, "versions", minor)

	modules, err := phpexec.New(filepath.Join(folder, "php.exe")).Modules(t.Context(), filepath.Join(folder, "php.ini"))
	if err != nil {
		t.Fatalf("php -m in %s: %v", folder, err)
	}

	for _, name := range listed {
		if !slices.Contains(modules, name) {
			t.Errorf("php -m of PHP %s lacks %s, want it listed; it lists %v", minor, name, modules)
		}
	}

	for _, name := range absent {
		if slices.Contains(modules, name) {
			t.Errorf("php -m of PHP %s lists %s, want it absent", minor, name)
		}
	}
}
