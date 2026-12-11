// Package doctor reports why PHP or Composer may not run as phpv sets them
// up: what runs before them in the PATH of a terminal, the Composer
// launcher, the VC++ runtime, the php.ini that PHP reads, and the
// extensions that the project in the working folder asks for. It only
// reads. Its use case never prints: commands.go turns its report into the
// lines and the document that the user reads.
package doctor

import (
	"github.com/joalvm/phpv/internal/home"
)

// Options is what a Service takes from the process that runs phpv, so a
// test can stand in for it.
type Options struct {
	// Getenv reads the environment of the running process, whose PATH is the
	// one that a terminal gives the programs it runs.
	Getenv func(string) string

	// UserEnvKey is the registry key, below HKEY_CURRENT_USER, that holds the
	// user environment: platform.UserEnvironmentKey in production, a
	// throwaway key in tests. Empty means no user environment to read.
	UserEnvKey string
}

// Service runs the checks of phpv doctor over one phpv folder.
type Service struct {
	home home.Home
	opts Options
}

// New returns the Service of the phpv folder of h.
func New(h home.Home, opts Options) *Service {
	return &Service{home: h, opts: opts}
}

// Run runs every check, in the order of the spec, and returns their report.
// A check that cannot run is a problem of the report, never an error, so one
// broken check hides none of the others. Run changes nothing: it takes no
// lock and writes no file.
func (s *Service) Run() Report {
	return Report{Checks: []Result{
		s.phpInPath(),
		s.composerInPath(),
	}}
}
