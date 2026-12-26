package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// notFound is the message Windows gives PHP for a DLL it cannot find.
const notFound = "The specified module could not be found"

// message is an error PHP raises while it starts: its type, like
// Warning, and its text.
type message struct {
	kind string
	text string
}

// builtInFile is the name of the file beside php.exe whose lines are the
// modules that a test builds into that PHP, besides the modules of
// PHP 8.5.13. Each build of a test is the same program, so this file is
// what tells one build from another.
const builtInFile = "fakephp-built-in.txt"

// leftOutFile is the name of the file beside php.exe whose lines are the
// modules of PHP 8.5.13 that a test leaves out of that PHP, like Zend
// OPcache for a build where opcache is a DLL.
const leftOutFile = "fakephp-left-out.txt"

// cannotLoadFile is the name of the file beside php.exe whose lines are the
// extensions that fail to load in that PHP though their DLL is in the ext
// folder, as a DLL does when one that it needs is missing.
const cannotLoadFile = "fakephp-cannot-load.txt"

// knowsFile is the name of the file beside php.exe whose lines are the
// settings that a test makes that PHP know besides its own, as name=value.
const knowsFile = "fakephp-settings.txt"

// started is what PHP has once it starts: the modules it loaded and the
// errors it raised on the way.
type started struct {
	modules     []string
	zendModules []string
	messages    []message
	// settings are those of knowsFile.
	settings map[string]any
}

// display is where display_errors sends an error.
type display int

const (
	displayOff display = iota
	displayStdout
	displayStderr
)

// startup loads the Zend extensions, then the extensions, as
// php_ini_register_extensions does, in the process proc, whose dir is the
// folder of php.exe, then raises the errors that a test forces with
// phpv_test.startup_error and phpv_test.deprecated.
func (c config) startup(proc process) started {
	phpDir := proc.dir
	leftOut := readModules(phpDir, leftOutFile)

	s := started{
		modules:     append(without(builtinModules(), leftOut), readModules(phpDir, builtInFile)...),
		zendModules: without(builtinZendModules(), leftOut),
		settings:    readSettings(phpDir, knowsFile),
	}
	extDir := c.value("extension_dir")
	cannotLoad := readModules(phpDir, cannotLoadFile)

	for _, name := range c.zendExtensions {
		if paths, loads := find(proc, extDir, name, cannotLoad); !loads {
			s.raise("Warning", fmt.Sprintf("Failed loading Zend extension '%s' (tried: %s)", name, paths))

			continue
		}

		s.modules = append(s.modules, moduleName(name))
		s.zendModules = append(s.zendModules, moduleName(name))
	}

	for _, name := range c.extensions {
		if paths, loads := find(proc, extDir, name, cannotLoad); !loads {
			s.raise("Warning", fmt.Sprintf("PHP Startup: Unable to load dynamic library '%s' (tried: %s)", name, paths))

			continue
		}

		s.modules = append(s.modules, moduleName(name))
	}

	if text := c.directives["phpv_test.startup_error"]; text != "" {
		s.raise("Warning", "PHP Startup: "+text)
	}

	if text := c.directives["phpv_test.deprecated"]; text != "" {
		s.raise("Deprecated", text)
	}

	return s
}

// raise records an error that PHP raises while it starts.
func (s *started) raise(kind, text string) {
	s.messages = append(s.messages, message{kind: kind, text: text})
}

// find loads the DLL of name from dir as php_load_extension does. The DLL
// loads when one of the files that candidates names exists and its module
// is not among cannotLoad. When it does not, find returns the paths PHP
// tried, as PHP names them, each with the message Windows gives PHP.
func find(proc process, dir, name string, cannotLoad []string) (string, bool) {
	tried := fmt.Sprintf("%s (%s), %s (%s)", join(dir, name), notFound, join(dir, "php_"+name+".dll"), notFound)

	if slices.Contains(cannotLoad, moduleName(name)) {
		return tried, false
	}

	for _, path := range candidates(proc, dir, name) {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return "", true
		}
	}

	return tried, false
}

// candidates returns the files that PHP asks Windows for when it loads the
// extension name from the extension_dir dir, in the order Windows looks.
//
// PHP asks for dir\name, and only when no file answers, for
// dir\php_name.dll. Windows adds .dll to the name that PHP gives when the
// file name has no dot, so extension=curl asks for ext\curl.dll, and
// extension=curl.dll and extension=php_curl.dll ask for those names alone.
// A dir that is not absolute is read in the folder of php.exe and then in
// the current folder: the first name in each of them before the second name
// in any. An absolute dir is the only folder there is.
//
// Windows also reads its system folders, between those two, and each folder
// of PATH after them. The fake reads neither, so what a test sees never
// depends on the system or on the PATH of the machine that runs it: a PATH
// that holds a PHP, as the PATH of a user of phpv does, would load the DLLs
// that a test leaves out on purpose.
func candidates(proc process, dir, name string) []string {
	first := join(dir, name)
	if !strings.Contains(filepath.Base(first), ".") {
		first += ".dll"
	}

	names := []string{first, join(dir, "php_"+name+".dll")}
	if filepath.IsAbs(first) {
		return names
	}

	var paths []string

	for _, file := range names {
		for _, folder := range []string{proc.dir, proc.cwd} {
			if folder != "" {
				paths = append(paths, filepath.Join(folder, file))
			}
		}
	}

	return paths
}

