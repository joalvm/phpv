package composer

import "github.com/joalvm/phpv/internal/buildinfo"

// LauncherState is what the copy of the launcher in the bin folder of the
// phpv folder holds, compared with the version of the phpv that asks.
type LauncherState struct {
	// Release reports whether the version asked is a release, that is exactly
	// vMAJOR.MINOR.PATCH. The copy of a phpv that is no release is never
	// stale, and phpv never refreshes it.
	Release bool

	// Exists reports whether bin\composer.exe exists.
	Exists bool

	// Version is the content of bin\.launcher-version: the version of the phpv
	// that wrote the copy. It is empty when composer.exe does not exist, and
	// when the file does not.
	Version string

	// Stale reports that the copy is not the one of the version asked: the
	// version is a release, composer.exe exists, and the version file holds
	// another text. It is the state that RefreshLauncher copies over.
	Stale bool
}

// LauncherState reads the copy of the launcher and compares it with version,
// the version of the phpv that asks, as RefreshLauncher does. It changes
// nothing, and takes no lock.
func (s *Service) LauncherState(version string) (LauncherState, error) {
	state := LauncherState{Release: buildinfo.IsRelease(version)}

	present, err := exists(s.home.LauncherPath())
	if err != nil || !present {
		return state, err
	}

	held, err := s.launcherVersion()
	if err != nil {
		return LauncherState{}, err
	}

	state.Exists = true
	state.Version = held
	state.Stale = state.Release && held != version

	return state, nil
}
