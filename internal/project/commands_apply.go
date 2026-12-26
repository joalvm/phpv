package project

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/phpini"
)

// noticeReleasesUnreadable is the code of the notice of a run that chose a PHP
// among the installed ones alone, since it could not read the published ones.
const noticeReleasesUnreadable = "releases_unreadable"

// document is the document of phpv sync --json: what the project asks for,
// and then what the sync did.
type document struct {
	Report
	phpini.SyncResult
}

// apply turns on the extensions of chosen and prints what it did, and ends
// the command as the result says.
func (c commands) apply(ctx context.Context, sess *session, chosen plan) error {
	report, opts := sess.report, sess.opts
	request := report.SyncRequest(chosen.unmarked)
	request.DryRun, request.Force = true, opts.force

	if !opts.dryRun {
		if err := c.announce(ctx, sess.s, request, chosen); err != nil {
			return err
		}
	}

	request.DryRun = opts.dryRun

	result, ran := sess.s.ini.SyncExtensions(ctx, request)
	if ran != nil && !renamed(ran) {
		return ran
	}

	sess.s.addSources(result.NeedsPECL, request.Version == "")

	if opts.dryRun {
		return c.finishDryRun(report, result, opts)
	}

	if err := c.printApplied(report, result); err != nil {
		return err
	}

	if err := c.recheck(ctx, sess); err != nil {
		return err
	}

	if ran != nil {
		phpini.DiagnoseVersions(c.out, ran, result.Versions)

		return c.out.Incomplete(document{Report: sess.report, SyncResult: result}, ran)
	}

	return c.finish(sess, result)
}

// recheck reads again, into sess, what the PHP meets of the platform once the
// run turned its extensions on, and prints what it could not say before.
func (c commands) recheck(ctx context.Context, sess *session) error {
	after, err := sess.s.recheck(ctx, sess.report)
	if err != nil {
		return err
	}

	checks := checksOfPending(sess.report.Requirements, after.Requirements)
	sess.report = after

	return c.printChecks(after, checks)
}

// finish prints the document and how the sync ends: the error of a name
// that PHP could not load, or the last block.
func (c commands) finish(sess *session, result phpini.SyncResult) error {
	if sess.unread {
		result.Notices = append(result.Notices, phpini.Notice{Code: noticeReleasesUnreadable})
	}

	if err := c.out.Document(document{Report: sess.report, SyncResult: result}); err != nil {
		return err
	}

	if len(result.NotLoaded) > 0 {
		if err := c.printNotLoaded(result.NotLoaded); err != nil {
			return err
		}

		return console.ErrIncomplete
	}

	return c.printEnd(sess.s, sess.report, result)
}

// renamed reports whether err is the failure of a rename, which leaves the
// result of the sync worth printing.
func renamed(err error) bool {
	_, ok := errors.AsType[*phpini.RenameError](err)

	return ok
}

// pendingNames returns the names of the extensions that a run turns on: the
// ones in the state Pending.
func pendingNames(extensions []Extension) []string {
	var names []string

	for _, extension := range extensions {
		if extension.State == Pending {
			names = append(names, extension.Name)
		}
	}

	return names
}

// announce prints the INFO that opens the work when there is some: in the
// global configuration, or in that of the version that request names, and,
// when the user did not choose in the box, how many extensions phpv turns on,
// which a dry run of request says.
func (c commands) announce(ctx context.Context, s *Service, request phpini.SyncRequest, chosen plan) error {
	version := request.Version

	if chosen.asked && version == "" {
		return c.out.Info("project.turning_on_chosen")
	}

	if chosen.asked {
		return c.out.Info("project.turning_on_chosen_version", version)
	}

	preview, err := s.ini.SyncExtensions(ctx, request)
	if err != nil {
		return err
	}

	count := len(turnedOn(preview))
	if count == 0 {
		return nil
	}

	if version == "" {
		return c.out.Info(c.texts.Plural("project.turning_on", count), count)
	}

	return c.out.Info(c.texts.Plural("project.turning_on_version", count), count, version)
}

// printApplied prints what the sync did: a leader line for each extension
// that it turned on, and for each that PHP could not load, and one for each
// php.ini that it regenerated, the backups of those that were edited by hand,
// then a warning for each notice, for each extension that the layer of the
// version turns off, and for each that a version lacks.
func (c commands) printApplied(report Report, result phpini.SyncResult) error {
	for _, left := range extensionLines(result) {
		if err := c.out.Leader(left); err != nil {
			return err
		}
	}

	label := console.Text{Key: "project.starts"}

	for _, version := range result.Versions {
		if len(result.Versions) > 1 {
			label = console.Text{Key: "project.starts_version", Args: []any{version.Version}}
		}

		if err := c.out.Leader(startsLine(version, label)); err != nil {
			return err
		}
	}

	if err := phpini.PrintBackups(c.out, result.BackupNames()); err != nil {
		return err
	}

	if err := c.printNotices(result); err != nil {
		return err
	}

	if err := c.printOffInVersion(report); err != nil {
		return err
	}

	return c.printNeedsPECL(result.NeedsPECL)
}

