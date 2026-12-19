package doctor

// launcher checks that the copy of the Composer launcher in the bin folder
// is there, and is the one of the phpv that runs. It is skipped when this
// phpv is no release, because the version of a build that is not a release
// names no launcher to compare and phpv never refreshes its copy either, and
// when Composer is not installed, because phpv copies the launcher only with
// Composer and a copy that nobody needs is no one's problem. phpv does not
// refresh the launcher before phpv doctor, which changes nothing, so a stale
// copy shows here as stale.
func (s *Service) launcher() Result {
	const id = "launcher"

	state, err := s.opts.Composer.LauncherState(s.opts.Version)
	if err != nil {
		return failed(id, err)
	}

	if !state.Release {
		return skip(id, say("not_a_release", s.opts.Version))
	}

	installed, err := s.opts.Composer.Present()
	if err != nil {
		return failed(id, err)
	}

	path := s.home.LauncherPath()

	switch {
	case !installed:
		return skip(id, say("no_composer"))
	case !state.Exists:
		return problem(id, say("launcher_missing", path), say("launcher_hint"), []string{path})
	case state.Stale:
		stale := say("launcher_stale", s.home.LauncherVersionPath(), state.Version, s.opts.Version)

		return problem(id, stale, say("launcher_hint"), []string{path})
	default:
		return pass(id, say("launcher_ok", s.opts.Version))
	}
}
