package doctor

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/joalvm/phpv/internal/platform"
)

// program is a program that a terminal runs by its name, and the file of
// phpv that it should run.
type program struct {
	// id is the id of the check, which also starts the keys of its texts.
	id string

	// name is the name that the terminal looks for, like php.
	name string

	// want is the file of phpv that the terminal should run.
	want string

	// folder is the folder of phpv that the user PATH holds so a terminal
	// finds want: current for PHP, bin for Composer.
	folder string
}

// phpInPath checks that the first php of the PATH is the one of the active
// version. It is skipped without an active version.
func (s *Service) phpInPath() Result {
	const id = "php_in_path"

	active, err := s.home.Active()
	if err != nil {
		return failed(id, err)
	}

	if active == "" {
		return skip(id, say("no_active_version"))
	}

	current := s.home.CurrentPath()

	return s.inPath(program{id: id, name: "php", want: filepath.Join(current, "php.exe"), folder: current})
}

// composerInPath checks that the first composer of the PATH is the launcher
// of phpv. It is skipped without that launcher.
func (s *Service) composerInPath() Result {
	const id = "composer_in_path"

	if !isFile(s.home.LauncherPath()) {
		return skip(id, say("no_launcher"))
	}

	return s.inPath(program{id: id, name: "composer", want: s.home.LauncherPath(), folder: s.home.BinDir()})
}

// inPath finds the programs that the PATH of the terminal finds for p, as a
// shell tries them, and checks that the file of phpv runs first.
func (s *Service) inPath(p program) Result {
	before, present := programsBefore(platform.FindPrograms(p.name, s.opts.Getenv), p.want)

	switch {
	case !present:
		return problem(p.id, say(p.id+"_none", p.want), s.noneHint(p), []string{p.want})
	case len(before) > 0:
		return problem(p.id, say(p.id+"_other", strings.Join(before, ", ")), say(p.id+"_other_hint"), before)
	default:
		return pass(p.id, say(p.id+"_ok", p.want))
	}
}

// noneHint tells a terminal that was open before phpv setup apart from a
// machine that phpv setup never prepared: when the user PATH already holds
// the folder of p, a new terminal reads it, and when it does not, or phpv
// cannot read it, the fix is phpv setup, which fails with its own message
// if the registry is the problem.
func (s *Service) noneHint(p program) Text {
	if held, err := s.userPathHolds(p.folder); err == nil && held {
		return say(p.id + "_none_new_terminal")
	}

	return say(p.id + "_none_setup")
}

// userPathHolds reports whether the user PATH has an entry for dir, as phpv
// setup compares entries. A run with no user environment holds nothing.
func (s *Service) userPathHolds(dir string) (bool, error) {
	if s.opts.UserEnvKey == "" {
		return false, nil
	}

	return platform.NewUserEnv(s.opts.UserEnvKey).HasPathFolder(dir)
}

// programsBefore returns the programs of found that come before want, in
// order, and whether want is in found at all. The paths compare as the
// system compares paths.
func programsBefore(found []string, want string) (before []string, present bool) {
	for i, path := range found {
		if rel, err := filepath.Rel(want, path); err != nil || rel != "." {
			continue
		}

		if i == 0 {
			return nil, true
		}

		return found[:i:i], true
	}

	return nil, false
}

// isFile reports whether path is a file, through any link.
func isFile(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.Mode().IsRegular()
}
