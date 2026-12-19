package composer

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"github.com/joalvm/phpv/internal/download"
)

// InstallResult is the document of phpv composer install, and what the
// command prints from it.
type InstallResult struct {
	// Version is the release that the command installed, like 2.11.4. It
	// is empty when composer.phar was there already: phpv runs no PHP to
	// read the version of a file it did not write.
	Version string `json:"version"`

	// Path is the path of composer.phar.
	Path string `json:"path"`

	// AlreadyInstalled reports that composer.phar was there, so the
	// command downloaded nothing.
	AlreadyInstalled bool `json:"already_installed"`

	// Size is how many bytes the download of composer.phar had, and Took how
	// long it took, which the command prints. Both are zero when nothing was
	// downloaded, and neither is part of the document.
	Size int64         `json:"-"`
	Took time.Duration `json:"-"`
}

// Install installs the highest stable release of Composer as
// composer.phar, as phpv composer install says, with the lock of the
// phpv folder held all along, after it cleans what earlier runs left. A
// composer.phar that is there already is kept, and nothing is downloaded.
// Install calls downloading with the URL of the file before it downloads
// it, and stops on its error. With a launcher (WithLauncher), it copies it
// when bin\composer.exe is missing, after composer.phar is in place or when
// it was; a copy that fails is the error of Install, and composer.phar stays,
// so the next Install finds it and copies again.
func (s *Service) Install(ctx context.Context, downloading func(url string) error) (result InstallResult, err error) {
	lock, err := s.home.Lock(ctx)
	if err != nil {
		return InstallResult{}, err
	}

	defer func() { err = errors.Join(err, lock.Release()) }()

	result, err = s.install(ctx, downloading)
	if err != nil {
		return InstallResult{}, err
	}

	if err := s.copyMissingLauncher(); err != nil {
		return InstallResult{}, err
	}

	return result, nil
}

// install is Install with the lock held, up to the copy of the launcher.
func (s *Service) install(ctx context.Context, downloading func(url string) error) (InstallResult, error) {
	if _, err := s.home.Clean(); err != nil {
		return InstallResult{}, err
	}

	path := s.home.ComposerPharPath()

	there, err := exists(path)
	if err != nil {
		return InstallResult{}, err
	}

	if there {
		return InstallResult{Path: path, AlreadyInstalled: true}, nil
	}

	latest, err := s.latest(ctx)
	if err != nil {
		return InstallResult{}, err
	}

	got, err := s.put(ctx, latest, downloading)
	if err != nil {
		return InstallResult{}, err
	}

	return InstallResult{Version: latest.version.String(), Path: path, Size: got.size, Took: got.took}, nil
}

// stored is what the download of composer.phar came to: its size in bytes
// and how long it took.
type stored struct {
	size int64
	took time.Duration
}

// put downloads the file of r into composer.phar, which a rename puts in
// its place once the SHA-256 of the file is the one that its .sha256sum
// file says. It creates the composer folder when it is missing, and
// leaves composer.phar as it was on any failure. The caller holds the
// lock.
func (s *Service) put(ctx context.Context, r release, downloading func(url string) error) (stored, error) {
	sum, err := s.checksum(ctx, r)
	if err != nil {
		return stored{}, err
	}

	return s.store(ctx, r, sum, downloading)
}

// store is put for a caller that read the checksum of r already: sum is
// the SHA-256 that the downloaded file must have.
func (s *Service) store(ctx context.Context, r release, sum string, downloading func(url string) error) (stored, error) {
	url := s.baseURL + r.path

	if err := downloading(url); err != nil {
		return stored{}, err
	}

	if err := os.MkdirAll(s.home.ComposerDir(), 0o750); err != nil {
		return stored{}, fmt.Errorf("create the composer folder %s: %w", s.home.ComposerDir(), err)
	}

	started := s.now()

	if err := s.client.File(ctx, url, s.home.ComposerPharPath(), sum); err != nil {
		return stored{}, storeError(url, s.home.ComposerPharPath(), err)
	}

	info, err := os.Stat(s.home.ComposerPharPath())
	if err != nil {
		return stored{}, fmt.Errorf("look at %s: %w", s.home.ComposerPharPath(), err)
	}

	return stored{size: info.Size(), took: s.now().Sub(started)}, nil
}

// storeError says why the file at url did not become composer.phar: it
// was downloaded and checked and could not take its place, so a Composer
// that runs may hold composer.phar, or it was not downloaded.
func storeError(url, path string, err error) error {
	if replace, ok := errors.AsType[*download.ReplaceError](err); ok {
		return &inUseError{path: path, err: replace.Err}
	}

	return &downloadError{url: url, err: err}
}

// exists reports whether something is at path.
func exists(path string) (bool, error) {
	_, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("look for %s: %w", path, err)
	}

	return true, nil
}
