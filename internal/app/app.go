// Package app is the top of phpv. For each run it builds the translator
// in the chosen language, the console and the root command, runs the
// command, and turns its result into an exit code. Only cmd/phpv calls
// it, and no package imports it.
package app

import (
	"context"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/project"
	"github.com/joalvm/phpv/internal/selfupdate"
	"github.com/joalvm/phpv/internal/setup"
	"github.com/joalvm/phpv/internal/versions"
)

// Deps is what a run of phpv takes from the process. cmd/phpv fills it
// from the real process; a test fills it with buffers and a fake
// environment, so tests run in parallel.
type Deps struct {
	// Args are the arguments after the program name.
	Args   []string
	Stdout io.Writer
	Stderr io.Writer

	// Executable is the path of the running program, or empty when it is
	// unknown. cmd/phpv reads it with os.Executable. A program that is
	// named composer is the launcher of Composer, not phpv.
	Executable string

	// Version is the version that phpv --version prints, and that the
	// launcher takes. Empty means the version go build stamped in the
	// binary; a test gives its own, since a test binary has none.
	Version string

	// Getwd returns the working folder, where phpv sync reads the
	// files of a Composer project. cmd/phpv passes os.Getwd; a test, the
	// folder of its project.
	Getwd func() (string, error)

	// Stdin is where a question reads its answer.
	Stdin io.Reader

	// StdinIsTerminal reports that Stdin is a terminal, where someone can
	// answer a question. cmd/phpv reads it with platform.IsTerminal; a
	// test, which cannot make a terminal, sets it.
	StdinIsTerminal bool

	// StdoutIsTerminal reports that Stdout is a terminal, where the full
	// screen of phpv can draw. cmd/phpv reads it with platform.IsTerminal; a
	// test sets it.
	StdoutIsTerminal bool

	// StderrIsTerminal reports that Stderr is a terminal, where a question
	// shows and a download shows its progress in one line that it rewrites.
	// cmd/phpv reads it with platform.IsTerminal; a test sets it.
	StderrIsTerminal bool

	// StdoutWidth returns how many columns the terminal of Stdout has now, and
	// StderrWidth the one of Stderr, or 0 when the stream is no terminal, as
	// nil does. cmd/phpv reads them with platform.TerminalWidth; a test sets
	// them.
	StdoutWidth func() int
	StderrWidth func() int

	// StdoutColor reports that Stdout shows color, which a run still
	// turns off for --json, --no-color and a NO_COLOR with a value.
	// cmd/phpv reads it with platform.EnableColor; a test sets it.
	StdoutColor bool

	// StderrColor is the same for Stderr, where the errors and the questions
	// print. The two streams are apart: stdout may be a terminal while
	// stderr is a file. cmd/phpv reads it with platform.EnableColor; a test
	// sets it.
	StderrColor bool

	// Getenv reads one environment variable, like os.Getenv.
	Getenv func(string) string

	// Environ returns the whole environment, like os.Environ. phpv doctor
	// starts PHP from it, and reads PHPRC and PHP_INI_SCAN_DIR in it. Nil
	// means os.Environ.
	Environ func() []string

	// LockWait is how long install, update, use, uninstall, ext, ini and the
	// full screen wait for another phpv to release the lock of the phpv folder;
	// zero is the wait that the home package defaults to, 10 seconds.
	// cmd/phpv leaves it zero; a test sets it in milliseconds, so a lock
	// held by another phpv does not cost seconds, or to minutes, so two runs
	// that wait for each other do not give up.
	LockWait time.Duration

	// PHPWait is how long a run of PHP that a command starts for itself may
	// take, like the check of a new php.ini, before phpv stops it; zero is
	// the wait that the phpexec package defaults to, 30 seconds. The PHP of
	// the Composer launcher has no bound. cmd/phpv leaves it zero; a test
	// sets it in milliseconds, so a PHP that never ends costs no seconds.
	PHPWait time.Duration

	// Now is the clock that measures how long the steps of a command take, as
	// the download of install and the write of a php.ini. Nil is time.Now;
	// a test sets one that advances by a fixed time, so the times that a
	// command prints are the same on every run.
	Now func() time.Time

	// Interruptible returns a context that ends when the user presses Ctrl-C,
	// and the function that gives Ctrl-C back its meaning, which is to end
	// the program. cmd/phpv passes one over the signals of the process, and a
	// download of a file uses it, as download.Options.Interruptible says. Nil
	// leaves Ctrl-C alone; a test passes a context that it ends.
	Interruptible func(ctx context.Context) (context.Context, context.CancelFunc)

	// UILanguage is the user's UI language, like es-ES, or empty.
	UILanguage string

	// ProductVersion reads the product version of an executable, like
	// 8.5.13 for a php.exe. cmd/phpv passes platform.ReadProductVersion;
	// a test, whose php.exe has no version resource, its own.
	ProductVersion func(path string) (string, error)

	// CheckVCRuntime compares the VC++ runtime that a php.exe needs with
	// the one Windows has. cmd/phpv passes platform.CheckSystemVCRuntime;
	// a test, its own, so a fake build needs no real runtime.
	CheckVCRuntime func(phpExe string) (platform.VCRuntime, error)

	// HoldFile keeps a file from being written, deleted or renamed until
	// the Closer it returns is closed. cmd/phpv passes platform.HoldFile;
	// a test, its own.
	HoldFile func(path string) (io.Closer, error)

	// VerifySignature checks that signer made the valid Authenticode
	// signature of a file. cmd/phpv passes platform.VerifySignature; a
	// test, its own.
	VerifySignature func(path, signer string) error

	// OriginalFilename returns the OriginalFilename string of the version
	// resource of a file. cmd/phpv passes platform.ReadOriginalFilename; a
	// test, its own.
	OriginalFilename func(path string) (string, error)

	// FolderAccess reads which accounts can change a folder. cmd/phpv
	// passes platform.ReadFolderAccess; a test, its own, so that no report
	// of phpv doctor depends on the access list of a temporary folder. Nil
	// means platform.ReadFolderAccess.
	FolderAccess func(folder string) (platform.FolderAccess, error)

	// RunElevated runs a program as administrator and returns its exit
	// code. cmd/phpv passes platform.RunElevated; a test, its own, so no
	// test runs the real installer of the VC++ runtime.
	RunElevated func(path string, args []string) (int, error)

	// Sources says where the index and the PHP builds come from. Zero
	// means phpbuild.DefaultSources; a test gives its fake servers.
	Sources phpbuild.Sources

	// VCRuntimeURLs are the links of the installer of the VC++ runtime.
	// Empty means Microsoft's; a test gives its fake server. phpv doctor
	// gives the first.
	VCRuntimeURLs []string

	// ComposerURL is the base URL of getcomposer.org, where the release
	// list and the files of Composer sit. Empty means getcomposer.org; a
	// test gives its fake server.
	ComposerURL string

	// PackagistURL is the base URL of packagist.org, where the search of
	// packages asks. Empty means packagist.org; a test gives its fake server.
	PackagistURL string

	// UserEnvKey is the registry key, below HKEY_CURRENT_USER, that holds
	// the user environment, where phpv setup puts the PATH and PHPV_HOME.
	// cmd/phpv passes platform.UserEnvironmentKey; a test passes a
	// throwaway key. phpv setup stops without one, so a test that gives
	// none never reaches the real environment.
	UserEnvKey string

	// Broadcast tells Windows that the user environment changed.
	// cmd/phpv passes platform.BroadcastEnvironmentChange; a test, a
	// counter. phpv setup stops without it.
	Broadcast func() error

	// ExplainDoubleClick makes a run give cobra the text that a double click
	// on phpv.exe shows. cobra keeps that text in package variables, which
	// only the real process may write: a test leaves it false, so its
	// parallel runs share no variable. cmd/phpv sets it.
	ExplainDoubleClick bool

	// ReleasesURL is the URL of the releases of phpv, where phpv
	// self-update reads the latest checksums.txt and downloads the zip.
	// cmd/phpv gives the releases of phpv on GitHub; a test gives its fake
	// server. Without one, phpv self-update has nothing to read.
	ReleasesURL string

	// UninstallKey is the registry key, below HKEY_CURRENT_USER and below
	// HKEY_LOCAL_MACHINE, where Windows lists installed programs and WinGet
	// the packages it installed, which phpv self-update leaves to WinGet.
	// cmd/phpv passes platform.UninstallKey; a test passes a throwaway key.
	// Without one, phpv self-update stops before it reads anything.
	UninstallKey string

	// Download tunes every download. Its zero value holds the production
	// timeouts and retries; a test sets their waits in milliseconds.
	Download download.Options

	// progress is where the download clients of a run report how far a file
	// is. Run sets it from the console, so the launcher, which downloads
	// nothing, and phpv doctor leave it nil.
	progress func(download.Progress)
}