// join adds file to dir as PHP does: with a separator only when dir does
// not end with one. The path keeps dir as written.
func join(dir, file string) string {
	if strings.HasSuffix(dir, "/") || strings.HasSuffix(dir, string(os.PathSeparator)) {
		return dir + file
	}

	return dir + string(os.PathSeparator) + file
}

// moduleName returns the module a DLL holds, from the name that loads it:
// curl for curl and for php_curl.dll.
func moduleName(name string) string {
	return strings.TrimSuffix(strings.TrimPrefix(name, "php_"), ".dll")
}

// value returns the value PHP runs with for a setting: the last one read,
// or PHP's default, with null as "".
func (c config) value(name string) string {
	if value, found := c.directives[name]; found {
		return value
	}

	value, _ := defaultSettings()[name].(string) // A null default reads as "".

	return value
}

// disabledCall returns the first function of disable_functions that code
// calls, or "" when it calls none: PHP 8 drops such a function, so the call
// is a fatal error.
func (c config) disabledCall(code string) string {
	for name := range strings.SplitSeq(c.value("disable_functions"), ",") {
		if name = strings.TrimSpace(name); name != "" && strings.Contains(code, name+"(") {
			return name
		}
	}

	return ""
}

// report prints each startup error where PHP sends it while it starts,
// as php_error_cb in main/main.c does: a log line on stderr when
// log_errors is on or display_startup_errors is off, then, when
// display_startup_errors is on, a display line where display_errors says:
// on stderr, or on stdout after a blank line.
func report(messages []message, c config, out, errs *strings.Builder) {
	target := displayTarget(c.value("display_errors"))
	startupErrors := iniBool(c.value("display_startup_errors"))
	logged := iniBool(c.value("log_errors")) || !startupErrors

	for _, m := range messages {
		if logged {
			fmt.Fprintf(errs, "PHP %s:  %s in Unknown on line 0\n", m.kind, m.text)
		}

		if !startupErrors {
			continue
		}

		switch target {
		case displayStderr:
			fmt.Fprintf(errs, "%s: %s in Unknown on line 0\n", m.kind, m.text)
		case displayStdout:
			fmt.Fprintf(out, "\n%s: %s in Unknown on line 0\n", m.kind, m.text)
		case displayOff:
			// PHP displays nothing.
		}
	}
}

// displayTarget reads display_errors as php_get_display_errors_mode does:
// stderr or 2 sends errors to stderr, on, yes, true, stdout or any other
// number but 0 to stdout, and anything else nowhere.
func displayTarget(value string) display {
	switch strings.ToLower(value) {
	case "on", "yes", "true", "stdout":
		return displayStdout
	case "stderr":
		return displayStderr
	}

	switch number(value) {
	case 0:
		return displayOff
	case 2:
		return displayStderr
	default:
		return displayStdout
	}
}

// iniBool reads a boolean setting as zend_ini_parse_bool does: on, yes,
// true and any number but 0 are true.
func iniBool(value string) bool {
	switch strings.ToLower(value) {
	case "on", "yes", "true":
		return true
	}

	return number(value) != 0
}

// number reads value as PHP's atoi does for a setting, with 0 for text
// that is no number.
func number(value string) int {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0
	}

	return n
}

// without returns names but for the ones that left lists.
func without(names, left []string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return slices.Contains(left, name) })
}

// readModules returns the modules that the file called name in phpDir
// lists, one on each line, and none when the file is missing.
func readModules(phpDir, name string) []string {
	data, err := os.ReadFile(filepath.Join(phpDir, name))
	if err != nil {
		return nil
	}

	var modules []string

	for _, line := range strings.Split(string(data), "\n") {
		if module := strings.TrimSpace(line); module != "" {
			modules = append(modules, module)
		}
	}

	return modules
}

// readSettings returns the settings that the file called name in phpDir
// lists, one as name=value on each line, and none when the file is missing.
func readSettings(phpDir, name string) map[string]any {
	settings := map[string]any{}

	for _, line := range readModules(phpDir, name) {
		directive, value, _ := strings.Cut(line, "=")
		settings[directive] = value
	}

	return settings
}
