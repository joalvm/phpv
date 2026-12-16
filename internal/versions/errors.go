package versions

import (
	"errors"
	"fmt"
)

// errNoActiveVersion reports that current points at no installed version:
// it is missing, it is no link, or its target is no installed version.
var errNoActiveVersion = errors.New("no version is active")

// errNoVersions reports that phpv update has no installed version to
// update.
var errNoVersions = errors.New("no version is installed")

// errFlagNeedsRemote reports phpv list --all without --remote: --all widens
// what --remote lists, and the list of installed versions has nothing to
// widen.
var errFlagNeedsRemote = errors.New("--all needs --remote")

// activeVersionError reports a version that phpv uninstall cannot remove
// because current points at it.
type activeVersionError struct {
	minor string
}

// Error names the version.
func (e *activeVersionError) Error() string {
	return "PHP " + e.minor + " is the active version"
}

// notInstalledError reports a minor version that has no folder in
// versions.
type notInstalledError struct {
	minor string

	// removing reports that the command was to uninstall it, so installing it
	// is no way out.
	removing bool
}

// Error names the version.
func (e *notInstalledError) Error() string {
	return "PHP " + e.minor + " is not installed"
}

// notPublishedError reports a minor version that downloads.php.net publishes
// no build of, with the versions that it does publish.
type notPublishedError struct {
	minor string

	// published are the versions that the user can choose, newest first: the
	// ones that PHP supports, or every one when phpv cannot tell them apart.
	published []string

	// ended is how many more are published and have no support.
	ended int

	err error
}

// Error names the version.
func (e *notPublishedError) Error() string { return e.err.Error() }

// Unwrap returns the error of the index.
func (e *notPublishedError) Unwrap() error { return e.err }

// downloadError reports what phpv could not download, the index of the
// PHP builds or a build, with the error of the download.
type downloadError struct {
	url string
	err error
}

// Error names the URL and the cause.
func (e *downloadError) Error() string {
	return fmt.Sprintf("download %s: %v", e.url, e.err)
}

// Unwrap returns the error of the download.
func (e *downloadError) Unwrap() error {
	return e.err
}

// unsafeEntryError reports an entry of the zip of a build that phpv does
// not extract: a name that leaves the staging folder, like ../php.exe, or
// an entry that is neither a file nor a folder, like a link.
type unsafeEntryError struct {
	zip  string
	name string
}

// Error names the zip and the entry.
func (e *unsafeEntryError) Error() string {
	return fmt.Sprintf("the zip %s holds %q, which leaves its folder or is no file", e.zip, e.name)
}

// buildTooLargeError reports a zip of a build that unpacks to more bytes
// than the bound of the Service, Options.MaxBuildSize. No real build is so
// large: it is a file that is not a build, or a zip made to fill the disk.
type buildTooLargeError struct {
	zip   string
	bound int64
}

// Error names the zip and the bound.
func (e *buildTooLargeError) Error() string {
	return fmt.Sprintf("the zip %s unpacks to more than %d bytes", e.zip, e.bound)
}

// vcRuntimeError reports a build whose php.exe needs a VC++ runtime that
// Windows lacks, still after the offer to install it, so phpv stops before
// PHP starts.
type vcRuntimeError struct {
	vc vcRuntimeResult
}

// Error names the version and the runtime it needs.
func (e *vcRuntimeError) Error() string {
	if e.vc.Installed == "" {
		return "PHP " + e.vc.minor + " needs the VC++ runtime " + e.vc.Needed + " and Windows has none"
	}

	return "PHP " + e.vc.minor + " needs the VC++ runtime " + e.vc.Needed + " and Windows has " + e.vc.Installed
}
