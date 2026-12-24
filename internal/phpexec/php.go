// Package phpexec runs php.exe: it reads the modules and the settings of
// a PHP, and checks that PHP starts cleanly with a php.ini before phpv
// writes it.
package phpexec

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"
)

// settingsCode prints the JSON of every setting that PHP knows, with the
// value it runs with. The ones it names have the value that the php.ini gives
// them, if it gives one: disable_functions, which Settings empties, and those
// that the CLI sets for itself over any php.ini, where a web script runs with
// the value of the php.ini. A byte that is no UTF-8, as in a path of the ANSI
// code page, prints as U+FFFD, where json_encode would fail and print nothing.
const settingsCode = `$settings = ini_get_all(null, false); $ini = (string) php_ini_loaded_file(); ` +
	`$file = $ini === '' ? [] : @parse_ini_file($ini); ` +
	`foreach (['disable_functions', 'html_errors', 'implicit_flush', 'max_execution_time', 'max_input_time', ` +
	`'output_buffering', 'register_argc_argv'] as $name) { $settings[$name] = $file[$name] ?? $settings[$name]; } ` +
	`echo json_encode($settings, JSON_INVALID_UTF8_SUBSTITUTE);`

// PHP runs one php.exe.
type PHP struct {
	exe string

	// environ returns the environment that PHP starts from: phpv's own,
	// except in tests.
	environ func() []string

	// wait is how long a run may take: zero means DefaultWait.
	wait time.Duration

	// dir is the folder that Attach starts PHP in: "" is the folder of phpv.
	dir string
}

// New returns the PHP whose executable is at exe.
func New(exe string) PHP {
	return NewWithEnviron(exe, os.Environ)
}

// NewWithEnviron returns the PHP whose executable is at exe and that starts
// from the environment that environ returns, like os.Environ does for New.
// phpv doctor uses it, so that PHP and the check read one environment.
func NewWithEnviron(exe string, environ func() []string) PHP {
	return PHP{exe: exe, environ: environ}
}

// WithDir returns a PHP like p whose Attach starts in dir, for a run that
// no user typed: PHP loads a DLL of a relative name from the folder that it
// starts in, which may be a project. The other runs of PHP always start in
// the folder of php.exe.
func (p PHP) WithDir(dir string) PHP {
	p.dir = dir

	return p
}

// Modules returns the names that php -m lists under [PHP Modules] and
// [Zend Modules], as PHP prints them, sorted and without repeats. It runs
// PHP with the php.ini at ini, or with none when ini is "".
func (p PHP) Modules(ctx context.Context, ini string) ([]string, error) {
	stdout, err := p.read(ctx, ini, "-m")
	if err != nil {
		return nil, err
	}

	names, err := parseModules(stdout)
	if err != nil {
		return nil, fmt.Errorf("read the modules that %s lists: %w", p.exe, err)
	}

	return names, nil
}

// Settings returns every setting that ini_get_all(null, false) reports,
// with null as "" and, for those that the CLI sets for itself, the value of
// the php.ini. It runs PHP with the php.ini at ini, or with none when
// ini is "". Like Modules, it passes no display flags with -d: they would
// change the settings it reads. An empty disable_functions keeps the functions
// that settingsCode calls, which a hardened php.ini may take away.
func (p PHP) Settings(ctx context.Context, ini string) (map[string]string, error) {
	stdout, err := p.read(ctx, ini, "-d", "disable_functions=", "-r", settingsCode)
	if err != nil {
		return nil, err
	}

	settings, err := parseSettings(stdout)
	if err != nil {
		return nil, fmt.Errorf("read the settings that %s prints: %w", p.exe, err)
	}

	return settings, nil
}

// Script runs the PHP file at script with args, which PHP hands to the
// file whatever they look like, and returns what it printed on stdout. It
// runs PHP with the php.ini at ini, or with none when ini is "". Like
// Modules, it leaves out PHPRC and PHP_INI_SCAN_DIR from PHP's
// environment, so the php.ini it reads is the one it is given. A PHP that
// exits with a code other than 0 is an error, with what it printed on
// stderr.
func (p PHP) Script(ctx context.Context, ini, script string, args ...string) (string, error) {
	return p.read(ctx, ini, append([]string{script}, args...)...)
}

// startupFlags returns the flags that make PHP print every startup line on
// stderr, and log none.
func startupFlags() []string {
	return []string{
		"-d", "display_startup_errors=1", "-d", "display_errors=stderr",
		"-d", "error_reporting=-1", "-d", "log_errors=0",
	}
}

// CheckStartup starts PHP with the php.ini at ini, or with none when ini
// is "", with every startup error displayed on stderr and none logged,
// and runs "echo 1;". It returns a *StartupError when a line that PHP
// prints names a startup problem, a warning or a syntax error, or when
// PHP does not print 1 and exit with 0. A deprecation alone passes.
func (p PHP) CheckStartup(ctx context.Context, ini string) error {
	out, err := p.start(ctx, ini, append(startupFlags(), "-r", "echo 1;")...)
	if err != nil {
		return err
	}

	stdout := nonBlankLines(out.stdout)
	lines := append(stdout, nonBlankLines(out.stderr)...)

	if out.code != 0 || len(stdout) == 0 || stdout[len(stdout)-1] != "1" {
		return &StartupError{Exe: p.exe, Ini: ini, Lines: lines, ExitCode: out.code}
	}

	if problems := problemLines(lines); len(problems) > 0 {
		return &StartupError{Exe: p.exe, Ini: ini, Lines: problems}
	}

	return nil
}

// read runs PHP with the php.ini at ini and args, and returns what it
// printed on stdout. A PHP that exits with a code other than 0 is an
// error, with what it printed on stderr.
func (p PHP) read(ctx context.Context, ini string, args ...string) (string, error) {
	out, err := p.start(ctx, ini, args...)
	if err != nil {
		return "", err
	}

	if out.code != 0 {
		return "", fmt.Errorf("run %s: exit code %d: %s", p.exe, out.code, strings.TrimSpace(out.stderr))
	}

	return out.stdout, nil
}
