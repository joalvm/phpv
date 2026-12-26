package versions

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpbuild"
)

// Version is a minor version as the full screen lists it: one that is
// installed, one that downloads.php.net publishes, or both.
type Version struct {
	// Minor is the minor version, like 8.5.
	Minor string

	// Patch is the patch that the row shows: the installed one, which is empty
	// when phpv cannot read it, and the newest published one for a version
	// that is not installed or is damaged, whose repair puts it.
	Patch string

	// Latest is the newest patch that downloads.php.net publishes, or empty
	// when it publishes no build of the version.
	Latest string

	// Support is how far the PHP project supports the version, and until
	// when. Its state is phpbuild.SupportUnknown when the project does not say.
	Support phpbuild.SupportPeriod

	// Installed reports a folder of the version in the phpv folder, and Active
	// that current points at it.
	Installed bool
	Active    bool

	// Damaged reports a folder without its php.exe, which has no patch until
	// it is repaired.
	Damaged bool

	// Behind reports an installed patch older than Latest.
	Behind bool
}

// Overview is what the tab of versions shows: every version newest first.
type Overview struct {
	Versions []Version

	// Unread is why a part of the list could not be read, or nil when all of it
	// could: the builds that downloads.php.net publishes, without which the
	// versions are the installed ones, with no latest patch and no support.
	Unread error
}

// Overview reads the versions, installed and published, newest first. A
// downloads.php.net that cannot be read is not an error: the installed versions
// are listed, and Unread says why the others are not. The support document that
// cannot be read leaves the support of each version unknown, as phpv list
// --remote does, since the list is whole without it.
func (s *Service) Overview(ctx context.Context) (Overview, error) {
	var overview Overview

	published, err := s.published(ctx)
	if _, down := errors.AsType[*downloadError](err); down {
		overview.Unread, published = err, nil
	} else if err != nil {
		return Overview{}, err
	}

	// The list is whole without the support: see the comment of Overview.
	_ = s.markSupport(ctx, published)

	installed, err := s.list()
	if err != nil {
		return Overview{}, err
	}

	overview.Versions = merged(published, installed)

	return overview, nil
}

// merged returns a version for each minor version of published and installed,
// newest first.
func merged(published []publishedVersion, installed []installedVersion) []Version {
	versions := make([]Version, 0, len(published)+len(installed))
	known := make(map[string]bool, len(published))

	for _, version := range published {
		// The state is Support, which says unknown when the period was not read.
		period := version.period
		period.State = version.Support

		row := Version{
			Minor: version.Minor, Patch: version.Patch, Latest: version.Patch, Support: period,
			Installed: version.installed, Active: version.active, Behind: version.outdated, Damaged: version.Damaged,
		}
		// A damaged version has no patch of its own: its row shows the one
		// that the repair puts, which is the published one.
		if version.installed && !version.Damaged {
			row.Patch = version.InstalledPatch
		}

		versions = append(versions, row)
		known[version.Minor] = true
	}

	for _, version := range installed {
		if !known[version.Minor] {
			versions = append(versions, Version{
				Minor: version.Minor, Patch: version.Patch, Support: phpbuild.SupportPeriod{State: phpbuild.SupportUnknown},
				Installed: true, Active: version.Active, Damaged: version.Damaged,
			})
		}
	}

	slices.SortFunc(versions, func(a, b Version) int { return cmp.Compare(0, home.CompareMinor(a.Minor, b.Minor)) })

	return versions
}
