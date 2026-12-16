package doctor

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/joalvm/phpv/internal/home"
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
// version, through current. The php.exe of an installed version, found in
// the folder of that version, is a problem first: that entry pins the
// version, whatever phpv use chooses. It is skipped without an active
// version.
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
	p := program{id: id, name: "php", want: filepath.Join(current, "php.exe"), folder: current}
	found := platform.FindPrograms(p.name, s.opts.Getenv)

	if len(found) > 0 && s.pinsAVersion(found[0]) {
		return problem(id, say(id+"_pinned", found[0]), say(id+"_pinned_hint"), []string{found[0]})
	}

	return s.inPath(p, found)
}

// pinsAVersion reports whether php, the first php that the PATH finds, is
// the php.exe of an installed version that the PATH reaches through the
// folder of that version, and not through current. The folder of a version is
// named for its minor version and sits below versions, which is told by the
// file, so a spelling of its parents does not hide it; current is named
// current, under any spelling of its parents.
func (s *Service) pinsAVersion(php string) bool {
	folder := filepath.Dir(php)

	return strings.EqualFold(filepath.Base(php), "php.exe") &&
		home.ValidateMinor(filepath.Base(folder)) == nil &&
		sameFile(filepath.Dir(folder), s.home.VersionsDir())
}

// composerInPath checks that the first composer of the PATH is the launcher
// of phpv. It is skipped without that launcher.
func (s *Service) composerInPath() Result {
	const id = "composer_in_path"

	if !isFile(s.home.LauncherPath()) {
		return skip(id, say("no_launcher"))
	}

	p := program{id: id, name: "composer", want: s.home.LauncherPath(), folder: s.home.BinDir()}

	return s.inPath(p, platform.FindPrograms(p.name, s.opts.Getenv))
}

// inPath checks that the file of phpv runs first among found, the programs
// that the PATH of the terminal finds for p, as a shell tries them. Its ok
// names the file by the path that the PATH found it at.
func (s *Service) inPath(p program, found []string) Result {
	before, at := programsBefore(found, p.want)

	switch {
	case at == "":
		return s.notFound(p)
	case len(before) > 0:
		return problem(p.id, say(p.id+"_other", strings.Join(before, ", ")), say(p.id+"_other_hint"), before)
	default:
		return pass(p.id, say(p.id+"_ok", at))
	}
}

// notFound words the problem of a PATH that finds no file of phpv for p. When
// an entry of the PATH names the folder of phpv only through a %VARIABLE%,
// it says so: Windows did not expand the entry, and no shell expands it.
func (s *Service) notFound(p program) Result {
	if entry := s.unexpandedEntry(p.folder); entry != "" {
		return problem(p.id, say(p.id+"_unexpanded", entry), say(p.id+"_unexpanded_hint", p.folder), []string{entry})
	}

	return problem(p.id, say(p.id+"_none", p.want), s.noneHint(p), []string{p.want})
}

// unexpandedEntry returns the entry of the PATH of the terminal, as it is
// written, that names folder through a %VARIABLE%, or "" when none does. The
// search of a program does not expand it, so that entry finds nothing. A
// variable that the terminal does not define leaves its entry as it is, and
// names nothing that phpv can tell.
func (s *Service) unexpandedEntry(folder string) string {
	for _, entry := range filepath.SplitList(s.opts.Getenv("PATH")) {
		expanded := platform.ExpandFolder(entry, s.opts.Getenv)
		if expanded == entry {
			continue
		}

		if rel, err := filepath.Rel(folder, expanded); err == nil && rel == "." {
			return entry
		}
	}

	return ""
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
// order, and the path of found that is want, "" when want is not in found.
// A path is want when the system compares it as the same path, or when it is
// the same file, as one that spells a folder of phpv with its 8.3 names, or
// by the folder of the version that current points to.
func programsBefore(found []string, want string) (before []string, at string) {
	for i, path := range found {
		if !sameProgram(path, want) {
			continue
		}

		if i == 0 {
			return nil, path
		}

		return found[:i:i], path
	}

	return nil, ""
}

// sameProgram reports whether a and b are the same file: the system compares
// their paths as equal, or they are one file under two spellings.
func sameProgram(a, b string) bool {
	if rel, err := filepath.Rel(b, a); err == nil && rel == "." {
		return true
	}

	infoA, err := os.Stat(a)
	if err != nil {
		return false
	}

	infoB, err := os.Stat(b)

	return err == nil && os.SameFile(infoA, infoB)
}

// isFile reports whether path is a file, through any link.
func isFile(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.Mode().IsRegular()
}
