package app_test

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/app"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/platform"
)

// machine is what a run of a version command finds: the phpv folder, the
// PATH, the language, the base URLs of the PHP builds and of Composer, the
// VC++ runtime of Windows, and the terminal.
type machine struct {
	root         string
	path         string
	lang         string
	downloadsURL string
	composerURL  string

	// releasesURL is the base URL of the releases of phpv, or "" for a
	// run that has none, which phpv self-update refuses.
	releasesURL string

	// project is the working folder of the run, where the files of a
	// Composer project go.
	project string

	// windows is the VC++ runtime of the machine and its installer: one
	// that serves every PHP when it is nil.
	windows *vcWindows

	// typed is what the user types in the terminal of stdin, or nil when
	// stdin is no terminal.
	typed *string

	// color is stdout showing color, as a terminal does.
	color bool

	// env holds variables of the run beyond those that every run has.
	env map[string]string

	// executable is the path of the running program, or "" for one that
	// phpv does not know.
	executable string

	// phpvVersion is the version of the running phpv, or "" for the one
	// that a test binary has, (devel).
	phpvVersion string

	// userEnvKey is the registry key that stands for the user environment
	// of the run, and broadcast what announces its change: "" and nil for
	// a run that gets none, which phpv setup refuses.
	userEnvKey string
	broadcast  func() error

	// uninstallKey is the registry key that stands for the list of
	// installed programs of the run, where WinGet lists its packages.
	uninstallKey string

	// lockWait is how long a command waits for another phpv to release the
	// lock of the phpv folder, or 0 for the default of phpv: a test of a lock
	// that stays held sets it to a few milliseconds, and a test of two runs
	// that wait for each other sets it to more than a run takes.
	lockWait time.Duration

	// phpWait is how long the PHP that a command starts for itself may take,
	// or 0 for the default of phpv: a test with a PHP that never ends sets
	// it to a few milliseconds.
	phpWait time.Duration

	// stderrTerminal is stderr being a terminal, where a download shows its
	// progress.
	stderrTerminal bool

	// mirrors are the mirrors of the PHP builds, or none.
	mirrors []phpbuild.Mirror

	// open are the accounts, besides its user, that can change the phpv
	// folder of the machine, once the folder exists: none by default.
	open []platform.Account
}

// productVersionFile is the file beside the php.exe of a test that holds
// the product version a real php.exe has in its version resource. The
// php.exe of a fake build is the fake PHP, the same for every patch, so
// its patch cannot live inside it.
const productVersionFile = "product-version.txt"

// newMachine returns a machine whose phpv folder has a space and non-ASCII
// letters in its path, with a version folder for each minor version of
// patches, whose php.exe has that patch.
func newMachine(t *testing.T, patches map[string]string) machine {
	t.Helper()

	root := filepath.Join(t.TempDir(), "phpv ñandú")

	for minor, patch := range patches {
		writePHP(t, filepath.Join(root, "versions", minor), patch)
	}

	return machine{root: root, project: t.TempDir(), uninstallKey: noUninstallEntries}
}

// writePHP writes a php.exe into dir whose patch is patch. An empty patch
// leaves it without one, like a php.exe without a version resource.
func writePHP(t *testing.T, dir, patch string) {
	t.Helper()

	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatalf("create %s: %v", dir, err)
	}

	files := map[string]string{"php.exe": "a php.exe"}
	if patch != "" {
		files[productVersionFile] = patch
	}

	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatalf("write %s in %s: %v", name, dir, err)
		}
	}
}

// readPatch reads the patch of the php.exe at path from the product
// version file beside it. Without that file it fails, as
// platform.ReadProductVersion does for a php.exe without a version
// resource.
func readPatch(path string) (string, error) {
	data, err := os.ReadFile(filepath.Join(filepath.Dir(path), productVersionFile))
	if err != nil {
		return "", err
	}

	return string(data), nil
}

