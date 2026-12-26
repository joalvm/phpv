// Command fakephp answers like php.exe of PHP 8.5.13 NTS x64, as run on
// 2026-12-10, for what phpv's tests ask of PHP: -n, -c and -d to set it
// up, -m for its modules, --ini for the files it reads, -r with "echo 1;",
// with "echo getcwd();" for the folder it started in, with the JSON of
// ini_get_all(null, false), or with the code that reports the files and the
// modules of one start, and a script file, whose lines tell it what to do
// (script.go). Package phpexectest builds it once for every test
// binary.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// settingsCall is the call in the code of -r that asks for the settings.
const settingsCall = "ini_get_all(null, false)"

// fileCode is the part of that code that asks for what the php.ini says, and
// substituteFlag the flag that keeps json_encode going past a byte that is no
// UTF-8.
const (
	fileCode       = "@parse_ini_file($ini)"
	substituteFlag = "JSON_INVALID_UTF8_SUBSTITUTE"
)

// reportCall is the call in the code of -r that asks for the php.ini that
// PHP loaded, with the other files it parsed and its modules.
const reportCall = "php_ini_loaded_file()"

// cwdCode is the code of -r that asks for the folder PHP started in.
const cwdCode = "echo getcwd();"

func main() {
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "fakephp: %v\n", err)
		os.Exit(1)
	}

	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "fakephp: %v\n", err)
		os.Exit(1)
	}

	proc := process{
		dir:     filepath.Dir(exe),
		cwd:     cwd,
		scanDir: os.Getenv("PHP_INI_SCAN_DIR"),
		phprc:   os.Getenv("PHPRC"),
		iniPath: os.Getenv(iniPathVariable),
		ansi:    os.Getenv(ansiPathsVariable) != "",
		stdin:   os.Stdin,
		env:     os.LookupEnv,
	}

	os.Exit(run(os.Args[1:], proc, os.Stdout, os.Stderr))
}

// process is what PHP takes from the process it runs in.
type process struct {
	// dir is the folder of php.exe, where Windows looks first for a DLL
	// that a relative path names.
	dir string
	// cwd is the folder the process started in, which getcwd() returns.
	cwd string
	// scanDir is PHP_INI_SCAN_DIR.
	scanDir string
	// phprc is PHPRC, the folder where PHP looks first for its php.ini.
	phprc string
	// iniPath is the folder that stands for the registry value IniFilePath,
	// where PHP looks after PHPRC: a test cannot write the registry.
	iniPath string
	// ansi makes the report print the files that PHP loaded and parsed in
	// Windows-1252, the ANSI code page of a Western Windows, as the real PHP
	// does, where a letter like ñ is one byte that is no UTF-8 (toANSI).
	ansi bool
	// stdin is what a script reads, or nothing when it is nil.
	stdin io.Reader
	// env looks up an environment variable for a script, which finds none
	// when env is nil.
	env func(name string) (string, bool)
	// patience is how long a script waits for a file before it gives up,
	// or defaultPatience when it is zero.
	patience time.Duration
}

// invocation is what the command line asks of PHP.
type invocation struct {
	noIni     bool
	ini       string
	overrides []string
	modules   bool
	showIni   bool

	// inline reports that -r gave code to run, which is in code.
	inline bool
	code   string

	// file is the script file that PHP runs, and args the arguments that
	// follow it: PHP gives them to the script, whatever they look like.
	file string
	args []string
}

// run answers args as PHP does in proc, and returns the exit code. A
// test that counts the runs has the fake note each one first (see
// logRun). A stream that fails exits with 1. What -m and -r print is held back until
// the end, so a stream that fails prints nothing of it; a script prints
// as it goes, like PHP, since a test reads its first lines while it waits.
func run(args []string, proc process, stdout, stderr io.Writer) int {
	var out, errs strings.Builder

	if err := logRun(proc.dir, args); err != nil {
		fmt.Fprintf(&errs, "fakephp: %v\n", err)

		return deliver(1, &out, &errs, stdout, stderr)
	}

	if code, text, refused := refusal(proc.dir); refused {
		errs.WriteString(text)

		return deliver(code, &out, &errs, stdout, stderr)
	}

	if hangs(proc.dir) {
		return hang(proc, stderr)
	}

	inv, err := parseArgs(args)
	if err != nil {
		fmt.Fprintf(&errs, "fakephp: %v\n", err)

		return deliver(1, &out, &errs, stdout, stderr)
	}

	if inv.file != "" {
		return runScript(inv, proc, stdout, stderr)
	}

	return deliver(answer(inv, proc, &out, &errs), &out, &errs, stdout, stderr)
}

// deliver writes what a run printed, errors first, and returns code, or 1
// when a stream fails.
func deliver(code int, out, errs *strings.Builder, stdout, stderr io.Writer) int {
	if _, err := io.WriteString(stderr, errs.String()); err != nil {
		return 1
	}

	if _, err := io.WriteString(stdout, out.String()); err != nil {
		return 1
	}

	return code
}

