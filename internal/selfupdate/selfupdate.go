// Package selfupdate brings phpv to the newest release with phpv
// self-update. It reads checksums.txt of the latest release, downloads the
// zip of this machine's architecture, checks it against that file, and puts
// the phpv.exe it holds in place of the running one. A phpv that Scoop or
// WinGet installed is left to it, and the Composer launcher is refreshed
// from the new phpv.exe. Its use cases never print: commands.go turns their
// results and errors into what the user reads.
package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/joalvm/phpv/internal/buildinfo"
	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/platform"
)

// Options is what a Service takes from the program that runs phpv.
type Options struct {
	// Executable is the path of the running phpv. Without it the update
	// has nothing to replace.
	Executable string

	// Version is the version of the running phpv, as phpv --version prints
	// it.
	Version string

	// ReleasesURL is the URL of the releases of phpv, like
	// https://github.com/joalvm/phpv/releases: checksums.txt of the latest
	// release sits at /latest/download, and the zip of a tag at
	// /download/<tag>. A final slash is dropped.
	ReleasesURL string

	// Composer refreshes the launcher of Composer once phpv is updated. Nil
	// means no phpv folder is known, so no launcher lies there to refresh.
	Composer *composer.Service

	// UninstallKey is the registry key, below HKEY_CURRENT_USER and below
	// HKEY_LOCAL_MACHINE, where Windows lists installed programs and WinGet
	// the packages it installed: platform.UninstallKey in production, a
	// throwaway key in tests.
	UninstallKey string

	// Now is the clock that measures how long the download takes. Nil means
	// time.Now.
	Now func() time.Time
}

// Service runs the update of one phpv.
type Service struct {
	client       *download.Client
	exe          string
	version      string
	releasesURL  string
	composer     *composer.Service
	uninstallKey string
	now          func() time.Time
}

// New returns the Service that updates the phpv of opts, and downloads
// through client.
func New(client *download.Client, opts Options) *Service {
	now := opts.Now
	if now == nil {
		now = time.Now
	}

	return &Service{
		client:       client,
		exe:          opts.Executable,
		version:      opts.Version,
		releasesURL:  strings.TrimSuffix(opts.ReleasesURL, "/"),
		composer:     opts.Composer,
		uninstallKey: opts.UninstallKey,
		now:          now,
	}
}

// Result is what phpv self-update did, which --json prints as it is.
type Result struct {
	// Scoop is true when Scoop installed phpv, so nothing was downloaded.
	Scoop bool `json:"scoop"`

	// WinGet is true when WinGet installed phpv, so nothing was downloaded.
	WinGet bool `json:"winget"`

	// Current is the version of the phpv that ran the command, as it was
	// before the update.
	Current string `json:"current"`

	// Latest is the version of the latest release, and nil when Scoop or
	// WinGet installed phpv, which makes no request to read it.
	Latest *string `json:"latest"`

	// Updated is true when the new phpv.exe is in place.
	Updated bool `json:"updated"`

	// LauncherCopied is true when this run copied the new phpv.exe as the
	// launcher of Composer.
	LauncherCopied bool `json:"launcher_copied"`

	// launcherLater is true when the update was done but Composer keeps the
	// launcher in use, so the next command of phpv copies it.
	launcherLater bool

	// launcherErr is why no launcher was copied after an update, when the
	// copy failed; the update is done all the same.
	launcherErr error

	// leftErr is why a temporary file of the update stays beside phpv.exe,
	// and nil when none does.
	leftErr error

	// wingetPackage is the identifier of the WinGet package that installed
	// phpv, like joalvm.phpv, which the line that names the upgrade holds.
	wingetPackage string

	// size is how many bytes the download of the zip had, and took how long
	// it took, which the step of the download prints.
	size int64
	took time.Duration
}

