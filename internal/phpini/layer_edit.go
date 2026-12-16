package phpini

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// bareKey is a key that TOML reads without quotes. Any other key, like a
// directive with a dot, is written quoted, or TOML would read it as a
// dotted key: a nested table.
var bareKey = regexp.MustCompile(`^[A-Za-z0-9_-]+`)

// setExtension returns text, the content of the layer file at path, with
// the extension name turned on or off.
func setExtension(path string, text []byte, name string, on bool) ([]byte, error) {
	if !namePattern.MatchString(name) {
		return nil, &LayerError{Path: path, Key: name, Err: ErrName}
	}

	edited := setKey(string(text), extensionsTable, name, strconv.FormatBool(on))

	return checkEdit(path, text, edited, name, func(l *Layer) { l.Extensions[name] = on })
}

// removeExtension returns text without the extension name, which then
// inherits from a weaker layer.
func removeExtension(path string, text []byte, name string) ([]byte, error) {
	edited := removeKey(string(text), extensionsTable, name)

	return checkEdit(path, text, edited, name, func(l *Layer) { delete(l.Extensions, name) })
}

// setSetting returns text with directive set to value, written as a TOML
// string.
func setSetting(path string, text []byte, directive, value string) ([]byte, error) {
	if err := checkSetting(directive, value); err != nil {
		return nil, &LayerError{Path: path, Key: directive, Err: err}
	}

	edited := setKey(string(text), settingsTable, directive, tomlString(value))

	return checkEdit(path, text, edited, directive, func(l *Layer) { l.Settings[directive] = value })
}

// removeSetting returns text without directive, which then inherits from a
// weaker layer.
func removeSetting(path string, text []byte, directive string) ([]byte, error) {
	edited := removeKey(string(text), settingsTable, directive)

	return checkEdit(path, text, edited, directive, func(l *Layer) { delete(l.Settings, directive) })
}

// checkSetting checks a directive and its value as ReadLayer does, so a
// refused edit names its rule instead of failing to read back.
func checkSetting(directive, value string) error {
	if !namePattern.MatchString(directive) {
		return ErrName
	}

	if directive == extensionDir {
		return ErrExtensionDir
	}

	if loadsExtension(directive) {
		return ErrExtensionDirective
	}

	return checkSettingText(value)
}

// checkEdit returns edited, the text of the layer file at path after an
// edit of key, when it reads back as the layer that change makes of the
// old text. The line editor reads lines, not TOML, so any other result
// means it misread the text, and the edit stops before anything is
// written.
func checkEdit(path string, old []byte, edited, key string, change func(*Layer)) ([]byte, error) {
	before, err := parseLayer(path, old)
	if err != nil {
		return nil, err
	}

	want := Layer{Extensions: map[string]bool{}, Settings: map[string]string{}}
	maps.Copy(want.Extensions, before.Extensions)
	maps.Copy(want.Settings, before.Settings)
	change(&want)

	after, err := parseLayer(path, []byte(edited))
	if err != nil {
		return nil, &LayerError{Path: path, Key: key, Err: fmt.Errorf("%w: %v", ErrUnsafeEdit, err)}
	}

	if !maps.Equal(after.Extensions, want.Extensions) || !maps.Equal(after.Settings, want.Settings) {
		return nil, &LayerError{Path: path, Key: key, Err: ErrUnsafeEdit}
	}

	return []byte(edited), nil
}

// setKey returns text with key of table set to value, the TOML text of a
// value: the value of the key's line replaced, or a line added after the
// last key of the table, or the table added at the end of text.
func setKey(text, table, key, value string) string {
	mark, body := cutByteOrderMark(text)
	lines := strings.SplitAfter(body, "\n")
	place := findKey(lines, table, key)
	newLine := tomlKey(key) + " = " + value
	eol := lineEnding(body)

	switch {
	case place.key >= 0:
		line := lines[place.key]
		lines[place.key] = line[:place.value.start] + value + line[place.value.end:]
	case place.header >= 0:
		lines = insertLine(lines, place.last, newLine, eol)
	default:
		return mark + body + separator(body, eol) + "[" + table + "]" + eol + newLine + eol
	}

	return mark + strings.Join(lines, "")
}

// cutByteOrderMark returns the byte order mark that text starts with, or
// "" when it has none, and the rest of text. The editor reads the rest,
// where the mark would hide the first header, and puts the mark back at
// the start.
func cutByteOrderMark(text string) (string, string) {
	if body, found := strings.CutPrefix(text, byteOrderMark); found {
		return byteOrderMark, body
	}

	return "", text
}

// insertLine returns lines with line, ended by eol, after the line at
// index i, which first gets eol when it ends a text without a final line
// ending.
func insertLine(lines []string, i int, line, eol string) []string {
	if !strings.HasSuffix(lines[i], "\n") {
		lines[i] += eol
	}

	return slices.Insert(lines, i+1, line+eol)
}

// separator returns what goes between text and a section added after it,
// like a table of a layer file or the block of a php.ini: a line ending
// for its last line, and a blank line to set the section apart, unless
// text is empty or already ends with one.
func separator(text, eol string) string {
	switch {
	case text == "" || strings.HasSuffix(text, eol+eol):
		return ""
	case strings.HasSuffix(text, "\n"):
		return eol
	default:
		return eol + eol
	}
}

