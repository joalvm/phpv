// Package setup makes a machine ready for phpv with one command, phpv
// setup: it puts the folders of phpv, and the one of the commands of
// Composer's global packages, in the user PATH, saves PHPV_HOME, copies phpv
// as the launcher of Composer when Composer is installed, migrates a
// PowerShell phpv installation, and warns about every other PHP that the PATH
// finds. Each step changes only what is missing, so a second run changes
// nothing. Its use case never prints: commands.go turns its result and its
// errors into what the user reads.
package setup

import (
	"context"
	"time"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/platform"
)

// homeVariable is the user variable that holds the phpv folder.
const homeVariable = "PHPV_HOME"

// Options is what a Service takes from the process that runs phpv. A
// Service refuses to run, before it writes anything, without every field
// but Version and PHPWait, so a test that forgets one never reaches the
// real registry.
type Options struct {
	// UserEnvKey is the registry key, below HKEY_CURRENT_USER, that holds
	// the user environment: platform.UserEnvironmentKey in production, a
	// throwaway key in tests.
	UserEnvKey string

	// Broadcast tells Windows that the user environment changed:
	// platform.BroadcastEnvironmentChange in production, a counter in
	// tests.
	Broadcast func() error

	// Executable is the path of the running phpv binary, which becomes the
	// launcher of Composer.
	Executable string

	// Version is the version of the running phpv, which the launcher
	// records.
	Version string

	// Composer copies the launcher.
	Composer *composer.Service

	// Getenv reads the environment of the running process, whose PATH finds
	// the other PHPs.
	Getenv func(string) string

	// PHPWait is how long a run of PHP may take when a migration checks a
	// new php.ini. Zero means the default of phpexec.
	PHPWait time.Duration
}

// Service runs the steps of phpv setup in one phpv folder.
type Service struct {
	home home.Home
	opts Options
}

// New returns the Service of the phpv folder of h.
func New(h home.Home, opts Options) *Service {
	return &Service{home: h, opts: opts}
}

// PathResult is what a run did to the user PATH: the entries it added, in
// the order of the PATH after the run, and the entries it took out.
type PathResult struct {
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
}

// HomeResult is PHPV_HOME: its value, and whether the run saved it.
type HomeResult struct {
	Value string `json:"value"`
	Saved bool   `json:"saved"`
}

// LauncherResult is the launcher of Composer: its path, whether the run
// copied it, and whether it skipped the copy because Composer is not
// installed. A run copies the launcher only with Composer: a composer.exe
// without it would hide another Composer that the PATH finds.
type LauncherResult struct {
	Path    string `json:"path"`
	Copied  bool   `json:"copied"`
	Skipped bool   `json:"skipped"`
}

// Result is what phpv setup did, as its --json document holds it. Migration
// is nil, which prints as null, when no PowerShell phpv installation was
// recognized.
type Result struct {
	Path      PathResult     `json:"path"`
	PhpvHome  HomeResult     `json:"phpv_home"`
	Launcher  LauncherResult `json:"launcher"`
	Migration *Migration     `json:"migration"`
	OtherPHP  []string       `json:"other_php"`

	// announceErr is the error of the broadcast, which no step needs: new
	// terminals read the change at the next sign-in all the same.
	announceErr error
}

// complete reports whether the Service holds every option that a step
// reads, so Run knows it before the first step writes the registry, a folder
// or a file.
func (s *Service) complete() bool {
	o := s.opts

	return o.UserEnvKey != "" && o.Broadcast != nil && o.Executable != "" &&
		o.Composer != nil && o.Getenv != nil
}

// Run does the steps of phpv setup in order, and stops at the first that
// fails. A step that fails after another changed the user environment still
// announces that change, so new terminals see what was done.
func (s *Service) Run(ctx context.Context) (Result, error) {
	if !s.complete() {
		return Result{}, errIncomplete
	}

	result := Result{
		Path:     PathResult{Added: []string{}, Removed: []string{}},
		PhpvHome: HomeResult{Value: s.home.Root()},
		Launcher: LauncherResult{Path: s.home.LauncherPath()},
		OtherPHP: []string{},
	}

	err := s.steps(ctx, &result)

	if len(result.Path.Added) > 0 || len(result.Path.Removed) > 0 || result.PhpvHome.Saved {
		result.announceErr = s.opts.Broadcast()
	}

	return result, err
}

// steps does the steps of phpv setup, and records in result what each
// changed.
func (s *Service) steps(ctx context.Context, result *Result) error {
	env := platform.NewUserEnv(s.opts.UserEnvKey)

	if err := s.putOnPath(env, result); err != nil {
		return err
	}

	if err := s.saveHome(env, result); err != nil {
		return err
	}

	if err := s.copyLauncher(result); err != nil {
		return err
	}

	if err := s.migrate(ctx, env, result); err != nil {
		return err
	}

	result.OtherPHP = s.otherPHP()

	return nil
}

// putOnPath puts the bin folder, the folder of the active version and the
// folder of the commands of the global packages of Composer in the user
// PATH, in that order, each when it is not there yet. The last one goes
// right after the active version, so a global command never wins over
// composer.exe or php.exe, and it goes in before it exists: a terminal finds
// the command of a package that a later composer global require adds.
func (s *Service) putOnPath(env platform.UserEnv, result *Result) error {
	before, err := env.PathEntries()
	if err != nil {
		return &userEnvError{value: "PATH", err: err}
	}

	written, err := env.PrependPath(s.home.BinDir(), s.home.CurrentPath(), s.home.ComposerBinDir())
	if err != nil {
		return &userEnvError{value: "PATH", err: err}
	}

	if !written {
		return nil
	}

	after, err := env.PathEntries()
	if err != nil {
		return &userEnvError{value: "PATH", err: err}
	}

	result.Path.Added = onlyIn(after, before)

	return nil
}

// copyLauncher copies phpv as the launcher of Composer when Composer is
// installed. Without it, it copies nothing and records that it skipped the
// copy, so the report does not claim a launcher that is not there. The copy
// comes with Composer when phpv install composer runs, and a later run of
// phpv setup finds it already there.
func (s *Service) copyLauncher(result *Result) error {
	installed, err := s.opts.Composer.Present()
	if err != nil {
		return err
	}

	if !installed {
		result.Launcher.Skipped = true

		return nil
	}

	copied, err := s.opts.Composer.CopyLauncher(s.opts.Executable, s.opts.Version)
	if err != nil {
		return err
	}

	result.Launcher.Copied = copied

	return nil
}

// saveHome saves the phpv folder as the user variable PHPV_HOME, when the
// variable does not name it already.
func (s *Service) saveHome(env platform.UserEnv, result *Result) error {
	saved, err := env.SetFolderVariable(homeVariable, s.home.Root())
	if err != nil {
		return &userEnvError{value: homeVariable, err: err}
	}

	result.PhpvHome.Saved = saved

	return nil
}

// onlyIn returns the entries of list that other lacks, in the order of
// list, where an entry that list holds three times and other twice counts
// once.
func onlyIn(list, other []string) []string {
	counts := map[string]int{}
	for _, entry := range other {
		counts[entry]++
	}

	only := []string{}

	for _, entry := range list {
		if counts[entry] > 0 {
			counts[entry]--

			continue
		}

		only = append(only, entry)
	}

	return only
}
