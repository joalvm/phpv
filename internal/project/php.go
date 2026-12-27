package project

import (
	"fmt"
	"slices"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/versions"
)

// phpState says what Enter does with a row of the box of PHP.
type phpState int

const (
	// phpActive is the active PHP: Enter goes on with it.
	phpActive phpState = iota
	// phpInstalled is an installed version whose patch meets the project:
	// Enter activates it.
	phpInstalled
	// phpUpdated is an installed version whose patch does not meet the
	// project and whose newest one does: Enter updates it and activates it.
	phpUpdated
	// phpNotInstalled is a published version that is not installed: Enter
	// installs it and activates it.
	phpNotInstalled
)

// phpRow is a row of the box of PHP: a minor version that meets the project.
type phpRow struct {
	// minor is the minor version, like 8.3.
	minor string
	// patch is the patch that the version has, or the one that Enter brings.
	patch string
	state phpState
	// support is how far the PHP project supports the minor version.
	support phpbuild.Support
	// note says what is worth saying of the row, as the suffix of the key of
	// its text: "platform", "lowest", "lowest_security", "lowest_ended",
	// "security" or "ended", or nothing.
	note string
}

// phpChoice is what the box of PHP offers: the rows, newest first, and the
// one where the cursor starts.
type phpChoice struct {
	rows   []phpRow
	cursor int
}

// candidate is a minor version that may be a row of the box of PHP: what the
// machine has of it, and what downloads.php.net publishes.
type candidate struct {
	minor string

	// installed says that the version is installed. patch is its patch, when
	// known says that phpv can read it.
	installed bool
	patch     phpbuild.Version
	known     bool

	// release is the newest build that is published, when published.
	release   versions.Release
	published bool
}

// minorOf returns the minor version of v, like 8.3.
func minorOf(v phpbuild.Version) string {
	return fmt.Sprintf("%d.%d", v.Major, v.Minor)
}

// phpChoice returns the box of PHP for the project of report: the minor
// versions that meet it, installed or published, as the releases that
// downloads.php.net publishes say, which are none when it cannot be read.
// byItself says that the box opens by itself, since the PHP of the machine
// does not meet the project, and not because the user asked for it.
func (s *Service) phpChoice(report Report, releases []versions.Release, byItself bool) (phpChoice, error) {
	candidates, err := s.candidates(releases)
	if err != nil {
		return phpChoice{}, err
	}

	var rows []phpRow

	for _, c := range candidates {
		if row, meets := report.rules.row(c, report.PHP.Minor); meets {
			rows = append(rows, row)
		}
	}

	slices.SortFunc(rows, func(a, b phpRow) int { return home.CompareMinor(b.minor, a.minor) })

	for i := range rows {
		rows[i].note = report.rules.noteOf(rows[i], i == len(rows)-1)
	}

	return phpChoice{rows: rows, cursor: cursorOf(rows, report.rules.platform, byItself)}, nil
}

// candidates returns every minor version that is installed or that releases
// publishes, in no order.
func (s *Service) candidates(releases []versions.Release) ([]candidate, error) {
	installed, err := s.home.Installed()
	if err != nil {
		return nil, err
	}

	candidates := make([]candidate, 0, len(installed)+len(releases))

	for _, minor := range installed {
		found := candidate{minor: minor, installed: true}
		found.patch, found.known = s.home.Patch(minor)
		candidates = append(candidates, found)
	}

	for _, release := range releases {
		if i := slices.IndexFunc(candidates, func(c candidate) bool { return c.minor == release.Minor }); i >= 0 {
			candidates[i].release, candidates[i].published = release, true

			continue
		}

		candidates = append(candidates, candidate{minor: release.Minor, release: release, published: true})
	}

	return candidates, nil
}

// row returns the row of c, and false when the version does not meet the
// project. An installed version is compared by its patch, and one that is not
// installed by the newest build that is published. An installed version whose
// patch phpv cannot read meets the project only through that build.
func (r rules) row(c candidate, active string) (phpRow, bool) {
	row := phpRow{minor: c.minor, support: phpbuild.SupportUnknown}
	if c.published {
		row.support = c.release.Support
	}

	switch {
	case c.installed && c.known && r.meets(c.patch):
		row.patch, row.state = c.patch.String(), phpInstalled
		if c.minor == active {
			row.state = phpActive
		}
	case c.published && r.meets(c.release.Patch):
		row.patch, row.state = c.release.Patch.String(), phpNotInstalled
		if c.installed {
			row.state = phpUpdated
		}
	default:
		return phpRow{}, false
	}

	return row, true
}

// noteOf returns the note of row: the version that the project is made for
// says so, the last row says that it is the lowest that the project asks for,
// and any row says that PHP supports it in part only or no more.
func (r rules) noteOf(row phpRow, last bool) string {
	var support string

	switch row.support {
	case phpbuild.SupportSecurity:
		support = "security"
	case phpbuild.SupportEOL:
		support = "ended"
	case phpbuild.SupportSupported, phpbuild.SupportUnknown:
	}

	switch {
	case r.platform != nil && row.minor == minorOf(*r.platform):
		return "platform"
	case last && support == "":
		return "lowest"
	case last:
		return "lowest_" + support
	default:
		return support
	}
}

// cursorOf returns the row where the cursor starts: the version that the
// project is made for, when it is a row. Otherwise, when the box opens by
// itself, the newest row that is installed. Otherwise the lowest row that PHP
// still supports, or the last row.
func cursorOf(rows []phpRow, platform *phpbuild.Version, byItself bool) int {
	ofTheProject := func(row phpRow) bool { return platform != nil && row.minor == minorOf(*platform) }
	installedOnItsOwn := func(row phpRow) bool { return byItself && row.state != phpNotInstalled }

	for _, wanted := range []func(phpRow) bool{ofTheProject, installedOnItsOwn} {
		if i := slices.IndexFunc(rows, wanted); i >= 0 {
			return i
		}
	}

	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].support != phpbuild.SupportEOL {
			return i
		}
	}

	return len(rows) - 1
}