// in returns the machine with phpv speaking lang.
func (m machine) in(lang string) machine {
	m.lang = lang

	return m
}

// colored returns the machine with stdout showing color.
func (m machine) colored() machine {
	m.color = true

	return m
}

// startedAs returns the machine with the program that runs named name, in
// the bin folder of the phpv folder, as the launcher is.
func (m machine) startedAs(name string) machine {
	m.executable = filepath.Join(m.root, "bin", name)

	return m
}

// runningFrom returns the machine whose running program is the file at
// path, with the version of phpv that it has.
func (m machine) runningFrom(path, version string) machine {
	m.executable = path
	m.phpvVersion = version

	return m
}

// withEnv returns the machine with the variable name set to value.
func (m machine) withEnv(name, value string) machine {
	m.env = maps.Clone(m.env)
	if m.env == nil {
		m.env = map[string]string{}
	}

	m.env[name] = value

	return m
}

// environOf returns the variables of env as name=value entries, in name
// order. It is never empty, which a process takes for its parent's
// environment: the real one never reaches a PHP that a test starts.
func environOf(env map[string]string) []string {
	entries := []string{"PHPV_TESTING=1"}

	for _, name := range slices.Sorted(maps.Keys(env)) {
		if env[name] != "" {
			entries = append(entries, name+"="+env[name])
		}
	}

	return entries
}

// run runs phpv with args on the machine.
func (m machine) run(args ...string) run {
	return runDeps(m.deps(args))
}

// deps returns the dependencies of a run of phpv args on the machine. Its
// downloads report every read, so a test sees the progress of a small file.
func (m machine) deps(args []string) app.Deps {
	env := map[string]string{"PHPV_HOME": m.root, "PATH": m.path, "PHPV_LANG": m.lang}
	maps.Copy(env, m.env)

	windows := m.windows
	if windows == nil {
		windows = &vcWindows{installed: platform.LinkerVersion{Major: 14, Minor: 44}}
	}

	deps := app.Deps{
		Args:             args,
		Stdin:            strings.NewReader(""),
		StdoutColor:      m.color,
		Getenv:           func(name string) string { return env[name] },
		Environ:          func() []string { return environOf(env) },
		ProductVersion:   readPatch,
		CheckVCRuntime:   windows.checkVCRuntime,
		HoldFile:         windows.holdFile,
		VerifySignature:  windows.verifySignature,
		OriginalFilename: windows.originalFilename,
		FolderAccess:     m.readFolderAccess,
		RunElevated:      windows.runElevated,
		Sources:          fakeSources(m.downloadsURL),
		ComposerURL:      m.composerURL,
		ReleasesURL:      m.releasesURL,
		Executable:       m.executable,
		Version:          m.phpvVersion,
		UserEnvKey:       m.userEnvKey,
		UninstallKey:     m.uninstallKey,
		Broadcast:        m.broadcast,
		Getwd:            func() (string, error) { return m.project, nil },
		VCRuntimeURLs:    []string{windows.url},
		Download:         download.Options{Backoff: time.Millisecond, ProgressEvery: -time.Nanosecond},
		LockWait:         m.lockWait,
		BusyWait:         busyWait,
		PHPWait:          m.phpWait,
	}

	// A question reaches the user where stdin and stderr are terminals.
	if m.typed != nil {
		deps.Stdin = strings.NewReader(*m.typed)
		deps.StdinIsTerminal = true
	}

	deps.StderrIsTerminal = m.stderrTerminal || m.typed != nil

	// Where stderr is a terminal for its line of progress, every read of a
	// download reports.
	if m.stderrTerminal {
		deps.Download.ProgressEvery = -time.Nanosecond
	}

	deps.Sources.Mirrors = m.mirrors

	return deps
}

