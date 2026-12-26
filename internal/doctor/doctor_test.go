package doctor

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform"
)

// phpvVersion is the version of the phpv that a test runs, a release.
const phpvVersion = "v0.2.0"

// fixture is a phpv folder of a test and the options of a Service over it.
type fixture struct {
	home    home.Home
	env     map[string]string
	options Options

	// project is the working folder of the Service: an empty folder, where
	// a test writes the files of a Composer project.
	project string
}

// newFixture returns a fixture whose phpv folder has a space and non-ASCII
// letters in its path, and whose process environment is empty: its PATH
// finds no program, the PHP that it starts has no PHPRC, and its user
// environment is that of no key. Its phpv is a release, and its Windows has
// a VC++ runtime that serves every PHP, and a phpv folder, once it exists,
// that no account but its user can change.
func newFixture(t *testing.T) fixture {
	t.Helper()

	h := home.New(filepath.Join(t.TempDir(), "phpv ñandú"), home.Options{})
	f := fixture{home: h, env: map[string]string{}, project: t.TempDir()}
	f.options = Options{
		Getenv:         func(name string) string { return f.env[name] },
		Getwd:          func() (string, error) { return f.project, nil },
		Environ:        func() []string { return []string{"PHPV_TESTING=1"} },
		Version:        phpvVersion,
		Composer:       composer.New(h, download.New(download.Options{}), ""),
		CheckVCRuntime: serveEveryPHP,
		FolderAccess:   privateFolder,
	}

	return f
}

// serveEveryPHP stands in for a Windows whose VC++ runtime 14.44 serves the
// PHP 14.40 needs.
func serveEveryPHP(string) (platform.VCRuntime, error) {
	return platform.VCRuntime{
		Needed:    platform.LinkerVersion{Major: 14, Minor: 40},
		Installed: platform.LinkerVersion{Major: 14, Minor: 44},
		Enough:    true,
	}, nil
}

// service returns the Service of the fixture.
func (f fixture) service() *Service {
	return New(f.home, f.options)
}

// activate makes minor an installed, active version, with the files that
// names gives its folder.
func (f fixture) activate(t *testing.T, minor string, names ...string) {
	t.Helper()

	dir, err := f.home.VersionPath(minor)
	if err != nil {
		t.Fatal(err)
	}

	writeFiles(t, dir, names...)

	if err := platform.SetJunction(f.home.CurrentPath(), dir); err != nil {
		t.Fatalf("activate %s: %v", minor, err)
	}
}

// activateFake makes minor an installed, active version whose php.exe is the
// fake PHP, and returns the folder of the version.
func (f fixture) activateFake(t *testing.T, minor string) string {
	t.Helper()

	f.activate(t, minor)

	dir, err := f.home.VersionPath(minor)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Link(phpexectest.Build(t), filepath.Join(dir, "php.exe")); err != nil {
		t.Fatalf("link the fake PHP into %s: %v", dir, err)
	}

	return dir
}

// writeFiles writes each file of names inside dir, and returns their paths.
// It replaces a file that is there and never writes into it: a php.exe may
// be a link to the fake PHP, which every test of every package runs.
func writeFiles(t *testing.T, dir string, names ...string) []string {
	t.Helper()

	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	paths := make([]string, 0, len(names))

	for _, name := range names {
		path := filepath.Join(dir, name)
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte("a program"), 0o700); err != nil {
			t.Fatal(err)
		}

		paths = append(paths, path)
	}

	return paths
}

// result returns the result of the check id, and stops the test when the
// report has no such check.
func result(t *testing.T, report Report, id string) Result {
	t.Helper()

	for _, check := range report.Checks {
		if check.ID == id {
			return check
		}
	}

	t.Fatalf("the report has no check %q", id)

	return Result{}
}

func TestRun_RunsEveryCheckInTheOrderOfTheSpec(t *testing.T) {
	t.Parallel()

	got := newFixture(t).service().Run(t.Context())

	ids := make([]string, 0, len(got.Checks))
	for _, check := range got.Checks {
		ids = append(ids, check.ID)
	}

	want := []string{"php_in_path", "composer_in_path", "launcher", "versions", "vc_runtime", "php_ini_read", "php_ini_current", "php_ini_edited", "project_extensions", "home_access"}
	if diff := cmp.Diff(want, ids); diff != "" {
		t.Errorf("the ids of Run() (-want +got):\n%s", diff)
	}
}

