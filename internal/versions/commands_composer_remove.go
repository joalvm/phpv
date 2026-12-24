package versions

import (
	"context"

	"github.com/joalvm/phpv/internal/console"
)

// uninstallComposerAlone is phpv uninstall composer: it removes Composer, its
// launcher and its global packages, and prints DONE with how many global
// packages left with it, a faint line with the files that stayed, when any did,
// and one that says how to install Composer again. Its error is the error of
// the command, and --json prints what the uninstall removed and kept.
func (c commands) uninstallComposerAlone(ctx context.Context, s *Service) error {
	removed, err := s.composer.Uninstall(ctx)
	if err != nil {
		return err
	}

	if count := len(removed.GlobalPackages); count > 0 {
		err = c.out.Done(c.texts.Plural("versions.composer_removed_with", count), count)
	} else {
		err = c.out.Done("versions.composer_removed")
	}

	if err != nil {
		return err
	}

	if err := c.sayKept(removed.Kept); err != nil {
		return err
	}

	if err := c.out.Detail("versions.composer_removed_detail"); err != nil {
		return err
	}

	return c.out.Document(removed)
}

// sayKept prints the files of the folder of Composer that stayed, with the
// folder as Windows writes it, and nothing when there were none.
func (c commands) sayKept(kept []string) error {
	if len(kept) == 0 {
		return nil
	}

	paths := make(console.Names, len(kept))
	for i, name := range kept {
		paths[i] = `composer\` + name
	}

	return c.out.Detail(c.texts.Plural("versions.composer_kept", len(kept)), paths)
}