// Run runs phpv once with deps and returns its exit code. Started under
// the name composer, it runs the launcher of Composer instead.
func Run(deps Deps) int {
	if isLauncher(deps.Executable) {
		return launch(deps)
	}

	// cobra reads os.Args when it gets nil, so no arguments are an empty
	// slice.
	args := deps.Args
	if args == nil {
		args = []string{}
	}

	translator := newTranslator(deps)
	out := newConsole(deps, readGlobalFlags(args), translator)
	deps.progress = progressReporter(out)

	if deps.ExplainDoubleClick {
		explainDoubleClick(translator)
	}

	if !readsOnly(args) {
		cleanOldPhpv(deps, out)
	}

	root := newRoot(translator, out, deps)
	root.SetArgs(args)
	root.SetOut(platform.UntilUnread(deps.Stdout))
	root.SetErr(platform.UntilUnread(deps.Stderr))

	return out.Report(execute(root, args), errorTable())
}

// errorTable maps the errors that every command shares, like a phpv
// folder that no variable names, and then the errors of each feature.
// phpini comes after versions, whose rows read an error of the phpv
// folder or of a version name first, and composer comes after them, with the
// rows of versions for a lock and a checksum that read right for it too.
// setup comes next: the launcher that Windows keeps in use is a composer
// error. project comes next, with the one error that only it raises.
// selfupdate comes last: a download whose sum does not match reads as a
// versions error before it.
func errorTable() console.Table {
	shared := console.Table{
		console.Sentinel(home.ErrNoRoot, console.UserError{Code: "no_home", MessageKey: "app.no_home", HintKey: "app.no_home_hint"}),
		console.Sentinel(download.ErrInterrupted, console.UserError{Code: "interrupted", MessageKey: "app.interrupted"}),
		console.Typed(func(e *phpexec.TimeoutError) console.UserError {
			return console.UserError{Code: "php_timeout", MessageKey: "app.php_timeout", MessageArgs: []any{e.Exe, e.Wait.Seconds()}, HintKey: "app.php_timeout_hint"}
		}),
		console.Typed(func(e *home.ReadOnlyError) console.UserError {
			return console.UserError{Code: "file_read_only", MessageKey: "app.file_read_only", MessageArgs: []any{e.Path}, HintKey: "app.file_read_only_hint"}
		}),
		console.Typed(func(e *home.DamagedError) console.UserError {
			return console.UserError{Code: "version_damaged", MessageKey: "app.version_damaged", MessageArgs: []any{e.Minor}, HintKey: "app.version_damaged_hint", HintArgs: []any{e.Minor, e.Minor}}
		}),
		console.Typed(func(e *platform.WriteError) console.UserError { return writeFailed(e.Path) }),
		console.Typed(func(e *download.ReplaceError) console.UserError { return writeFailed(e.Dest) }),
	}

	return slices.Concat(shared, versions.ErrorTable(), phpini.ErrorTable(), composer.ErrorTable(), project.ErrorTable(), setup.ErrorTable(), selfupdate.ErrorTable())
}

