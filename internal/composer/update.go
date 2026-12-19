package composer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/joalvm/phpv/internal/phpexec"
)

// versionPrefix starts the line of composer --version that holds the
// version: Composer prints "Composer version <version> <date>".
const versionPrefix = "Composer version "

// UpdateResult is what the update of composer.phar did, and what phpv update
// prints from it as the line of Composer.
type UpdateResult struct {
	// From is the version that composer.phar was, like 2.10.1, or "" when
	// phpv could not read it. When the checksum shows that composer.phar
	// is the target, From is the target's version.
	From string `json:"from"`

	// To is the version of the target: the release that composer.phar is,
	// or would be, after the update. It is not the installed version when
	// that is newer, like a release candidate of the next version.
	To string `json:"to"`

	// Updated reports that the update replaced composer.phar.
	Updated bool `json:"updated"`

	// Path is the path of composer.phar.
	Path string `json:"path"`

	// Size is how many bytes the download of the new composer.phar had, and
	// Took how long it took, which the command prints. Both are zero when
	// nothing was downloaded, and neither is part of the document.
	Size int64         `json:"-"`
	Took time.Duration `json:"-"`
}

// Update replaces composer.phar with the target release when the
// installed version is older, as phpv update says, with the lock
// of the phpv folder held all along, after it cleans what earlier runs
// left. Update calls downloading with the URL of the file before it
// downloads it, and stops on its error. A missing composer.phar is
// ErrNotInstalled. With a launcher (WithLauncher), it copies it when
// bin\composer.exe is missing, whether the update replaced composer.phar or
// found it up to date; a copy that fails is the error of Update, and
// composer.phar stays as the update left it.
func (s *Service) Update(ctx context.Context, downloading func(url string) error) (result UpdateResult, err error) {
	lock, err := s.home.Lock(ctx)
	if err != nil {
		return UpdateResult{}, err
	}

	defer func() { err = errors.Join(err, lock.Release()) }()

	result, err = s.update(ctx, downloading)
	if err != nil {
		return UpdateResult{}, err
	}

	if err := s.copyMissingLauncher(); err != nil {
		return UpdateResult{}, err
	}

	return result, nil
}

// update is Update with the lock held.
func (s *Service) update(ctx context.Context, downloading func(url string) error) (UpdateResult, error) {
	if _, err := s.home.Clean(); err != nil {
		return UpdateResult{}, err
	}

	path := s.home.ComposerPharPath()

	there, err := exists(path)
	if err != nil {
		return UpdateResult{}, err
	}

	if !there {
		return UpdateResult{}, ErrNotInstalled
	}

	installed, err := s.installed(ctx)
	if err != nil {
		return UpdateResult{}, err
	}

	found, err := s.releases(ctx)
	if err != nil {
		return UpdateResult{}, err
	}

	target := choose(found, installed)
	result := UpdateResult{To: target.version.String(), Path: path}

	if installed.known() {
		result.From = installed.String()

		if installed.compare(target.version) >= 0 {
			return result, nil
		}
	}

	return s.replace(ctx, result, target, downloading)
}

// installed asks Composer for its version: it runs the active PHP, with
// the php.ini beside it, on composer.phar --version --no-ansi, as the
// launcher runs it. The version is unknown, the zero version, when no PHP
// is active, when PHP or Composer fails, or when what Composer prints
// holds no version. Only a context that ends and a PHP that outlives its
// wait are errors: a PHP that a debugger holds is no sign of an old
// Composer, and the command stops, not guesses.
func (s *Service) installed(ctx context.Context) (version, error) {
	php := phpexec.New(s.activePHP()).WithWait(s.phpWait)

	out, err := php.Script(ctx, filepath.Join(s.home.CurrentPath(), "php.ini"), s.home.ComposerPharPath(), "--version", "--no-ansi")
	if err != nil {
		if timeout, ok := errors.AsType[*phpexec.TimeoutError](err); ok {
			return version{}, timeout
		}

		if ctxErr := ctx.Err(); ctxErr != nil {
			return version{}, fmt.Errorf("read the version of composer.phar: %w", ctxErr)
		}

		return version{}, nil
	}

	return versionIn(out), nil
}

// versionIn returns the version that the first line "Composer version
// <version> <date>" of out holds, and the unknown version when out has no
// such line or the version is none.
func versionIn(out string) version {
	for line := range strings.Lines(out) {
		rest, found := strings.CutPrefix(strings.TrimSpace(line), versionPrefix)
		if !found {
			continue
		}

		text, _, _ := strings.Cut(rest, " ")

		v, _ := parseVersion(text)

		return v
	}

	return version{}
}

// choose returns the release that an update goes to: the highest one with
// the major and minor numbers of the installed version, so a user who
// chose the LTS line stays on it. When the version is unknown, or stable
// has no release of its line, the highest release of all.
func choose(found []release, installed version) release {
	if installed.known() {
		line := slices.DeleteFunc(slices.Clone(found), func(r release) bool {
			return !r.version.sameLine(installed)
		})

		if len(line) > 0 {
			return highest(line)
		}
	}

	return highest(found)
}

// replace downloads the target over composer.phar, unless composer.phar is
// the target already. A composer.phar of a known version, which is older
// than the target, cannot be the target's file, so only one of an unknown
// version, with no From in result, has its SHA-256 compared with the
// checksum of the target, which finds the file the target is, or a
// damaged one to replace.
func (s *Service) replace(ctx context.Context, result UpdateResult, target release, downloading func(url string) error) (UpdateResult, error) {
	sum, err := s.checksum(ctx, target)
	if err != nil {
		return UpdateResult{}, err
	}

	if result.From == "" {
		same, err := hasSum(result.Path, sum)
		if err != nil {
			return UpdateResult{}, err
		}

		if same {
			result.From = result.To

			return result, nil
		}
	}

	got, err := s.store(ctx, target, sum, downloading)
	if err != nil {
		return UpdateResult{}, err
	}

	result.Updated, result.Size, result.Took = true, got.size, got.took

	return result, nil
}

// hasSum reports whether the SHA-256 of the file at path is sum, in
// lowercase hexadecimal.
func hasSum(path, sum string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, fmt.Errorf("read %s to compare it with its checksum: %w", path, err)
	}

	digest := sha256.Sum256(data)

	return hex.EncodeToString(digest[:]) == sum, nil
}
