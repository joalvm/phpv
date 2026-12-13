package phpbuild

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

var (
	// ntsX64Key matches the key of an NTS x64 build in releases.json,
	// like nts-vs17-x64.
	ntsX64Key = regexp.MustCompile(`^nts-v[cs]\d+-x64$`)

	sha256Pattern = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
)

// releasesEntry is the part of a build in releases.json that phpv reads.
type releasesEntry struct {
	Zip struct {
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	} `json:"zip"`
}

// parseReleasesJSON reads releases.json, or its copy on www.php.net, into
// an index whose zips hang from releases/ under base, as The release
// index, step 7, says. Each top-level key is a minor version; of its
// builds, only the NTS x64 ones count, and the higher compiler wins. A key
// that is no minor version is skipped; a build whose zip or sum phpv
// cannot read stops the index.
func parseReleasesJSON(text string, base *url.URL) (Index, error) {
	var minors map[string]map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &minors); err != nil {
		return Index{}, fmt.Errorf("read releases.json: %w", err)
	}

	folder := base.JoinPath("releases")
	archive := base.JoinPath("releases", "archives")

	var latest []Build

	for minor, builds := range minors {
		if !minorPattern.MatchString(minor) {
			continue
		}

		best, found, err := bestOfMinor(minor, builds)
		if err != nil {
			return Index{}, err
		}

		if !found {
			continue
		}

		best.build.URL = folder.JoinPath(best.build.File).String()
		best.build.ArchiveURL = archive.JoinPath(best.build.File).String()
		latest = append(latest, best.build)
	}

	slices.SortFunc(latest, func(a, b Build) int { return a.Version.Compare(b.Version) })

	return Index{latest: latest}, nil
}

// bestOfMinor returns the NTS x64 build of minor with the highest
// compiler among builds, the entries of minor in releases.json, and
// whether minor has one.
func bestOfMinor(minor string, builds map[string]json.RawMessage) (candidate, bool, error) {
	var (
		best  candidate
		found bool
	)

	for key, raw := range builds {
		if !ntsX64Key.MatchString(strings.ToLower(key)) {
			continue
		}

		next, err := releasesBuild(minor, raw)
		if err != nil {
			return candidate{}, false, err
		}

		if !found || next.compiler > best.compiler {
			best, found = next, true
		}
	}

	return best, found, nil
}

// releasesBuild reads one NTS x64 entry of minor: its zip must be a build
// phpv installs of that minor version, and its sum a SHA-256.
func releasesBuild(minor string, raw json.RawMessage) (candidate, error) {
	var entry releasesEntry
	if err := json.Unmarshal(raw, &entry); err != nil {
		return candidate{}, fmt.Errorf("read releases.json: PHP %s: %w", minor, err)
	}

	next, ok := parseBuild(entry.Zip.Path)
	if !ok || fmt.Sprintf("%d.%d", next.build.Version.Major, next.build.Version.Minor) != minor {
		return candidate{}, fmt.Errorf("read releases.json: PHP %s: %q is no build of that version", minor, entry.Zip.Path)
	}

	if !sha256Pattern.MatchString(entry.Zip.SHA256) {
		return candidate{}, fmt.Errorf("read releases.json: PHP %s: %q is not a SHA-256", minor, entry.Zip.SHA256)
	}

	next.build.SHA256 = strings.ToLower(entry.Zip.SHA256)

	return next, nil
}