// writeFailed is the user error of a file that this machine did not let
// phpv write. It comes before the rows of every feature, which would blame
// the download that the file came from.
func writeFailed(path string) console.UserError {
	return console.UserError{Code: "write_failed", MessageKey: "app.write_failed", MessageArgs: []any{path}, HintKey: "app.write_failed_hint"}
}

// homepage is where the User-Agent of phpv sends who reads it.
const homepage = "https://github.com/joalvm/phpv"

// newClient returns the download client of a run: the options of deps, with
// the wait of the run for a busy destination, its report, its Ctrl-C, and the
// name and version of phpv, which every request carries.
func newClient(deps Deps) *download.Client {
	options := deps.Download
	options.UserAgent = "phpv/" + deps.version() + " (+" + homepage + ")"
	options.Progress = deps.progress
	options.Interruptible = deps.Interruptible

	return download.New(options)
}

// composerService returns what builds the Service of the composer commands
// from deps when one of them runs.
func composerService(deps Deps, out *console.Console) func() (*composer.Service, error) {
	return func() (*composer.Service, error) {
		root, err := home.Resolve(deps.Getenv)
		if err != nil {
			return nil, err
		}

		h := home.New(root, home.Options{LockWait: deps.LockWait, ProductVersion: deps.ProductVersion, Left: traceLeft(out)})

		return newComposer(deps, h, newClient(deps)), nil
	}
}

// newComposer returns the Service of Composer in the phpv folder h, with the
// binary of this run as the launcher that installing or updating Composer
// copies when bin\composer.exe is missing.
func newComposer(deps Deps, h home.Home, client *download.Client) *composer.Service {
	return composer.New(h, client, deps.ComposerURL).
		WithPackagist(deps.PackagistURL).
		WithPHPWait(deps.PHPWait).
		WithClock(deps.Now).
		WithLauncher(deps.Executable, deps.version())
}

