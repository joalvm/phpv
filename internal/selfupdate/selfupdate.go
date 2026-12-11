// Package selfupdate brings phpv to the newest release with phpv
// self-update. It reads checksums.txt of the latest release, downloads the
// zip of this machine's architecture, checks it against that file, and puts
// the phpv.exe it holds in place of the running one. A phpv that Scoop
// installed is left to Scoop, and the Composer launcher is refreshed from
// the new phpv.exe. Its use cases never print: commands.go turns their
// results and errors into what the user reads.
package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/joalvm/phpv/internal/buildinfo"
	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/download"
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
}

// Service runs the update of one phpv.
type Service struct {
	client      *download.Client
	exe         string
	version     string
	releasesURL string
	composer    *composer.Service
}

// New returns the Service that updates the phpv of opts, and downloads
// through client.
func New(client *download.Client, opts Options) *Service {
	return &Service{
		client:      client,
		exe:         opts.Executable,
		version:     opts.Version,
		releasesURL: strings.TrimSuffix(opts.ReleasesURL, "/"),
		composer:    opts.Composer,
	}
}

// Result is what phpv self-update did, which --json prints as it is.
type Result struct {
	// Scoop is true when Scoop installed phpv, so nothing was downloaded.
	Scoop bool `json:"scoop"`

	// Current is the version of the phpv that ran the command, as it was
	// before the update.
	Current string `json:"current"`

	// Latest is the version of the latest release, and nil when Scoop
	// installed phpv, which makes no request to read it.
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
}

// Run updates the running phpv to the latest release. A phpv that Scoop
// installed is left alone, and so is one that is the newest release. Until
// the new phpv.exe is in place, a failure leaves the old one where it was
// and leaves no temporary file. After it, a launcher that cannot be copied
// does not fail the update: Result says so.
func (s *Service) Run(ctx context.Context) (Result, error) {
	if s.exe == "" || s.releasesURL == "" {
		return Result{}, errIncomplete
	}

	if installedByScoop(s.exe) {
		return Result{Scoop: true, Current: s.version}, nil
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

	if err := s.install(ctx, latest); err != nil {
		return Result{}, err
	}

	result.Updated = true
	s.refreshLauncher(&result)

	return result, nil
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

// Clean deletes the phpv.exe.old that an update leaves beside the
// executable at exe, once the phpv that renamed itself to it has ended. A
// file that a phpv started before the update still runs from stays, and
// Clean returns the error: a later run tries again. Without a file, or
// without an executable path, it does nothing.
func Clean(exe string) error {
	if exe == "" {
		return nil
	}

	if err := removeOld(exe); err != nil {
		return fmt.Errorf("delete the phpv that an update left: %w", err)
	}

	return nil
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
