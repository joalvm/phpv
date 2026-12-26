package versions

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/platform"
)

// installedVersion is a version in the versions folder, as phpv list
// prints it.
type installedVersion struct {
	Minor string `json:"minor"`

	// Patch is the product version of its php.exe, like 8.5.13, or empty
	// when phpv cannot read one.
	Patch string `json:"patch"`

	Active bool `json:"active"`

	// Damaged reports a version without its php.exe, which has no patch.
	Damaged bool `json:"damaged"`
}

// publishedVersion is the latest build of a minor version that
// downloads.php.net publishes, as phpv list --remote prints it.
type publishedVersion struct {
	Minor string `json:"minor"`
	Patch string `json:"patch"`

	// InstalledPatch is the patch of the installed version, or empty when
	// the version is not installed, is damaged or its patch cannot be read.
	InstalledPatch string `json:"installed_patch"`

	// Damaged reports a version of this machine without its php.exe.
	Damaged bool `json:"damaged"`

	// Support is how far the PHP project supports the minor version. It is
	// phpbuild.SupportUnknown until markSupport reads the document, and when
	// the document does not say.
	Support phpbuild.Support `json:"support"`

	// SupportUntil is the day that Support ends, as YYYY-MM-DD, or nil when
	// the document gives none.
	SupportUntil *string `json:"support_until"`

	// installed tells an installed version whose patch cannot be read
	// from one that is not installed, outdated marks an installed patch
	// older than the published one, and active marks the version that
	// current points at. Only the text output shows them. period is Support
	// with the days that it and the security fixes end, which the full screen
	// shows.
	installed bool
	outdated  bool
	active    bool
	period    phpbuild.SupportPeriod
}

// list returns the installed and the damaged versions, sorted as numbers,
// each with its patch, and marks the one that current points at. A current
// that points at no version marks none: list shows what there is, and
// phpv use tells what is wrong with current. With no version, the list is
// empty, never nil, so JSON prints it as an array.
func (s *Service) list() ([]installedVersion, error) {
	minors, damaged, err := s.heldVersions()
	if err != nil {
		return nil, err
	}

	active, err := s.activeOrNone()
	if err != nil {
		return nil, err
	}

	versions := make([]installedVersion, 0, len(minors))
	for _, minor := range minors {
		version := installedVersion{Minor: minor, Active: minor == active}
		if _, version.Damaged = damaged[minor]; !version.Damaged {
			version.Patch = s.patch(minor)
		}

		versions = append(versions, version)
	}

	return versions, nil
}

// worthInstalling reports a version that is not installed and whose support
// goes on, or is unknown.
func (v publishedVersion) worthInstalling() bool {
	return !v.installed && v.Support != phpbuild.SupportEOL
}

// activeOrNone returns the minor version that current points at, or "" when
// it points at no installed version, which is no error for a list.
func (s *Service) activeOrNone() (string, error) {
	active, err := s.activeMinor()
	if err != nil && !errors.Is(err, errNoActiveVersion) {
		return "", err
	}

	return active, nil
}

// heldVersions returns every version that phpv holds, installed or damaged,
// sorted as numbers, and the damaged ones by their minor version.
func (s *Service) heldVersions() ([]string, map[string]home.DamagedVersion, error) {
	installed, err := s.home.Installed()
	if err != nil {
		return nil, nil, err
	}

	damaged, err := s.damagedVersions()
	if err != nil {
		return nil, nil, err
	}

	held := slices.AppendSeq(installed, maps.Keys(damaged))
	slices.SortFunc(held, home.CompareMinor)

	return held, damaged, nil
}

// extensionCounts returns how many extensions each installed version loads:
// the ones its PHP has built in and the ones it loads from its DLLs. A layer
// that cannot be read, or a PHP that does not run, leaves its version without
// a count: the others keep theirs, and the first of those errors comes with
// them.
func (s *Service) extensionCounts(ctx context.Context) (map[string]int, error) {
	installed, err := s.home.Installed()
	if err != nil {
		return nil, err
	}

	counts := map[string]int{}

	var failed error

	for _, minor := range installed {
		loaded, err := s.ini.LoadedExtensions(ctx, minor)
		if err != nil {
			failed = cmp.Or(failed, err)

			continue
		}

		maps.Copy(counts, loaded.Loaded)
	}

	return counts, failed
}

// current returns the active version and its patch. When current points
// at a damaged version, it returns a *home.DamagedError, and when it points
// at no other installed version, an error that matches errNoActiveVersion.
func (s *Service) current() (installedVersion, error) {
	if minor, err := s.activeMinor(); err == nil && minor != "" {
		if err := s.home.CheckDamaged(minor); err != nil {
			return installedVersion{}, err
		}
	}

	minor, err := s.activeVersion()
	if err != nil {
		return installedVersion{}, err
	}

	return installedVersion{Minor: minor, Patch: s.patch(minor), Active: true}, nil
}