// phpiniService returns what builds the Service of the ext and ini
// commands from deps when one of them runs. Its text editor is the program
// of EDITOR, with the streams of the run.
func phpiniService(deps Deps, out *console.Console) func() (*phpini.Service, error) {
	return func() (*phpini.Service, error) {
		root, err := home.Resolve(deps.Getenv)
		if err != nil {
			return nil, err
		}

		editor := platform.Editor{Command: deps.Getenv("EDITOR"), Stdin: deps.Stdin, Stdout: deps.Stdout, Stderr: deps.Stderr}

		h := home.New(root, home.Options{LockWait: deps.LockWait, ProductVersion: deps.ProductVersion, Left: traceLeft(out)})

		return phpini.New(h).WithEditor(editor).WithPHPWait(deps.PHPWait).WithClock(deps.Now), nil
	}
}

// projectService returns what builds the Service of phpv sync from deps when
// it runs. It turns extensions on through the Service of phpini, which needs
// no editor.
func projectService(deps Deps, out *console.Console) func() (*project.Service, error) {
	return func() (*project.Service, error) {
		root, err := home.Resolve(deps.Getenv)
		if err != nil {
			return nil, err
		}

		h := home.New(root, home.Options{LockWait: deps.LockWait, ProductVersion: deps.ProductVersion, Left: traceLeft(out)})
		ini := phpini.New(h).WithPHPWait(deps.PHPWait).WithClock(deps.Now)

		return project.New(h, ini, newComposer(deps, h, newClient(deps))), nil
	}
}

// versionsService returns what builds the Service of the version commands
// from deps when one of them runs: the help and --version of phpv need no
// phpv folder.
func versionsService(deps Deps, out *console.Console) func() (*versions.Service, error) {
	return func() (*versions.Service, error) {
		root, err := home.Resolve(deps.Getenv)
		if err != nil {
			return nil, err
		}

		h := home.New(root, home.Options{LockWait: deps.LockWait, ProductVersion: deps.ProductVersion, Left: traceLeft(out)})
		client := newClient(deps)

		return versions.New(h, versions.Options{
			ProductVersion:   deps.ProductVersion,
			CheckVCRuntime:   deps.CheckVCRuntime,
			HoldFile:         deps.HoldFile,
			VerifySignature:  deps.VerifySignature,
			OriginalFilename: deps.OriginalFilename,
			RunElevated:      deps.RunElevated,
			Client:           client,
			Sources:          deps.Sources,
			VCRuntimeURLs:    deps.VCRuntimeURLs,
			Getenv:           deps.Getenv,
			Composer:         newComposer(deps, h, client),
			PHPWait:          deps.PHPWait,
			Now:              deps.Now,
		}), nil
	}
}

// newConsole returns the console of one run: the streams of deps, and the
// global flags, which cobra has not parsed yet.
func newConsole(deps Deps, flags globalFlags, translator *i18n.Translator) *console.Console {
	// A box draws on the terminal of stderr itself, not on a writer over it.
	errOut := deps.Stderr
	if !deps.StderrIsTerminal {
		errOut = platform.UntilUnread(deps.Stderr)
	}

	return console.New(console.Options{
		Stdout:           platform.UntilUnread(deps.Stdout),
		Stderr:           errOut,
		Stdin:            deps.Stdin,
		StdinIsTerminal:  deps.StdinIsTerminal,
		StderrIsTerminal: deps.StderrIsTerminal,
		Yes:              flags.yes,
		Translator:       translator,
		JSON:             flags.json,
		Color:            showColor(deps, flags),
		StderrColor:      showStderrColor(deps, flags),
		Verbose:          flags.verbose,
		Width:            deps.StdoutWidth,
		StderrWidth:      deps.StderrWidth,
	})
}

// showColor reports whether the console of a run paints: stdout shows
// color, the run asks for no JSON and no --no-color, and NO_COLOR has no
// value. A NO_COLOR that is empty leaves color on, as no-color.org says.
func showColor(deps Deps, flags globalFlags) bool {
	return paints(deps.StdoutColor, deps, flags)
}

// showStderrColor is showColor for stderr.
func showStderrColor(deps Deps, flags globalFlags) bool {
	return paints(deps.StderrColor, deps, flags)
}

// paints reports whether a stream that shows color gets it in this run.
func paints(shows bool, deps Deps, flags globalFlags) bool {
	return shows && !flags.json && !flags.noColor && deps.Getenv("NO_COLOR") == ""
}

// newTranslator builds the translator of the chosen language from the
// translation files embedded in phpv. Choose returns only a language of
// the list, so its only failure is a broken translation file: a mistake
// in phpv's own files that no input can cause, and that the test of the
// translation files catches first.
func newTranslator(deps Deps) *i18n.Translator {
	lang := i18n.Choose(deps.Getenv, deps.UILanguage)

	translator, err := i18n.New(lang)
	if err != nil {
		panic(fmt.Sprintf("app: build the translator: %v", err))
	}

	return translator
}
