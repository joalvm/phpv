package versions

import (
	"cmp"
	"context"
	"strings"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
)

func (c commands) update() *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:   "update [version]",
		Short: c.texts.Text("versions.update_short"),
		Long:  c.texts.Text("versions.update_long"),
		Args:  optionalVersion,
		RunE: c.run(func(ctx context.Context, s *Service, args []string) error {
			opts := updateOptions{force: force, downloading: c.announceDownload, offerRuntime: c.proposeVCRuntime(s)}
			if len(args) == 1 {
				opts.minor = args[0]
			}

			result, err := s.update(ctx, opts)
			if err != nil {
				return err
			}

			if err := c.warnUpdated(result); err != nil {
				return err
			}

			result.Composer, err = c.updateComposer(ctx, s, opts.minor)
			if err != nil {
				return err
			}

			if err := c.out.Print(c.updateText(result), result); err != nil {
				return err
			}

			if result.kept() {
				return console.ErrIncomplete
			}

			return nil
		}),
	}

	console.AddSwitch(cmd.Flags(), &force, "force", "", c.texts.Text("versions.flag_force"))

	return cmd
}

// optionalVersion accepts no argument, or one minor version like 8.5.
func optionalVersion(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}

	return oneVersion(cmd, args)
}

// warnUpdated tells on stderr, for each version, what its new build
// skips, and the folder of its old patch when a running program keeps it
// until a later run removes it. With --json, both are fields of the
// result instead.
func (c commands) warnUpdated(result updateResult) error {
	for _, update := range result.Versions {
		if err := c.warnNotices(update.Minor, update.Notices); err != nil {
			return err
		}

		if update.AsideLater == "" {
			continue
		}

		if err := c.out.Warn(c.texts.Text("versions.aside_later", update.AsideLater)); err != nil {
			return err
		}
	}

	return nil
}

// updateText returns what phpv update prints on stdout: one line per
// version, up to date, updated from one patch to the other, or kept on
// its patch with how to free its folder or which runtime to install, then
// the line of Composer.
func (c commands) updateText(result updateResult) string {
	lines := make([]string, 0, len(result.Versions))

	for _, update := range result.Versions {
		lines = append(lines, c.updateLine(update))
	}

	if line := c.composerUpdateLine(result.Composer); line != "" {
		lines = append(lines, line)
	}

	return strings.Join(lines, "\n")
}

// updateLine returns the line of one version. A patch that cannot be read
// is never shown: the minor version stands for it.
func (c commands) updateLine(update versionUpdate) string {
	switch {
	case update.Status == statusCurrent:
		return c.texts.Text("versions.update_current", update.Minor, cmp.Or(update.To, update.Minor))
	case update.Reason == reasonVCRuntimeMissing:
		return c.texts.Text("versions.update_kept_runtime", update.Minor, cmp.Or(update.From, update.Minor), update.runtime.Needed, update.runtime.link, update.Minor)
	case update.Status == statusKept:
		return c.texts.Text("versions.update_kept", update.Minor, cmp.Or(update.From, update.Minor), update.heldFolder, update.Minor)
	case update.From == "":
		return c.texts.Text("versions.update_done_minor", update.Minor, update.To)
	default:
		return c.texts.Text("versions.update_done", update.Minor, update.From, update.To)
	}
}

func (c commands) uninstall() *cobra.Command {
	return &cobra.Command{
		Use:   "uninstall <version>",
		Short: c.texts.Text("versions.uninstall_short"),
		Long:  c.texts.Text("versions.uninstall_long"),
		Args:  oneVersion,
		RunE: c.run(func(ctx context.Context, s *Service, args []string) error {
			result, err := s.uninstall(ctx, args[0])
			if err != nil {
				return err
			}

			if err := c.out.Print(c.texts.Text("versions.uninstall_done", result.Minor), result); err != nil {
				return err
			}

			if result.Removed {
				return nil
			}

			return c.out.Warn(c.texts.Text("versions.aside_later", result.aside))
		}),
	}
}
