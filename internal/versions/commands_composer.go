package versions

import (
	"context"
	"errors"
	"slices"

	"github.com/joalvm/phpv/internal/composer"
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
}

// offerComposer is step 8 of phpv install: when composer.phar is missing,
// it asks to install Composer, and installs it on yes, as phpv composer
// install does. The question is the console's: with --yes the answer is
// yes, and with --json or with no terminal it is no. A failure only
// warns: the exit code of phpv install stays what it was.
func (c commands) offerComposer(ctx context.Context, s *Service) (composerInstallResult, error) {
	present, err := s.composer.Present()
	if err != nil {
		return composerInstallResult{Outcome: composerFailed}, c.warnComposerFailed(err, "install")
	}

	if present {
		return composerInstallResult{Outcome: composerPresent}, nil
	}

	yes, err := c.out.Ask(c.texts.Text("versions.composer_question"))
	if err != nil {
		return composerInstallResult{}, err
	}

	if !yes {
		return composerInstallResult{Outcome: composerRefused}, nil
	}

	return c.installComposer(ctx, s)
}

// installComposer installs Composer and tells what came of it. Another
// phpv that installed it first leaves it present.
func (c commands) installComposer(ctx context.Context, s *Service) (composerInstallResult, error) {
	installed, err := s.composer.Install(ctx, c.announceDownload)

	switch {
	case err != nil:
		return composerInstallResult{Outcome: composerFailed}, c.warnComposerFailed(err, "install")
	case installed.AlreadyInstalled:
		return composerInstallResult{Outcome: composerPresent}, nil
	default:
		return composerInstallResult{Outcome: composerInstalled, Version: installed.Version}, nil
	}
}

// updateComposer is step 10 of phpv update: without a version, and when
// composer.phar exists, it updates Composer as phpv composer update does.
// minor is the version that the user named, or empty. A failure only warns:
// the exit code of phpv update stays what it was.
func (c commands) updateComposer(ctx context.Context, s *Service, minor string) (composerUpdateResult, error) {
	if minor != "" {
		return composerUpdateResult{Outcome: composerSkipped}, nil
	}

	updated, err := s.composer.Update(ctx, c.announceDownload)

	switch {
	case errors.Is(err, composer.ErrNotInstalled):
		return composerUpdateResult{Outcome: composerAbsent}, nil
	case err != nil:
		return composerUpdateResult{Outcome: composerFailed}, c.warnComposerFailed(err, "update")
	case updated.Updated:
		return composerUpdateResult{Outcome: composerUpdated, From: updated.From, To: updated.To}, nil
	default:
		return composerUpdateResult{Outcome: composerUpToDate, From: updated.From, To: updated.To}, nil
	}
}

// warnComposerFailed tells on stderr why Composer could not be installed
// or updated, as an error reads, and that phpv left it as it was, with the
// phpv composer command that tries again: command is install or update.
// With --json, the outcome of the result says it instead.
func (c commands) warnComposerFailed(why error, command string) error {
	if err := c.out.Explain(why, slices.Concat(ErrorTable(), composer.ErrorTable())); err != nil {
		return err
	}

	return c.out.Warn(c.texts.Text("versions.composer_failed", command))
}

// composerInstallLine returns the line that phpv install prints on stdout
// for the Composer it installed, and "" for any other outcome.
func (c commands) composerInstallLine(result composerInstallResult) string {
	if result.Outcome != composerInstalled {
		return ""
	}

	return c.texts.Text("versions.composer_installed", result.Version)
}

// composerUpdateLine returns the line that phpv update prints on stdout for
// the Composer it looked at, and "" for the outcomes that say nothing: no
// composer.phar, an update of one version, and a failure, which went to
// stderr.
func (c commands) composerUpdateLine(result composerUpdateResult) string {
	switch result.Outcome {
	case composerUpToDate:
		return c.texts.Text("versions.composer_up_to_date", result.From)
	case composerUpdated:
		if result.From == "" {
			return c.texts.Text("versions.composer_replaced", result.To)
		}

		return c.texts.Text("versions.composer_updated", result.From, result.To)
	case composerPresent, composerInstalled, composerRefused, composerFailed, composerAbsent, composerSkipped:
	}

	return ""
}
