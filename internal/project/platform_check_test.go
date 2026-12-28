package project

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// composerSees gives the machine a composer.phar that lists packages, each a
// name and a version, as the platform of every PHP.
func composerSees(t *testing.T, m machine, packages ...string) {
	t.Helper()

	entries := []string{`{"name": "composer", "version": "2.11.4"}`}

	for _, pkg := range packages {
		name, version, _ := strings.Cut(pkg, " ")
		entries = append(entries, `{"name": `+strconv.Quote(name)+`, "version": `+strconv.Quote(version)+`}`)
	}

	composerRuns(t, m, `stdout {"platform": [`+strings.Join(entries, ", ")+`]}`)
}

// composerRuns gives the machine a composer.phar that does what the script of
// the fake PHP says, which the php of 8.5 runs.
func composerRuns(t *testing.T, m machine, script ...string) {
	t.Helper()

	// Composer runs php, the name of PHP on every system but Windows.
	php := filepath.Join(m.home.VersionsDir(), "8.5", "php")
	if err := os.Link(phpexectest.Build(t), php); err != nil && !errors.Is(err, fs.ErrExist) {
		t.Fatal(err)
	}

	if err := os.MkdirAll(m.home.ComposerDir(), 0o750); err != nil {
		t.Fatal(err)
	}

	content := strings.Join(script, "\n") + "\n"
	if err := os.WriteFile(m.home.ComposerPharPath(), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// verdicts returns, by package, what the document of got says of each
// requirement: whether composer install accepts it and whether PHP meets it, as
// in "false true", with null for what phpv does not know.
func verdicts(t *testing.T, got result) map[string]string {
	t.Helper()

	answer := func(value any) string {
		known, ok := value.(bool)
		if !ok {
			return "null"
		}

		return strconv.FormatBool(known)
	}

	said := map[string]string{}

	list, ok := decoded(t, got)["requirements"].([]any)
	if !ok {
		t.Fatalf("document of phpv %s has no list of requirements", got.stdout)
	}

	for _, entry := range list {
		check, ok := entry.(map[string]any)
		if !ok {
			t.Fatalf("requirement %v is no object", entry)
		}

		name, _ := check["package"].(string)
		said[name] = answer(check["install"]) + " " + answer(check["run"])
	}

	return said
}

// simulating returns a composer.json that requires link of constraint and
// simulates, with config.platform, that the package is simulated.
func simulating(section, pkg, constraint, simulated string) string {
	manifest := `{"name": "acme/shop-api", ` + strconv.Quote(section) + `: {` +
		strconv.Quote(pkg) + `: ` + strconv.Quote(constraint) + `}`
	if simulated != "" {
		manifest += `, "config": {"platform": {` + strconv.Quote(pkg) + `: ` + simulated + `}}`
	}

	return manifest + `}`
}

func TestSync_JudgesEachRequirementAsComposerInstallAndAsPHP(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		manifest string
		want     map[string]string
		says     string
	}{
		"an_extension_of_another_version": {
			manifest: simulating("require", "ext-json", "^7.4", ""),
			want:     map[string]string{"ext-json": "false false"},
			says: "WARNING composer.json asks for json ^7.4, and PHP 8.5 has 8.5.13. No setting of phpv changes" +
				" that version. INFO Nothing to turn on. The project only lacks json ^7.4.",
		},
		"an_extension_that_composer_is_told_is_not_there": {
			manifest: simulating("require", "ext-json", "*", "false"),
			want:     map[string]string{"ext-json": "false true"},
			says: "WARNING composer.json tells Composer that ext-json is not there, and composer.json asks for it." +
				" → Change or remove config.platform in composer.json",
		},
		"an_extension_that_no_version_meets": {
			manifest: simulating("require", "ext-pcntl", "^6", `"5.0.0"`),
			want:     map[string]string{"ext-pcntl": "false false"},
			says: "WARNING composer.json tells Composer that ext-pcntl is 5.0.0, and composer.json does not admit" +
				" it. → Change or remove config.platform in composer.json",
		},
		"a_php_of_require_dev": {
			manifest: simulating("require-dev", "php", "^7.4", ""),
			want:     map[string]string{"php": "false false"},
			says:     "WARNING PHP 8.5 is newer than the project admits.",
		},
		"a_simulated_php_that_composer_refuses": {
			manifest: simulating("require", "php", "^8.1", `"7.4.33"`),
			want:     map[string]string{"php": "false true"},
			says: "WARNING composer.json tells Composer that php is 7.4.33, and composer.json does not admit it." +
				" → Change or remove config.platform in composer.json INFO Nothing to turn on. composer install" +
				" will refuse the project because of PHP ^8.1.",
		},
		"a_simulated_php_that_composer_accepts": {
			manifest: simulating("require", "php", "^7.4", `"7.4.33"`),
			want:     map[string]string{"php": "true false"},
			says: "WARNING composer.json tells Composer that php is 7.4.33, which does meet it." +
				" What runs later uses PHP 8.5.13.",
		},
		"everything_met": {
			manifest: `{"name": "acme/shop-api", "require": {"php": "^8.1", "ext-json": "*"}}`,
			want:     map[string]string{"ext-json": "true true", "php": "true true"},
			says:     "DONE The project has everything it asks for.",
		},
		"a_library_of_another_version": {
			manifest: simulating("require", "lib-openssl", "^1.1", ""),
			want:     map[string]string{"lib-openssl": "false false"},
			says:     "WARNING composer.json asks for lib-openssl ^1.1, and PHP 8.5 has 3.0.15.",
		},
		"a_package_that_php_does_not_have": {
			manifest: simulating("require", "lib-nada", "*", ""),
			want:     map[string]string{"lib-nada": "false false"},
			says:     "WARNING composer.json asks for lib-nada *, and PHP 8.5 does not have it.",
		},
		"a_version_that_phpv_cannot_compare": {
			manifest: simulating("require", "lib-openssl", "no constraint", ""),
			want:     map[string]string{"lib-openssl": "null null"},
			says: "WARNING phpv cannot compare lib-openssl no constraint. INFO The project has everything that" +
				" phpv could check.",
		},
		"nothing_asked": {
			manifest: `{"name": "acme/shop-api"}`,
			want:     map[string]string{},
			says:     "DONE The project has everything it asks for.",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13"}})
			composerSees(t, m, "php 8.5.13", "ext-json 8.5.13", "lib-openssl 3.0.15")
			dir := projectIn(t, "shop", tc.manifest, "")

			got := m.run(t, english(), dir, "sync", "--json")
			if diff := cmp.Diff(tc.want, verdicts(t, got)); diff != "" {
				t.Errorf("install and run of each requirement (-want +got):\n%s", diff)
			}

			text := consoletest.Collapsed(m.run(t, english(), dir, "sync").shown())
			if !strings.Contains(text, tc.says) {
				t.Errorf("phpv sync printed %q, want it to say %q", text, tc.says)
			}
		})
	}
}