// printSkipped prints a warning for each extension that a version skips, since
// its build has no DLL for it, though the layer that the sync wrote turns it
// on. It is for the panel, which has no warning for the ones that need PECL.
func (c commands) printSkipped(result phpini.SyncResult) error {
	for _, version := range result.Versions {
		for _, name := range version.Skipped {
			if err := c.warnSkipped(version.Version, name); err != nil {
				return err
			}
		}
	}

	return nil
}

// warnSkipped prints the warning of the extension name that the version minor
// skips.
func (c commands) warnSkipped(minor, name string) error {
	return c.out.Warning("project.skipped", minor, name, name)
}

// printNotices prints a warning for each extension that a version skips and no
// warning of PECL says, for each damaged version, which takes the extensions
// of the global layer once it is repaired, and one for every php.ini that is
// late, which only a dry run says.
func (c commands) printNotices(result phpini.SyncResult) error {
	for _, notice := range result.Notices {
		var err error

		switch notice.Code {
		case phpini.NoticeDLLMissing:
			err = c.warnSkipped(notice.Version, notice.Name)
		case phpini.NoticeVersionDamaged:
			err = phpini.WarnDamaged(c.out, notice.Version)
		}

		if err != nil {
			return err
		}
	}

	return phpini.WarnStale(c.out, result.Notices)
}

// printOffInVersion prints a warning for each extension of the project that
// the layer of the version turns off, with the command that turns it on.
func (c commands) printOffInVersion(report Report) error {
	for _, extension := range report.Extensions {
		if extension.State != OffInVersion {
			continue
		}

		if err := c.out.Warning("project.off_in_version", extension.Name, report.PHP.Minor); err != nil {
			return err
		}

		if err := c.out.Next("project.off_in_version_next", extension.Name, report.PHP.Minor); err != nil {
			return err
		}
	}

	return nil
}

// extensionLines returns the leader line of each extension that the sync
// turned on and each that PHP could not load, sorted by name.
func extensionLines(result phpini.SyncResult) []console.Leader {
	states := map[string]console.State{}

	for _, name := range turnedOn(result) {
		states[name] = console.TurnedOn()
	}

	for _, left := range result.NotLoaded {
		states[left.Name] = console.DoesNotLoad()
	}

	lines := make([]console.Leader, 0, len(states))

	for _, name := range slices.Sorted(maps.Keys(states)) {
		lines = append(lines, console.Leader{Label: console.Value(name), State: states[name]})
	}

	return lines
}

// startsLine returns the leader line of the php.ini of a version that the sync
// regenerated, which label says: PHP starts with it, or the rename failed and
// it did not.
func startsLine(version phpini.RegeneratedVersion, label console.Text) console.Leader {
	line := console.Leader{Label: label, State: console.Done()}

	if !version.Written {
		line.State = console.NotWritten()
	}

	return line
}

// printNeedsPECL prints a warning for each extension that some version has
// no DLL for and does not build in, which says where it comes from.
func (c commands) printNeedsPECL(missing []phpini.NeedsPECL) error {
	for _, extension := range missing {
		if err := c.warnMissing(extension); err != nil {
			return err
		}
	}

	return nil
}

// warnMissing prints the warning of missing, and the folders that its DLL goes
// in when it comes from PECL. It names the versions that lack it when another
// installed one has it.
func (c commands) warnMissing(missing phpini.NeedsPECL) error {
	source := phpbuild.Source(missing.Source)

	var err error

	switch {
	case source == phpbuild.SourceNotOnWindows:
		return c.out.Warning("project.not_on_windows", missing.Name)
	case missing.Elsewhere:
		err = c.out.Warning("project.needs_pecl_in", missing.Name, console.Names(missing.Versions))
	case source == phpbuild.SourceUnknown:
		return c.out.Warning("project.unknown_extension", missing.Name)
	default:
		err = c.out.Warning("project.needs_pecl", missing.Name)
	}

	if err != nil || source != phpbuild.SourcePECL {
		return err
	}

	return c.out.Aside("project.needs_pecl_where", console.Names(missing.Versions))
}

// printNotLoaded prints an error for each extension that PHP could not load,
// with what PHP said. The rest of the extensions stayed on.
func (c commands) printNotLoaded(left []phpini.NotLoadedExtension) error {
	for _, extension := range left {
		if err := c.out.Problem("project.not_loaded", extension.Version, extension.Name); err != nil {
			return err
		}

		// Reason is a line that phpexec.NotLoaded read, so it has a message.
		message, _ := phpexec.NotLoadedMessage(extension.Reason)

		if err := c.out.Detail("project.php_says", console.Quote(message)); err != nil {
			return err
		}

		if err := c.out.Detail("project.not_loaded_why"); err != nil {
			return err
		}
	}

	return nil
}
