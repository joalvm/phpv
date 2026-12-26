package doctor

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/platform"
)

// phpIniRead checks that the php.ini that PHP reads when a terminal runs it
// is the one of phpv for the active version, and that PHP parses no other
// .ini file. It starts the active version as a shell runs PHP, with the
// environment of this process, so PHPRC, PHP_INI_SCAN_DIR and the registry
// change what it reads, as they do for the user. ctx stops that PHP. It is
// skipped when no version is active, and then it starts nothing. A damaged
// active version is a problem with the step that repairs it, and a PHP that
// does not start is a problem of its own.
func (s *Service) phpIniRead(ctx context.Context) Result {
	const id = "php_ini_read"

	active, err := s.home.Active()
	if err != nil {
		return failed(id, err)
	}

	if active == "" {
		return skip(id, say("no_active_version"))
	}

	damaged, err := s.activeDamaged(active)
	if err != nil {
		return failed(id, err)
	}

	if damaged {
		return damagedIni(id, active)
	}

	dir, err := s.home.VersionPath(active)
	if err != nil {
		return failed(id, err)
	}

	report, err := s.php(filepath.Join(s.home.CurrentPath(), "php.exe")).Report(ctx)
	if startup, ok := errors.AsType[*phpexec.StartupError](err); ok {
		return notStarting(id, active, startup)
	}

	if err != nil {
		return failed(id, err)
	}

	return s.judgeIni(id, filepath.Join(dir, "php.ini"), report.Ini)
}

// judgeIni compares the files that PHP read with own, the php.ini of phpv for
// the active version. A php.ini that PHP loaded in place of own comes before
// the files it parsed besides it: it is the bigger problem.
func (s *Service) judgeIni(id, own string, loaded phpexec.LoadedIni) Result {
	environ := s.opts.Environ()

	switch {
	case loaded.File == "":
		return problem(id, say("php_ini_read_none", own), say("php_ini_read_none_hint"), []string{own})
	case !platform.SameFile(loaded.File, own):
		return problem(id, say("php_ini_read_other", loaded.File, own), otherIniHint(loaded.File, environ), []string{loaded.File})
	case len(loaded.Additional) > 0:
		scan := cmp.Or(environValue(environ, "PHP_INI_SCAN_DIR"), loaded.ScanDir)

		return problem(id, say("php_ini_read_scan", console.List(loaded.Additional)), say("php_ini_read_scan_hint", scan), loaded.Additional)
	default:
		return pass(id, say("php_ini_read_ok", own)).withDatum(s.insideFolder(own))
	}
}

// otherIniHint says what makes PHP read file in place of the php.ini of
// phpv. PHP reads a php-cli.ini before any php.ini, so a file of that name,
// whatever its case, is the cause whether PHPRC is set or not. Any other
// file comes from PHPRC, or else from the registry value IniFilePath.
func otherIniHint(file string, environ []string) Text {
	if strings.EqualFold(filepath.Base(file), "php-cli.ini") {
		return say("php_ini_read_cli_hint")
	}

	if phprc := environValue(environ, "PHPRC"); phprc != "" {
		return say("php_ini_read_phprc_hint", phprc)
	}

	return say("php_ini_read_registry_hint")
}

// notStarting returns the problem of an active PHP that does not start: what
// it printed, or the code it exited with when it printed nothing.
func notStarting(id, minor string, startup *phpexec.StartupError) Result {
	hint := say("php_not_starting_hint")

	if len(startup.Lines) == 0 {
		return problem(id, say("php_not_starting_code", minor, startup.ExitCode), hint, nil)
	}

	return problem(id, say("php_not_starting", minor, strings.Join(startup.Lines, "; ")), hint, nil)
}

// environValue returns the value of the variable name in environ, a list of
// name=value entries, or "" when it is not there. Windows names a variable in
// any case.
func environValue(environ []string, name string) string {
	for _, entry := range environ {
		if key, value, found := strings.Cut(entry, "="); found && strings.EqualFold(key, name) {
			return value
		}
	}

	return ""
}

// phpIniEdited checks that no installed version has a php.ini that was edited
// by hand since phpv wrote it, which the next change of a layer would not
// overwrite without --force. A version with no php.ini has none to edit. It is
// skipped when no version is installed.
func (s *Service) phpIniEdited() Result {
	const id = "php_ini_edited"

	minors, err := s.home.Installed()
	if err != nil {
		return failed(id, err)
	}

	if len(minors) == 0 {
		return skip(id, say("no_versions"))
	}

	var edited, paths []string

	for _, minor := range minors {
		path := filepath.Join(s.home.VersionsDir(), minor, "php.ini")

		text, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		if err != nil {
			return failed(id, err)
		}

		if phpini.Edited(text) {
			edited = append(edited, minor)
			paths = append(paths, path)
		}
	}

	if len(edited) == 0 {
		return pass(id, say("php_ini_edited_ok"))
	}

	list := console.List(edited)

	return problem(id, say("php_ini_edited", list), say("php_ini_edited_hint"), paths).withDatum(value(list.String()))
}