func TestSync_TellsAnExtensionThatPHPDoesNotLoadFromOneThatItLoads(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13", dlls: []string{"gd", "intl"}}})
	m.turnOn(t, "gd")
	phpexectest.CannotLoad(t, filepath.Join(m.home.VersionsDir(), "8.5"), "gd")

	// intl is loaded by a php.ini that someone edited, and no layer turns it on.
	ini := filepath.Join(m.home.VersionsDir(), "8.5", "php.ini")
	if err := os.WriteFile(ini, []byte("extension_dir=ext\nextension=gd\nextension=intl\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	dir := projectIn(t, "shop", composerWith("acme/shop-api", "", "gd", "intl"), "")

	got := m.run(t, english(), dir, "sync", "--check", "--json")
	document := decoded(t, got)
	want := []any{extension("gd", "not_loaded"), extension("intl", "active")}

	if diff := cmp.Diff(want, document["extensions"]); diff != "" {
		t.Errorf("extensions (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff(map[string]string{"ext-gd": "false false", "ext-intl": "true true"}, verdicts(t, got)); diff != "" {
		t.Errorf("install and run of each requirement (-want +got):\n%s", diff)
	}

	text := consoletest.Collapsed(m.run(t, english(), dir, "sync", "--check").shown())
	for _, line := range []string{
		"gd does not load composer.json",
		"ERROR The project lacks 1 extension: gd. A library that its DLL needs is usually missing.",
	} {
		if !strings.Contains(text, line) {
			t.Errorf("phpv sync --check printed %q, want it to hold %q", text, line)
		}
	}

	text = consoletest.Collapsed(m.run(t, english(), dir, "sync").shown())
	warned := "WARNING composer.json asks for gd, and PHP 8.5 does not load it. A library that its DLL needs is usually" +
		" missing."

	if !strings.Contains(text, warned) {
		t.Errorf("phpv sync printed %q, want it to hold %q", text, warned)
	}
}

func TestSync_PrintsEveryStateOfAnExtensionInItsDocument(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13", dlls: []string{"curl", "gd", "intl", "zip"}}})
	m.turnOn(t, "curl", "zip")
	m.layerTurnsOff(t, "8.5", "intl")
	phpexectest.CannotLoad(t, filepath.Join(m.home.VersionsDir(), "8.5"), "zip")

	dir := projectIn(t, "shop", composerWith("acme/shop-api", "", "curl", "gd", "intl", "json", "redis", "zip"), "")

	got := m.run(t, english(), dir, "sync", "--check", "--json")

	want := []any{
		extension("curl", "active"), extension("gd", "pending"), extension("intl", "off_in_version"),
		extension("json", "built_in"), extension("redis", "missing"), extension("zip", "not_loaded"),
	}
	if diff := cmp.Diff(want, decoded(t, got)["extensions"]); diff != "" {
		t.Errorf("extensions (-want +got):\n%s", diff)
	}

	wantChecks := map[string]string{
		"ext-curl": "true true", "ext-gd": "false false", "ext-intl": "false false",
		"ext-json": "true true", "ext-redis": "false false", "ext-zip": "false false",
	}
	if diff := cmp.Diff(wantChecks, verdicts(t, got)); diff != "" {
		t.Errorf("install and run of each requirement (-want +got):\n%s", diff)
	}
}
