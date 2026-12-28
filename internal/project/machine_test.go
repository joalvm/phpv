package project

import (
	"bytes"
	"flag"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
	"github.com/joalvm/phpv/internal/versions"
)

// testLockWait bounds a wait for the lock that a test expects to end early:
// it runs out only when the lock is never released, which fails the test.
const testLockWait = 5 * time.Second

// productVersionFile is the file beside a fake php.exe that holds its patch,
// which stands for the version resource of a real one.
const productVersionFile = "product-version.txt"

// phpIni is the php.ini-development of every fake build: the base that the
// layers are rendered on.
const phpIni = "[PHP]\nmemory_limit = 128M\n"

func TestMain(m *testing.M) {
	flag.Bool("update", false, "rewrite the golden files of the tests")
	m.Run()
}

// build is a fake build of PHP: the DLLs of its ext folder, the ones that
// load as Zend extensions, the extensions that its PHP fails to load though
// it has their DLL, and the modules that it builds in besides those of PHP
// 8.5.13, which every fake PHP lists.
type build struct {
	// patch is the product version of its php.exe, like 8.5.13. Without
	// one, phpv cannot read the patch of the version.
	patch      string
	dlls       []string
	zends      []string
	cannotLoad []string
	builtIn    []string
}

// machine is a phpv folder with fake builds installed, the service that reads
// it, and the service of the version commands that changes its PHP, over a
// fake downloads.php.net.
type machine struct {
	home     home.Home
	ini      *phpini.Service
	service  *Service
	versions *versions.Service

	// window is what phpv sync opens, if it has one.
	window OpenWindow
}

// readProductVersion reads the patch of the php.exe at path from the file
// beside it. Without that file it fails, as the version resource of a php.exe
// that has none does.
func readProductVersion(path string) (string, error) {
	data, err := os.ReadFile(filepath.Join(filepath.Dir(path), productVersionFile))
	if err != nil {
		return "", err
	}

	return string(data), nil
}

// enoughRuntime is the check of a machine whose VC++ runtime serves every PHP.
func enoughRuntime(string) (platform.VCRuntime, error) {
	return platform.VCRuntime{
		Needed:    platform.LinkerVersion{Major: 14, Minor: 40},
		Installed: platform.LinkerVersion{Major: 14, Minor: 44},
		Enough:    true,
	}, nil
}

// steppingClock returns a clock that advances 100 ms with each call, so the
// times that a command prints are the same on every run.
func steppingClock() func() time.Time {
	var calls atomic.Int64

	start := time.Date(2026, time.December, 15, 10, 0, 0, 0, time.UTC)

	return func() time.Time { return start.Add(time.Duration(calls.Add(1)) * 100 * time.Millisecond) }
}

// versionsOf returns the service of the version commands over h, whose
// downloads come from the sources of sources, which are never the real ones.
func versionsOf(h home.Home, sources phpbuild.Sources) *versions.Service {
	return versions.New(h, versions.Options{
		ProductVersion: readProductVersion,
		CheckVCRuntime: enoughRuntime,
		Client:         download.New(download.Options{Backoff: time.Millisecond}),
		Sources:        sources,
		Now:            steppingClock(),
	})
}

// composerOf returns the Service of Composer in h, which downloads nothing: a
// test that wants one writes the composer.phar.
func composerOf(h home.Home) *composer.Service {
	return composer.New(h, download.New(download.Options{}), "http://127.0.0.1:1")
}

// sourcesOf returns the sources of a fake downloads.php.net.
func sourcesOf(server *phpbuildtest.Server) phpbuild.Sources {
	return phpbuild.Sources{Downloads: server.URL, ReleasesJSON: server.ReleasesJSONURL(), Branches: server.BranchesURL()}
}

// serve returns the machine with a fake downloads.php.net that publishes
// builds, and the server, which a test may change.
func (m machine) serve(t *testing.T, builds ...phpbuildtest.Build) (machine, *phpbuildtest.Server) {
	t.Helper()

	server := phpbuildtest.NewServer(t, builds...)
	m.versions = versionsOf(m.home, sourcesOf(server))

	return m, server
}

