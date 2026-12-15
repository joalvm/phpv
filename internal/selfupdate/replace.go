package selfupdate

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/joalvm/phpv/internal/platform"
)

// executableName is the file of a release zip that holds phpv, and the name
// that phpv.exe.old and every temporary file derive from.
const executableName = "phpv.exe"

// errNoExecutable reports a zip that holds no phpv.exe at its root, or that
// is no zip at all: a release that phpv cannot update from.
var errNoExecutable = errors.New("the zip holds no " + executableName)

// oldPath returns the file that the running phpv is renamed to when its
// update puts the new one in its place: Windows does not let a running
// program be overwritten, but lets it be renamed.
func oldPath(exe string) string {
	return exe + ".old"
}

// extractExecutable writes the phpv.exe of the zip at zipPath into a new
// file at dest, with permission perm, which the program that runs next
// needs. A zip with no phpv.exe, or no zip, is errNoExecutable. It never
// removes dest: a failed write leaves the half of a file that the caller,
// who chose its name, removes.
func extractExecutable(zipPath, dest string, perm fs.FileMode) error {
	archive, err := zip.OpenReader(zipPath)
	if errors.Is(err, zip.ErrFormat) {
		return errNoExecutable
	}

	if err != nil {
		return fmt.Errorf("open %s: %w", zipPath, err)
	}

	defer func() { _ = archive.Close() }()

	index := slices.IndexFunc(archive.File, func(file *zip.File) bool { return file.Name == executableName })
	if index < 0 {
		return errNoExecutable
	}

	entry, err := archive.File[index].Open()
	if err != nil {
		return fmt.Errorf("read %s of %s: %w", executableName, zipPath, err)
	}

	defer func() { _ = entry.Close() }()

	if err := platform.CreateFile(dest, perm, entry); err != nil {
		return fmt.Errorf("write %s from %s: %w", dest, zipPath, err)
	}

	return nil
}

// install downloads the zip of rel beside the running phpv, checks it,
// takes phpv.exe out of it and puts it in place of the running one. The
// zip and the new file sit beside the executable under .tmp- names, so the
// final renames stay on one volume, and a failed run removes them.
func (s *Service) install(ctx context.Context, rel release) (err error) {
	dir := filepath.Dir(s.exe)
	zipPath := filepath.Join(dir, ".tmp-"+executableName+"-"+rand.Text()+".zip")
	freshPath := filepath.Join(dir, ".tmp-"+executableName+"-"+rand.Text())

	defer func() {
		if cleanup := removeAll(zipPath, freshPath); cleanup != nil {
			err = errors.Join(err, cleanup)
		}
	}()

	url := s.releasesURL + "/download/" + rel.version + "/" + rel.zip
	if err := s.client.File(ctx, url, zipPath, rel.sum); err != nil {
		return &downloadError{url: url, err: err}
	}

	info, err := os.Stat(s.exe)
	if err != nil {
		return fmt.Errorf("look for %s: %w", s.exe, err)
	}

	err = extractExecutable(zipPath, freshPath, info.Mode().Perm())
	if errors.Is(err, errNoExecutable) {
		return &noReleaseBuildError{arch: runtime.GOARCH}
	}

	if err != nil {
		return err
	}

	if err := checkProgram(freshPath); err != nil {
		return err
	}

	return swap(s.exe, freshPath, busyWaits())
}

// checkProgram fails unless the file at path is a program of this machine:
// a PE file of runtime.GOARCH. Anything else that a release holds under the
// name phpv.exe, like a text file or a build for another machine, is a
// release with no phpv.exe for this one, and must not take the place of the
// phpv that runs. It reads the file and never starts it.
func checkProgram(path string) error {
	arch, err := platform.ReadArchitecture(path)

	switch {
	case errors.Is(err, platform.ErrNotPE), err == nil && arch != runtime.GOARCH:
		return &noReleaseBuildError{arch: runtime.GOARCH}
	default:
		return err
	}
}

// removeAll removes each file of paths, and leaves out the ones that are
// not there.
func removeAll(paths ...string) error {
	var errs []error

	for _, path := range paths {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// checkFolder fails unless phpv can create a file in the folder of the
// running phpv.exe, where install writes the zip and the new phpv.exe, and
// removes it. It leaves no entry behind when it passes.
func (s *Service) checkFolder() error {
	dir := filepath.Dir(s.exe)

	probe, err := os.CreateTemp(dir, ".tmp-"+executableName+"-*")
	if err != nil {
		return &folderNotWritableError{folder: dir, err: err}
	}

	if err := errors.Join(probe.Close(), os.Remove(probe.Name())); err != nil {
		return &folderNotWritableError{folder: dir, err: err}
	}

	return nil
}
