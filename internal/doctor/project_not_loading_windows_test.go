package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// unableToLoad returns the line that the fake PHP prints for an extension of
// the php.ini that it cannot load from the ext folder, as PHP prints it when
// a DLL, or one it needs, is not there.
func unableToLoad(name string) string {
	return "Warning: PHP Startup: Unable to load dynamic library '" + name + "' (tried: ext\\" + name +
		" (The specified module could not be found), ext\\php_" + name + ".dll (The specified module could not be found)) in Unknown on line 0"
}

// failedLoading is unableToLoad for a Zend extension.
func failedLoading(name string) string {
	return "Warning: Failed loading Zend extension '" + name + "' (tried: ext\\" + name +
		" (The specified module could not be found), ext\\php_" + name + ".dll (The specified module could not be found)) in Unknown on line 0"
}

func notLoadingProblem(extensions string, lines ...string) Result {
	return Result{
		ID: "project_extensions", Status: StatusProblem,
		Message: Text{Key: "doctor.project_extensions_not_loading", Args: []any{"8.5", extensions, strings.Join(lines, "; ")}},
		Hint:    Text{Key: "doctor.project_extensions_not_loading_hint"},
		Items:   lines,
	}
}

func TestProjectExtensions_GivesTheLinesOfPHPForTheExtensionsItFailsToLoad(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		required []string
		dlls     []string
		ini      string
		want     Result
	}{
		{
			name:     "an_extension_that_is_on_and_one_that_has_no_dll",
			required: []string{"pdo_firebird", "redis"},
			ini:      "extension_dir = \"ext\"\nextension = pdo_firebird\n",
			want:     notLoadingProblem("pdo_firebird", unableToLoad("pdo_firebird")),
		},
		{
			name:     "an_extension_that_is_off_is_left_for_the_run_after",
			required: []string{"pdo_firebird", "mbstring"}, dlls: []string{"mbstring"},
			ini:  "extension_dir = \"ext\"\nextension = pdo_firebird\n",
			want: notLoadingProblem("pdo_firebird", unableToLoad("pdo_firebird")),
		},
		{
			name:     "a_zend_extension",
			required: []string{"xdebug"},
			ini:      "extension_dir = \"ext\"\nzend_extension = xdebug\n",
			want:     notLoadingProblem("xdebug", failedLoading("xdebug")),
		},
		{
			name:     "the_dll_as_the_php_ini_names_it_in_any_case",
			required: []string{"redis"},
			ini:      "extension_dir = \"ext\"\nextension = PHP_REDIS.DLL\n",
			want:     notLoadingProblem("redis", unableToLoad("PHP_REDIS.DLL")),
		},
		{
			name:     "the_extensions_sorted_and_the_lines_in_the_order_of_PHP",
			required: []string{"redis", "imagick", "gd"},
			ini:      "extension_dir = \"ext\"\nextension = redis\nextension = php_imagick.dll\nzend_extension = php_gd.dll\n",
			want: notLoadingProblem("gd, imagick, redis",
				failedLoading("php_gd.dll"), unableToLoad("redis"), unableToLoad("php_imagick.dll")),
		},
		{
			name:     "a_line_of_an_extension_that_the_project_does_not_ask_for_changes_nothing",
			required: []string{"mbstring", "redis"}, dlls: []string{"mbstring"},
			ini: "extension_dir = \"ext\"\nextension = pdo_firebird\n",
			want: Result{
				ID: "project_extensions", Status: StatusProblem,
				Message: Text{Key: "doctor.project_extensions_both", Args: []any{"8.5", "mbstring", "redis"}},
				Hint:    Text{Key: "doctor.project_extensions_both_hint"},
				Items:   []string{"mbstring", "redis"},
			},
		},
		{
			name:     "a_line_of_an_extension_that_PHP_loads_all_the_same_changes_nothing",
			required: []string{"json"},
			ini:      "extension_dir = \"ext\"\nextension = json\n",
			want:     Result{ID: "project_extensions", Status: StatusOK, Message: Text{Key: "doctor.project_extensions_ok", Args: []any{"8.5"}}},
		},
		{
			name:     "a_library_that_is_a_path_names_no_extension",
			required: []string{"redis"},
			ini:      "extension_dir = \"ext\"\nextension = \"C:\\other\\php_redis.dll\"\n",
			want: Result{
				ID: "project_extensions", Status: StatusProblem,
				Message: Text{Key: "doctor.project_extensions_pecl", Args: []any{"8.5", "redis"}},
				Hint:    Text{Key: "doctor.project_extensions_pecl_hint"},
				Items:   []string{"redis"},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			projectFake(t, f, tc.required, tc.dlls...)
			writeIni(t, f, "8.5", tc.ini)

			if diff := cmp.Diff(tc.want, projectCheck(t, f), ignoringTheScreen()); diff != "" {
				t.Errorf("project_extensions of a project that requires %q, with the php.ini %q (-want +got):\n%s", tc.required, tc.ini, diff)
			}
		})
	}
}

func TestProjectExtensions_CountsAFileThatIsNoPEFileAsNoDLL(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	dir := projectFake(t, f, []string{"redis"})
	writeFiles(t, filepath.Join(dir, "ext"), "php_redis.dll")

	want := Result{
		ID: "project_extensions", Status: StatusProblem,
		Message: Text{Key: "doctor.project_extensions_pecl", Args: []any{"8.5", "redis"}},
		Hint:    Text{Key: "doctor.project_extensions_pecl_hint"},
		Items:   []string{"redis"},
	}
	if diff := cmp.Diff(want, projectCheck(t, f), ignoringTheScreen()); diff != "" {
		t.Errorf("project_extensions of a project that requires redis, with a text file as its DLL (-want +got):\n%s", diff)
	}
}

func TestProjectExtensions_FailsWhenTheExportsOfADLLCannotBeRead(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	dir := projectFake(t, f, []string{"redis"})

	// A file cut inside its section is a PE file whose export table cannot
	// be read.
	path := filepath.Join(dir, "ext", "php_redis.dll")
	whole := platformtest.PE{Exports: []string{"get_module"}}.Bytes("php_redis.dll")

	if err := os.WriteFile(path, whole[:len(whole)-1], 0o600); err != nil {
		t.Fatal(err)
	}

	if got := projectCheck(t, f); got.Err == nil || got.Status != StatusProblem || got.Message.Key != "" {
		t.Errorf("project_extensions of a project that requires redis, with a DLL that is cut = %+v, want a problem with the error that stopped it", got)
	}
}
