package doctor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// projectFake makes version 8.5 active, with the fake PHP and a project that
// requires the extensions names, each as ext-<name>, and returns the folder
// of the version. The folder of its DLLs holds php_<name>.dll for each of
// dlls, a file that exports what PHP looks for in an extension.
func projectFake(t *testing.T, f fixture, names []string, dlls ...string) string {
	t.Helper()

	dir := f.activateFake(t, "8.5")
	writeExtensionDLLs(t, filepath.Join(dir, "ext"), dlls...)

	manifest := `{"require": {"php": ">=8.2"`
	for _, name := range names {
		manifest += `, "ext-` + name + `": "*"`
	}

	writeProject(t, f, "composer.json", manifest+"}}")

	return dir
}

// writeExtensionDLLs writes php_<name>.dll in the folder dir for each of
// names, with the export that PHP looks for in an extension.
func writeExtensionDLLs(t *testing.T, dir string, names ...string) {
	t.Helper()

	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	for _, name := range names {
		platformtest.WritePE(t, filepath.Join(dir, "php_"+name+".dll"), platformtest.PE{Exports: []string{"get_module"}})
	}
}

func TestProjectExtensions_IsOkWhenPHPLoadsEveryExtensionTheProjectAsksFor(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		required []string
	}{
		{name: "no_extension", required: nil},
		{name: "extensions_that_php_builds_in", required: []string{"json", "ctype", "dom"}},
		{name: "a_name_with_capitals_that_php_lists_in_lowercase", required: []string{"PDO"}},
		{name: "opcache_that_php_lists_as_zend_opcache", required: []string{"zend-opcache"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			projectFake(t, f, tc.required)

			want := Result{ID: "project_extensions", Status: StatusOK, Message: Text{Key: "doctor.project_extensions_ok", Args: []any{"8.5"}}}
			if diff := cmp.Diff(want, projectCheck(t, f), ignoringTheScreen()); diff != "" {
				t.Errorf("project_extensions of a project that requires %q (-want +got):\n%s", tc.required, diff)
			}
		})
	}
}

func TestProjectExtensions_NamesOnlyTheOnesThatTheLayerOfTheVersionTurnsOff(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	projectFake(t, f, []string{"gd", "intl", "mbstring", "redis"}, "gd", "intl", "mbstring")

	if err := os.MkdirAll(f.home.ConfigDir(), 0o750); err != nil {
		t.Fatal(err)
	}

	layer := "[extensions]\nintl = false\ngd = false\nmbstring = true\n"
	if err := os.WriteFile(filepath.Join(f.home.ConfigDir(), "8.5.toml"), []byte(layer), 0o600); err != nil {
		t.Fatal(err)
	}

	want := Result{
		ID: "project_extensions", Status: StatusProblem,
		Message: Text{Key: "doctor.project_extensions_off", Args: []any{"8.5", "gd, intl"}},
		Hint:    Text{Key: "doctor.project_extensions_off_hint", Args: []any{"gd intl", "8.5"}},
		Items:   []string{"gd", "intl"},
	}
	if diff := cmp.Diff(want, projectCheck(t, f), ignoringTheScreen()); diff != "" {
		t.Errorf("project_extensions with gd and intl off in the layer of 8.5 (-want +got):\n%s", diff)
	}
}

func TestProjectExtensions_NamesTheMissingOnesThatPhpvSyncTurnsOnAndThosePECLHas(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		required []string
		dlls     []string
		message  Text
		hint     Text
		items    []string
	}{
		{
			name:     "one_that_has_its_dll",
			required: []string{"json", "mbstring"}, dlls: []string{"mbstring", "gd"},
			message: Text{Key: "doctor.project_extensions_missing", Args: []any{"8.5", "mbstring"}},
			hint:    Text{Key: "doctor.project_extensions_sync_hint"},
			items:   []string{"mbstring"},
		},
		{
			name:     "one_that_has_none",
			required: []string{"json", "redis"}, dlls: []string{"mbstring"},
			message: Text{Key: "doctor.project_extensions_pecl", Args: []any{"8.5", "redis"}},
			hint:    Text{Key: "doctor.project_extensions_pecl_hint"},
			items:   []string{"redis"},
		},
		{
			name:     "both_in_the_order_of_their_names",
			required: []string{"xdebug", "redis", "mbstring", "gd"}, dlls: []string{"mbstring", "gd"},
			message: Text{Key: "doctor.project_extensions_both", Args: []any{"8.5", "gd, mbstring", "redis, xdebug"}},
			hint:    Text{Key: "doctor.project_extensions_both_hint"},
			items:   []string{"gd", "mbstring", "redis", "xdebug"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			projectFake(t, f, tc.required, tc.dlls...)

			want := Result{ID: "project_extensions", Status: StatusProblem, Message: tc.message, Hint: tc.hint, Items: tc.items}
			if diff := cmp.Diff(want, projectCheck(t, f), ignoringTheScreen()); diff != "" {
				t.Errorf("project_extensions of a project that requires %q, with the DLLs of %q (-want +got):\n%s", tc.required, tc.dlls, diff)
			}
		})
	}
}

