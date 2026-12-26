package versions

import (
	"context"
	"slices"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpbuild"
)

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

			return c.printInstalled(ctx, s)
		}),
	}

	console.AddSwitch(cmd.Flags(), &remote, "remote", "", c.texts.Text("versions.flag_remote"))

	return cmd
}

// printInstalled prints the installed versions, newest first, each with how
// many extensions its PHP loads. The count is left out when a layer cannot be
// read or a PHP does not run, which --verbose says; the list is whole without
// it.
func (c commands) printInstalled(ctx context.Context, s *Service) error {
	versions, err := s.list()
	if err != nil {
		return err
	}

	counts, err := s.extensionCounts(ctx)
	if err != nil {
		c.out.Trace("%v", err)
	}

	if err := c.listInstalled(versions, counts); err != nil {
		return err
	}

	return c.out.Document(versionsDocument[installedVersion]{Versions: versions})
}

// listInstalled prints the report of phpv list: the topic, which counts the
// versions that run, a leader line per version, how to repair each damaged one
// and the two hints, or the topic and the way to install one.
func (c commands) listInstalled(versions []installedVersion, counts map[string]int) error {
	if len(versions) == 0 {
		if err := c.out.Topic(console.BadgePHP, "versions.list_none"); err != nil {
			return err
		}

		return c.out.Next("versions.list_none_next")
	}

	healthy := countHealthy(versions)
	if err := c.out.Topic(console.BadgePHP, c.texts.Plural("versions.list_installed", healthy), healthy); err != nil {
		return err
	}

	for _, version := range slices.Backward(versions) {
		if err := c.out.Leader(c.installedLeader(version, counts)); err != nil {
			return err
		}
	}

	if err := c.repairHints(versions); err != nil {
		return err
	}

	return c.listHints(versions)
}

// countHealthy returns how many of versions are not damaged.
func countHealthy(versions []installedVersion) int {
	healthy := 0

	for _, version := range versions {
		if !version.Damaged {
			healthy++
		}
	}

	return healthy
}

// repairHints prints how to repair each damaged version of versions, the
// newest first.
func (c commands) repairHints(versions []installedVersion) error {
	for _, version := range slices.Backward(versions) {
		if !version.Damaged {
			continue
		}

		if err := c.out.Next("versions.list_repair", version.Minor, version.Minor); err != nil {
			return err
		}
	}

	return nil
}

// installedLeader returns the line of an installed version: its minor
// version and patch, how many extensions it loads when that is known, and, for
// the active one, its minor version in strong text and ACTIVE.
func (c commands) installedLeader(version installedVersion, counts map[string]int) console.Leader {
	line := console.Leader{Name: console.Piece{Text: console.Value(version.Minor)}, Label: patchLabel(version.Patch)}

	if count, known := counts[version.Minor]; known {
		line.Datum = []console.Piece{console.Faint(c.texts.Plural("versions.list_extensions", count), count)}
	}

	if version.Active {
		line.Name.Tone, line.State = console.ToneStrong, console.Active()
	}

	if version.Damaged {
		line.Datum, line.State = []console.Piece{console.Faint("versions.list_damaged")}, console.Problem()
	}

	return line
}

// patchLabel returns the label of a version beside its minor version: its
// patch, or nothing when the patch cannot be read.
func patchLabel(patch string) console.Text {
	if patch == "" {
		return console.Text{}
	}

	return console.Value(patch)
}

// listHints prints the line that ends phpv list: the version that phpv use
// would switch to, when there is one, and phpv list --remote.
func (c commands) listHints(versions []installedVersion) error {
	for _, version := range slices.Backward(versions) {
		if !version.Active && !version.Damaged {
			return c.out.Detail("versions.list_switch", version.Minor)
		}
	}

	return c.out.Detail("versions.list_published")
}

