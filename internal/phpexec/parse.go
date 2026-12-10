package phpexec

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// parseModules reads the names that php -m prints under [PHP Modules] and
// [Zend Modules], sorted and without repeats. A line before [PHP Modules],
// like a startup warning that display_errors sends to stdout, is no
// module.
func parseModules(stdout string) ([]string, error) {
	var names []string

	listing := false

	for _, line := range nonBlankLines(stdout) {
		switch {
		case line == "[PHP Modules]" || line == "[Zend Modules]":
			listing = true
		case listing:
			names = append(names, line)
		}
	}

	if !listing {
		return nil, errors.New("no [PHP Modules] in the output of php -m")
	}

	slices.Sort(names)

	return slices.Compact(names), nil
}

// parseSettings reads the JSON of ini_get_all(null, false), with null as
// "". The JSON is the last line: startup lines that display_errors sends
// to stdout come before it.
func parseSettings(stdout string) (map[string]string, error) {
	lines := nonBlankLines(stdout)
	if len(lines) == 0 {
		return nil, errors.New("no settings in the output of PHP")
	}

	var values map[string]*string
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &values); err != nil {
		return nil, fmt.Errorf("decode the JSON of the settings: %w", err)
	}

	settings := make(map[string]string, len(values))

	for name, value := range values {
		settings[name] = ""
		if value != nil {
			settings[name] = *value
		}
	}

	return settings, nil
}

// startupProblem reports whether a line that PHP prints while it starts
// names a problem: a startup error ("PHP Startup"), a warning
// ("Warning:") or a syntax error in an ini file ("syntax error"). A
// deprecation is no problem, though PHP 8.5 words its startup
// deprecations with "PHP Startup" too.
func startupProblem(line string) bool {
	if strings.HasPrefix(line, "Deprecated:") || strings.HasPrefix(line, "PHP Deprecated:") {
		return false
	}

	return strings.Contains(line, "PHP Startup") || strings.Contains(line, "Warning:") || strings.Contains(line, "syntax error")
}