func TestRun_ReportsAnEmptyPhpvFolder(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	got := f.service().Run(t.Context())

	// The launcher check is skipped, and no problem: without composer.phar
	// there is no Composer, so no launcher to ask for.
	want := []Result{
		{ID: "php_in_path", Status: StatusSkipped, Message: Text{Key: "doctor.no_active_version"}},
		{ID: "composer_in_path", Status: StatusSkipped, Message: Text{Key: "doctor.no_launcher"}},
		{ID: "launcher", Status: StatusSkipped, Message: Text{Key: "doctor.no_composer"}},
		{ID: "versions", Status: StatusSkipped, Message: Text{Key: "doctor.no_versions"}},
		{ID: "vc_runtime", Status: StatusSkipped, Message: Text{Key: "doctor.no_versions"}},
		{ID: "php_ini_read", Status: StatusSkipped, Message: Text{Key: "doctor.no_active_version"}},
		{ID: "php_ini_current", Status: StatusSkipped, Message: Text{Key: "doctor.no_versions"}},
		{ID: "php_ini_edited", Status: StatusSkipped, Message: Text{Key: "doctor.no_versions"}},
		{ID: "project_extensions", Status: StatusSkipped, Message: Text{Key: "doctor.no_project"}},
		{ID: "home_access", Status: StatusSkipped, Message: Text{Key: "doctor.no_home"}},
	}
	if diff := cmp.Diff(want, got.Checks, ignoringTheScreen()); diff != "" {
		t.Errorf("Run() on an empty phpv folder (-want +got):\n%s", diff)
	}

	if got.Problems() != 0 {
		t.Errorf("Run().Problems() on an empty phpv folder = %d, want none", got.Problems())
	}
}

func TestRun_ReportsTheMissingLauncherOfAPhpvFolderWithComposer(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.putComposer(t)

	got := result(t, f.service().Run(t.Context()), "launcher")

	want := Result{
		ID: "launcher", Status: StatusProblem,
		Message: Text{Key: "doctor.launcher_missing", Args: []any{f.home.LauncherPath()}},
		Hint:    Text{Key: "doctor.launcher_hint"},
		Items:   []string{f.home.LauncherPath()},
	}
	if diff := cmp.Diff(want, got, ignoringTheScreen()); diff != "" {
		t.Errorf("launcher of a phpv folder with composer.phar and no composer.exe (-want +got):\n%s", diff)
	}
}

func TestRun_ACheckThatCannotRunIsAProblemWithItsError(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.options.Version = "(devel)"
	// A current that is a real folder is not the link that phpv switches:
	// no check can tell which version is active.
	writeFiles(t, f.home.CurrentPath(), "php.exe")

	got := f.service().Run(t.Context())

	check := result(t, got, "php_in_path")
	if _, ok := errors.AsType[*platform.NotJunctionError](check.Err); !ok || check.Status != StatusProblem {
		t.Errorf("php_in_path over a real current = status %q, error %v, want a problem with the *platform.NotJunctionError", check.Status, check.Err)
	}

	if composerCheck := result(t, got, "composer_in_path"); composerCheck.Status == "" {
		t.Errorf("composer_in_path did not run after a check that failed")
	}

	// php_ini_read reads the same current.
	if got.Problems() != 2 {
		t.Errorf("Run().Problems() = %d, want 2: the checks that failed", got.Problems())
	}
}

func TestReport_CountsTheChecksThatFound(t *testing.T) {
	t.Parallel()

	report := Report{Checks: []Result{
		{ID: "a", Status: StatusOK},
		{ID: "b", Status: StatusProblem},
		{ID: "c", Status: StatusSkipped},
		{ID: "d", Status: StatusProblem},
	}}

	if got := report.Problems(); got != 2 {
		t.Errorf("Problems() = %d, want 2", got)
	}

	if got := (Report{}).Problems(); got != 0 {
		t.Errorf("Problems() of no checks = %d, want 0", got)
	}
}

func TestRun_ChangesNothingInThePhpvFolder(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	dir := f.activateFake(t, "8.5")
	writeFiles(t, dir, "php.ini")
	writeFiles(t, f.home.BinDir(), "composer.exe")
	writeFiles(t, filepath.Join(f.home.Root(), "other"), "php.exe")
	f.env["PATH"] = filepath.Join(f.home.Root(), "other")

	before := snapshot(t, f.home.Root())
	f.service().Run(t.Context())

	if diff := cmp.Diff(before, snapshot(t, f.home.Root())); diff != "" {
		t.Errorf("the phpv folder after Run() (-before +after):\n%s", diff)
	}
}

// snapshot returns every file and folder below root with its content, and
// where a link points, so two snapshots tell that nothing changed: a run
// that took the lock would leave its file behind.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()

	found := map[string]string{}

	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}

		switch {
		// Windows reports a junction as an irregular file, not as a link.
		case entry.Type()&(os.ModeSymlink|os.ModeIrregular) != 0:
			target, err := os.Readlink(path)
			found[rel] = "link to " + target

			return err
		case entry.IsDir():
			found[rel] = "folder"
		default:
			data, err := os.ReadFile(path)
			found[rel] = string(data)

			return err
		}

		return nil
	})
	if err != nil {
		t.Fatalf("read %s: %v", root, err)
	}

	return found
}
