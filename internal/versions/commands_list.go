package versions

import (
	"context"
	"slices"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpbuild"
)

// hintGap is what separates the two hints that end phpv list. It is a value
// and not a part of the text because a text wraps between words, and a run of
// spaces in it would shrink to one.
const hintGap = "   "

func (c commands) list() *cobra.Command {
	var remote, all bool

	cmd := &cobra.Command{
		Use:   "list",
		Short: c.texts.Text("versions.list_short"),
		Long:  c.texts.Text("versions.list_long"),
		Args:  noArguments,
		RunE: c.run(func(ctx context.Context, s *Service, _ []string) error {
			switch {
			case all && !remote:
				return errFlagNeedsRemote
			case remote:
				return c.printPublished(ctx, s, func(version publishedVersion) bool {
					return !all && version.endedAndAbsent()
				})
			default:
				return c.printInstalled(s)
			}
		}),
	}

	console.AddSwitch(cmd.Flags(), &remote, "remote", "", c.texts.Text("versions.flag_remote"))
	console.AddSwitch(cmd.Flags(), &all, "all", "", c.texts.Text("versions.flag_all"))

	return cmd
}

// printInstalled prints the installed versions, newest first, each with how
// many extensions it loads. The count is left out when the layers cannot be
// read, which --verbose says; the list is whole without it.
func (c commands) printInstalled(s *Service) error {
	versions, err := s.list()
	if err != nil {
		return err
	}

	counts, err := s.extensionCounts()
	if err != nil {
		c.out.Trace("%v", err)
	}

	if err := c.listInstalled(versions, counts); err != nil {
		return err
	}

	return c.out.Document(versionsDocument[installedVersion]{Versions: versions})
}

// listInstalled prints the report of phpv list: the topic, a leader line per
// version and the two hints, or the topic and the way to install one.
func (c commands) listInstalled(versions []installedVersion, counts map[string]int) error {
	if len(versions) == 0 {
		if err := c.out.Topic(console.BadgePHP, "versions.list_none"); err != nil {
			return err
		}

		return c.out.Next("versions.list_none_next")
	}

	if err := c.out.Topic(console.BadgePHP, c.texts.Plural("versions.list_installed", len(versions)), len(versions)); err != nil {
		return err
	}

	for _, version := range slices.Backward(versions) {
		if err := c.out.Leader(c.installedLeader(version, counts)); err != nil {
			return err
		}
	}

	return c.listHints(versions)
}

// installedLeader returns the line of an installed version: its minor
// version and patch, how many extensions it loads when that is known, and
// ACTIVE for the active one.
func (c commands) installedLeader(version installedVersion, counts map[string]int) console.Leader {
	line := console.Leader{Label: versionLabel(version.Minor, version.Patch)}

	if count, known := counts[version.Minor]; known {
		line.Datum = []console.Piece{console.Faint(c.texts.Plural("versions.list_extensions", count), count)}
	}

	if version.Active {
		line.State = console.Active()
	}

	return line
}

// versionLabel returns the label of a version on its line: the minor version
// and its patch, or the minor version alone when its patch cannot be read.
func versionLabel(minor, patch string) console.Text {
	if patch == "" {
		return console.Value(minor)
	}

	return console.Text{Key: "versions.list_label", Args: []any{minor, patch}}
}

// listHints prints the line that ends phpv list: the version that phpv use
// would switch to, when there is one, and phpv list --remote.
func (c commands) listHints(versions []installedVersion) error {
	published := console.Text{Key: "versions.list_published"}

	for _, version := range slices.Backward(versions) {
		if !version.Active {
			hint := console.Text{Key: "versions.list_switch", Args: []any{version.Minor}}

			return c.out.Detail("versions.list_hints", hint, console.Value(hintGap), published)
		}
	}

	return c.out.Detail(published.Key)
}

// printPublished prints the versions that downloads.php.net publishes, newest
// first, with how far PHP supports each one, except the ones that leavesOut
// names, which become one line that says how many. A support that cannot be
// read is a warning after the list, and leaves no version out.
func (c commands) printPublished(ctx context.Context, s *Service, leavesOut func(publishedVersion) bool) error {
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

	shown, err := c.listPublished(versions, leavesOut)
	if err != nil {
		return err
	}

	if supportErr != nil {
		if err := c.out.Warning("versions.remote_support_unread"); err != nil {
			return err
		}
	}

	if err := c.suggestUpdates(shown); err != nil {
		return err
	}

	return c.out.Document(versionsDocument[publishedVersion]{Versions: versions})
}

// listPublished prints the topic and the lines of phpv list --remote, and
// returns the versions that have a line.
func (c commands) listPublished(versions []publishedVersion, leavesOut func(publishedVersion) bool) ([]publishedVersion, error) {
	if err := c.out.Topic(console.BadgePHP, "versions.remote_title"); err != nil {
		return nil, err
	}

	var shown, left []publishedVersion

	for _, version := range slices.Backward(versions) {
		if leavesOut(version) {
			left = append(left, version)
		} else {
			shown = append(shown, version)
		}
	}

	for _, version := range shown {
		if err := c.out.Leader(c.publishedLeader(version)); err != nil {
			return nil, err
		}
	}

	return shown, c.sayLeftOut(left)
}

// publishedLeader returns the line of a published version: its minor version
// and latest patch, its support when it is known, the patch installed when it
// is an older one, and ACTIVE or INSTALLED when the version is on this
// machine.
func (c commands) publishedLeader(version publishedVersion) console.Leader {
	line := console.Leader{Label: versionLabel(version.Minor, version.Patch)}

	if piece, known := c.supportPiece(version.Support); known {
		line.Datum = append(line.Datum, piece)
	}

	if version.outdated {
		line.Datum = append(line.Datum, console.Piece{Text: console.Value(version.InstalledPatch), Tone: console.ToneWarning})
	}

	switch {
	case version.active:
		line.State = console.Active()
	case version.outdated:
		line.State = console.InstalledBehind()
	case version.installed:
		line.State = console.Installed()
	}

	return line
}

// supportPiece returns how far PHP supports a version, as the datum of its
// line: faint when it has full support or none, and a warning when it has
// security fixes only. An unknown support has no piece.
func (c commands) supportPiece(support phpbuild.Support) (console.Piece, bool) {
	switch support {
	case phpbuild.SupportSupported:
		return console.Faint("versions.support_supported"), true
	case phpbuild.SupportSecurity:
		return console.Piece{Text: console.Text{Key: "versions.support_security"}, Tone: console.ToneWarning}, true
	case phpbuild.SupportEOL:
		return console.Faint("versions.support_eol"), true
	case phpbuild.SupportUnknown:
		return console.Piece{}, false
	}

	return console.Piece{}, false
}

// sayLeftOut prints the line that tells how many versions at end of life
// phpv list --remote left out, from which to which, and the flag that shows
// them. left is newest first, and has nothing when no version was left out.
func (c commands) sayLeftOut(left []publishedVersion) error {
	switch len(left) {
	case 0:
		return nil
	case 1:
		return c.out.Detail(c.texts.Plural("versions.list_hidden", 1), left[0].Minor)
	default:
		return c.out.Detail(c.texts.Plural("versions.list_hidden", len(left)), len(left), left[len(left)-1].Minor, left[0].Minor)
	}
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