// succeed runs phpv with args on the machine, and stops the test unless
// phpv exits with 0. It adds --verbose, so a command that a test needs
// for its setup and that fails prints its full error chain, not only the
// line that phpv shows a user.
func (m machine) succeed(t *testing.T, args ...string) {
	t.Helper()

	if got := m.run(append(slices.Clone(args), "--verbose")...); got.code != 0 {
		t.Fatalf("phpv %s --verbose = %+v, want exit 0", strings.Join(args, " "), got)
	}
}

func (m machine) current() string {
	return filepath.Join(m.root, "current")
}

// activate points current at minor, as phpv use does.
func (m machine) activate(t *testing.T, minor string) {
	t.Helper()

	if err := platform.SetJunction(m.current(), filepath.Join(m.root, "versions", minor)); err != nil {
		t.Fatalf("activate %s: %v", minor, err)
	}
}

// assertOutput fails unless the run of phpv args printed and exited as
// want.
func assertOutput(t *testing.T, args []string, got, want run) {
	t.Helper()

	if got != want {
		t.Errorf("phpv %v = exit %d, stdout %q, stderr %q, want exit %d, stdout %q, stderr %q",
			args, got.code, got.stdout, got.stderr, want.code, want.stdout, want.stderr)
	}
}

// printed is a run that exits 0 with stdout and nothing on stderr.
func printed(stdout string) run {
	return run{stdout: stdout}
}

// failed is a run that exits with code and stderr, and prints nothing on
// stdout.
func failed(code int, stderr string) run {
	return run{stderr: stderr, code: code}
}

// assertJSON fails unless phpv args exits with code and prints want as
// JSON on stdout, and nothing on stderr: with --json, the warnings are
// fields of the result.
func assertJSON(t *testing.T, m machine, args []string, code int, want any) {
	t.Helper()

	got := m.run(append(args, "--json")...)

	var document any
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
		t.Fatalf("phpv %v --json printed %q: %v", args, got.stdout, err)
	}

	if diff := cmp.Diff(want, document); got.code != code || got.stderr != "" || diff != "" {
		t.Errorf("phpv %v --json = exit %d, stderr %q, want exit %d and nothing on stderr; (-want +got):\n%s",
			args, got.code, got.stderr, code, diff)
	}
}

// errorJSON is the --json document of an error with code.
func errorJSON(code, message, hint string) map[string]any {
	return map[string]any{"error": map[string]any{"code": code, "message": message, "hint": hint}}
}

