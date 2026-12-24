package composer

import (
	"errors"
	"fmt"
	"strings"

	"github.com/joalvm/phpv/internal/console"
)

// ErrNotInstalled reports that composer.phar is missing from the phpv
// folder, for a command that needs it. For Uninstall, it also says that
// nothing of a Composer is left to remove.
var ErrNotInstalled = errors.New("composer.phar is not installed")

// ErrNoActiveVersion reports that no PHP version is active: the folder
// of the active version has no PHP to run Composer with.
var ErrNoActiveVersion = errors.New("no PHP version is active")

// errPackageVersion reports a text that is no version of a package of the
// platform.
var errPackageVersion = errors.New("phpv cannot read the version")

// noPlatformError reports a run of Composer that printed no list of the
// platform: command is what phpv asked it.
type noPlatformError struct {
	command string
}

// Error names the command.
func (e *noPlatformError) Error() string {
	return fmt.Sprintf("composer %s printed no list of the platform", e.command)
}

// phpFailedError reports the PHP of the active version that did not start,
// or that stopped before it ended, with the error of the run.
type phpFailedError struct {
	exe string
	err error
}

// Error names the PHP and the cause.
func (e *phpFailedError) Error() string {
	return fmt.Sprintf("run %s: %v", e.exe, e.err)
}

// Unwrap returns the error of the run.
func (e *phpFailedError) Unwrap() error {
	return e.err
}

// downloadError reports what phpv could not download from getcomposer.org,
// the release list, a checksum or a file, with the error of the download.
type downloadError struct {
	url string
	err error
}

// Error names the URL and the cause.
func (e *downloadError) Error() string {
	return fmt.Sprintf("download %s: %v", e.url, e.err)
}

// Unwrap returns the error of the download, so a checksum that does not
// match still reads as one.
func (e *downloadError) Unwrap() error {
	return e.err
}

// searchError reports a search of packagist.org that did not end in a list.
type searchError struct {
	reason string
	err    error
}

// Error names the site and the reason.
func (e *searchError) Error() string {
	return "search packages on packagist.org: " + e.reason
}

// Unwrap returns the error of the request or of its answer.
func (e *searchError) Unwrap() error {
	return e.err
}

// inUseError reports a composer.phar that a file already downloaded and
// checked could not replace, which on Windows is a Composer that runs. The
// file at path is as it was.
type inUseError struct {
	path string
	err  error
}

// Error names composer.phar and the cause.
func (e *inUseError) Error() string {
	return fmt.Sprintf("replace %s: %v", e.path, e.err)
}

// Unwrap returns the error of the rename.
func (e *inUseError) Unwrap() error {
	return e.err
}

// releasesError reports a release list or a checksum that breaks the rules
// of the release list: what getcomposer.org sent is not what phpv reads.
type releasesError struct {
	url    string
	reason string
}

// Error names the URL and what is wrong with it.
func (e *releasesError) Error() string {
	return fmt.Sprintf("%s breaks the rules of the release list: %s", e.url, e.reason)
}

// globalAction is what a run of composer global does.
type globalAction int

const (
	updateAction globalAction = iota
	addAction
	removeAction
	outdatedAction
)

// GlobalError reports a run of composer global that did not do its work: the
// package it was about, the command that a user types to see all of it, and
// why, in the words of Composer.
type GlobalError struct {
	action  globalAction
	pkg     string
	command string
	reason  []string
}

// Error names the command and the reason.
func (e *GlobalError) Error() string {
	return e.command + ": " + strings.Join(e.reason, "; ")
}

// userError returns what the user reads of e, whose message says what
// Composer could not do.
func (e *GlobalError) userError() console.UserError {
	reason := strings.Join(e.reason, "; ")
	user := userError("composer_global_failed", []any{e.pkg, reason}, e.command)

	switch e.action {
	case updateAction:
		user.MessageKey = "composer.composer_global_failed_update"
	case addAction:
		user.MessageKey = "composer.composer_global_failed_add"
	case removeAction:
		user.MessageKey = "composer.composer_global_failed_remove"
	case outdatedAction:
		user.MessageKey, user.MessageArgs = "composer.composer_global_failed_outdated", []any{reason}
	}

	return user
}

// ProjectMissingError reports a folder with neither composer.json nor
// composer.lock, which names the extensions of a project. It is exported so
// that a caller can tell a folder that is no project from one that cannot be
// read.
type ProjectMissingError struct {
	dir string
}

