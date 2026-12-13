package phpini

import (
	"bytes"
	"slices"
	"strings"
)

// iniFile is what the text of a php.ini says, read as PHP reads it: the
// effective directives, the extensions it loads, and, apart, what only a
// path or a host gets.
type iniFile struct {
	// directives maps each directive to its last value, outside the
	// sections that PHP applies only to a path or a host. A value is the
	// text that PHP gets: without the quotes it was written in.
	directives map[string]string
	// extensions holds the name of each extension that an extension= or
	// zend_extension= line loads by name: gd for gd, php_gd.dll and
	// gd.dll, in lowercase.
	extensions map[string]bool
	// paths are the values of the extension lines that name a path, as
	// written, once each, in the order of the file.
	paths []string
	// conditional are the entries of the [PATH=...] and [HOST=...]
	// sections, in the order of the file.
	conditional []conditionalEntry
}

// conditionalEntry is one entry of a [PATH=...] or [HOST=...] section.
type conditionalEntry struct {
	// section is the header of the section, without its brackets, like
	// PATH=C:\www.
	section string
	// name is the directive, or for an extension line, extension=gd.
	name string
	// value is the value, as iniFile reads it.
	value string
}

// The two lines of a php.ini that load an extension.
const (
	extensionLine     = "extension"
	zendExtensionLine = "zend_extension"
)

// loadsExtension reports whether name, compared without case as PHP
// does, is a line that loads an extension.
func loadsExtension(name string) bool {
	return strings.EqualFold(name, extensionLine) || strings.EqualFold(name, zendExtensionLine)
}

// lineKind is what a line of a php.ini is.
type lineKind int

const (
	// lineSkipped is a blank line, a comment, or a line that says nothing.
	lineSkipped lineKind = iota
	// lineSection is a section header, like [PHP].
	lineSection
	// lineEntry is name = value.
	lineEntry
)

// iniLine is one line of a php.ini, read: for a section, its header in
// name; for an entry, its name and its value.
type iniLine struct {
	kind  lineKind
	name  string
	value string
}

// readIni reads text, the content of a php.ini, as PHP reads it. A byte
// order mark at the start is skipped, and lines end in LF or CRLF. The
// last value of a directive wins. A directive in a section that PHP
// applies only to a path or a host, which PHP's CLI never reads, is
// conditional, and goes apart. Every other section header is skipped, as
// PHP skips it, and its entries are directives like the rest.
func readIni(text []byte) iniFile {
	file := iniFile{directives: map[string]string{}, extensions: map[string]bool{}}
	section := ""

	for raw := range bytes.Lines(bytes.TrimPrefix(text, []byte(byteOrderMark))) {
		line := readIniLine(string(raw))

		switch line.kind {
		case lineSkipped:
		case lineSection:
			section = conditionalSection(line.name)
		case lineEntry:
			file.add(section, line)
		}
	}

	return file
}

// conditionalSection returns header when it opens a section that PHP
// applies only to a path or a host, as [PATH=C:\www] and [HOST=a.test] do,
// and "" for every other section. PHP tells them by the first four
// characters of the header, in any case, with no "=" needed and no space
// skipped before them: [PATHOLOGY] and [hostile] are conditional, and
// [ PATH=C:\www] is an ordinary section, whose entries apply everywhere.
// Checked with PHP 7.4.33, 8.4.28 and 8.5.13 on 2026-12-10.
func conditionalSection(header string) string {
	if len(header) >= 4 && (strings.EqualFold(header[:4], "PATH") || strings.EqualFold(header[:4], "HOST")) {
		return header
	}

	return ""
}

// add notes the entry line of the section, which is "" outside a
// conditional section.
func (f *iniFile) add(section string, line iniLine) {
	loads := loadsExtension(line.name)

	if section != "" {
		name := line.name
		if loads {
			name = strings.ToLower(name) + "=" + line.value
		}

		f.conditional = append(f.conditional, conditionalEntry{section: section, name: name, value: line.value})

		return
	}

	if !loads {
		f.directives[line.name] = line.value

		return
	}

	f.addExtension(line.value)
}

// addExtension notes the extension that an extension line loads: by name,
// or, when its value has a \, a / or a :, by path.
func (f *iniFile) addExtension(value string) {
	if strings.ContainsAny(value, `\/:`) {
		if !slices.Contains(f.paths, value) {
			f.paths = append(f.paths, value)
		}

		return
	}

	name := strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(value), "php_"), ".dll")
	if name != "" {
		f.extensions[name] = true
	}
}

// readIniLine reads one line of a php.ini, with its line ending if it has
// one. A line with no =, outside a section header, says nothing.
func readIniLine(raw string) iniLine {
	text := strings.TrimSpace(raw)

	switch {
	case text == "" || text[0] == ';':
		return iniLine{}
	case text[0] == '[':
		header, _, closed := strings.Cut(text[1:], "]")
		if !closed {
			return iniLine{}
		}

		return iniLine{kind: lineSection, name: header}
	}

	name, rest, found := strings.Cut(text, "=")
	if !found {
		return iniLine{}
	}

	return iniLine{kind: lineEntry, name: strings.TrimSpace(name), value: readIniValue(rest)}
}

// readIniValue reads the value that comes after the = of an entry. A value
// in double quotes loses its quotes, and \", \\ and \$ become ", \ and $:
// the reverse of iniString. A value in single quotes loses its quotes and
// keeps everything else. A bare value stays as written, up to a ; that
// starts a comment, without the spaces around it.
func readIniValue(rest string) string {
	rest = strings.TrimLeft(rest, " \t")

	switch {
	case rest == "":
		return ""
	case rest[0] == '"':
		return unquoteDouble(rest[1:])
	case rest[0] == '\'':
		inside, _, _ := strings.Cut(rest[1:], "'")

		return inside
	}

	bare, _, _ := strings.Cut(rest, ";")

	return strings.TrimRight(bare, " \t")
}

// unquoteDouble returns what a double-quoted value holds, given the text
// after its opening quote: up to the closing quote, or the end of the line
// for a value that never closes.
func unquoteDouble(text string) string {
	var b strings.Builder

	for i := 0; i < len(text); i++ {
		switch {
		case text[i] == '"':
			return b.String()
		case text[i] == '\\' && i+1 < len(text) && strings.IndexByte(`"\$`, text[i+1]) >= 0:
			i++

			b.WriteByte(text[i])
		default:
			b.WriteByte(text[i])
		}
	}

	return b.String()
}
