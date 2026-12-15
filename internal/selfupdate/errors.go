package selfupdate

import (
	"errors"
	"fmt"
)

// errIncomplete reports a Service that lacks what only the program that
// runs phpv can give it: the path of the running binary, the URL of the
// releases and the registry key of installed programs. It is a mistake of
// the program, never of the user, so no table maps it.
var errIncomplete = errors.New("self-update needs the path of the running phpv, the URL of its releases and the registry key of installed programs")

// notAReleaseError reports a running phpv whose version is no release, like
// (devel) or a pseudo-version, so it cannot tell which release is newer.
type notAReleaseError struct {
	version string
}

// Error names the version.
func (e *notAReleaseError) Error() string {
	return fmt.Sprintf("phpv %s is not a release", e.version)
}

// noReleaseBuildError reports a latest release that has no phpv.exe for the
// architecture of this machine: its checksums.txt lists no zip for it, or
// its zip holds no phpv.exe.
type noReleaseBuildError struct {
	arch string
}

// Error names the architecture.
func (e *noReleaseBuildError) Error() string {
	return "the latest release has no " + executableName + " for " + e.arch
}

// inUseError reports a phpv.exe.old that an earlier update left and that
// cannot be deleted, because a phpv started before that update still runs
// from it.
type inUseError struct {
	path string
	err  error
}

// Error names the file and the cause.
func (e *inUseError) Error() string {
	return fmt.Sprintf("delete %s: %v", e.path, e.err)
}

// Unwrap returns the error of the removal.
func (e *inUseError) Unwrap() error {
	return e.err
}

// downloadError reports what phpv could not download from the releases, the
// checksums or the zip, with the error of the download.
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

// folderNotWritableError reports a folder beside the running phpv.exe where
// phpv cannot create a file, as a folder that needs administrator rights
// refuses it: the update has nowhere to write its zip and its new phpv.exe.
type folderNotWritableError struct {
	folder string
	err    error
}

// Error names the folder and the cause.
func (e *folderNotWritableError) Error() string {
	return fmt.Sprintf("create a file in %s: %v", e.folder, e.err)
}

// Unwrap returns the error of the file that could not be created.
func (e *folderNotWritableError) Unwrap() error {
	return e.err
}
