package composer

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// versionPattern matches a version without suffix: three numbers joined
// by dots, like 2.11.4, and nothing else. A suffix, a prefix like v, a
// missing number and a commit hash are not a version.
var versionPattern = regexp.MustCompile(`^([0-9]+)\.([0-9]+)\.([0-9]+)$`)

// sumPattern matches a SHA-256 sum: 64 hexadecimal digits.
var sumPattern = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

// release is a valid entry of the stable array of the release list.
type release struct {
	// version is the version of the release, like 2.11.4.
	version string

	// path is where its file sits under the base URL, with its first
	// slash, like /download/2.11.4/composer.phar.
	path string
}

// versionNumbers returns the three numbers of a version without suffix,
// and false for anything else, a number too big for an int included.
func versionNumbers(version string) ([3]int, bool) {
	match := versionPattern.FindStringSubmatch(version)
	if match == nil {
		return [3]int{}, false
	}

	var numbers [3]int

	for i := range numbers {
		n, err := strconv.Atoi(match[i+1])
		if err != nil {
			return [3]int{}, false
		}

		numbers[i] = n
	}

	return numbers, true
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

	if _, ok := versionNumbers(entry.Version); !ok || !strings.HasPrefix(entry.Path, "/") {
		return release{}, false
	}

	return release{version: entry.Version, path: entry.Path}, true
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

	best := found[0]

	for _, r := range found[1:] {
		if newer(r.version, best.version) {
			best = r
		}
	}

	return best, nil
}

// newer reports whether version a is higher than version b. Both are
// versions without suffix, as releases leaves nothing else.
func newer(a, b string) bool {
	left, _ := versionNumbers(a)
	right, _ := versionNumbers(b)

	for i := range left {
		if left[i] != right[i] {
			return left[i] > right[i]
		}
	}

	return false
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
