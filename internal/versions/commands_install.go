package versions

import (
	"cmp"
	"context"
	"strings"

	"github.com/spf13/cobra"
)

func (c commands) install() *cobra.Command {
	return &cobra.Command{
		Use:   "install <version>",
		Short: c.texts.Text("versions.install_short"),
		Long:  c.texts.Text("versions.install_long"),
		Args:  oneVersion,
		RunE: c.run(func(ctx context.Context, s *Service, args []string) error {
			result, err := s.install(ctx, args[0], c.announceSource, c.proposeVCRuntime(s))
			if err != nil {
				return err
			}

			if err := c.warnInstalled(result); err != nil {
				return err
			}

			// A version installed already has no staged build to hold the
			// offer, so it gets the offer after the install, and an offer
			// refused before comes back.
			if result.AlreadyInstalled {
				result.VCRuntime, err = c.offerVCRuntime(ctx, s, result.Minor)
				if err != nil {
					return err
				}
			}

			result.Composer, err = c.offerComposer(ctx, s)
			if err != nil {
				return err
			}

			return c.out.Print(c.installText(result), result)
		}),
	}
}

// announceDownload tells on stderr which URL phpv downloads, before the
// download starts.
func (c commands) announceDownload(url string) error {
	return c.out.Warn(c.texts.Text("versions.install_download", url))
}

// announceSource tells on stderr which URL phpv downloads, before the
// download starts. When the URL before it failed, it first says so, and
// that phpv tries the next source.
func (c commands) announceSource(url, failed string) error {
	if failed != "" {
		if err := c.out.Warn(c.texts.Text("versions.download_next", failed)); err != nil {
			return err
		}
	}

	return c.announceDownload(url)
}

// warnInstalled tells on stderr the notices of an install, and that a real
// folder in the place of current leaves the version inactive. With --json,
// the notices are a field of the result instead.
func (c commands) warnInstalled(result installResult) error {
	if err := c.warnNotices(result.Minor, result.Notices); err != nil {
		return err
	}

	if result.realCurrent == "" {
		return nil
	}

	return c.out.Warn(c.texts.Text("versions.install_current_not_junction", result.realCurrent, result.Minor, result.Minor))
}

// warnNotices tells on stderr each notice of minor. With --json, the
// notices are a field of the result instead.
func (c commands) warnNotices(minor string, notices []notice) error {
	for _, n := range notices {
		if err := c.out.Warn(c.texts.Text("versions.notice_missing_dll", minor, n.Extension, n.Extension)); err != nil {
			return err
		}
	}

	return nil
}

// installText returns what phpv install prints on stdout: the patch it
// installed and its folder, or the patch installed already with the phpv
// update that brings a newer one, then the version that became active,
// then the Composer it installed.
func (c commands) installText(result installResult) string {
	line := c.texts.Text("versions.install_done", result.Patch, result.Path)
	if result.AlreadyInstalled {
		line = c.texts.Text("versions.install_already", cmp.Or(result.Patch, result.Minor), result.Minor)
	}

	lines := []string{line}
	if result.activated {
		lines = append(lines, c.texts.Text("versions.install_active", result.Minor))
	}

	if line := c.composerInstallLine(result.Composer); line != "" {
		lines = append(lines, line)
	}

	return strings.Join(lines, "\n")
}