// printPublished prints every version that downloads.php.net publishes,
// newest first, with how far PHP supports each one, and then what to do: the
// updates that bring a newer patch, and the install of one that is missing. A
// support that cannot be read is a warning after the list.
func (c commands) printPublished(ctx context.Context, s *Service) error {
	versions, err := s.published(ctx)
	if err != nil {
		return err
	}

	// The list is whole without the support, so a document that cannot be
	// read leaves the support out and warns, and never fails the command.
	supportErr := s.markSupport(ctx, versions)
	if supportErr != nil {
		c.out.Trace("%v", supportErr)
	}

	newest := slices.Clone(versions)
	slices.Reverse(newest)

	if err := c.listPublished(newest); err != nil {
		return err
	}

	if supportErr != nil {
		if err := c.out.Warning("versions.remote_support_unread"); err != nil {
			return err
		}
	}

	if err := c.suggestUpdates(newest); err != nil {
		return err
	}

	if err := c.suggestInstall(newest); err != nil {
		return err
	}

	return c.out.Document(versionsDocument[publishedVersion]{Versions: versions})
}

// listPublished prints the topic of phpv list --remote and a line for each of
// versions.
func (c commands) listPublished(versions []publishedVersion) error {
	if err := c.out.Topic(console.BadgePHP, "versions.remote_title"); err != nil {
		return err
	}

	for _, version := range versions {
		if err := c.out.Leader(c.publishedLeader(version)); err != nil {
			return err
		}
	}

	return nil
}

// publishedLeader returns the line of a published version: its minor version
// and latest patch, its support when it is known, the patch installed when it
// is an older one, and ACTIVE or INSTALLED when the version is on this
// machine.
func (c commands) publishedLeader(version publishedVersion) console.Leader {
	line := console.Leader{
		Name:  console.Piece{Text: console.Value(version.Minor), Tone: console.ToneStrong},
		Label: patchLabel(version.Patch),
	}

	if piece, known := supportPiece(version); known {
		line.Datum = append(line.Datum, piece)
	}

	if version.outdated {
		line.Datum = append(line.Datum, console.Piece{Text: console.Value(version.InstalledPatch), Tone: console.ToneWarning})
	}

	if version.Damaged {
		line.Datum = append(line.Datum, console.Faint("versions.list_damaged"))
	}

	switch {
	case version.Damaged:
		line.State = console.Problem()
	case version.active:
		line.State = console.Active()
	case version.outdated:
		line.State = console.InstalledBehind()
	case version.installed:
		line.State = console.Installed()
	}

	return line
}

// supportPiece returns how far PHP supports version, and until when, as the
// datum of its line: plain while it has full support, a warning when it has
// security fixes only, and faint when it has none. An unknown support has no
// piece.
func supportPiece(version publishedVersion) (console.Piece, bool) {
	switch version.Support {
	case phpbuild.SupportSupported:
		if until := version.SupportUntil; until != nil {
			return console.Plain("versions.support_supported_until", *until), true
		}

		return console.Plain("versions.support_supported"), true
	case phpbuild.SupportSecurity:
		text := console.Text{Key: "versions.support_security"}
		if until := version.SupportUntil; until != nil {
			text = console.Text{Key: "versions.support_security_until", Args: []any{*until}}
		}

		return console.Piece{Text: text, Tone: console.ToneWarning}, true
	case phpbuild.SupportEOL:
		return console.Faint("versions.support_eol"), true
	case phpbuild.SupportUnknown:
		return console.Piece{}, false
	}

	return console.Piece{}, false
}

// suggestUpdates prints, for each version whose installed patch is older
// than the published one, the phpv update that brings the new patch.
func (c commands) suggestUpdates(versions []publishedVersion) error {
	for _, version := range versions {
		if !version.outdated {
			continue
		}

		if err := c.out.Next("versions.remote_update_next", version.Minor); err != nil {
			return err
		}
	}

	return nil
}

// suggestInstall ends phpv list --remote with the install of the first of
// versions, newest first, that is worth installing, when there is one.
func (c commands) suggestInstall(versions []publishedVersion) error {
	i := slices.IndexFunc(versions, publishedVersion.worthInstalling)
	if i < 0 {
		return nil
	}

	return c.out.Detail("versions.remote_install", versions[i].Minor)
}