// published returns build b as downloads.php.net serves it: a zip of the files
// that installing b writes, whose php.exe says that its patch is patch.
func published(t *testing.T, patch string, b build) phpbuildtest.Build {
	t.Helper()

	version, err := phpbuild.ParseVersion(patch)
	if err != nil {
		t.Fatal(err)
	}

	minor := strconv.Itoa(version.Major) + "." + strconv.Itoa(version.Minor)
	scratch := home.New(t.TempDir(), home.Options{})

	b.patch = patch
	install(t, scratch, phpexectest.Build(t), minor, b)

	dir, err := scratch.VersionPath(minor)
	if err != nil {
		t.Fatal(err)
	}

	files := map[string][]byte{}

	err = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		name, err := filepath.Rel(dir, path)
		files[filepath.ToSlash(name)] = data

		return err
	})
	if err != nil {
		t.Fatalf("read the files of the build %s: %v", patch, err)
	}

	return phpbuildtest.Build{Version: patch, Compiler: "vs17", Files: files}
}

// newMachine returns a machine with the builds installed, each under its
// minor version, and active the one of active, or none when it is "".
func newMachine(t *testing.T, active string, builds map[string]build) machine {
	t.Helper()

	h := home.New(t.TempDir(), home.Options{
		LockWait:       testLockWait,
		BusyWait:       50 * time.Millisecond,
		ProductVersion: readProductVersion,
	})
	fake := phpexectest.Build(t)

	for minor, b := range builds {
		install(t, h, fake, minor, b)
	}

	if active != "" {
		machine{home: h}.use(t, active)
	}

	ini := phpini.New(h)

	// Nothing is published until a test serves builds.
	return machine{home: h, ini: ini, service: New(h, ini, composerOf(h)), versions: versionsOf(h, sourcesOf(phpbuildtest.NewServer(t)))}
}

// use makes minor the active version.
func (m machine) use(t *testing.T, minor string) {
	t.Helper()

	dir, err := m.home.VersionPath(minor)
	if err != nil {
		t.Fatalf("VersionPath(%q) error = %v", minor, err)
	}

	if err := platform.SetJunction(m.home.CurrentPath(), dir); err != nil {
		t.Fatalf("make %s the active version: %v", minor, err)
	}
}

// install writes the fake build b in the folder of minor.
func install(t *testing.T, h home.Home, fake, minor string, b build) {
	t.Helper()

	dir, err := h.VersionPath(minor)
	if err != nil {
		t.Fatalf("VersionPath(%q) error = %v", minor, err)
	}

	if err := os.MkdirAll(filepath.Join(dir, "ext"), 0o750); err != nil {
		t.Fatalf("create the folders of %s: %v", dir, err)
	}

	if err := os.Link(fake, filepath.Join(dir, "php.exe")); err != nil {
		t.Fatalf("link the fake PHP into %s: %v", dir, err)
	}

	writeFile(t, filepath.Join(dir, "php.ini-development"), phpIni)

	if b.patch != "" {
		writeFile(t, filepath.Join(dir, productVersionFile), b.patch)
	}

	for _, name := range b.dlls {
		platformtest.WritePE(t, filepath.Join(dir, "ext", "php_"+name+".dll"), platformtest.PE{Exports: []string{"get_module"}})
	}

	for _, name := range b.zends {
		platformtest.WritePE(t, filepath.Join(dir, "ext", "php_"+name+".dll"), platformtest.PE{Exports: []string{"zend_extension_entry"}})
	}

	if len(b.builtIn) > 0 {
		phpexectest.BuildIn(t, dir, b.builtIn...)
	}

	if len(b.cannotLoad) > 0 {
		phpexectest.CannotLoad(t, dir, b.cannotLoad...)
	}
}

// turnOn turns the extensions on in the global layer, with the layers of
// phpv, as a user of phpv ext enable does.
func (m machine) turnOn(t *testing.T, names ...string) {
	t.Helper()

	req := phpini.ExtensionRequest{Names: names, State: phpini.ExtensionOn}
	if _, err := m.ini.SetExtensions(t.Context(), req); err != nil {
		t.Fatalf("turn on %v: %v", names, err)
	}
}

// turnOnIn turns the extensions on in the layer of the minor version only.
func (m machine) turnOnIn(t *testing.T, minor string, names ...string) {
	t.Helper()

	req := phpini.ExtensionRequest{Version: minor, Names: names, State: phpini.ExtensionOn}
	if _, err := m.ini.SetExtensions(t.Context(), req); err != nil {
		t.Fatalf("turn on %v in the layer of %s: %v", names, minor, err)
	}
}

