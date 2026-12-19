package versions

import (
	"context"
	"errors"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/download"
)

// composerOutcome is what a Composer step of phpv install or phpv update
// came to, as the outcome of composer says it in --json.
type composerOutcome string

const (
	// composerPresent is a composer.phar that was there, so phpv install
	// asked nothing.
	composerPresent composerOutcome = "present"

	// composerInstalled is a Composer that phpv install installed.
	composerInstalled composerOutcome = "installed"

	// composerRefused is a question answered no, or that no one could
	// answer.
	composerRefused composerOutcome = "refused"

	// composerFailed is an install or an update of Composer that failed.
	composerFailed composerOutcome = "failed"

	// composerAbsent is a phpv update that found no composer.phar to
	// update.
	composerAbsent composerOutcome = "absent"

	// composerSkipped is a phpv update of one version, which leaves
	// Composer alone.
	composerSkipped composerOutcome = "skipped"

	// composerUpToDate is a composer.phar that was the newest release of
	// its line.
	composerUpToDate composerOutcome = "up_to_date"

	// composerUpdated is a composer.phar that phpv update replaced.
	composerUpdated composerOutcome = "updated"
)

// composerInstallResult is what the offer to install Composer came to, as
// composer says it in the --json result of phpv install.
type composerInstallResult struct {
	Outcome composerOutcome `json:"outcome"`

	// Version is the release installed now, empty for every other outcome.
	Version string `json:"version"`
}

// composerUpdateResult is what the update of Composer came to, as composer
// says it in the --json result of phpv update.
type composerUpdateResult struct {
	Outcome composerOutcome `json:"outcome"`

	// From is the version that composer.phar was, empty when phpv could not
	// read it, and for the outcomes absent, skipped and failed.
	From string `json:"from"`

	// To is the version that composer.phar is, or would be, empty for the
	// outcomes absent, skipped and failed.
	To string `json:"to"`

	// err is the error of an update that failed, which the report words
	// after the versions.
	err error
}

// installComposerAlone is phpv install composer: INFO, the step of the
// download with its release, the step of the checksum, and DONE that
// composer works now. A composer.phar that is there already downloads
// nothing, and DONE says so and names phpv update. Its error is the error
// of the command, and --json prints what the install did.
func (c commands) installComposerAlone(ctx context.Context, s *Service) error {
	installed, err := s.composer.Install(ctx, c.announceComposer)
	if err != nil {
		return err
	}

	if installed.AlreadyInstalled {
		if err := c.out.Done("versions.composer_present"); err != nil {
			return err
		}

		if err := c.out.Detail("versions.composer_present_detail"); err != nil {
			return err
		}

		return c.out.Document(installed)
	}

	if err := c.composerDownloadStep(installed); err != nil {
		return err
	}

	if err := c.checkedStep(); err != nil {
		return err
	}

	if err := c.out.Done("versions.composer_ready", installed.Version); err != nil {
		return err
	}

	return c.out.Document(installed)
}

// composerDownloadStep prints the step of the download of composer.phar, with
// its release. Its datum is plain, as the approved screen install-composer
// draws it.
func (c commands) composerDownloadStep(installed composer.InstallResult) error {
	return c.out.Leader(console.Leader{
		Label: console.Text{Key: "versions.composer_step_download", Args: []any{installed.Version}},
		Datum: []console.Piece{console.Plain("versions.step_download_datum", c.out.Megabytes(installed.Size), c.out.Elapsed(installed.Took))},
		State: console.Done(),
	})
}

// offerComposer is step 8 of phpv install: when composer.phar is missing,
// it asks to install Composer, and installs it on yes, as phpv install
// composer does. The question is the console's: with --yes the answer is
// yes, and with --json or with no terminal it is no. A failure only
// warns: the exit code of phpv install stays what it was.
func (c commands) offerComposer(ctx context.Context, s *Service) (composerInstallResult, error) {
	present, err := s.composer.Present()
	if err != nil {
		return composerInstallResult{Outcome: composerFailed}, c.warnComposerFailed(err, tryInstallingComposer)
	}

	if present {
		return composerInstallResult{Outcome: composerPresent}, nil
	}

	yes, err := c.out.Ask("versions.composer_question")
	if err != nil {
		return composerInstallResult{}, err
	}

	if !yes {
		return composerInstallResult{Outcome: composerRefused}, nil
	}

	return c.installComposer(ctx, s)
}

