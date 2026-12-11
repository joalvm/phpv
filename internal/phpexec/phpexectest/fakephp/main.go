// Command fakephp answers like php.exe of PHP 8.5.13 NTS x64, as run on
// 2026-12-10, for what phpv's tests ask of PHP: -n, -c and -d to set it
// up, -m for its modules, and -r with "echo 1;" or with the JSON of
// ini_get_all(null, false). Package phpexectest builds it once for every
// test binary.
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
)

// settingsCall is the call in the code of -r that asks for the settings.
const settingsCall = "ini_get_all(null, false)"

func main() {
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "fakephp: %v\n", err)
		os.Exit(1)
	}

	os.Exit(run(os.Args[1:], process{dir: filepath.Dir(exe), scanDir: os.Getenv("PHP_INI_SCAN_DIR")}, os.Stdout, os.Stderr))
}

// process is what PHP takes from the process it runs in.
type process struct {
	// dir is the folder of php.exe, where Windows looks first for a DLL
	// that a relative path names.
	dir string
	// scanDir is PHP_INI_SCAN_DIR.
	scanDir string
}

// invocation is what the command line asks of PHP.
type invocation struct {
	noIni     bool
	ini       string
	overrides []string
	modules   bool
	script    bool
	code      string
}

// run answers args as PHP does in proc, and returns the exit code. A
// stream that fails exits with 1.
func run(args []string, proc process, stdout, stderr io.Writer) int {
	var out, errs strings.Builder

	code := answer(args, proc, &out, &errs)

	if _, err := io.WriteString(stderr, errs.String()); err != nil {
		return 1
	}

	if _, err := io.WriteString(stdout, out.String()); err != nil {
		return 1
	}

	return code
}

// answer reads the configuration, starts as PHP starts, then prints the
// modules or runs the code. Code the fake does not answer is a fatal
// error, which exits PHP with 255. A test that counts the runs has the
// fake note each one first (see logRun).
func answer(args []string, proc process, out, errs *strings.Builder) int {
	if err := logRun(proc.dir, args); err != nil {
		fmt.Fprintf(errs, "fakephp: %v\n", err)

		return 1
	}

	inv, err := parseArgs(args)
	if err != nil {
		fmt.Fprintf(errs, "fakephp: %v\n", err)

		return 1
	}

	cfg := configure(inv, proc.scanDir, errs)
	started := cfg.startup(proc.dir)
	report(started.messages, cfg, out, errs)

	switch {
	case inv.modules:
		printModules(out, started)
	case inv.code == "echo 1;":
		out.WriteString("1")
	case strings.Contains(inv.code, settingsCall):
		printSettings(out, cfg, started)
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
		case "-c", "-d", "-r":
			if i+1 == len(args) {
				return invocation{}, fmt.Errorf("option %s needs a value", args[i])
			}

			inv.take(args[i], args[i+1])
			i++
		default:
			return invocation{}, fmt.Errorf("unknown option %q", args[i])
		}
	}

	if inv.modules == inv.script {
		return invocation{}, errors.New("give either -m or -r")
	}

	return inv, nil
}

// take keeps the value of -c, -d or -r.
func (inv *invocation) take(option, value string) {
	switch option {
	case "-c":
		inv.ini = value
	case "-d":
		inv.overrides = append(inv.overrides, value)
	default:
		inv.script, inv.code = true, value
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
// whatever the ini says.
func printSettings(out *strings.Builder, cfg config, started started) {
	settings := defaultSettings()

	for _, module := range started.modules {
		maps.Copy(settings, moduleSettings()[module])
	}

	for name := range settings {
		if value, found := cfg.directives[name]; found {
			settings[name] = value
		}
	}

	data, err := json.Marshal(settings)
	if err != nil {
		panic("fakephp: settings of strings must encode: " + err.Error())
	}

	out.Write(data)
}
