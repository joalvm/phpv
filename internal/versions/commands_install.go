package versions

import (
	"cmp"
	"context"

	"github.com/spf13/cobra"
)

// install returns phpv install, which installs a minor version of PHP and
// offers Composer after it, or installs Composer alone when the argument is
// composer.
func (c commands) install() *cobra.Command {
	return &cobra.Command{
		Use:   "install <version|composer>",
		Short: c.texts.Text("versions.install_short"),
		Long:  c.texts.Text("versions.install_long"),
		Args:  versionOrComposer,
		RunE: c.run(func(ctx context.Context, s *Service, args []string) error {
			if args[0] == composerArgument {
				return c.installComposerAlone(ctx, s)
			}

			result, err := c.installVersion(ctx, s, args[0])
			if err != nil {
				return err
			}

			result.Composer, err = c.offerComposer(ctx, s)
			if err != nil {
				return err
			}

			return c.out.Document(result)
		}),
	}
}

// installVersion installs minor as phpv install does, up to the question
// whether to use it from now on: the steps, the warnings and DONE. What
// follows is the offer of Composer, which the command makes and the full
// screen does not, since Composer has its own row there.
func (c commands) installVersion(ctx context.Context, s *Service, minor string) (installResult, error) {
	result, err := s.install(ctx, minor, installSteps{c: c}, c.proposeVCRuntime(s))
	if err != nil {
		return installResult{}, err
	}

	return c.installed(ctx, s, result)
}

// installed prints what comes after the steps of phpv install: the warnings
// of the install, then DONE, then the question whether to use the version
// from now on, when another one is active. A version installed already has no
// staged build to hold the VC++ runtime offer, so it gets the offer after the
// install, and an offer refused before comes back.
func (c commands) installed(ctx context.Context, s *Service, result installResult) (installResult, error) {
	var err error

	if result.AlreadyInstalled {
		result.VCRuntime, err = c.offerVCRuntime(ctx, s, result.Minor)
		if err != nil {
			return installResult{}, err
		}
	}

	if err := c.warnInstalled(result); err != nil {
		return installResult{}, err
	}

	if err := c.installDone(result); err != nil {
		return installResult{}, err
	}

	return c.activate(ctx, s, result)
}

// installDone says that the version is installed, or that it was, with the
// phpv update that brings its newest patch.
func (c commands) installDone(result installResult) error {
	if !result.AlreadyInstalled {
		if err := c.out.Done("versions.install_done", result.Patch); err != nil {
			return err
		}

		return c.repairedBackup(result.Backup)
	}

	if err := c.out.Done("versions.install_already", cmp.Or(result.Patch, result.Minor)); err != nil {
		return err
	}

	return c.out.Detail("versions.install_already_detail", result.Minor)
}

// repairedBackup says where the php.ini of a repaired version went, when
// there was one to keep.
func (c commands) repairedBackup(backup *string) error {
	if backup == nil {
		return nil
	}

	return c.out.Detail("versions.repaired_backup", *backup)
}

// activate says that the first version installed became the active one, or
// asks whether to use the version from now on when another one is active,
// and makes it active on yes, as phpv use does. With --json, and with no
// terminal, the answer is no: the result says it in activated.
func (c commands) activate(ctx context.Context, s *Service, result installResult) (installResult, error) {
	switch {
	case result.Activated:
		return result, c.nowActive(s.activeResult(result.Minor))
	case !result.offerUse:
		return result, nil
	}

	yes, err := c.out.Ask("versions.install_use_question", result.Minor)
	if err != nil || !yes {
		return result, err
	}

	used, err := s.use(ctx, result.Minor)
	if err != nil {
		return installResult{}, err
	}

	result.Active, result.Activated = true, true

	return result, c.nowActive(used)
}

// nowActive says that the version that phpv install installed is the active
// one, after the warning of phpv use when php in the PATH is another one.
func (c commands) nowActive(result useResult) error {
	if err := c.warnPath(result); err != nil {
		return err
	}

	return c.out.Done("versions.install_active", cmp.Or(result.Patch, result.Minor))
}

// warnInstalled prints the warnings of an install: what the build skips,
// that a real folder in the place of current leaves the version inactive, and
// the restart that Windows asks for after the VC++ runtime. With --json, the
// notices are a field of the result instead.
func (c commands) warnInstalled(result installResult) error {
	if err := c.warnNotices(result.Minor, result.Notices); err != nil {
		return err
	}

	if result.realCurrent != "" {
		if err := c.out.Warning("versions.install_current_not_junction", result.realCurrent, result.Minor); err != nil {
			return err
		}

		if err := c.out.Next("versions.install_current_not_junction_next", result.Minor); err != nil {
			return err
		}
	}

	return c.warnRestart(result.VCRuntime)
}

// warnNotices prints a warning for each notice of minor. With --json, the
// notices are a field of the result instead.
func (c commands) warnNotices(minor string, notices []notice) error {
	for _, n := range notices {
		if err := c.out.Warning("versions.notice_missing_dll", minor, n.Extension, n.Extension); err != nil {
			return err
		}
	}

	return nil
}
