package phpexectest

// ansiPathsVariable is the environment variable that makes the fake PHP
// print the paths of the files it loaded and parsed in the ANSI code page. It
// is the name that package fakephp reads.
const ansiPathsVariable = "FAKEPHP_ANSI_PATHS"

// AnsiPaths returns the environment entry that makes the fake PHP print the
// php.ini that it loaded and the files it parsed in the ANSI code page of a
// Western Windows, Windows-1252, as the real PHP does: a letter like ñ is
// one byte that is no UTF-8. The scan folder stays in UTF-8, as the
// environment gives it, and so does the fake on a machine of another code
// page, since the fake does not ask Windows for it.
func AnsiPaths() string {
	return ansiPathsVariable + "=1"
}