// Run updates the running phpv to the latest release. A phpv that Scoop or
// WinGet installed is left alone, and so is one that is the newest release. Until
// the new phpv.exe is in place, a failure leaves the old one where it was.
// After it, neither a launcher that cannot be copied nor a temporary file
// that cannot be removed fails the update: Result says so.
func (s *Service) Run(ctx context.Context) (Result, error) {
	if !s.complete() {
		return Result{}, errIncomplete
	}

	if result, managed, err := s.managed(); managed || err != nil {
		return result, err
	}

	if !buildinfo.IsRelease(s.version) {
		return Result{}, &notAReleaseError{version: s.version}
	}

	if err := removeOld(s.exe); err != nil {
		return Result{}, &inUseError{path: oldPath(s.exe), err: err}
	}

	latest, err := s.latest(ctx)
	if err != nil {
		return Result{}, err
	}

	result := Result{Current: s.version, Latest: &latest.version}
	if !buildinfo.Newer(latest.version, s.version) {
		return result, nil
	}

	got, left, err := s.install(ctx, latest)
	if err != nil {
		return Result{leftErr: left}, err
	}

	result.Updated = true
	result.size, result.took = got.size, got.took
	result.leftErr = left
	s.refreshLauncher(&result)

	return result, nil
}

// complete reports whether the Service has what only the program that runs
// phpv can give it.
func (s *Service) complete() bool {
	return s.exe != "" && s.releasesURL != "" && s.uninstallKey != ""
}

// managed returns the result of a phpv that a package manager installed,
// Scoop or WinGet, and false for any other phpv. Such a phpv is left to its
// package manager, which keeps track of the file it installed: WinGet
// refuses to upgrade a phpv.exe whose SHA-256 is no longer the one it
// installed.
func (s *Service) managed() (Result, bool, error) {
	if installedByScoop(s.exe) {
		return Result{Scoop: true, Current: s.version}, true, nil
	}

	pkg, err := platform.NewWinGetPackages(s.uninstallKey).Of(s.exe)
	if err != nil {
		return Result{}, false, fmt.Errorf("find the WinGet package of %s: %w", s.exe, err)
	}

	if pkg == "" {
		return Result{}, false, nil
	}

	return Result{WinGet: true, Current: s.version, wingetPackage: pkg}, true, nil
}

// refreshLauncher copies the phpv.exe that is now in place as the launcher
// of Composer, as the refresh before every command does, and records the
// outcome in result. A missing launcher stays missing.
func (s *Service) refreshLauncher(result *Result) {
	if s.composer == nil {
		return
	}

	copied, err := s.composer.RefreshLauncher(s.exe, *result.Latest)
	result.LauncherCopied = copied
	result.launcherErr = err
	result.launcherLater = composer.IsLauncherInUse(err)
}

// Clean deletes what updates leave beside the executable at exe: the
// phpv.exe.old, once the phpv that renamed itself to it has ended, and the
// zip and the new phpv.exe of an update that was killed, once they are older
// than leftoverAge, since a younger one may be of an update that still runs.
// A file that a program still holds stays, and Clean returns the error: a
// later run tries again. Without a file, or without an executable path, it
// does nothing.
func Clean(exe string) error {
	if exe == "" {
		return nil
	}

	if err := errors.Join(removeOld(exe), removeLeftovers(filepath.Dir(exe))); err != nil {
		return fmt.Errorf("delete what an update of phpv left: %w", err)
	}

	return nil
}

// leftoverAge is how long after its last write a temporary file of an update
// counts as left by an update that was killed. Each write renews it.
const leftoverAge = time.Minute

// removeLeftovers deletes the temporary files of updates in dir that are
// older than leftoverAge.
func removeLeftovers(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	var old []string

	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), temporaryPrefix) {
			continue
		}

		// A file that is gone since the folder was listed is no leftover.
		if info, err := entry.Info(); err == nil && time.Since(info.ModTime()) > leftoverAge {
			old = append(old, filepath.Join(dir, entry.Name()))
		}
	}

	return removeAll(old...)
}

// removeOld deletes the phpv.exe.old beside exe. A missing file is no
// error. Windows refuses to delete a program that runs, with no error that
// tells it apart from another refusal, so every other error is a file in
// use.
func removeOld(exe string) error {
	err := os.Remove(oldPath(exe))
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return err
}