func TestList_PrintsTheInstalledVersionsAndMarksTheActiveOne(t *testing.T) {
	t.Parallel()

	none := newMachine(t, nil)
	one := newMachine(t, map[string]string{"8.5": "8.5.13"})
	one.activate(t, "8.5")

	two := newMachine(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	two.activate(t, "8.4")

	list := []string{"list"}
	assertOutput(t, list, none.run(list...), printed("No PHP version is installed. Install one with phpv install 8.5.\n"))
	assertOutput(t, list, none.in("es").run(list...), printed("No hay ninguna versión de PHP instalada. Instala una con phpv install 8.5.\n"))
	assertOutput(t, list, one.run(list...), printed("* 8.5  8.5.13\n"))
	assertOutput(t, list, two.in("es").run(list...), printed("* 8.4  8.4.16\n  8.5  8.5.13\n"))

	assertJSON(t, none, list, 0, map[string]any{"versions": []any{}})
	assertJSON(t, two, list, 0, map[string]any{"versions": []any{
		map[string]any{"minor": "8.4", "patch": "8.4.16", "active": true},
		map[string]any{"minor": "8.5", "patch": "8.5.13", "active": false},
	}})
}

func TestList_RemoteNamesTheUpdateOfAnOlderPatch(t *testing.T) {
	t.Parallel()

	server := phpbuildtest.NewServer(t,
		phpbuildtest.Build{Version: "8.4.16", Compiler: "vs17"},
		phpbuildtest.Build{Version: "8.5.13", Compiler: "vs17"},
	)
	server.SetSupport(t, map[string]string{"8.4": "security", "8.5": "stable"})

	m := newMachine(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.1"})
	m.downloadsURL = server.URL

	remote := []string{"list", "--remote"}
	assertOutput(t, remote, m.run(remote...), printed(""+
		"VERSION  LATEST  SUPPORT\n"+
		"8.4      8.4.16  security fixes only  installed\n"+
		"8.5      8.5.13  supported            8.5.1 installed: run phpv update 8.5\n"))
	assertOutput(t, remote, m.in("es").run(remote...), printed(""+
		"VERSIÓN  ÚLTIMA  SOPORTE\n"+
		"8.4      8.4.16  solo correcciones de seguridad  instalada\n"+
		"8.5      8.5.13  soportada                       8.5.1 instalada: ejecuta phpv update 8.5\n"))

	assertJSON(t, m, remote, 0, map[string]any{"versions": []any{
		map[string]any{"minor": "8.4", "patch": "8.4.16", "installed_patch": "8.4.16", "support": "security"},
		map[string]any{"minor": "8.5", "patch": "8.5.13", "installed_patch": "8.5.1", "support": "supported"},
	}})
}

func TestList_RemoteReportsAFailedDownload(t *testing.T) {
	t.Parallel()

	m := newMachine(t, nil)
	m.downloadsURL = phpbuildtest.NewServer(t).URL + "missing/"

	remote := []string{"list", "--remote"}
	assertOutput(t, remote, m.run(remote...), failed(1, consoletest.ErrorBlock("Could not download "+m.downloadsURL, "Check the internet connection, and the proxy in HTTPS_PROXY, then try again")))
	assertOutput(t, remote, m.in("es").run(remote...), failed(1, consoletest.ErrorBlock("No se pudo descargar "+m.downloadsURL, "Revisa la conexión a internet y el proxy de HTTPS_PROXY, y vuelve a intentarlo")))
	assertJSON(t, m, remote, 1, errorJSON("download_failed", "Could not download "+m.downloadsURL,
		"Check the internet connection, and the proxy in HTTPS_PROXY, then try again"))
}

func TestCurrent_PrintsTheActivePatchOrSuggestsUse(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	current := []string{"current"}

	assertOutput(t, current, m.run(current...), failed(1, consoletest.ErrorBlock("No PHP version is active", "Choose one with phpv use, like phpv use 8.5")))
	assertOutput(t, current, m.in("es").run(current...), failed(1, consoletest.ErrorBlock("Ninguna versión de PHP está activa", "Elige una con phpv use, como phpv use 8.5")))
	assertJSON(t, m, current, 1, errorJSON("no_active_version", "No PHP version is active",
		"Choose one with phpv use, like phpv use 8.5"))

	m.activate(t, "8.5")

	assertOutput(t, current, m.run(current...), printed("8.5.13\n"))
	assertOutput(t, current, m.in("es").run(current...), printed("8.5.13\n"))
	assertJSON(t, m, current, 0, map[string]any{"minor": "8.5", "patch": "8.5.13"})
}

func TestUse_SwitchesTheActiveVersion(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	m.activate(t, "8.4")
	m.path = m.current()

	assertOutput(t, []string{"use", "8.5"}, m.run("use", "8.5"), printed("Using PHP 8.5 (8.5.13).\n"))

	target, err := platform.ReadJunction(m.current())
	if want := filepath.Join(m.root, "versions", "8.5"); err != nil || filepath.Clean(target) != want {
		t.Errorf("after phpv use 8.5, current points at %q, %v, want %q", target, err, want)
	}

	assertOutput(t, []string{"current"}, m.run("current"), printed("8.5.13\n"))
	assertOutput(t, []string{"use", "8.4"}, m.in("es").run("use", "8.4"), printed("Usando PHP 8.4 (8.4.16).\n"))
	assertJSON(t, m, []string{"use", "8.5"}, 0,
		map[string]any{"minor": "8.5", "patch": "8.5.13", "path_warning": "", "other_php": ""})
}

func TestUse_WarnsOnStderrWhenPHPInThePathIsNotTheActiveOne(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})
	other := filepath.Join(t.TempDir(), "other php")
	writePHP(t, other, "7.4.33")

	use := []string{"use", "8.5"}

	assertOutput(t, use, m.run(use...), run{stdout: "Using PHP 8.5 (8.5.13).\n",
		stderr: "No php.exe is in the PATH. Run phpv setup, then open a new terminal.\n"})
	assertOutput(t, use, m.in("es").run(use...), run{stdout: "Usando PHP 8.5 (8.5.13).\n",
		stderr: "No hay ningún php.exe en el PATH. Ejecuta phpv setup y abre una terminal nueva.\n"})
	assertJSON(t, m, use, 0,
		map[string]any{"minor": "8.5", "patch": "8.5.13", "path_warning": "php_not_in_path", "other_php": ""})

	m.path = other + string(os.PathListSeparator) + m.current()

	assertOutput(t, use, m.run(use...), run{stdout: "Using PHP 8.5 (8.5.13).\n",
		stderr: "The first php.exe in the PATH is not the active one: it is in " + other + ".\n"})
	assertOutput(t, use, m.in("es").run(use...), run{stdout: "Usando PHP 8.5 (8.5.13).\n",
		stderr: "El primer php.exe del PATH no es el de la versión activa: está en " + other + ".\n"})
	assertJSON(t, m, use, 0,
		map[string]any{"minor": "8.5", "patch": "8.5.13", "path_warning": "other_php_first", "other_php": other})
}

