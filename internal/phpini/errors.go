package phpini

import (
	"errors"
	"fmt"
)

// What a layer file, or an edit of one, gets wrong. A *LayerError wraps
// one of them, so a command picks its message with errors.Is.
var (
	// ErrSyntax is text that is not valid TOML.
	ErrSyntax = errors.New("not valid TOML")
	// ErrTable is a key outside the tables extensions and settings, or one
	// of them written as something other than a table.
	ErrTable = errors.New("not one of the tables extensions and settings")
	// ErrNestedTable is a table inside extensions or settings. A bare
	// dotted key, like xdebug.mode, makes one too: a dotted directive is
	// written quoted, like "xdebug.mode".
	ErrNestedTable = errors.New("a nested table")
	// ErrArray is an array, or an array of tables.
	ErrArray = errors.New("an array")
	// ErrName is an extension or directive name with something other than
	// letters, digits, _, . and -.
	ErrName = errors.New("a name with something other than letters, digits, _, . and -")
	// ErrExtensionValue is an extension value other than true or false.
	ErrExtensionValue = errors.New("an extension value other than true or false")
	// ErrSettingValue is a setting value that is not a string, a finite
	// number or a boolean, like a date.
	ErrSettingValue = errors.New("a setting value that is not a string, a number or a boolean")
	// ErrExtensionDir is extension_dir, which phpv sets itself to the ext
	// folder of each version.
	ErrExtensionDir = errors.New("extension_dir, which phpv sets itself")
	// ErrLineBreak is a setting value with a line break.
	ErrLineBreak = errors.New("a value with a line break")
	// ErrDoubleQuote is a setting value with a double quote.
	ErrDoubleQuote = errors.New("a value with a double quote")
	// ErrUnsafeEdit is an edit that the line editor cannot make without
	// changing more than its key, like one of a value that runs over two
	// lines. The text of the layer stays as it was.
	ErrUnsafeEdit = errors.New("an edit that does not read back as asked")
)

// LayerError is a layer file that breaks a rule of the layer format, or an
// edit of one that phpv refuses. It matches the sentinel of the rule
// through errors.Is.
type LayerError struct {
	// Path is the layer file.
	Path string
	// Key is the key at fault as its table holds it, like memory_limit, or
	// the table itself, like php for a table phpv does not know. It is
	// empty when no key is at fault, as in most syntax errors.
	Key string
	// Err is the rule: one of the sentinels above. For ErrSyntax it also
	// wraps the parser's error, which holds the line and column.
	Err error
}

// Error names the file, the key when there is one, and the rule.
func (e *LayerError) Error() string {
	if e.Key == "" {
		return fmt.Sprintf("layer %s: %v", e.Path, e.Err)
	}

	return fmt.Sprintf("layer %s: key %s: %v", e.Path, e.Key, e.Err)
}

// Unwrap returns the rule.
func (e *LayerError) Unwrap() error {
	return e.Err
}

// MissingDLLError is an extension that a version layer turns on and the
// version lacks: its ext folder has no php_<Extension>.dll.
type MissingDLLError struct {
	// Version is the minor version, like 8.5.
	Version string
	// Extension is the name of the extension, like opcache.
	Extension string
}

// Error names the version and the DLL it lacks.
func (e *MissingDLLError) Error() string {
	return fmt.Sprintf("version %s has no php_%s.dll", e.Version, e.Extension)
}