// layerTurnsOff writes the extensions off in the layer of the minor version,
// though the global layer does not turn them on, as an edit by hand leaves it:
// phpv ext disable writes nothing where the global layer gives off.
func (m machine) layerTurnsOff(t *testing.T, minor string, names ...string) {
	t.Helper()

	edits := make([]phpini.Edit, 0, len(names))
	for _, name := range names {
		edits = append(edits, phpini.SetExtension{Name: name, On: false})
	}

	change := phpini.Change{Version: minor, Edits: edits}
	if _, err := m.ini.ApplyChanges(t.Context(), []phpini.Change{change}, phpini.ApplyOptions{}); err != nil {
		t.Fatalf("turn %v off in the layer of %s: %v", names, minor, err)
	}
}

// writeFile writes text at path, and stops the test when it cannot.
func writeFile(t *testing.T, path, text string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// projectIn returns a new folder named name that holds a composer.json with
// text, and a composer.lock with lock when it is not empty.
func projectIn(t *testing.T, name, manifest, lock string) string {
	t.Helper()

	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatalf("create %s: %v", dir, err)
	}

	if manifest != "" {
		writeFile(t, filepath.Join(dir, "composer.json"), manifest)
	}

	if lock != "" {
		writeFile(t, filepath.Join(dir, "composer.lock"), lock)
	}

	return dir
}

// composerWith returns the text of a composer.json named name that requires
// php and the extensions.
func composerWith(name, php string, extensions ...string) string {
	require := []string{}
	if php != "" {
		require = append(require, strconv.Quote("php")+": "+strconv.Quote(php))
	}

	for _, extension := range extensions {
		require = append(require, strconv.Quote("ext-"+extension)+`: "*"`)
	}

	return `{"name": ` + strconv.Quote(name) + `, "require": {` + strings.Join(require, ", ") + `}}`
}

// result is one run of phpv sync.
type result struct {
	stdout string
	stderr string
	code   int
}

// shown is what the user sees of a run: what it wrote to each stream.
func (r result) shown() string {
	return r.stdout + r.stderr
}

// errorTable is the table that app builds out of the tables of the features
// that phpv sync uses.
func errorTable() console.Table {
	return slices.Concat(versions.ErrorTable(), phpini.ErrorTable(), composer.ErrorTable(), ErrorTable())
}

// run runs phpv with args in the working folder dir, on the machine, with the
// console in the mode that --json and --yes choose, stdin no terminal, and
// every error reported through the tables.
func (m machine) run(t *testing.T, l consoletest.Look, dir string, args ...string) result {
	t.Helper()

	var stdout, stderr bytes.Buffer

	out, translator := newConsole(t, l, console.Options{Stdout: &stdout, Stderr: &stderr, Stdin: strings.NewReader("")}, args)
	code := m.execute(translator, out, dir, args)

	return result{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

// newConsole returns the console that phpv has in the look l, and its
// translator: opts with the color of l, the language of l, and the modes
// that --json and --yes of args choose.
func newConsole(t *testing.T, l consoletest.Look, opts console.Options, args []string) (*console.Console, *i18n.Translator) {
	t.Helper()

	translator, err := i18n.New(l.Lang)
	if err != nil {
		t.Fatal(err)
	}

	opts.Translator = translator
	opts.JSON = slices.Contains(args, "--json")
	opts.Yes = slices.Contains(args, "--yes")
	opts.Color, opts.StderrColor = l.Color, l.Color

	return console.New(opts), translator
}

// execute runs phpv with args in the working folder dir, on the machine, as
// app does: under the phpv root command, and returns its exit code.
func (m machine) execute(translator *i18n.Translator, out *console.Console, dir string, args []string) int {
	root := &cobra.Command{Use: "phpv", SilenceErrors: true, SilenceUsage: true}
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().Bool("yes", false, "")

	service := func() (*Service, error) { return m.service, nil }
	getwd := func() (string, error) { return dir, nil }

	changer := versions.NewChanger(translator, out, func() (*versions.Service, error) { return m.versions, nil }, errorTable())

	root.AddCommand(Commands(translator, out, Dependencies{Service: service, Changer: changer, Getwd: getwd, Window: m.window})...)

	root.SetArgs(args)
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)

	return out.Report(root.Execute(), errorTable())
}

// spanish is the look of the approved screens: Spanish, with color.
func spanish() consoletest.Look {
	return consoletest.Look{Lang: "es", Color: true}
}

// english is English without color, the look that a test reads for the words
// of a case.
func english() consoletest.Look {
	return consoletest.Look{Lang: i18n.English}
}
