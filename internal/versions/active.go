package versions

import "errors"

// ActiveVersion is the version that current points at, as a screen shows
// it: its minor version and its patch, which is empty when phpv cannot read
// one.
type ActiveVersion struct {
	Minor string
	Patch string
}

// Active returns the active version, and false when none is: no current,
// or a current that points at no installed version, which is no error for a
// screen that says so. A folder that phpv cannot read is the error.
func (s *Service) Active() (ActiveVersion, bool, error) {
	active, err := s.current()
	if errors.Is(err, errNoActiveVersion) {
		return ActiveVersion{}, false, nil
	}

	if err != nil {
		return ActiveVersion{}, false, err
	}

	return ActiveVersion{Minor: active.Minor, Patch: active.Patch}, true, nil
}
