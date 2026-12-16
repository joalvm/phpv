package versions

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/platform"
)

// commands builds the cobra commands of the feature.
type commands struct {
	texts *i18n.Translator
	out   *console.Console

	// service builds the Service when a command runs.
	service func() (*Service, error)

	// table maps the errors of every feature, so an error that does not end
	// the command is worded as the command that fails with it words it.
	table console.Table
}

// Commands returns phpv list, current, use, install, update and
// uninstall, with their texts from texts and their results printed
// through out. service builds the Service of a command when it runs, not
// before, so the help of phpv needs no phpv folder. table maps every error
// that a command of phpv reports: the error of a version that failed, and
// the one that left Composer as it was, are worded with it.
func Commands(texts *i18n.Translator, out *console.Console, service func() (*Service, error), table console.Table) []*cobra.Command {
	c := commands{texts: texts, out: out, service: service, table: table}

	return []*cobra.Command{c.list(), c.current(), c.use(), c.install(), c.update(), c.uninstall()}
}

// ErrorTable maps the errors of the version commands to the code, the
// message and the hint that the user reads. The first row that matches
// wins, so a current that points at no version reads as no active
// version before anything else that is wrong with it, and a download
// whose sum does not match reads as that before a failed download.
func ErrorTable() console.Table {
	return console.Table{
		console.Sentinel(home.ErrEmptyVersion, versionInvalid("")),
		console.Typed(func(e *home.VersionError) console.UserError { return versionInvalid(e.Value) }),
		console.Typed(func(e *notInstalledError) console.UserError {
			return userError("version_not_installed", []any{e.minor}, e.minor)
		}),
		console.Sentinel(errNoActiveVersion, userError("no_active_version", nil)),
		console.Typed(func(e *platform.NotJunctionError) console.UserError {
			return userError("current_not_junction", []any{e.Path})
		}),
		console.Typed(func(e *platform.JunctionUnsupportedError) console.UserError {
			return userError("junction_unsupported", []any{e.Folder})
		}),
		console.Typed(func(e *home.LockedError) console.UserError { return userError("locked", []any{e.Path}) }),
		console.Typed(noBuild),
		console.Typed(func(e *phpbuild.ChecksumSourceError) console.UserError {
			return userError("checksum_source", []any{e.URL})
		}),
		console.Typed(sourcesFailed),
		console.Typed(func(e *download.ChecksumError) console.UserError { return userError("checksum_mismatch", []any{e.URL}) }),
		console.Typed(func(e *downloadError) console.UserError { return userError("download_failed", []any{e.url}) }),
		console.Typed(func(e *buildTooLargeError) console.UserError {
			return userError("build_too_large", []any{e.zip, e.bound})
		}),
		console.Sentinel(errNoVersions, userError("no_versions", nil)),
		console.Typed(func(e *activeVersionError) console.UserError { return userError("version_active", []any{e.minor}) }),
		console.Typed(func(e *home.InUseError) console.UserError {
			return userError("version_in_use", []any{filepath.Base(e.Path)}, e.Path)
		}),
		console.Typed(func(e *vcRuntimeError) console.UserError { return vcRuntimeMissing(e.vc) }),
	}
}

// sourcesFailed is the user error of a download that failed from every
// source. It reads as a checksum that does not match only when every
// source gave other bytes; otherwise as a failed download, of the last
// URL, with a hint that lists every URL tried.
func sourcesFailed(e *download.SourcesError) console.UserError {
	urls := make([]string, 0, len(e.Failures))
	mismatched := 0

	for _, failure := range e.Failures {
		urls = append(urls, failure.URL)

		if _, ok := errors.AsType[*download.ChecksumError](failure.Err); ok {
			mismatched++
		}
	}

	last := urls[len(urls)-1]
	if mismatched == len(urls) {
		return userError("checksum_mismatch", []any{last})
	}

	user := userError("download_failed", []any{last}, strings.Join(urls, ", "))
	user.HintKey = "versions.download_failed_sources_hint"

	return user
}

