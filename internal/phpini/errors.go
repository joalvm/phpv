package phpini

import (
	"errors"
	"fmt"
	"strings"

	"github.com/joalvm/phpv/internal/phpexec"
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
	// ErrExtensionTwice is an extension that the table names twice, like GD
	// and gd.
	ErrExtensionTwice = errors.New("an extension named twice, in another case")
	// ErrSettingValue is a setting value that is not a string, a finite
	// number or a boolean, like a date.
	ErrSettingValue = errors.New("a setting value that is not a string, a number or a boolean")
	// ErrExtensionDir is extension_dir, which phpv sets itself to ext, the
	// folder beside php.exe.
	ErrExtensionDir = errors.New("extension_dir, which phpv sets itself")
	// ErrExtensionDirective is a setting named extension or
	// zend_extension, in any case: an extension is on or off in the
	// extensions table, and phpv writes its line with the DLL file name.
	ErrExtensionDirective = errors.New("extension or zend_extension, which load an extension")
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

// NotInstalledError is a change to the layer of a version that is not
// installed.
type NotInstalledError struct {
	// Version is the minor version, like 8.5.
	Version string
}

// Error names the version.
func (e *NotInstalledError) Error() string {
	return fmt.Sprintf("version %s is not installed", e.Version)
}

// EditedError names every php.ini that a change would overwrite and that
// someone edited by hand since phpv wrote it, or that phpv never wrote,
// like the php.ini of the PowerShell phpv. A change stops before it
// overwrites one, unless it is forced.
type EditedError struct {
	// Files are the edited php.ini files, in version order.
	Files []EditedFile
}

// EditedFile is one php.ini edited by hand.
type EditedFile struct {
	// Version is the minor version, like 8.5.
	Version string
	// Path is the php.ini.
	Path string
}

// Error names each version and its php.ini.
func (e *EditedError) Error() string {
	files := make([]string, 0, len(e.Files))
	for _, file := range e.Files {
		files = append(files, file.Version+" ("+file.Path+")")
	}

	return "php.ini edited by hand: " + strings.Join(files, ", ")
}

// CheckError is a php.ini that PHP of a version does not start cleanly
// with, so the change that would write it writes nothing.
type CheckError struct {
	// Version is the minor version, like 8.5.
	Version string
	// Err holds the lines that PHP printed about each problem.
	Err *phpexec.StartupError
}

// Error names the version and PHP's lines.
func (e *CheckError) Error() string {
	return fmt.Sprintf("the new php.ini of %s fails its startup check: %v", e.Version, e.Err)
}

// Unwrap returns the error of the startup check.
func (e *CheckError) Unwrap() error {
	return e.Err
}

// ImportCheckError reports a php.ini to import whose new version fails the
// startup check. What PHP complains about comes from that php.ini most
// times, where PHP starts with the same warning, so that file is the one to
// fix.
type ImportCheckError struct {
	// Path is the php.ini to import.
	Path string
	// Check is the failed check.
	Check *CheckError
}

// Error names the php.ini and the failed check.
func (e *ImportCheckError) Error() string {
	return "import " + e.Path + ": " + e.Check.Error()
}

// Unwrap returns the failed check.
func (e *ImportCheckError) Unwrap() error {
	return e.Check
}

// RenameError names the versions that kept their old php.ini because the
// new one could not take its place, as when a program holds the file open.
// The layer already holds the change, so running it again finishes the
// job.
type RenameError struct {
	// Versions are the minor versions, sorted as numbers.
	Versions []string
	// Err holds the error of each rename.
	Err error
}

// Error names the versions and why each rename failed.
func (e *RenameError) Error() string {
	return fmt.Sprintf("versions %s kept their old php.ini: %v", strings.Join(e.Versions, ", "), e.Err)
}

// Unwrap returns the errors of the renames.
func (e *RenameError) Unwrap() error {
	return e.Err
}

// NameError is an extension or directive name that breaks the name rule:
// it has something other than letters, digits, _, . and -.
type NameError struct {
	// Name is the name as the user typed it.
	Name string
}

// Error names the name.
func (e *NameError) Error() string {
	return fmt.Sprintf("name %q has something other than letters, digits, _, . and -", e.Name)
}

// UnknownExtensionError is an extension that no installed version has: no
// ext folder holds a php_<Name>.dll for it.
type UnknownExtensionError struct {
	// Name is the extension in lowercase, like gd.
	Name string
}

// Error names the extension.
func (e *UnknownExtensionError) Error() string {
	return fmt.Sprintf("no installed version has php_%s.dll", e.Name)
}

// BuiltInError is an extension that every version a change reaches builds
// in, so no layer turns it off.
type BuiltInError struct {
	// Versions are the minor versions that build it in, like 8.5.
	Versions []string
	// Extension is the name of the extension, like opcache.
	Extension string
}

// Error names the versions and the extension.
func (e *BuiltInError) Error() string {
	return fmt.Sprintf("PHP %s builds %s in, so no layer turns it off", strings.Join(e.Versions, ", "), e.Extension)
}

// ValueError is a setting value that no layer can hold: it has a line
// break or a double quote.
type ValueError struct {
	// Directive is the directive the value was meant for.
	Directive string
	// Err is the rule: ErrLineBreak or ErrDoubleQuote.
	Err error
}

// Error names the directive and the rule.
func (e *ValueError) Error() string {
	return fmt.Sprintf("the value of %s is not valid: %v", e.Directive, e.Err)
}

// Unwrap returns the rule.
func (e *ValueError) Unwrap() error {
	return e.Err
}

// ReservedError is a directive that phpv sets itself, so no layer can
// change it: extension_dir.
type ReservedError struct {
	// Directive is the directive, like extension_dir.
	Directive string
}

// Error names the directive.
func (e *ReservedError) Error() string {
	return fmt.Sprintf("%s is set by phpv itself", e.Directive)
}

// ExtensionDirectiveError is a setting named extension or zend_extension,
// in any case. Such a line would load a bare name, which PHP also looks
// for in the current folder, so an extension is turned on with phpv ext
// enable instead.
type ExtensionDirectiveError struct {
	// Directive is the directive as typed, like extension.
	Directive string
}

// Error names the directive.
func (e *ExtensionDirectiveError) Error() string {
	return fmt.Sprintf("%s loads an extension, which phpv ext enable turns on", e.Directive)
}

// NoActiveVersionError is a command that reads the active version when no
// version is active.
type NoActiveVersionError struct{}

// Error says no version is active.
func (e *NoActiveVersionError) Error() string {
	return "no PHP version is active"
}

// NoVersionsError is a command that works on the installed versions when
// none is installed.
type NoVersionsError struct{}

// Error says no version is installed.
func (e *NoVersionsError) Error() string {
	return "no PHP version is installed"
}

// UnknownDirectiveError is a directive that no layer sets and that PHP
// does not know, so there is no value to read.
type UnknownDirectiveError struct {
	// Directive is the directive as the user typed it.
	Directive string
	// Version is the minor version whose PHP was asked.
	Version string
}

// Error names the directive and the version.
func (e *UnknownDirectiveError) Error() string {
	return fmt.Sprintf("no layer sets %s and PHP %s does not know it", e.Directive, e.Version)
}

// PHPError is a PHP that did not run to give its modules and its settings.
type PHPError struct {
	// Version is the minor version, like 8.5.
	Version string
	// Err is what the run returned.
	Err error
}

// Error names the version and the cause.
func (e *PHPError) Error() string {
	return fmt.Sprintf("PHP %s did not run to read its modules and settings: %v", e.Version, e.Err)
}

// Unwrap returns the cause.
func (e *PHPError) Unwrap() error {
	return e.Err
}
