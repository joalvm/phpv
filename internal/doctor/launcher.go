package doctor

// launcher checks that the copy of the Composer launcher in the bin folder
// is there, and is the one of the phpv that runs. It is skipped when this
// phpv is no release: the version of a build that is not a release names no
// launcher to compare, and phpv never refreshes its copy either. A copy that
// phpv could not refresh at the start of this run, because Composer was
// running from it, shows here as stale.
func (s *Service) launcher() Result {
	const id = "launcher"

	state, err := s.opts.Composer.LauncherState(s.opts.Version)
	if err != nil {
		return failed(id, err)
	}

	path := s.home.LauncherPath()

	switch {
	case !state.Release:
		return skip(id, say("not_a_release", s.opts.Version))
	case !state.Exists:
		return problem(id, say("launcher_missing", path), say("launcher_hint"), []string{path})
	case state.Stale:
		stale := say("launcher_stale", s.home.LauncherVersionPath(), state.Version, s.opts.Version)

		return problem(id, stale, say("launcher_hint"), []string{path})
	default:
		return pass(id, say("launcher_ok", s.opts.Version))
	}
}
