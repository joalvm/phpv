package composer

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
)

// sumPattern matches a SHA-256 sum: 64 hexadecimal digits.
var sumPattern = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

// release is a valid entry of the stable array of the release list.
type release struct {
	// version is the version of the release, without suffix.
	version version

	// path is where its file sits under the base URL, with its first
	// slash, like /download/2.11.4/composer.phar.
	path string
}

// parseRelease returns the release that an entry of the stable array
// holds, and false for an entry that breaks the rules of the release list:
// one that is no object, or whose version is no version without suffix, or
// whose path does not start with a slash.
func parseRelease(raw json.RawMessage) (release, bool) {
	var entry struct {
		Version string `json:"version"`
		Path    string `json:"path"`
	}

	if err := json.Unmarshal(raw, &entry); err != nil {
		return release{}, false
	}

	v, ok := parseVersion(entry.Version)
	if !ok || v.suffix != "" || !strings.HasPrefix(entry.Path, "/") {
		return release{}, false
	}

	return release{version: v, path: entry.Path}, true
}

// releases returns the valid entries of the stable array of the release
// list, in the order the list gives them. The other arrays of the list
// are left out. A list with no valid entry is a *releasesError.
func (s *Service) releases(ctx context.Context) ([]release, error) {
	url := s.baseURL + "/versions"

	text, err := s.client.Text(ctx, url)
	if err != nil {
		return nil, &downloadError{url: url, err: err}
	}

	var list struct {
		Stable []json.RawMessage `json:"stable"`
	}

	if err := json.Unmarshal([]byte(text), &list); err != nil {
		return nil, &releasesError{url: url, reason: "it is no JSON object with a stable array: " + err.Error()}
	}

	var found []release

	for _, raw := range list.Stable {
		if r, ok := parseRelease(raw); ok {
			found = append(found, r)
		}
	}

	if len(found) == 0 {
		return nil, &releasesError{url: url, reason: "its stable array holds no release with a version and a path"}
	}

	return found, nil
}

// latest returns the release of the highest version of the stable array,
// whatever its place there.
func (s *Service) latest(ctx context.Context) (release, error) {
	found, err := s.releases(ctx)
	if err != nil {
		return release{}, err
	}

	return highest(found), nil
}

// highest returns the release of the highest version of found, which
// holds at least one release.
func highest(found []release) release {
	best := found[0]

	for _, r := range found[1:] {
		if r.version.compare(best.version) > 0 {
			best = r
		}
	}

	return best
}

// checksum returns the SHA-256 sum of the file of r, in lowercase, from
// the .sha256sum file beside it, whose first field must be the sum.
func (s *Service) checksum(ctx context.Context, r release) (string, error) {
	url := s.baseURL + r.path + ".sha256sum"

	text, err := s.client.Text(ctx, url)
	if err != nil {
		return "", &downloadError{url: url, err: err}
	}

	fields := strings.Fields(text)
	if len(fields) == 0 || !sumPattern.MatchString(fields[0]) {
		return "", &releasesError{url: url, reason: "its first field is no SHA-256 sum"}
	}

	return strings.ToLower(fields[0]), nil
}
