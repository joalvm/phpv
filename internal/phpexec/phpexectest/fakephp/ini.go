package main

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// quotedOverride matches the value of a -d entry that PHP's CLI puts
// inside double quotes: one that starts with neither a letter, a digit
// nor a quote.
var quotedOverride = regexp.MustCompile(`^[^0-9A-Za-z"']`)

// config is what PHP reads before it starts: the last value of each
// directive, and the extensions to load, in the order of their lines.
type config struct {
	directives     map[string]string
	extensions     []string
	zendExtensions []string

	// loaded is the php.ini that PHP read, empty when it read none, and
	// scanned the other files it parsed, in the order it parsed them.
	loaded  string
	scanned []string

	// file is what those files say, which a -d entry does not change: what
	// parse_ini_file reads of them.
	file map[string]string
}

// configure reads what PHP reads for inv, in PHP's order, so a later value
// wins: the php.ini of -c, or the one that PHP finds (findIni), and the
// files of PHP_INI_SCAN_DIR, both skipped with -n, then the -d entries
// (php_init_config in main/php_ini.c).
func configure(inv invocation, proc process, errs *strings.Builder) config {
	cfg := config{directives: map[string]string{}}

	if !inv.noIni {
		cfg.readIni(cmp.Or(inv.ini, findIni(proc)), errs)
		cfg.readScanDir(proc.scanDir, errs)
	}

	cfg.file = maps.Clone(cfg.directives)
	cfg.read(overrideText(inv.overrides), "Unknown", errs)

	return cfg
}

// readIni reads the php.ini at path, by its absolute path, as PHP names it,
// and does nothing for an empty path. PHP starts with its defaults when it
// cannot read that file.
func (c *config) readIni(path string, errs *strings.Builder) {
	if path == "" {
		return
	}

	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}

	if c.readFile(path, errs) {
		c.loaded = path
	}
}

// readScanDir reads the *.ini files of each folder of PHP_INI_SCAN_DIR in
// name order, each on its own: a syntax error drops only the rest of its
// file. PHP names each file by its folder as written. An empty entry,
// PHP's own scan folder, holds nothing here.
func (c *config) readScanDir(scanDir string, errs *strings.Builder) {
	for _, dir := range filepath.SplitList(scanDir) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}

		for _, entry := range entries {
			if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".ini") {
				continue
			}

			if file := join(dir, entry.Name()); c.readFile(file, errs) {
				c.scanned = append(c.scanned, file)
			}
		}
	}
}

// named returns the directives of the php.ini that code names between single
// quotes.
func (c config) named(code string) map[string]any {
	directives := map[string]any{}

	for name, value := range c.file {
		if strings.Contains(code, "'"+name+"'") {
			directives[name] = value
		}
	}

	return directives
}

// readFile reads the ini file at path, and reports whether PHP could read
// it.
func (c *config) readFile(path string, errs *strings.Builder) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}

	c.read(string(data), path, errs)

	return true
}

// overrideText returns the ini text that PHP's CLI makes of the -d
// entries, as php_cli.c does: a name alone sets it to 1, and a value that
// starts with neither a letter, a digit nor a quote goes inside double
// quotes. Five lines go before the first entry, which PHP 8.5.13 calls
// line 6 of a file named Unknown.
func overrideText(overrides []string) string {
	lines := []string{"", "", "", "", ""}

	for _, entry := range overrides {
		name, value, found := strings.Cut(entry, "=")

		switch {
		case !found:
			entry += "=1"
		case quotedOverride.MatchString(value):
			entry = name + `="` + value + `"`
		}

		lines = append(lines, entry)
	}

	return strings.Join(lines, "\n")
}

// read applies the lines of the ini text of file. A line that PHP's parser
// rejects prints its syntax error and drops the rest of the text, while
// the directives above it stay, as zend_parse_ini_file does.
func (c *config) read(text, file string, errs *strings.Builder) {
	for i, line := range strings.Split(text, "\n") {
		name, value, unexpected := parseLine(line)
		if name != "" {
			c.set(name, value)
		}

		if unexpected != "" {
			fmt.Fprintf(errs, "PHP:  syntax error, unexpected '%s' in %s on line %d\n", unexpected, file, i+1)

			return
		}
	}
}

// set applies one directive. Each extension= and zend_extension= line
// loads one more module; any other directive keeps its last value.
func (c *config) set(name, value string) {
	switch name {
	case "extension":
		c.extensions = append(c.extensions, value)
	case "zend_extension":
		c.zendExtensions = append(c.zendExtensions, value)
	default:
		c.directives[name] = value
	}
}

// parseLine reads one line of an ini text as PHP's ini parser does, for
// the cases the fake knows. It returns the name and the value of the
// directive the line sets, if any, and the token that PHP's parser
// rejects, if any. A ")" after a value comes too late: PHP has already
// set the directive to the value before it.
func parseLine(line string) (name, value, unexpected string) {
	line = strings.TrimSpace(line)

	if line == "" || line[0] == ';' || line[0] == '[' {
		return "", "", "" // A blank line, a comment or a section.
	}

	name, raw, found := strings.Cut(line, "=")
	if !found {
		return "", "", "" // A bare word: PHP's parser takes it and sets nothing.
	}

	name = strings.TrimSpace(name)
	if name == "" {
		return "", "", "="
	}

	text, unexpected := scanValue(raw)
	if text == "" && unexpected != "" {
		return "", "", unexpected
	}

	return name, interpret(text), unexpected
}

// scanValue returns the text of a value up to its comment, or up to the
// token PHP's parser rejects in it: a ")" that closes no "(". Inside
// quotes, a ";" or a ")" is part of the value, as in PHP.
func scanValue(raw string) (text, unexpected string) {
	depth := 0

	for i := 0; i < len(raw); i++ {
		switch raw[i] {
		case '"', '\'':
			i = closingQuote(raw, i)
		case ';':
			return strings.TrimSpace(raw[:i]), ""
		case '(':
			depth++
		case ')':
			if depth == 0 {
				return strings.TrimSpace(raw[:i]), ")"
			}

			depth--
		}
	}

	return strings.TrimSpace(raw), ""
}

// closingQuote returns the index of the quote that closes the one at
// start. In a double-quoted string, a backslash escapes the next
// character. A quote that nothing closes runs to the end of the line
// here, where PHP would read on into the next lines: the fake leaves
// that case out.
func closingQuote(raw string, start int) int {
	for i := start + 1; i < len(raw); i++ {
		switch {
		case raw[i] == '\\' && raw[start] == '"':
			i++
		case raw[i] == raw[start]:
			return i
		}
	}

	return len(raw) - 1
}

// interpret turns the text of a value into the value PHP keeps: the
// inside of a quoted string, or for a bare word of PHP's ini scanner,
// "1" for on, yes and true, and "" for off, no, none, null and false.
func interpret(text string) string {
	if len(text) >= 2 && (text[0] == '"' || text[0] == '\'') && text[len(text)-1] == text[0] {
		return text[1 : len(text)-1]
	}

	switch strings.ToLower(text) {
	case "on", "yes", "true":
		return "1"
	case "off", "no", "none", "null", "false":
		return ""
	}

	return text
}