// vcRuntimeMissing is the user error of a build whose php.exe needs a VC++
// runtime that Windows lacks after the offer to install it. The message
// says which runtime is installed, or that none is, and the hint gives the
// link of the installer.
func vcRuntimeMissing(vc vcRuntimeResult) console.UserError {
	user := userError("vc_runtime_missing", []any{vc.minor, vc.Needed}, vc.link)

	if vc.Installed != "" {
		user.MessageKey, user.MessageArgs = "versions.vc_runtime_old", []any{vc.minor, vc.Needed, vc.Installed}
	}

	return user
}

// userError returns the user error of code, whose message and hint are
// the texts versions.<code> and versions.<code>_hint, formatted with
// messageArgs and hintArgs.
func userError(code string, messageArgs []any, hintArgs ...any) console.UserError {
	return console.UserError{
		Code: code, MessageKey: "versions." + code, MessageArgs: messageArgs,
		HintKey: "versions." + code + "_hint", HintArgs: hintArgs,
	}
}

// noBuild is the user error of a minor version that downloads.php.net
// publishes no build of. Its hint names the minor versions that it does
// publish, so a version that never existed shows beside the ones that do,
// and with none it points to phpv list --remote.
func noBuild(e *phpbuild.NoBuildError) console.UserError {
	if len(e.Published) == 0 {
		return userError("build_not_found", []any{e.Minor})
	}

	user := userError("build_not_found", []any{e.Minor}, strings.Join(e.Published, ", "))
	user.HintKey = "versions.build_not_found_published_hint"

	return user
}

// versionInvalid is the user error of value, which is not a minor
// version: bad usage.
func versionInvalid(value string) console.UserError {
	user := userError("version_invalid", []any{value})
	user.BadUsage = true

	return user
}

// noArguments accepts no argument.
func noArguments(cmd *cobra.Command, args []string) error {
	return console.ExactArguments(cmd.CommandPath(), 0, len(args))
}

// oneVersion accepts one argument, a minor version like 8.5, so a command
// refuses any other value before it does any work.
func oneVersion(cmd *cobra.Command, args []string) error {
	if err := console.ExactArguments(cmd.CommandPath(), 1, len(args)); err != nil {
		return err
	}

	if err := home.ValidateMinor(args[0]); err != nil {
		return fmt.Errorf("read the version of %s: %w", cmd.CommandPath(), err)
	}

	return nil
}

// run returns the RunE of a command: it builds the Service, then does the
// work of the command with it.
func (c commands) run(work func(ctx context.Context, s *Service, args []string) error) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		s, err := c.service()
		if err != nil {
			return err
		}

		return work(cmd.Context(), s, args)
	}
}

// versionsDocument is the --json output of phpv list, with or without
// --remote.
type versionsDocument[T any] struct {
	Versions []T `json:"versions"`
}

// versionDocument is the --json output of phpv current.
type versionDocument struct {
	Minor string `json:"minor"`
	Patch string `json:"patch"`
}

func (c commands) list() *cobra.Command {
	var remote bool

	cmd := &cobra.Command{
		Use:   "list",
		Short: c.texts.Text("versions.list_short"),
		Long:  c.texts.Text("versions.list_long"),
		Args:  noArguments,
		RunE: c.run(func(ctx context.Context, s *Service, _ []string) error {
			if remote {
				return c.printPublished(ctx, s)
			}

			return c.printInstalled(s)
		}),
	}

	console.AddSwitch(cmd.Flags(), &remote, "remote", "", c.texts.Text("versions.flag_remote"))

	return cmd
}

func (c commands) printInstalled(s *Service) error {
	versions, err := s.list()
	if err != nil {
		return err
	}

	document := versionsDocument[installedVersion]{Versions: versions}
	if len(versions) == 0 {
		return c.out.Print(c.texts.Text("versions.list_none"), document)
	}

	rows := make([][]string, 0, len(versions))

	for _, version := range versions {
		marker := " "
		if version.Active {
			marker = "*"
		}

		rows = append(rows, []string{marker + " " + version.Minor, version.Patch})
	}

	return c.out.Print(columns(rows), document)
}