func TestUse_NamesTheMinorVersionOnceWhenItsPatchCannotBeRead(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.4": "8.4.16"})
	writePHP(t, filepath.Join(m.root, "versions", "8.5"), "")
	m.path = m.current()

	use := []string{"use", "8.5"}
	assertOutput(t, use, m.run(use...), printed("Using PHP 8.5.\n"))
	assertOutput(t, use, m.in("es").run(use...), printed("Usando PHP 8.5.\n"))
	assertJSON(t, m, use, 0, map[string]any{"minor": "8.5", "patch": "", "path_warning": "", "other_php": ""})
	assertOutput(t, []string{"current"}, m.run("current"), printed("8.5\n"))
}

func TestUse_RefusesAVersionThatIsNotInstalled(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.4": "8.4.16"})
	m.activate(t, "8.4")

	use := []string{"use", "8.6"}
	assertOutput(t, use, m.run(use...), failed(1, consoletest.ErrorBlock("PHP 8.6 is not installed", "Install it with phpv install 8.6")))
	assertOutput(t, use, m.in("es").run(use...), failed(1, consoletest.ErrorBlock("PHP 8.6 no está instalada", "Instálala con phpv install 8.6")))
	assertJSON(t, m, use, 1, errorJSON("version_not_installed", "PHP 8.6 is not installed", "Install it with phpv install 8.6"))
	assertOutput(t, []string{"current"}, m.run("current"), printed("8.4.16\n"))
}

func TestUse_LeavesACurrentThatIsARealFolder(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})
	writePHP(t, m.current(), "a PHP that phpv did not install")

	use := []string{"use", "8.5"}
	assertOutput(t, use, m.run(use...), failed(1, consoletest.ErrorBlock(consoletest.Piece(m.current())+" is a real folder, not the link that phpv switches", "Move that folder out of the phpv folder, then run the command again")))
	assertOutput(t, use, m.in("es").run(use...), failed(1, consoletest.ErrorBlock(consoletest.Piece(m.current())+" es una carpeta real, no el enlace que phpv cambia", "Mueve esa carpeta fuera de la carpeta de phpv y vuelve a ejecutar el comando")))
	assertJSON(t, m, use, 1, errorJSON("current_not_junction", m.current()+" is a real folder, not the link that phpv switches",
		"Move that folder out of the phpv folder, then run the command again"))

	if patch, err := readPatch(filepath.Join(m.current(), "php.exe")); err != nil || patch != "a PHP that phpv did not install" {
		t.Errorf("phpv use changed the real current folder: %q, %v", patch, err)
	}
}

