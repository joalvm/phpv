package versions

import "context"

// uninstallComposerAlone is phpv uninstall composer: it removes Composer, its
// launcher and its global packages, and prints DONE with how many global
// packages left with it and a faint line that says how to install Composer
// again. Its error is the error of the command, and --json prints what
// the uninstall removed.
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

	if err := c.out.Detail("versions.composer_removed_detail"); err != nil {
		return err
	}

	return c.out.Document(removed)
}
