package project

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// decoded returns what phpv sync --json printed on stdout, and stops the test
// when the output is not one JSON document.
func decoded(t *testing.T, got result) map[string]any {
	t.Helper()

	var document map[string]any
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
		t.Fatalf("stdout of phpv sync --json = %q, want a JSON document: %v", got.stdout, err)
	}

	return document
}

// extension returns the entry of an extension in the document.
func extension(name, state string) map[string]any {
	return map[string]any{"name": name, "state": state, "required_by": []any{"composer.json"}}
}

// names returns the list of names that the document has under a key.
func names(items ...string) []any {
	list := []any{}
	for _, item := range items {
		list = append(list, item)
	}

	return list
}

// written returns the entry of a version whose php.ini the run wrote.
func written(minor string) map[string]any {
	return map[string]any{"version": minor, "written": true, "skipped": []any{}, "backup": nil, "error": nil}
}

// changed returns the entry of an extension that the run turned on.
func changed(name string) map[string]any {
	return map[string]any{"kind": "extension", "name": name, "value": "on"}
}

// requirement returns the entry of a requirement of composer.json, judged
// without Composer, that composer install and PHP meet or do not.
func requirement(pkg, constraint, version string, met bool) map[string]any {
	return map[string]any{
		"package": pkg, "constraint": constraint, "conflicts": false, "required_by": []any{"composer.json"},
		"version": version, "simulated": "", "hidden": false, "install": met, "run": met,
	}
}

// laravelRequirements returns the entries of the requirements of laravelLike
// once phpv sync turned on what it could.
func laravelRequirements() []any {
	requirements := []any{}
	for _, name := range []string{"ctype", "curl", "gd", "intl", "json"} {
		requirements = append(requirements, requirement("ext-"+name, "*", "", true))
	}

	return append(requirements,
		requirement("ext-redis", "*", "", false), requirement("php", "^8.2", "8.5.13", true))
}

func TestSync_PrintsTheResultAsADocument(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", laravelBuilds())

	got := m.run(t, english(), projectIn(t, "shop", laravelLike(), ""), "sync", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv sync --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	want := map[string]any{
		"project": "acme/shop-api",
		"php": map[string]any{
			"requires": "^8.2", "platform": "", "version": "8.5.13", "meets": true, "refused_by": []any{},
		},
		"extensions": []any{
			extension("ctype", "built_in"), extension("curl", "pending"), extension("gd", "pending"),
			extension("intl", "pending"), extension("json", "built_in"), extension("redis", "missing"),
		},
		"composer":     "",
		"requirements": laravelRequirements(),
		"layer":        "global",
		"changed":      []any{changed("curl"), changed("gd"), changed("intl")},
		"unchanged":    []any{},
		"versions":     []any{written("8.4"), written("8.5")},
		"notices":      []any{},
		"dry_run":      false,
		"built_in":     names("ctype", "json"),
		"needs_pecl": []any{map[string]any{
			"name": "redis", "versions": names("8.4", "8.5"), "source": "pecl",
			"url": "https://downloads.php.net/~windows/pecl/releases/redis/",
		}},
		"not_loaded": []any{},
	}

	if document := decoded(t, got); !reflect.DeepEqual(document, want) {
		t.Errorf("document of phpv sync --json = %v, want %v", document, want)
	}
}

func TestSync_ADryRunPrintsTheDocumentWithItsFlagAndWritesNothing(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", laravelBuilds())

	got := m.run(t, english(), projectIn(t, "shop", laravelLike(), ""), "sync", "--php", "8.4", "--dry-run", "--json")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv sync --php 8.4 --dry-run --json = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	document := decoded(t, got)

	if document["dry_run"] != true || document["layer"] != "8.4" {
		t.Errorf("document of a dry run for 8.4 has dry_run %v and layer %v, want true and 8.4", document["dry_run"], document["layer"])
	}

	if php, _ := document["php"].(map[string]any); php["version"] != "8.4.9" {
		t.Errorf("document of a dry run for 8.4 has php %v, want the version 8.4.9", php)
	}

	if want := []any{changed("curl"), changed("gd"), changed("intl")}; !reflect.DeepEqual(document["changed"], want) {
		t.Errorf("document of a dry run for 8.4 changed %v, want %v", document["changed"], want)
	}

	path, err := m.home.LayerPath("8.4")
	if err != nil {
		t.Fatal(err)
	}

	layer, err := os.ReadFile(path)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the layer of 8.4 after phpv sync --dry-run = %q, %v, want no file", layer, err)
	}
}

func TestSync_LeavesOutWhatPHPCannotLoadAndFailsAfterTurningOnTheRest(t *testing.T) {
	t.Parallel()

	builds := laravelBuilds()
	builds["8.4"] = build{patch: "8.4.9", dlls: []string{"gd", "intl", "curl"}, cannotLoad: []string{"gd"}}

	m := newMachine(t, "8.5", builds)

	got := m.run(t, english(), projectIn(t, "shop", composerWith("acme/shop-api", "^8.2", "gd", "intl"), ""), "sync", "--json")
	if got.code != 1 || got.stderr != "" {
		t.Errorf("phpv sync --json with an extension that PHP cannot load = exit %d, stderr %q, want exit 1 and nothing on stderr", got.code, got.stderr)
	}

	document := decoded(t, got)

	if want := []any{changed("intl")}; !reflect.DeepEqual(document["changed"], want) {
		t.Errorf("document changed = %v, want %v", document["changed"], want)
	}

	assertNotLoaded(t, document["not_loaded"], "gd", "8.4")

	for _, minor := range []string{"8.4", "8.5"} {
		assertIntlWithoutGD(t, m, minor)
	}
}

// assertNotLoaded fails the test unless left is the list of the one extension
// called name that the PHP of version could not load, with the line that PHP
// printed.
func assertNotLoaded(t *testing.T, left any, name, version string) {
	t.Helper()

	list, _ := left.([]any)
	if len(list) != 1 {
		t.Fatalf("document not_loaded = %v, want one extension", left)
	}

	entry, _ := list[0].(map[string]any)

	reason, _ := entry["reason"].(string)
	if entry["name"] != name || entry["version"] != version || !strings.Contains(reason, "Unable to load dynamic library 'php_"+name+".dll'") {
		t.Errorf("document not_loaded = %v, want %s in %s with the line that PHP printed", entry, name, version)
	}
}

// assertIntlWithoutGD fails the test unless the php.ini of minor turns intl on
// and leaves gd out.
func assertIntlWithoutGD(t *testing.T, m machine, minor string) {
	t.Helper()

	dir, err := m.home.VersionPath(minor)
	if err != nil {
		t.Fatal(err)
	}

	ini, err := os.ReadFile(filepath.Join(dir, "php.ini"))
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(ini), "php_gd.dll") || !strings.Contains(string(ini), "\nextension=php_intl.dll\n") {
		t.Errorf("the php.ini of %s = %q, want intl on and no gd", minor, ini)
	}
}
