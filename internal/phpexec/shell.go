package phpexec

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/joalvm/phpv/internal/platform"
)

// The lines of php --ini that this package reads, and what PHP prints in
// place of a file or a folder that it does not have.
const (
	loadedLabel     = "Loaded Configuration File:"
	scanLabel       = "Scan for additional .ini files in:"
	additionalLabel = "Additional .ini files parsed:"
	noFile          = "(none)"
)

// LoadedIni is what php --ini says about the files that PHP reads.
type LoadedIni struct {
	// File is the php.ini that PHP loaded, or "" when it loaded none.
	File string

	// ScanDir is the folders that PHP scans for more .ini files, as PHP
	// names them, or "" when it scans none.
	ScanDir string

	// Additional is the .ini files that PHP parsed besides File, in the
	// order it listed them.
	Additional []string
}

// LoadedIni runs php --ini as a shell runs PHP: no -n and no -c, and phpv's
// environment unchanged, PHPRC and PHP_INI_SCAN_DIR included, so it names
// the files that PHP reads for a user, not for phpv. A PHP that exits with a
// code other than 0 is a *StartupError, with what it printed. PHP prints
// the paths in the ANSI code page of Windows: they come back as UTF-8.
func (p PHP) LoadedIni(ctx context.Context) (LoadedIni, error) {
	stdout, err := p.shellStdout(ctx, "--ini")
	if err != nil {
		return LoadedIni{}, err
	}

	loaded, err := parseLoadedIni(stdout)
	if err != nil {
		return LoadedIni{}, fmt.Errorf("read the files that %s loads: %w", p.exe, err)
	}

	return loaded, nil
}

// LoadedModules runs php -m as a shell runs PHP, like LoadedIni does, so it
// lists the modules that PHP loads for a user, with the php.ini and the
// extensions that a terminal gives it, not for phpv. It returns the names as
// PHP prints them, sorted and without repeats, like Modules. A PHP that
// exits with a code other than 0 is a *StartupError, with what it printed.
func (p PHP) LoadedModules(ctx context.Context) ([]string, error) {
	stdout, err := p.shellStdout(ctx, "-m")
	if err != nil {
		return nil, err
	}

	names, err := parseModules(stdout)
	if err != nil {
		return nil, fmt.Errorf("read the modules that %s loads: %w", p.exe, err)
	}

	return names, nil
}

// shellStdout runs PHP with args as a shell runs it, and returns what it
// printed on stdout, as UTF-8. A PHP that exits with a code other than 0 is
// a *StartupError, with every line that it printed.
func (p PHP) shellStdout(ctx context.Context, args ...string) (string, error) {
	out, err := p.shell(ctx, args...)
	if err != nil {
		return "", err
	}

	stdout, stderr := platform.FromANSI(out.stdout), platform.FromANSI(out.stderr)

	if out.code != 0 {
		lines := append(nonBlankLines(stdout), nonBlankLines(stderr)...)

		return "", &StartupError{Exe: p.exe, Shell: true, Lines: lines, ExitCode: out.code}
	}

	return stdout, nil
}

// parseLoadedIni reads the output of php --ini. A line that comes before
// the report, like a startup warning, is left out. The files PHP parsed
// follow their label, each but the last ended by a comma, on lines of their
// own after the first. A path has colons, so each line is cut at its label,
// not at a colon.
func parseLoadedIni(stdout string) (LoadedIni, error) {
	var (
		loaded LoadedIni
		found  bool
		files  bool
	)

	for line := range strings.Lines(stdout) {
		line = strings.TrimSpace(line)

		if value, ok := strings.CutPrefix(line, loadedLabel); ok {
			loaded.File, found, files = fileOf(value), true, false

			continue
		}

		if value, ok := strings.CutPrefix(line, scanLabel); ok {
			loaded.ScanDir, files = fileOf(value), false

			continue
		}

		if value, ok := strings.CutPrefix(line, additionalLabel); ok {
			line, files = value, true
		}

		if files {
			loaded.Additional = append(loaded.Additional, parsedFiles(line)...)
		}
	}

	if !found {
		return LoadedIni{}, errors.New("php --ini prints no Loaded Configuration File line")
	}

	return loaded, nil
}

// fileOf returns the value of a line of php --ini without the double quotes
// that PHP 8.5 puts around a path, "" for (none).
func fileOf(value string) string {
	value = strings.TrimSpace(value)
	if value == noFile {
		return ""
	}

	if inner, ok := strings.CutPrefix(value, `"`); ok {
		if inner, ok = strings.CutSuffix(inner, `"`); ok {
			return inner
		}
	}

	return value
}

// parsedFiles returns the files that a line of the list of parsed files
// holds: one, ended by a comma but for the last of the list. A comma inside
// a name stays in it. It returns none for (none) and for a blank line.
func parsedFiles(line string) []string {
	if name := fileOf(strings.TrimSuffix(strings.TrimSpace(line), ",")); name != "" {
		return []string{name}
	}

	return nil
}
