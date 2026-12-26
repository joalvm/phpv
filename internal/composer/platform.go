package composer

import (
	"context"
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/phpexec"
)

// platformCommand is what Composer is asked to list the platform.
const platformCommand = "show --platform --format=json --no-interaction --no-plugins"

// platformName matches the name of a package of the platform, in lowercase:
// the PLATFORM_PACKAGE_REGEX of Composer.
var platformName = regexp.MustCompile(`^(?:php(?:-64bit|-ipv6|-zts|-debug)?|hhvm|` +
	`(?:ext|lib)-[a-z0-9](?:[_.-]?[a-z0-9]+)*|composer(?:-(?:plugin|runtime)-api)?)$`)

// Platform is what Composer sees in the PHP of a version: the version of PHP,
// of each extension that PHP loads, of each library and of each API of
// Composer.
type Platform struct {
	// Composer is the version of Composer that answered, or "" when its list
	// does not name it.
	Composer string

	// packages holds the version of each package by its name, in lowercase.
	packages map[string]PackageVersion
}

// Version returns the version of the package name of the platform, like
// ext-gd, without case, and false when Composer does not list it.
func (p Platform) Version(name string) (PackageVersion, bool) {
	v, ok := p.packages[strings.ToLower(name)]

	return v, ok
}

// Platform asks composer.phar what it sees in the PHP of minor, with the
// php.ini of that version. Composer runs in the phpv folder, never in the one
// of a project, so no composer.json changes the answer.
//
// Without composer.phar it returns ErrNotInstalled. A PHP that does not run,
// that fails or that outlives its wait is a *phpFailedError, and an output
// with no list of the platform, a *noPlatformError.
func (s *Service) Platform(ctx context.Context, minor string) (Platform, error) {
	dir, err := s.home.VersionPath(minor)
	if err != nil {
		return Platform{}, err
	}

	phar := s.home.ComposerPharPath()

	there, err := exists(phar)
	if err != nil {
		return Platform{}, err
	}

	if !there {
		return Platform{}, ErrNotInstalled
	}

	exe := filepath.Join(dir, phpName)
	php := phpexec.NewWithEnviron(exe, s.platformEnviron).WithWait(s.phpWait)
	args := append(strings.Fields(platformCommand), "--working-dir="+s.home.Root())

	out, err := php.Script(ctx, filepath.Join(dir, "php.ini"), phar, args...)
	if err != nil {
		return Platform{}, &phpFailedError{exe: exe, err: err}
	}

	found, ok := readPlatform(out)
	if !ok {
		return Platform{}, &noPlatformError{command: platformCommand}
	}

	return found, nil
}

// platformEnviron returns the environment of the launcher without COMPOSER,
// which names a composer.json in place of the one of the folder.
func (s *Service) platformEnviron() []string {
	return slices.DeleteFunc(s.launchEnviron(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")

		return strings.EqualFold(name, "COMPOSER")
	})
}

// readPlatform returns the platform that the document in out lists, and false
// when out has no document with a package of the platform. A name that is none
// of the platform and a version that phpv cannot read are left out.
func readPlatform(out string) (Platform, bool) {
	var document struct {
		Platform []struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"platform"`
	}

	// What follows the document, like a notice of PHP at its end, is not read.
	if err := json.NewDecoder(strings.NewReader(fromDocument(out))).Decode(&document); err != nil {
		return Platform{}, false
	}

	packages := map[string]PackageVersion{}

	for _, entry := range document.Platform {
		name := strings.ToLower(entry.Name)
		if !isPrintable(entry.Name) || !platformName.MatchString(name) {
			continue
		}

		if _, repeated := packages[name]; repeated {
			continue
		}

		if v, err := ParsePackageVersion(entry.Version); err == nil {
			packages[name] = v
		}
	}

	if len(packages) == 0 {
		return Platform{}, false
	}

	return Platform{Composer: packages["composer"].String(), packages: packages}, true
}

// fromDocument returns out from its first line that starts with {, where the
// document starts: PHP may print warnings before it. It returns "" when no
// line does.
func fromDocument(out string) string {
	at := 0

	for line := range strings.Lines(out) {
		if strings.HasPrefix(line, "{") {
			return out[at:]
		}

		at += len(line)
	}

	return ""
}