// activeVersion returns the installed version that current points at.
// When current points at no installed version, it returns an error that
// matches errNoActiveVersion.
func (s *Service) activeVersion() (string, error) {
	minor, err := s.activeMinor()
	if err != nil {
		return "", err
	}

	if minor == "" {
		return "", errNoActiveVersion
	}

	installed, err := s.isInstalled(minor)
	if err != nil {
		return "", err
	}

	if !installed {
		return "", fmt.Errorf("%w: current points at %s, which is not installed", errNoActiveVersion, minor)
	}

	return minor, nil
}

// published returns the latest build of each minor version that
// downloads.php.net publishes, oldest first, with the patch of each
// installed one. An index that cannot be read is a *downloadError.
func (s *Service) published(ctx context.Context) ([]publishedVersion, error) {
	index, err := s.fetchIndex(ctx)
	if err != nil {
		return nil, err
	}

	minors, damaged, err := s.heldVersions()
	if err != nil {
		return nil, err
	}

	active, err := s.activeOrNone()
	if err != nil {
		return nil, err
	}

	builds := index.Latest()

	versions := make([]publishedVersion, 0, len(builds))
	for _, build := range builds {
		version := publishedVersion{
			Minor:   fmt.Sprintf("%d.%d", build.Version.Major, build.Version.Minor),
			Patch:   build.Version.String(),
			Support: phpbuild.SupportUnknown,
		}

		version.active = version.Minor == active

		version.installed = slices.Contains(minors, version.Minor)
		if _, version.Damaged = damaged[version.Minor]; version.installed && !version.Damaged {
			version.InstalledPatch = s.patch(version.Minor)
			version.outdated = isOlder(version.InstalledPatch, build.Version)
		}

		versions = append(versions, version)
	}

	return versions, nil
}

// markSupport sets the support of each of versions to the state that the
// PHP project gives its minor version, and the day that it ends. A version
// that the document does not name stays unknown. With no version it asks
// nothing. A document that cannot be read is the error, and leaves every
// version unknown.
func (s *Service) markSupport(ctx context.Context, versions []publishedVersion) error {
	if len(versions) == 0 {
		return nil
	}

	support, err := phpbuild.FetchSupport(ctx, s.client, s.sources)
	if err != nil {
		return err
	}

	for i, version := range versions {
		period, named := support[version.Minor]
		if !named {
			continue
		}

		versions[i].Support, versions[i].period = period.State, period
		if period.Until != "" {
			versions[i].SupportUntil = &period.Until
		}
	}

	return nil
}

// fetchIndex reads the index of the PHP builds. An index that cannot be
// read is a *downloadError that names the base URL of the builds.
func (s *Service) fetchIndex(ctx context.Context) (phpbuild.Index, error) {
	index, err := phpbuild.Fetch(ctx, s.client, s.sources)
	if err != nil {
		return phpbuild.Index{}, &downloadError{url: s.sources.Downloads, err: err}
	}

	return index, nil
}

// isOlder reports whether patch, like 8.5.1, is an older release than
// version. A patch that does not parse, like an empty one, is not.
func isOlder(patch string, version phpbuild.Version) bool {
	installed, err := phpbuild.ParseVersion(patch)

	return err == nil && installed.Compare(version) < 0
}

// activeMinor returns the minor version that current points at, or ""
// when there is no current. A current that is no link, or that points
// outside versions, is an error that matches errNoActiveVersion and wraps
// what is wrong with it.
func (s *Service) activeMinor() (string, error) {
	minor, err := s.home.Active()

	_, notJunction := errors.AsType[*platform.NotJunctionError](err)
	_, outside := errors.AsType[*home.TargetError](err)

	if notJunction || outside {
		return "", fmt.Errorf("%w: %w", errNoActiveVersion, err)
	}

	return minor, err
}

// isInstalled reports whether minor has its folder in versions.
func (s *Service) isInstalled(minor string) (bool, error) {
	minors, err := s.home.Installed()
	if err != nil {
		return false, err
	}

	return slices.Contains(minors, minor), nil
}

// patch returns the installed patch of minor: the product version of its
// php.exe, or "" when phpv cannot read one, as when php.exe is missing.
// The version stays installed, so the commands show it without a patch
// instead of failing.
func (s *Service) patch(minor string) string {
	version, err := s.productVersion(filepath.Join(s.home.VersionsDir(), minor, "php.exe"))
	if err != nil {
		return ""
	}

	return version
}