// installComposer installs Composer and tells what came of it: the step of
// the download, then DONE with the release. Another phpv that installed it
// first leaves it present.
func (c commands) installComposer(ctx context.Context, s *Service) (composerInstallResult, error) {
	installed, err := s.composer.Install(ctx, c.traceDownload)

	switch {
	case errors.Is(err, download.ErrInterrupted):
		return composerInstallResult{}, err
	case err != nil:
		return composerInstallResult{Outcome: composerFailed}, c.warnComposerFailed(err, tryInstallingComposer)
	case installed.AlreadyInstalled:
		return composerInstallResult{Outcome: composerPresent}, nil
	}

	if err := c.downloadStep("versions.step_composer", installed.Size, installed.Took); err != nil {
		return composerInstallResult{}, err
	}

	return composerInstallResult{Outcome: composerInstalled, Version: installed.Version}, c.out.Done("versions.composer_installed", installed.Version)
}

// updateComposer is step 10 of phpv update: without a version, and when
// composer.phar exists, it updates Composer and prints its line. minor is
// the version that the user named, or empty. A failure only warns, after the
// versions: the result holds its error, and the exit code of phpv update
// stays what it was.
func (c commands) updateComposer(ctx context.Context, s *Service, minor string) (composerUpdateResult, error) {
	if minor != "" {
		return composerUpdateResult{Outcome: composerSkipped}, nil
	}

	updated, err := s.composer.Update(ctx, c.traceDownload)
	if err != nil {
		return notUpdated(err)
	}

	if updated.Updated {
		return composerUpdateResult{Outcome: composerUpdated, From: updated.From, To: updated.To}, c.out.Leader(composerMoved(updated.From, updated.To))
	}

	return composerUpdateResult{Outcome: composerUpToDate, From: updated.From, To: updated.To}, c.out.Leader(composerKept())
}

// notUpdated is the result of phpv update for a Composer that did not
// update: absent when there is no composer.phar, failed with the error of
// the update otherwise. Neither ends the command, but an interruption of the
// user does.
func notUpdated(why error) (composerUpdateResult, error) {
	if errors.Is(why, composer.ErrNotInstalled) {
		return composerUpdateResult{Outcome: composerAbsent}, nil
	}

	if errors.Is(why, download.ErrInterrupted) {
		return composerUpdateResult{}, why
	}

	return composerUpdateResult{Outcome: composerFailed, err: why}, nil
}

// composerMoved returns the line of Composer in phpv update when it moved:
// the release that it moved from and to.
func composerMoved(from, to string) console.Leader {
	return console.Leader{Label: console.Value("Composer"), Datum: console.Moved(from, to), State: console.Updated()}
}

// composerKept returns the line of Composer in phpv update when it was the
// newest release of its line.
func composerKept() console.Leader {
	return console.Leader{Label: console.Value("Composer"), State: console.UpToDate()}
}

// The texts that follow a Composer that failed to install or to update: the
// command that tries again.
const (
	tryInstallingComposer = "versions.composer_failed_next_install"
	tryUpdatingComposer   = "versions.composer_failed_next_update"
)

// warnComposerFailed tells why Composer could not be installed or updated,
// as an error reads, and the command that tries again: tryAgain is
// tryInstallingComposer or tryUpdatingComposer. With --json, the outcome of
// the result says it instead.
func (c commands) warnComposerFailed(why error, tryAgain string) error {
	if err := c.out.WarningOf(why, c.table); err != nil {
		return err
	}

	return c.out.Next(tryAgain)
}