func TestProjectExtensions_IsOkWithoutADLLThatComposerTakesAsThere(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	projectFake(t, f, nil)
	writeProject(t, f, "composer.json", `{"require": {"ext-pcntl": "*"}, "config": {"platform": {"ext-pcntl": "8.0"}}}`)

	want := Result{ID: "project_extensions", Status: StatusOK, Message: Text{Key: "doctor.project_extensions_ok", Args: []any{"8.5"}}}
	if diff := cmp.Diff(want, projectCheck(t, f), ignoringTheScreen()); diff != "" {
		t.Errorf("project_extensions of a project that sets ext-pcntl in config.platform (-want +got):\n%s", diff)
	}
}

func TestProjectExtensions_ABuildWhereOpcacheIsADLLNamesPhpvSync(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	dir := projectFake(t, f, []string{"zend-opcache"}, "opcache")
	phpexectest.LeaveOut(t, dir, "Zend OPcache")

	want := Result{
		ID: "project_extensions", Status: StatusProblem,
		Message: Text{Key: "doctor.project_extensions_missing", Args: []any{"8.5", "opcache"}},
		Hint:    Text{Key: "doctor.project_extensions_sync_hint"},
		Items:   []string{"opcache"},
	}
	if diff := cmp.Diff(want, projectCheck(t, f), ignoringTheScreen()); diff != "" {
		t.Errorf("project_extensions of a project that requires ext-zend-opcache, with PHP not loading it and its DLL in ext (-want +got):\n%s", diff)
	}
}

func TestProjectExtensions_IsOkWhenThePhpIniLoadsTheDLLThatTheBuildLacks(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	dir := projectFake(t, f, []string{"zend-opcache"}, "opcache")
	phpexectest.LeaveOut(t, dir, "Zend OPcache")
	writeIni(t, f, "8.5", "extension_dir = \"ext\"\nzend_extension = opcache\n")

	want := Result{ID: "project_extensions", Status: StatusOK, Message: Text{Key: "doctor.project_extensions_ok", Args: []any{"8.5"}}}
	if diff := cmp.Diff(want, projectCheck(t, f), ignoringTheScreen()); diff != "" {
		t.Errorf("project_extensions with the php.ini turning opcache on (-want +got):\n%s", diff)
	}
}

func TestProjectExtensions_ReadsWhatAShellLoadsNotWhatPhpvLoads(t *testing.T) {
	t.Parallel()

	rc := t.TempDir()
	if err := os.WriteFile(filepath.Join(rc, "php.ini"), []byte("extension_dir = \""+filepath.Join(rc, "ext")+"\"\nextension = redis\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	writeFiles(t, filepath.Join(rc, "ext"), "php_redis.dll")

	// A PHPRC that points PHP to another php.ini turns redis on for a shell,
	// where phpv runs PHP with -n and its own php.ini.
	f := newFixture(t).withEnviron("PHPRC=" + rc)
	projectFake(t, f, []string{"redis"})

	want := Result{ID: "project_extensions", Status: StatusOK, Message: Text{Key: "doctor.project_extensions_ok", Args: []any{"8.5"}}}
	if diff := cmp.Diff(want, projectCheck(t, f), ignoringTheScreen()); diff != "" {
		t.Errorf("project_extensions with a PHPRC that loads redis (-want +got):\n%s", diff)
	}
}

func TestProjectExtensions_IsAProblemWhenTheActivePHPDoesNotStart(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	dir := projectFake(t, f, []string{"redis"})
	phpexectest.Refuse(t, dir, 1, "VCRUNTIME140.dll was not found")

	want := Result{
		ID: "project_extensions", Status: StatusProblem,
		Message: Text{Key: "doctor.php_not_starting", Args: []any{"8.5", "VCRUNTIME140.dll was not found"}},
		Hint:    Text{Key: "doctor.php_not_starting_hint"},
	}
	if diff := cmp.Diff(want, projectCheck(t, f), ignoringTheScreen()); diff != "" {
		t.Errorf("project_extensions of a PHP that does not start (-want +got):\n%s", diff)
	}
}

func TestProjectExtensions_FailsWhenThereIsNoPHPToRun(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.activate(t, "8.5")
	writeProject(t, f, "composer.json", `{"require": {"ext-redis": "*"}}`)

	if got := projectCheck(t, f); got.Err == nil || got.Status != StatusProblem || got.Message.Key != "" {
		t.Errorf("project_extensions of an active version with no php.exe = %+v, want a problem with the error that stopped it", got)
	}
}
