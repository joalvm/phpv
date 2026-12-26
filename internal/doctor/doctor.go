// Package doctor reports why PHP or Composer may not run as phpv sets them
// up: what runs before them in the PATH of a terminal, the Composer
// launcher, a version without its php.exe, the VC++ runtime, the php.ini
// that PHP reads, the extensions that the project in the working folder asks
// for, and the accounts that can change the phpv folder. It only reads. Its
// use case never prints: commands.go turns its report into the lines and the
// document that the user reads.
package doctor

import (
	"cmp"
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/versions"
)

// Options is what a Service takes from the process that runs phpv, so a
// test can stand in for it.
type Options struct {
	// Getenv reads the environment of the running process, whose PATH is the
	// one that a terminal gives the programs it runs.
	Getenv func(string) string

	// Environ returns the environment that PHP starts from, and where the
	// checks read PHPRC and PHP_INI_SCAN_DIR: os.Environ in production. Nil
	// means os.Environ.
	Environ func() []string

	// Getwd returns the working folder, where the check of the project's
	// extensions reads composer.json and composer.lock: os.Getwd in
	// production. Nil means os.Getwd.
	Getwd func() (string, error)

	// UserEnvKey is the registry key, below HKEY_CURRENT_USER, that holds the
	// user environment: platform.UserEnvironmentKey in production, a
	// throwaway key in tests. Empty means no user environment to read.
	UserEnvKey string

	// Version is the version of this phpv, as phpv --version prints it: the
	// version that the copy of the launcher is compared with.
	Version string

	// Composer reads the state of the launcher. The checks download nothing,
	// so it needs no more than the phpv folder.
	Composer *composer.Service

	// CheckVCRuntime compares the VC++ runtime that a php.exe needs with the
	// one Windows has, as platform.CheckSystemVCRuntime does.
	CheckVCRuntime func(phpExe string) (platform.VCRuntime, error)

	// VCRuntimeURL is the URL of the installer of the VC++ runtime, which the
	// hint of a runtime that is missing or old gives. Empty means Microsoft's
	// permanent link to the latest one.
	VCRuntimeURL string

	// PHPWait is how long a run of PHP may take before the check that
	// started it stops it. Zero means the default of phpexec.
	PHPWait time.Duration

	// FolderAccess reads which accounts can change a folder, as
	// platform.ReadFolderAccess does. Nil means platform.ReadFolderAccess.
	FolderAccess func(folder string) (platform.FolderAccess, error)
}

// Service runs the checks of phpv doctor over one phpv folder.
type Service struct {
	home home.Home
	opts Options
}

// New returns the Service of the phpv folder of h.
func New(h home.Home, opts Options) *Service {
	opts.VCRuntimeURL = cmp.Or(opts.VCRuntimeURL, versions.VCRedistURL)

	if opts.Environ == nil {
		opts.Environ = os.Environ
	}

	if opts.Getwd == nil {
		opts.Getwd = os.Getwd
	}

	if opts.FolderAccess == nil {
		opts.FolderAccess = platform.ReadFolderAccess
	}

	return &Service{home: h, opts: opts}
}

// Run runs every check, in the order of the spec, and returns their report.
// A check that cannot run is a problem of the report, never an error, so one
// broken check hides none of the others. ctx stops the PHP that the checks
// start: php_ini_read and project_extensions share one start of it. Run
// changes nothing: it takes no lock and writes no file.
func (s *Service) Run(ctx context.Context) Report {
	started := s.startPHP(ctx)

	return Report{Checks: []Result{
		s.phpInPath(),
		s.composerInPath(),
		s.launcher(),
		s.versionFolders(),
		s.vcRuntime(),
		s.phpIniRead(started),
		s.phpIniCurrent(),
		s.phpIniEdited(),
		s.projectExtensions(started),
		s.homeAccess(),
	}}
}

// startPHP returns the one start of the active PHP that the checks which read
// it share, as a shell starts it. PHP starts on the first call, and every
// call after returns what that start gave, whether a report or an error, so
// a run starts PHP once, or never when no check asks.
func (s *Service) startPHP(ctx context.Context) func() (phpexec.Report, error) {
	exe := filepath.Join(s.home.CurrentPath(), "php.exe")

	return sync.OnceValues(func() (phpexec.Report, error) {
		return s.php(exe).Report(ctx)
	})
}

// php returns the PHP at exe, which starts from the environment of the run
// and is stopped after the wait of the Service.
func (s *Service) php(exe string) phpexec.PHP {
	return phpexec.NewWithEnviron(exe, s.opts.Environ).WithWait(s.opts.PHPWait)
}
