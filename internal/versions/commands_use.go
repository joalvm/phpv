package versions

import (
	"cmp"
	"context"

	"github.com/spf13/cobra"
)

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

			return c.used(result)
		}),
	}
}

// used prints the report of phpv use, and its document.
func (c commands) used(result useResult) error {
	if err := c.printActive(result); err != nil {
		return err
	}

	return c.out.Document(result)
}

// printActive prints the blocks that say which version is active now: a
// warning when php in the PATH is not the active version, with the step that
// fixes it, then which version is active now and what that reaches. With
// --json, the warning is a field of the result instead. phpv install prints
// them too when it makes the version active.
func (c commands) printActive(result useResult) error {
	if err := c.warnPath(result); err != nil {
		return err
	}

	if err := c.out.Done("versions.use_done", cmp.Or(result.Patch, result.Minor)); err != nil {
		return err
	}

	return c.out.Detail("versions.use_done_detail")
}

// warnPath warns when php in the PATH is not the active version, and says
// what to do about it.
func (c commands) warnPath(result useResult) error {
	switch result.PathWarning {
	case phpNotInPath:
		if err := c.out.Warning("versions.use_not_in_path"); err != nil {
			return err
		}

		return c.out.Next("versions.use_not_in_path_next")
	case otherPHPFirst:
		if err := c.out.Warning("versions.use_other_first", result.OtherPHP); err != nil {
			return err
		}

		return c.out.Next("versions.use_other_first_next")
	case pathOK:
	}

	return nil
}
