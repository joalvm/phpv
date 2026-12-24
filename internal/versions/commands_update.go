package versions

import (
	"cmp"
	"context"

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
			opts := updateOptions{force: force, steps: updateSteps{c: c}, offerRuntime: c.proposeVCRuntime(s)}
			if len(args) == 1 {
				opts.minor = args[0]
			}

			return c.updateVersions(ctx, s, opts)
		}),
	}

	console.AddSwitch(cmd.Flags(), &force, "force", "", c.texts.Text("versions.flag_force"))

	return cmd
}

// updateVersions is phpv update: it updates what opts says, then Composer when
// opts names no version, and prints the report. A version that keeps its patch,
// or whose update failed, ends with console.ErrIncomplete after its warning.
func (c commands) updateVersions(ctx context.Context, s *Service, opts updateOptions) error {
	result, err := s.update(ctx, opts)
	if err != nil {
		return err
	}

	result.Composer, err = c.updateComposer(ctx, s, opts.minor)
	if err != nil {
		return err
	}

	c.wordFailures(result)

	if err := c.updated(result); err != nil {
		return err
	}

	if result.incomplete() {
		return console.ErrIncomplete
	}

	return nil
}

// optionalVersion accepts no argument, or one minor version like 8.5.
func optionalVersion(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}

	return oneVersion(cmd, args)
}

// updated prints the report of phpv update after the line of each version
// and of Composer: what each version needs from the user, in the order of
// the lines, then what Composer needs, the restart that Windows asks for, and DONE with what
// phpv installed.
func (c commands) updated(result updateResult) error {
	for _, update := range result.Versions {
		if err := c.warnUpdated(update); err != nil {
			return err
		}
	}

	if result.Composer.err != nil {
		if err := c.warnComposerFailed(result.Composer.err, tryUpdatingComposer); err != nil {
			return err
		}
	}

	if err := c.warnRestart(result.VCRuntime); err != nil {
		return err
	}

	if err := c.updateDone(result); err != nil {
		return err
	}

	return c.out.Document(result)
}

// warnUpdated prints what a version needs from the user: what its new build
// skips, where the php.ini of a repaired version went, the folder of its old patch when a running program keeps it until a
// later run removes it, why it keeps its patch with the step that lets it
// move, or the error that failed its update. With --json, they are fields of
// the result instead.
func (c commands) warnUpdated(update versionUpdate) error {
	if err := c.warnNotices(update.Minor, update.Notices); err != nil {
		return err
	}

	if err := c.repairedBackup(update.Backup); err != nil {
		return err
	}

	if update.AsideLater != "" {
		if err := c.out.Warning("versions.aside_later", update.AsideLater); err != nil {
			return err
		}
	}

	switch update.Status {
	case statusKept:
		return c.warnKept(update)
	case statusFailed:
		return c.out.ProblemOf(update.err, c.table)
	default:
		return nil
	}
}

// warnKept says why a version keeps its patch, and what to do about it.
func (c commands) warnKept(update versionUpdate) error {
	patch := cmp.Or(update.From, update.Minor)

	if update.Reason == reasonVCRuntimeMissing {
		if err := c.out.Warning("versions.update_kept_runtime", update.Minor, patch, update.runtime.Needed); err != nil {
			return err
		}

		return c.out.Next("versions.update_kept_runtime_next", update.runtime.link, update.Minor)
	}

	if err := c.out.Warning("versions.update_kept", update.Minor, patch, update.heldFolder); err != nil {
		return err
	}

	return c.out.Next("versions.update_kept_next", update.Minor)
}

// updateDone says how many updates phpv installed, PHP and Composer together,
// or that everything is up to date. When nothing was installed and a version
// was kept or failed, or Composer failed, nothing went well, so it says
// nothing.
func (c commands) updateDone(result updateResult) error {
	installed := 0

	for _, update := range result.Versions {
		if update.Status == statusUpdated {
			installed++
		}
	}

	if result.Composer.Outcome == composerUpdated {
		installed++
	}

	switch {
	case installed > 0:
		return c.out.Done(c.texts.Plural("versions.update_done", installed), installed)
	case result.incomplete() || result.Composer.Outcome == composerFailed:
		return nil
	default:
		return c.out.Done("versions.update_nothing")
	}
}

// wordFailures gives each version of result whose update failed its
// reason and its error, with the code, the message and the hint that phpv
// update <minor> reports for the same error, found in the table of the run.
// It changes result.Versions in place.
func (c commands) wordFailures(result updateResult) {
	for i, update := range result.Versions {
		if update.Status != statusFailed {
			continue
		}

		code, message, hint := c.out.Diagnose(update.err, c.table)
		result.Versions[i].Reason = code
		result.Versions[i].Error = &updateFailure{Code: code, Message: message, Hint: hint}
	}
}

func (c commands) uninstall() *cobra.Command {
	return &cobra.Command{
		Use:   "uninstall <version|composer>",
		Short: c.texts.Text("versions.uninstall_short"),
		Long:  c.texts.Text("versions.uninstall_long"),
		Args:  versionOrComposer,
		RunE: c.run(func(ctx context.Context, s *Service, args []string) error {
			if args[0] == composerArgument {
				return c.uninstallComposerAlone(ctx, s)
			}

			result, err := s.uninstall(ctx, args[0])
			if err != nil {
				return err
			}

			return c.uninstalled(result)
		}),
	}
}

// uninstalled prints the report of phpv uninstall: a warning when a program
// still uses the folder, which a later run removes, then what was done and
// where the settings of the version stay.
func (c commands) uninstalled(result uninstallResult) error {
	if !result.Removed {
		if err := c.out.Warning("versions.aside_later", result.aside); err != nil {
			return err
		}
	}

	if err := c.out.Done("versions.uninstall_done", result.Minor); err != nil {
		return err
	}

	if result.layerKept {
		if err := c.out.Detail("versions.uninstall_layer_kept", result.Minor); err != nil {
			return err
		}
	}

	return c.out.Document(result)
}