// answer reads the configuration, starts as PHP starts, then prints the
// modules or the files it read, or runs the code. Code the fake does not answer is a fatal
// error, which exits PHP with 255.
func answer(inv invocation, proc process, out, errs *strings.Builder) int {
	cfg := configure(inv, proc, errs)
	started := cfg.startup(proc)
	report(started.messages, cfg, out, errs)

	if name := cfg.disabledCall(inv.code); name != "" {
		fmt.Fprintf(errs, "Fatal error: Uncaught Error: Call to undefined function %s() in Command line code:1\n", name)

		return 255
	}

	switch {
	case inv.modules:
		printModules(out, started)
	case inv.showIni:
		printIni(out, inv, proc, cfg)
	case inv.code == "echo 1;":
		out.WriteString("1")
	case inv.code == cwdCode:
		out.WriteString(proc.cwd)
	case strings.Contains(inv.code, settingsCall):
		printSettings(out, inv.code, cfg, started)
	case strings.Contains(inv.code, reportCall):
		printReport(out, proc, cfg, started)
	default:
		fmt.Fprintf(errs, "fakephp: no answer for -r %q\n", inv.code)

		return 255
	}

	return 0
}

// parseArgs reads the options of PHP's command line that the fake knows.
// A value follows its option as the next argument.
func parseArgs(args []string) (invocation, error) {
	var inv invocation

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-n":
			inv.noIni = true
		case "-m":
			inv.modules = true
		case "--ini":
			inv.showIni = true
		case "-c", "-d", "-r":
			if i+1 == len(args) {
				return invocation{}, fmt.Errorf("option %s needs a value", args[i])
			}

			inv.take(args[i], args[i+1])
			i++
		default:
			if strings.HasPrefix(args[i], "-") {
				return invocation{}, fmt.Errorf("unknown option %q", args[i])
			}

			inv.file, inv.args = args[i], args[i+1:]

			return inv, inv.validate()
		}
	}

	return inv, inv.validate()
}

// validate checks that the command line asks for exactly one of the
// modules, the files of --ini, the code of -r and a script file.
func (inv invocation) validate() error {
	asked := 0

	for _, given := range []bool{inv.modules, inv.showIni, inv.inline, inv.file != ""} {
		if given {
			asked++
		}
	}

	if asked != 1 {
		return errors.New("give one of -m, --ini, -r or a script file")
	}

	return nil
}

// take keeps the value of -c, -d or -r.
func (inv *invocation) take(option, value string) {
	switch option {
	case "-c":
		inv.ini = value
	case "-d":
		inv.overrides = append(inv.overrides, value)
	default:
		inv.inline, inv.code = true, value
	}
}

// printModules prints the modules as php -m does: each section sorted
// without case, as module_name_cmp sorts it, and followed by a blank line.
func printModules(out *strings.Builder, started started) {
	out.WriteString("[PHP Modules]\n")

	for _, name := range sortedWithoutCase(started.modules) {
		out.WriteString(name + "\n")
	}

	out.WriteString("\n[Zend Modules]\n")

	for _, name := range sortedWithoutCase(started.zendModules) {
		out.WriteString(name + "\n")
	}

	out.WriteString("\n")
}

// sortedWithoutCase returns a copy of names sorted without case.
func sortedWithoutCase(names []string) []string {
	return slices.SortedFunc(slices.Values(names), func(a, b string) int {
		return strings.Compare(strings.ToLower(a), strings.ToLower(b))
	})
}

// printSettings prints the JSON of ini_get_all(null, false): every setting
// PHP knows, with the value it read or its default, those of the modules
// it loaded included. A directive PHP does not know is not a setting,
// whatever the ini says. Those of the CLI have its own value, unless code has
// fileCode and names them: then they have the one of the php.ini, if it has
// it. A value that is no UTF-8 makes json_encode fail, and PHP prints nothing,
// unless code has substituteFlag.
func printSettings(out *strings.Builder, code string, cfg config, started started) {
	settings := defaultSettings()
	maps.Copy(settings, started.settings)

	for _, module := range started.modules {
		maps.Copy(settings, moduleSettings()[module])
	}

	for name := range settings {
		if value, found := cfg.directives[name]; found {
			settings[name] = value
		}

		if text, _ := settings[name].(string); !utf8.ValidString(text) && !strings.Contains(code, substituteFlag) {
			return
		}
	}

	maps.Copy(settings, cliSettings())

	if cfg.loaded != "" && strings.Contains(code, fileCode) {
		maps.Copy(settings, cfg.named(code))
	}

	data, err := json.Marshal(settings)
	if err != nil {
		panic("fakephp: settings of strings must encode: " + err.Error())
	}

	out.Write(data)
}
