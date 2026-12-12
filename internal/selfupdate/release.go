package selfupdate

import (
	"context"
	"regexp"
	"runtime"
	"strings"

	"github.com/joalvm/phpv/internal/buildinfo"
)

// release is the zip of the latest release for one architecture, as
// checksums.txt lists it.
type release struct {
	// version is the tag of the release, like v0.1.1.
	version string

	// zip is the file name of the zip, like phpv_0.1.1_windows_amd64.zip.
	zip string

	// sum is the SHA-256 of the zip, in lowercase hexadecimal.
	sum string
}

var (
	// sumPattern matches a SHA-256 in hexadecimal.
	sumPattern = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

	// zipPattern matches the name of the zip of a release, which GoReleaser
	// writes as phpv_<version without its v>_windows_<arch>.zip: the
	// version, then the architecture.
	zipPattern = regexp.MustCompile(`^phpv_(\d+\.\d+\.\d+)_windows_([a-z0-9]+)\.zip$`)
)

// latest reads checksums.txt of the latest release and returns its zip for
// the architecture of this machine, or a *noReleaseBuildError when the
// release lists none.
func (s *Service) latest(ctx context.Context) (release, error) {
	url := s.releasesURL + "/latest/download/checksums.txt"

	text, err := s.client.Text(ctx, url)
	if err != nil {
		return release{}, &downloadError{url: url, err: err}
	}

	found, ok := findZip(text, runtime.GOARCH)
	if !ok {
		return release{}, &noReleaseBuildError{arch: runtime.GOARCH}
	}

	return found, nil
}

// findZip returns the zip for arch that text, a checksums.txt, lists. Each
// line reads <sha256>  <name>, where a binary-mode * may precede the name.
// A line that is no such zip, or whose version is no release, is skipped,
// since a version that no release rule accepts can never be newer.
func findZip(text, arch string) (release, bool) {
	for line := range strings.Lines(text) {
		fields := strings.Fields(line)
		if len(fields) != 2 || !sumPattern.MatchString(fields[0]) {
			continue
		}

		name := strings.TrimPrefix(fields[1], "*")

		match := zipPattern.FindStringSubmatch(name)
		if match == nil || match[2] != arch || !buildinfo.IsRelease("v"+match[1]) {
			continue
		}

		return release{version: "v" + match[1], zip: name, sum: strings.ToLower(fields[0])}, true
	}

	return release{}, false
}
