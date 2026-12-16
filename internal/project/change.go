package project

import (
	"fmt"
	"slices"
)

// Change is the command that changes the PHP to the one that the project is
// made for.
type Change struct {
	// Minor is the minor version of that PHP, like 8.3.
	Minor string
	// Installed says that it is installed, so phpv use changes to it, and
	// phpv install is the command otherwise.
	Installed bool
}

// Change returns the change that takes the PHP of report to the PHP that the
// project is made for, the minor version of config.platform.php, and false
// when there is none: the project says no such version, the version is the
// one that the project is compared with, the project does not admit it, or it
// is installed with a patch that does not meet the project.
func (s *Service) Change(report Report) (Change, bool, error) {
	platform := report.rules.platform
	if platform == nil {
		return Change{}, false, nil
	}

	minor := fmt.Sprintf("%d.%d", platform.Major, platform.Minor)
	if minor == report.PHP.Minor || !report.rules.hasMinor(platform.Major, platform.Minor) {
		return Change{}, false, nil
	}

	installed, err := s.home.Installed()
	if err != nil {
		return Change{}, false, err
	}

	if !slices.Contains(installed, minor) {
		return Change{Minor: minor}, true, nil
	}

	if patch, known := s.home.Patch(minor); known && !report.rules.meets(patch) {
		return Change{}, false, nil
	}

	return Change{Minor: minor, Installed: true}, true, nil
}