// removeKey returns text without the line that sets key in table. A key
// the table does not have leaves text as it is.
func removeKey(text, table, key string) string {
	mark, body := cutByteOrderMark(text)
	lines := strings.SplitAfter(body, "\n")

	place := findKey(lines, table, key)
	if place.key < 0 {
		return text
	}

	return mark + strings.Join(slices.Delete(lines, place.key, place.key+1), "")
}

// lineEnding returns the line ending of text: that of its first line, or
// \n for a text of one line.
func lineEnding(text string) string {
	if i := strings.IndexByte(text, '\n'); i > 0 && text[i-1] == '\r' {
		return "\r\n"
	}

	return "\n"
}

// keyPlace is where a table and one of its keys sit in the lines of a
// layer file. An index is -1 when the text has no such line.
type keyPlace struct {
	// header is the line that opens the table.
	header int
	// last is the last line of the table that sets a key, or its header
	// when no line does.
	last int
	// key is the line that sets the key, and value the span of its value
	// in that line.
	key   int
	value span
}

// span is the bytes of a line from start up to, but not including, end.
type span struct {
	start, end int
}

// findKey finds table, and the line that sets key in it, in lines: an
// extension in any case. The lines before the first header, and those of
// other tables, are not the table's.
func findKey(lines []string, table, key string) keyPlace {
	place := keyPlace{header: -1, last: -1, key: -1}
	current := ""

	for i, line := range lines {
		if name, ok := headerName(line); ok {
			current = name
			if name == table {
				place.header, place.last = i, i
			}

			continue
		}

		if current != table {
			continue
		}

		lineKey, value, ok := parseKeyLine(line)
		if !ok {
			continue
		}

		place.last = i
		if lineKey == key || table == extensionsTable && strings.EqualFold(lineKey, key) {
			place.key, place.value = i, value
		}
	}

	return place
}

// headerName reads a line that opens a table, like [settings], and returns
// the name of the table and whether the line is a header at all. A header
// the line editor never writes under, like [[x]] or [a.b], has no name.
func headerName(line string) (string, bool) {
	i := skipBlanks(line, 0)
	if i >= len(line) || line[i] != '[' {
		return "", false
	}

	name, end, ok := readKey(line, skipBlanks(line, i+1))
	end = skipBlanks(line, end)

	if !ok || end >= len(line) || line[end] != ']' {
		return "", true
	}

	return name, true
}

// parseKeyLine reads a line that sets a key, like gd = true, and returns
// the key and the span of its value in the line, and whether the line sets
// a key at all: a header, a comment or a blank line does not.
func parseKeyLine(line string) (string, span, bool) {
	content := strings.TrimRight(line, "\r\n")

	key, end, ok := readKey(content, skipBlanks(content, 0))
	if !ok {
		return "", span{}, false
	}

	equals := skipBlanks(content, end)
	if equals >= len(content) || content[equals] != '=' {
		return "", span{}, false
	}

	start := skipBlanks(content, equals+1)

	return key, span{start: start, end: valueEnd(content, start)}, true
}

// readKey reads the key that starts at i in s, bare or quoted, and returns
// it with the index after it. It does not decode escapes: the key of a
// valid layer is a name, which needs none, and a key it misreads fails
// the read back of the edit.
func readKey(s string, i int) (string, int, bool) {
	rest := s[i:]

	for _, quote := range []string{`"`, `'`} {
		if !strings.HasPrefix(rest, quote) {
			continue
		}

		n := strings.Index(rest[1:], quote)
		if n < 0 {
			return "", 0, false
		}

		return rest[1 : 1+n], i + n + 2, true
	}

	n := len(bareKey.FindString(rest))

	return rest[:n], i + n, n > 0
}

// valueEnd returns the index after the value that starts at i in s: a
// string up to its closing quotes, which a valid layer never holds inside
// it, and a boolean or a number up to a blank or a comment. A value that
// does not end on its line, like a multi-line string, runs to the end of
// s, and its edit fails the read back.
func valueEnd(s string, i int) int {
	rest := s[i:]

	for _, quote := range []string{`"""`, `'''`, `"`, `'`} {
		if !strings.HasPrefix(rest, quote) {
			continue
		}

		if n := strings.Index(rest[len(quote):], quote); n >= 0 {
			return i + 2*len(quote) + n
		}

		return len(s)
	}

	if n := strings.IndexAny(rest, " \t#"); n >= 0 {
		return i + n
	}

	return len(s)
}

// skipBlanks returns the index of the first byte at or after i in s that
// is not a space or a tab.
func skipBlanks(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}

	return i
}

// tomlKey returns key as TOML writes it: bare when TOML reads it so, and
// quoted otherwise, so a directive like xdebug.mode is not read as a
// dotted key.
func tomlKey(key string) string {
	if key != "" && bareKey.FindString(key) == key {
		return key
	}

	return tomlString(key)
}

// tomlString returns s as a TOML basic string, with its double quotes,
// backslashes and control characters escaped.
func tomlString(s string) string {
	var b strings.Builder

	b.WriteByte('"')

	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case unicode.IsControl(r) && r != '\t':
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}

	b.WriteByte('"')

	return b.String()
}