func TestVersions_BadUsageExitsTwo(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})

	cases := []struct {
		args   []string
		stderr string
		code   string
	}{
		{args: []string{"use", "8.5.13"}, code: "version_invalid",
			stderr: consoletest.ErrorBlock("\"8.5.13\" is not a minor version of PHP", "Give a minor version, like 8.5")},
		{args: []string{"use", "latest"}, code: "version_invalid",
			stderr: consoletest.ErrorBlock("\"latest\" is not a minor version of PHP", "Give a minor version, like 8.5")},
		{args: []string{"use"}, code: "usage",
			stderr: consoletest.ErrorBlock("The number of arguments of \"phpv use\" must be 1", "Run phpv use --help")},
		{args: []string{"list", "8.5"}, code: "usage",
			stderr: consoletest.ErrorBlock("The number of arguments of \"phpv list\" must be 0", "Run phpv list --help")},
		{args: []string{"current", "--remote"}, code: "usage",
			stderr: consoletest.ErrorBlock("Unknown flag \"--remote\"", "Run phpv current --help")},
		{args: []string{"install", "8.5.13"}, code: "version_invalid",
			stderr: consoletest.ErrorBlock("\"8.5.13\" is not a minor version of PHP", "Give a minor version, like 8.5")},
	}

	for _, tc := range cases {
		assertOutput(t, tc.args, m.run(tc.args...), failed(2, tc.stderr))

		spanishRun := m.in("es").run(tc.args...)
		if spanishRun.code != 2 || spanishRun.stderr == tc.stderr {
			t.Errorf("phpv %v in Spanish = exit %d, stderr %q, want exit 2 in Spanish", tc.args, spanishRun.code, spanishRun.stderr)
		}

		got := m.run(append(tc.args, "--json")...)

		var document struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(got.stdout), &document); err != nil || got.code != 2 || document.Error.Code != tc.code {
			t.Errorf("phpv %v --json = exit %d, %q, %v, want exit 2 and code %q", tc.args, got.code, got.stdout, err, tc.code)
		}
	}

	if _, err := os.Stat(m.current()); err == nil {
		t.Errorf("a bad usage of phpv created %s", m.current())
	}
}

func TestVersions_WithoutAPhpvFolderSaysWhatToSet(t *testing.T) {
	t.Parallel()

	// Neither PHPV_HOME nor LOCALAPPDATA is set.
	var nowhere machine

	message := "Neither PHPV_HOME nor LOCALAPPDATA is set"
	hint := "Set PHPV_HOME to the folder where phpv keeps its PHP versions"
	spanishMessage := "Ni PHPV_HOME ni LOCALAPPDATA están definidas"
	spanishHint := "Define PHPV_HOME con la carpeta donde phpv guarda sus versiones de PHP"

	for _, args := range [][]string{{"list"}, {"list", "--remote"}, {"current"}, {"use", "8.5"}, {"install", "8.5"}} {
		assertOutput(t, args, nowhere.run(args...), failed(1, consoletest.ErrorBlock(message, hint)))
		assertOutput(t, args, nowhere.in("es").run(args...), failed(1, consoletest.ErrorBlock(spanishMessage, spanishHint)))
		assertJSON(t, nowhere, args, 1, errorJSON("no_home", message, hint))
	}
}

// fakeSources returns the sources of a fake downloads.php.net at
// downloads: its listings, its releases.json and its support document,
// and no mirror, so no run reaches a real host. Empty downloads means the
// sources of the release.
func fakeSources(downloads string) phpbuild.Sources {
	if downloads == "" {
		return phpbuild.Sources{}
	}

	return phpbuild.Sources{
		Downloads:    downloads,
		ReleasesJSON: downloads + "releases/releases.json",
		Branches:     downloads + phpbuildtest.BranchesPath,
	}
}