// Error names the folder.
func (e *ProjectMissingError) Error() string {
	return fmt.Sprintf("%s holds neither composer.json nor composer.lock", e.dir)
}

// projectInvalidError reports a file of a project that is not valid JSON:
// file is its name, composer.json or composer.lock, and err what the
// decoder said.
type projectInvalidError struct {
	file string
	err  error
}

// Error names the file and the cause.
func (e *projectInvalidError) Error() string {
	return fmt.Sprintf("%s is not valid JSON: %v", e.file, e.err)
}

// Unwrap returns the error of the decoder.
func (e *projectInvalidError) Unwrap() error {
	return e.err
}

// installedError reports an installed.json of the global folder that is not
// the one that Composer 2 writes.
type installedError struct {
	path string
	err  error
}

// Error names the file and the cause.
func (e *installedError) Error() string {
	return fmt.Sprintf("%s is not the installed.json of Composer 2: %v", e.path, e.err)
}

// Unwrap returns what is wrong with the file.
func (e *installedError) Unwrap() error {
	return e.err
}

// runningError reports a Composer that phpv uninstall could not set aside,
// because Composer, or a command of a global package, runs: Windows refused
// the rename, and Composer stays as it was.
type runningError struct {
	err error
}

// Error names the cause.
func (e *runningError) Error() string {
	return fmt.Sprintf("Composer is running: %v", e.err)
}

// Unwrap returns the error of the refused rename.
func (e *runningError) Unwrap() error {
	return e.err
}

// launcherInUseError reports a bin\composer.exe that Windows refused to
// replace, because a Composer runs from it, with the error of the rename.
type launcherInUseError struct {
	path string
	err  error
}

// Error names the file and the cause.
func (e *launcherInUseError) Error() string {
	return fmt.Sprintf("replace %s: %v", e.path, e.err)
}

// Unwrap returns the error of the rename.
func (e *launcherInUseError) Unwrap() error {
	return e.err
}

// IsLauncherInUse reports whether err, or an error it wraps, is a launcher
// that Windows refused to replace because a Composer runs from it, which
// the next command of phpv copies again.
func IsLauncherInUse(err error) bool {
	_, ok := errors.AsType[*launcherInUseError](err)

	return ok
}

// ErrorTable maps the errors of composer to the code, the message and the
// hint that the user reads. It leaves out the errors of the phpv folder
// and of a download whose sum does not match, which versions.ErrorTable
// maps and reads right for Composer too, and comes after it, so a
// download that fails on a sum reads as that first.
func ErrorTable() console.Table {
	return console.Table{
		console.Sentinel(ErrNotInstalled, userError("composer_not_installed", nil)),
		console.Sentinel(ErrNoActiveVersion, userError("no_active_version", nil)),
		console.Typed(func(e *phpFailedError) console.UserError {
			return userError("php_failed", []any{e.exe})
		}),
		console.Typed(func(e *releasesError) console.UserError {
			return userError("composer_releases_invalid", []any{e.url})
		}),
		console.Typed(func(e *searchError) console.UserError {
			return userError("packages_search_failed", []any{e.reason})
		}),
		console.Typed(func(e *inUseError) console.UserError {
			return userError("composer_in_use", []any{e.path})
		}),
		console.Typed(func(e *downloadError) console.UserError {
			return userError("download_failed", []any{e.url})
		}),
		console.Typed(func(*ProjectMissingError) console.UserError {
			return userError("composer_json_missing", nil)
		}),
		console.Typed(func(e *projectInvalidError) console.UserError {
			return userError("composer_json_invalid", []any{e.file})
		}),
		console.Typed(func(e *launcherInUseError) console.UserError {
			return userError("launcher_in_use", []any{e.path})
		}),
		console.Typed(func(*runningError) console.UserError {
			return userError("composer_running", nil)
		}),
		console.Typed(func(e *installedError) console.UserError {
			return userError("composer_installed_invalid", []any{e.path})
		}),
		console.Typed((*GlobalError).userError),
	}
}

// userError returns the user error of code, whose message and hint are
// the texts composer.<code> and composer.<code>_hint, formatted with
// messageArgs and hintArgs.
func userError(code string, messageArgs []any, hintArgs ...any) console.UserError {
	return console.UserError{
		Code: code, MessageKey: "composer." + code, MessageArgs: messageArgs,
		HintKey: "composer." + code + "_hint", HintArgs: hintArgs,
	}
}
