package versions

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"strings"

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
			if e.removing {
				return console.UserError{
					Code: "version_not_installed", MessageKey: "versions.version_not_installed", MessageArgs: []any{e.minor},
					HintKey: "versions.version_not_installed_list_hint",
				}
			}

			return userError("version_not_installed", []any{e.minor}, e.minor)
		}),
		console.Sentinel(errNoActiveVersion, userError("no_active_version", nil)),
		console.Sentinel(errFlagNeedsRemote, flagNeedsRemote()),
		console.Typed(func(e *platform.NotJunctionError) console.UserError {
			return userError("current_not_junction", []any{e.Path})
		}),
		console.Typed(func(e *platform.JunctionUnsupportedError) console.UserError {
			return userError("junction_unsupported", []any{e.Folder})
		}),
		console.Typed(func(e *home.LockedError) console.UserError { return userError("locked", []any{e.Path}) }),
		console.Typed(notPublished),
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
		console.Typed(func(e *home.StagingInUseError) console.UserError {
			return userError("build_in_use", []any{e.Version})
		}),
		console.Typed(func(e *vcRuntimeError) console.UserError { return vcRuntimeMissing(e.vc) }),
	}
}

// sourcesFailed is the user error of a download that failed from every
// source. It reads as a checksum that does not match only when every source
// that has the file gave other bytes; otherwise as a failed download, of the
// last URL, with a hint that lists every URL tried.
func sourcesFailed(e *download.SourcesError) console.UserError {
	urls := make([]string, 0, len(e.Failures))
	for _, failure := range e.Failures {
		urls = append(urls, failure.URL)
	}

	if sum, ok := mismatch(e); ok {
		return userError("checksum_mismatch", []any{sum.URL})
	}

	user := userError("download_failed", []any{urls[len(urls)-1]}, strings.Join(urls, ", "))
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

// notPublished is the user error of a minor version that downloads.php.net
// publishes no build of. Its hint names the versions that the user can choose,
// and says how many more have no support. With none to choose, it points to
// phpv list --remote.
func notPublished(e *notPublishedError) console.UserError {
	user := userError("build_not_found", []any{e.minor})
	if len(e.published) == 0 {
		return user
	}

	user.HintArgs = []any{console.List(e.published)}

	switch e.ended {
	case 0:
		user.HintKey = "versions.build_not_found_published_hint"
	case 1:
		user.HintKey = "versions.build_not_found_ended_hint_one"
	default:
		user.HintKey = "versions.build_not_found_ended_hint_many"
		user.HintArgs = append(user.HintArgs, e.ended)
	}

	return user
}

// versionInvalid is the user error of value, which is not a minor
// version: bad usage.
func versionInvalid(value string) console.UserError {
	user := userError("version_invalid", []any{value})
	user.BadUsage = true

	return user
}

// flagNeedsRemote is the user error of --all without --remote: bad usage,
// and the hint gives the command that works.
func flagNeedsRemote() console.UserError {
	user := userError("flag_needs_remote", nil)
	user.BadUsage = true

	return user
}

// noArguments accepts no argument.
func noArguments(cmd *cobra.Command, args []string) error {
	return console.ExactArguments(cmd.CommandPath(), 0, len(args))
}

// composerArgument is the word that phpv install and phpv uninstall take in
// the place of a minor version, to work on Composer.
const composerArgument = "composer"

// versionOrComposer accepts one argument, which is composer exactly or a
// minor version like 8.5, so a command refuses any other value before it
// does any work.
func versionOrComposer(cmd *cobra.Command, args []string) error {
	if len(args) == 1 && args[0] == composerArgument {
		return nil
	}

	return oneVersion(cmd, args)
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
