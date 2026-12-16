package phpini

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/joalvm/phpv/internal/home"
)

// Layer is what one layer file says: the extensions it turns on or off,
// and the settings it gives php.ini. The zero value is the empty layer,
// the one a missing file gives.
type Layer struct {
	// Extensions maps an extension name in lowercase, like gd for
	// php_gd.dll, to true when the layer turns it on and false when it turns
	// it off. A name the layer leaves out inherits from a weaker layer.
	Extensions map[string]bool
	// Settings maps a directive, like memory_limit, to its value as php.ini
	// gets it.
	Settings map[string]string
}

// setting returns the value that the layer gives directive, or nil when it
// says nothing of it.
func (l Layer) setting(directive string) *string {
	value, present := l.Settings[directive]
	if !present {
		return nil
	}

	return &value
}

// The tables of a layer file.
const (
	extensionsTable = "extensions"
	settingsTable   = "settings"
)

// extensionDir is the directive that phpv sets itself, to extensionFolder.
const extensionDir = "extension_dir"

// extensionFolder is the extension_dir of every php.ini. PHP on Windows
// looks for a relative one beside its php.exe, so one php.ini serves a
// staging folder, versions\<minor> and current. An absolute path breaks a
// phpv folder with letters beyond ASCII: PHP loads extensions through the
// ANSI functions of Windows, which read the UTF-8 of php.ini as another
// path.
const extensionFolder = "ext"

// byteOrderMark is the UTF-8 byte order mark that some Windows editors
// write at the start of a file. A layer is read past it, and an edit keeps
// it, though TOML has no place for it.
const byteOrderMark = "\ufeff"

// namePattern is what an extension or directive name is made of. Every
// name goes into php.ini unquoted, and an extension name into a DLL name
// too, so nothing that PHP's ini parser reads as an operator gets in.
var namePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// ReadLayer reads the layer file at path and checks every rule of the
// layer format. A missing file is the empty layer. A file that breaks a
// rule returns a *LayerError.
func ReadLayer(path string) (Layer, error) {
	text, err := readLayerText(path)
	if err != nil {
		return Layer{}, err
	}

	return parseLayer(path, text)
}

// readLayerText returns the text of the layer file at path, and none for a
// missing file.
func readLayerText(path string) ([]byte, error) {
	text, err := os.ReadFile(path)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read the layer %s: %w", path, err)
	}

	return text, nil
}

// writeLayerText writes text as the layer file at path in one step, waiting
// the busy wait of h for a file that a program holds, and creates the config
// folder for a first layer.
func writeLayerText(h home.Home, path string, text []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("create the folder of %s: %w", path, err)
	}

	return h.WriteFile(path, text)
}

// parseLayer reads text, the content of the layer file at path, past the
// byte order mark it may start with.
func parseLayer(path string, text []byte) (Layer, error) {
	var doc map[string]any
	if err := toml.Unmarshal(bytes.TrimPrefix(text, []byte(byteOrderMark)), &doc); err != nil {
		return Layer{}, syntaxError(path, err)
	}

	var layer Layer

	for _, table := range slices.Sorted(maps.Keys(doc)) {
		if key, err := layer.readTable(table, doc[table]); err != nil {
			return Layer{}, &LayerError{Path: path, Key: key, Err: err}
		}
	}

	return layer, nil
}

// syntaxError reports text that is not valid TOML, with the line where the
// parser stopped and, when the parser names one, the key.
func syntaxError(path string, err error) *LayerError {
	decodeErr, ok := errors.AsType[*toml.DecodeError](err)
	if !ok {
		return &LayerError{Path: path, Err: fmt.Errorf("%w: %w", ErrSyntax, err)}
	}

	line, _ := decodeErr.Position()

	return &LayerError{
		Path: path,
		Key:  strings.Join(decodeErr.Key(), "."),
		Err:  fmt.Errorf("%w at line %d: %w", ErrSyntax, line, err),
	}
}

// readTable reads the table called name into l. When the table breaks a
// rule, it returns the key at fault and the rule.
func (l *Layer) readTable(name string, value any) (string, error) {
	if name != extensionsTable && name != settingsTable {
		return name, ErrTable
	}

	if _, ok := value.([]any); ok {
		return name, ErrArray
	}

	entries, ok := value.(map[string]any)
	if !ok {
		return name, ErrTable
	}

	if name == extensionsTable {
		return l.readExtensions(entries)
	}

	return l.readSettings(entries)
}

// readExtensions reads the extensions table into l. The case of a name does
// not matter, as that of a DLL does not to Windows, so a table that has one
// twice says two things of one extension.
func (l *Layer) readExtensions(entries map[string]any) (string, error) {
	l.Extensions = make(map[string]bool, len(entries))

	for _, key := range slices.Sorted(maps.Keys(entries)) {
		if err := checkEntry(key, entries[key]); err != nil {
			return key, err
		}

		on, ok := entries[key].(bool)
		if !ok {
			return key, ErrExtensionValue
		}

		name := strings.ToLower(key)
		if _, twice := l.Extensions[name]; twice {
			return key, ErrExtensionTwice
		}

		l.Extensions[name] = on
	}

	return "", nil
}

// readSettings reads the settings table into l.
func (l *Layer) readSettings(entries map[string]any) (string, error) {
	l.Settings = make(map[string]string, len(entries))

	for _, directive := range slices.Sorted(maps.Keys(entries)) {
		if err := checkEntry(directive, entries[directive]); err != nil {
			return directive, err
		}

		if directive == extensionDir {
			return directive, ErrExtensionDir
		}

		if loadsExtension(directive) {
			return directive, ErrExtensionDirective
		}

		value, err := settingValue(entries[directive])
		if err != nil {
			return directive, err
		}

		l.Settings[directive] = value
	}

	return "", nil
}

// checkEntry checks what both tables ask of an entry: a flat key, a value
// that is not an array, and a name phpv can write.
func checkEntry(name string, value any) error {
	switch value.(type) {
	case map[string]any:
		return ErrNestedTable
	case []any:
		return ErrArray
	}

	if !namePattern.MatchString(name) {
		return ErrName
	}

	return nil
}

// settingValue returns a setting value as php.ini gets it: a string as it
// is, a number as its decimal text, like 512 or 1.5, and a boolean as On
// or Off.
func settingValue(value any) (string, error) {
	switch v := value.(type) {
	case string:
		if err := checkSettingText(v); err != nil {
			return "", err
		}

		return v, nil
	case int64:
		return strconv.FormatInt(v, 10), nil
	case float64:
		return floatText(v)
	case bool:
		if v {
			return "On", nil
		}

		return "Off", nil
	default:
		// A date or a time, which php.ini has no form for.
		return "", ErrSettingValue
	}
}

// checkSettingText checks a string value, which php.ini gets on one line
// and, unless it is an expression, inside double quotes.
func checkSettingText(value string) error {
	if strings.ContainsAny(value, "\r\n") {
		return ErrLineBreak
	}

	if strings.Contains(value, `"`) {
		return ErrDoubleQuote
	}

	return nil
}

// floatText returns the decimal text of a float. TOML's inf and nan have
// none.
func floatText(value float64) (string, error) {
	if math.IsInf(value, 0) || math.IsNaN(value) {
		return "", ErrSettingValue
	}

	return strconv.FormatFloat(value, 'f', -1, 64), nil
}
