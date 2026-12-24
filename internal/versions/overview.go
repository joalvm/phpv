package versions

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/joalvm/phpv/internal/composer"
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
	// that is not installed.
	Patch string

	// Latest is the newest patch that downloads.php.net publishes, or empty
	// when it publishes no build of the version.
	Latest string

	// Support is how far the PHP project supports the version, or
	// phpbuild.SupportUnknown when it does not say.
	Support phpbuild.Support

	// Installed reports a folder of the version in the phpv folder, and Active
	// that current points at it.
	Installed bool
	Active    bool

	// Damaged reports a folder without its php.exe, which has no patch until
	// it is repaired.
	Damaged bool

	// Behind reports an installed patch older than Latest.
	Behind bool

	// Folder is the folder of an installed version, relative to the phpv
	// folder, like versions\8.5, and empty for any other.
	Folder string
}

// Overview is what the tab of versions shows: every version newest first, and
// Composer.
type Overview struct {
	Versions []Version

	// Composer is composer.phar as the tab shows it.
	Composer composer.Status

	// Unread is why a part of the list could not be read, or nil when all of it
	// could: the builds that downloads.php.net publishes, without which the
	// versions are the installed ones, with no latest patch and no support, or
	// what Composer says of itself.
	Unread error
}

// Overview reads the versions, installed and published, newest first, and
// Composer. A downloads.php.net that cannot be read is not an error: the
// installed versions are listed, and Unread says why the others are not. The
// support document that cannot be read leaves the support of each version
// unknown, as phpv list --remote does, since the list is whole without it. A
// Composer that cannot be asked, as with a PHP that a debugger holds, is listed
// with what is known of it.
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

	for i, version := range overview.Versions {
		if version.Installed {
			overview.Versions[i].Folder = filepath.Join(filepath.Base(s.home.VersionsDir()), version.Minor)
		}
	}

	overview.Composer, err = s.composer.Status(ctx)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return Overview{}, fmt.Errorf("read Composer: %w", ctxErr)
	}

	if overview.Unread == nil {
		overview.Unread = err
	}

	return overview, nil
}

// merged returns a version for each minor version of published and installed,
// newest first.
func merged(published []publishedVersion, installed []installedVersion) []Version {
	versions := make([]Version, 0, len(published)+len(installed))
	known := make(map[string]bool, len(published))

	for _, version := range published {
		row := Version{
			Minor: version.Minor, Patch: version.Patch, Latest: version.Patch, Support: version.Support,
			Installed: version.installed, Active: version.active, Behind: version.outdated, Damaged: version.Damaged,
		}
		if version.installed {
			row.Patch = version.InstalledPatch
		}

		versions = append(versions, row)
		known[version.Minor] = true
	}

	for _, version := range installed {
		if !known[version.Minor] {
			versions = append(versions, Version{
				Minor: version.Minor, Patch: version.Patch, Support: phpbuild.SupportUnknown,
				Installed: true, Active: version.Active, Damaged: version.Damaged,
			})
		}
	}

	slices.SortFunc(versions, func(a, b Version) int { return cmp.Compare(0, home.CompareMinor(a.Minor, b.Minor)) })

	return versions
}