func (c commands) printPublished(ctx context.Context, s *Service) error {
	versions, err := s.published(ctx)
	if err != nil {
		return err
	}

	// The list is whole without the support, so a document that cannot be
	// read leaves the column empty and warns, and never fails the command.
	if err := s.markSupport(ctx, versions); err != nil {
		c.out.Trace("%v", err)

		if err := c.out.Warn(c.texts.Text("versions.remote_support_unread")); err != nil {
			return err
		}
	}

	rows := make([][]string, 0, len(versions)+1)

	if len(versions) > 0 {
		rows = append(rows, []string{
			c.texts.Text("versions.remote_header_version"),
			c.texts.Text("versions.remote_header_patch"),
			c.texts.Text("versions.remote_header_support"),
		})
	}

	for _, version := range versions {
		rows = append(rows, []string{version.Minor, version.Patch, c.supportText(version.Support), c.publishedNote(version)})
	}

	return c.out.Print(columns(rows), versionsDocument[publishedVersion]{Versions: versions})
}

// supportText returns what phpv list --remote writes for a support state:
// nothing for an unknown one.
func (c commands) supportText(support phpbuild.Support) string {
	switch support {
	case phpbuild.SupportSupported:
		return c.texts.Text("versions.support_supported")
	case phpbuild.SupportSecurity:
		return c.texts.Text("versions.support_security")
	case phpbuild.SupportEOL:
		return c.texts.Text("versions.support_eol")
	case phpbuild.SupportUnknown:
		return ""
	}

	return ""
}

// publishedNote returns what phpv list --remote writes after a published
// version: that it is installed, or the phpv update that brings its new
// patch.
func (c commands) publishedNote(version publishedVersion) string {
	switch {
	case version.outdated:
		return c.texts.Text("versions.remote_update", version.InstalledPatch, version.Minor)
	case version.installed:
		return c.texts.Text("versions.remote_installed")
	default:
		return ""
	}
}

func (c commands) current() *cobra.Command {
	return &cobra.Command{
		Use:   "current",
		Short: c.texts.Text("versions.current_short"),
		Long:  c.texts.Text("versions.current_long"),
		Args:  noArguments,
		RunE: c.run(func(_ context.Context, s *Service, _ []string) error {
			active, err := s.current()
			if err != nil {
				return err
			}

			// A patch that cannot be read leaves the minor version, the
			// most that phpv knows.
			return c.out.Print(cmp.Or(active.Patch, active.Minor), versionDocument{Minor: active.Minor, Patch: active.Patch})
		}),
	}
}

func (c commands) use() *cobra.Command {
	return &cobra.Command{
		Use:   "use <version>",
		Short: c.texts.Text("versions.use_short"),
		Long:  c.texts.Text("versions.use_long"),
		Args:  oneVersion,
		RunE: c.run(func(ctx context.Context, s *Service, args []string) error {
			result, err := s.use(ctx, args[0])
			if err != nil {
				return err
			}

			if err := c.out.Print(c.useDone(result), result); err != nil {
				return err
			}

			return c.warnPath(result)
		}),
	}
}

// useDone returns the line of phpv use that says which version is active
// now: with its patch, or alone when its patch cannot be read.
func (c commands) useDone(result useResult) string {
	if result.Patch == "" {
		return c.texts.Text("versions.use_done_minor", result.Minor)
	}

	return c.texts.Text("versions.use_done", result.Minor, result.Patch)
}

// warnPath warns on stderr when php in the PATH is not the active version.
// With --json, the warning is a field of the result instead.
func (c commands) warnPath(result useResult) error {
	switch result.PathWarning {
	case phpNotInPath:
		return c.out.Warn(c.texts.Text("versions.use_not_in_path"))
	case otherPHPFirst:
		return c.out.Warn(c.texts.Text("versions.use_other_first", result.OtherPHP))
	case pathOK:
	}

	return nil
}

// columns lays rows out in columns two spaces apart, each column as wide
// as its widest cell, and ends no line with spaces.
func columns(rows [][]string) string {
	widths := map[int]int{}

	for _, row := range rows {
		for i, cell := range row {
			widths[i] = max(widths[i], utf8.RuneCountInString(cell))
		}
	}

	lines := make([]string, 0, len(rows))

	for _, row := range rows {
		var line strings.Builder

		for i, cell := range row {
			line.WriteString(cell)
			line.WriteString(strings.Repeat(" ", widths[i]-utf8.RuneCountInString(cell)+2))
		}

		lines = append(lines, strings.TrimRight(line.String(), " "))
	}

	return strings.Join(lines, "\n")
}
