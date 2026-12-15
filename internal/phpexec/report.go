package phpexec

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/platform"
)

// reportCode is the code that one start of PHP runs to say what it read. It
// prints one datum on each line, after its label: the php.ini that PHP
// loaded, the value of PHP_INI_SCAN_DIR, each other .ini file that it
// parsed, and each module, those of PHP and then those of Zend. The files
// of php_ini_scanned_files() are split at the comma and the line end that
// PHP writes after each but the last, so a comma inside a name stays in it.
// The code holds no double quote, which a command line would have to escape.
const reportCode = `echo 'ini:', (string) php_ini_loaded_file(), PHP_EOL, ` +
	`'scan:', (string) getenv('PHP_INI_SCAN_DIR'), PHP_EOL; ` +
	`foreach (preg_split('/,\r?\n/', (string) php_ini_scanned_files(), -1, PREG_SPLIT_NO_EMPTY) as $file) ` +
	`{ echo 'parsed:', $file, PHP_EOL; } ` +
	`foreach (array_merge(get_loaded_extensions(), get_loaded_extensions(true)) as $module) ` +
	`{ echo 'module:', $module, PHP_EOL; }`

// The labels of the lines that reportCode prints.
const (
	iniLabel    = "ini:"
	scanLabel   = "scan:"
	parsedLabel = "parsed:"
	moduleLabel = "module:"
)

// LoadedIni is the files that PHP read when it started.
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

// Report is what one start of PHP says about itself, as a shell starts it.
type Report struct {
	// Ini is what php --ini says: the files that PHP read.
	Ini LoadedIni

	// Modules is the names that php -m lists, as PHP prints them, sorted
	// and without repeats.
	Modules []string

	// Problems is the startup lines that name a problem, by the rule that
	// CheckStartup uses, in the order that PHP printed them. A deprecation
	// is no problem.
	Problems []string
}

// Report starts PHP once, as a shell starts it: no -n and no -c, and phpv's
// environment unchanged, PHPRC and PHP_INI_SCAN_DIR included, so it reports
// what PHP reads and loads for a user, not for phpv. The four -d flags of
// CheckStartup make PHP print its startup lines, and change no file that it
// reads and no module that it loads. A PHP that starts and prints startup
// lines is a Report with them in Problems, not an error. A PHP that exits
// with a code other than 0 is a *StartupError, with what it printed.
//
// PHP prints the files in the ANSI code page of Windows, and an environment
// variable in UTF-8: each line comes back as UTF-8.
func (p PHP) Report(ctx context.Context) (Report, error) {
	out, err := p.shell(ctx, reportArgs()...)
	if err != nil {
		return Report{}, err
	}

	if out.code != 0 {
		stdout, stderr := platform.FromANSI(out.stdout), platform.FromANSI(out.stderr)
		lines := append(nonBlankLines(stdout), nonBlankLines(stderr)...)

		return Report{}, &StartupError{Exe: p.exe, Shell: true, Lines: lines, ExitCode: out.code}
	}

	report, err := parseReport(out.stdout, out.stderr)
	if err != nil {
		return Report{}, fmt.Errorf("read the files and the modules that %s loads: %w", p.exe, err)
	}

	return report, nil
}

// reportArgs returns the command line of the start of Report.
func reportArgs() []string {
	return []string{
		"-d", "display_startup_errors=1", "-d", "display_errors=stderr",
		"-d", "error_reporting=-1", "-d", "log_errors=0", "-r", reportCode,
	}
}

// parseReport reads what reportCode printed on stdout, and the startup lines
// that PHP printed on stdout and stderr. A line of stdout with no label is a
// startup line that display_errors sent there, so it comes before the lines
// of stderr.
func parseReport(stdout, stderr string) (Report, error) {
	var (
		report Report
		found  bool
		other  []string
	)

	for _, line := range decodedLines(stdout) {
		label, value, ok := dataLine(line)
		if !ok {
			other = append(other, line)

			continue
		}

		switch label {
		case iniLabel:
			report.Ini.File, found = value, true
		case scanLabel:
			report.Ini.ScanDir = value
		case parsedLabel:
			report.Ini.Additional = append(report.Ini.Additional, value)
		case moduleLabel:
			report.Modules = append(report.Modules, value)
		}
	}

	if !found {
		return Report{}, errors.New("PHP prints no " + iniLabel + " line")
	}

	slices.Sort(report.Modules)
	report.Modules = slices.Compact(report.Modules)
	report.Problems = problemLines(append(other, decodedLines(stderr)...))

	return report, nil
}

// dataLine splits a line that reportCode printed into its label and its
// value, and reports false for a line with no label.
func dataLine(line string) (label, value string, ok bool) {
	for _, label := range [...]string{iniLabel, scanLabel, parsedLabel, moduleLabel} {
		if value, ok := strings.CutPrefix(line, label); ok {
			return label, value, true
		}
	}

	return "", "", false
}

// decodedLines returns the lines of text, each without its line end and as
// UTF-8. It decodes line by line, since a start prints a file in the ANSI
// code page and an environment variable in UTF-8.
func decodedLines(text string) []string {
	var lines []string

	for line := range strings.Lines(text) {
		lines = append(lines, platform.FromANSI(strings.TrimRight(line, "\r\n")))
	}

	return lines
}

// problemLines returns the lines that name a startup problem, without their
// surrounding spaces.
func problemLines(lines []string) []string {
	var problems []string

	for _, line := range lines {
		if line = strings.TrimSpace(line); startupProblem(line) {
			problems = append(problems, line)
		}
	}

	return problems
}
