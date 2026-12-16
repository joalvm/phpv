// Package phpbuild reads the builds of PHP for Windows that
// downloads.php.net publishes: the latest patch of each minor version,
// where its zip downloads from, and the checksum the zip must match.
package phpbuild

import (
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	// namePattern finds the file names of a listing, whatever markup
	// holds them: phpv reads the names, never the layout of the page.
	namePattern = regexp.MustCompile(`[\w.-]+`)

	// buildPattern matches the whole name of a build phpv installs: NTS,
	// x64, and a compiler of vc or vs and its number, in any case:
	// archives/ writes VC14 and VC15 for PHP 7.0 to 7.3. Debug packs,
	// developer packs, thread-safe, 32-bit and republished builds have
	// other names.
	buildPattern = regexp.MustCompile(`^php-(\d+\.\d+\.\d+)-nts-Win32-((?i:v[cs])(\d+))-x64\.zip$`)

	// sumPattern matches a line of sha256sum.txt: a SHA-256, and the name
	// of its file marked as binary.
	sumPattern = regexp.MustCompile(`^([0-9a-fA-F]{64}) \*(\S+)$`)

	minorPattern = regexp.MustCompile(`^\d+\.\d+$`)
)

// sumsFile is the file of releases/ with the SHA-256 of each of its builds.
const sumsFile = "sha256sum.txt"

// oldestCompiler is the number of the oldest compiler phpv installs the
// builds of, vc14. PHP 5.5 and 5.6, built with VC11, need the VC++ 2012
// runtime, which phpv does not check.
const oldestCompiler = 14

// Build is a zip of PHP for Windows, NTS and x64, as downloads.php.net
// publishes it.
type Build struct {
	Version Version

	// Compiler is the Visual C++ compiler the build comes from, like vs17,
	// in lowercase whatever the case of the file name.
	Compiler string

	// File is the name of the zip, like php-8.5.13-nts-Win32-vs17-x64.zip.
	File string

	// URL is where the index found the zip.
	URL string

	// ArchiveURL is the URL of the same zip in releases/archives/, where a
	// patch moves when the next one comes out. It is empty for a build the
	// index found in archives/ already.
	ArchiveURL string

	// SHA256 is the sum that the PHP project publishes for the zip, in
	// hexadecimal: its line of sha256sum.txt, or its value in
	// releases.json. It is empty when the zip has none, as a build of
	// archives/ until Checksum reads its SPDX document.
	SHA256 string
}

// Index holds the latest build of each minor version. Its zero value is
// an index with no build.
type Index struct {
	latest []Build
}

// NoBuildError reports a minor version with no build in the index.
type NoBuildError struct {
	Minor string

	// Published are the minor versions the index has a build of, each once,
	// oldest first and sorted as numbers: 8.10 comes after 8.9. It is empty
	// for an index with no build.
	Published []string
}

// Error names the minor version.
func (e *NoBuildError) Error() string {
	return "no build of PHP " + e.Minor
}

// candidate is a build with the number of its compiler, which decides
// between two builds of one patch.
type candidate struct {
	build    Build
	compiler int
}

// Parse reads the releases/ and releases/archives/ listings of
// downloads.php.net, and its releases/sha256sum.txt, into an index.
// baseURL is the absolute URL of the folder that holds releases/.
//
// A patch listed in releases/ comes from there, with the sum of its line;
// archives/ adds only the patches that releases/ lacks. Of two builds of
// one patch, the higher compiler wins.
func Parse(releases, archives, sums, baseURL string) (Index, error) {
	base, err := parseBase(baseURL)
	if err != nil {
		return Index{}, err
	}

	return parse(releases, archives, sums, base)
}

// parseBase reads the base URL of the builds, which must be absolute: the
// URL of every build hangs from it.
func parseBase(baseURL string) (*url.URL, error) {
	base, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("parse the base URL of the builds: %w", err)
	}

	if !base.IsAbs() || base.Host == "" {
		return nil, fmt.Errorf("parse the base URL of the builds: %q is not an absolute URL", baseURL)
	}

	return base, nil
}

// parse reads the index once Parse or Fetch has read its base URL.
func parse(releases, archives, sums string, base *url.URL) (Index, error) {
	checksums, err := parseSums(sums)
	if err != nil {
		return Index{}, err
	}

	archive := base.JoinPath("releases", "archives")
	patches := listed(releases, base.JoinPath("releases"), archive, checksums)

	for version, older := range listed(archives, archive, nil, nil) {
		if _, found := patches[version]; !found {
			patches[version] = older
		}
	}

	return Index{latest: latestOfEachMinor(patches)}, nil
}

// Latest returns the latest build of each minor version, oldest first.
func (i Index) Latest() []Build {
	return slices.Clone(i.latest)
}

// Find returns the latest build of minor, a minor version like 8.5. A
// minor version with no build is a *NoBuildError.
func (i Index) Find(minor string) (Build, error) {
	if !minorPattern.MatchString(minor) {
		return Build{}, fmt.Errorf("find a build of %q: want a minor version like 8.5", minor)
	}

	for _, build := range i.latest {
		if fmt.Sprintf("%d.%d", build.Version.Major, build.Version.Minor) == minor {
			return build, nil
		}
	}

	return Build{}, &NoBuildError{Minor: minor, Published: i.minors()}
}

// minors returns the minor version of each build of the index, oldest first.
func (i Index) minors() []string {
	names := make([]string, 0, len(i.latest))

	for _, build := range i.latest {
		names = append(names, fmt.Sprintf("%d.%d", build.Version.Major, build.Version.Minor))
	}

	return names
}

// parseSums reads sha256sum.txt into the sum of each file it names. A
// line that is neither blank nor a sum is an error: a checksum file that
// phpv cannot read stops it, and never turns the checks off.
func parseSums(text string) (map[string]string, error) {
	sums := map[string]string{}

	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		parts := sumPattern.FindStringSubmatch(line)
		if parts == nil {
			return nil, fmt.Errorf("read sha256sum.txt: line %d is not a SHA-256 and a file name", i+1)
		}

		sums[parts[2]] = parts[1]
	}

	return sums, nil
}

// listed returns the build of each patch that listing names, as a file of
// folder, with its sum from sums. A non-nil archive is the folder where
// the same file goes once a newer patch comes out.
func listed(listing string, folder, archive *url.URL, sums map[string]string) map[Version]candidate {
	found := map[Version]candidate{}

	for _, name := range namePattern.FindAllString(listing, -1) {
		next, ok := parseBuild(name)
		if !ok {
			continue
		}

		if kept, seen := found[next.build.Version]; seen && kept.compiler >= next.compiler {
			continue
		}

		next.build.URL = folder.JoinPath(name).String()
		if archive != nil {
			next.build.ArchiveURL = archive.JoinPath(name).String()
		}

		next.build.SHA256 = sums[name]
		found[next.build.Version] = next
	}

	return found
}

// parseBuild reads the version and the compiler of a build from its file
// name, and reports whether name is a build phpv installs. A number too
// large for an int names no build phpv can compare, and a compiler older
// than vc14 no build phpv installs.
func parseBuild(name string) (candidate, bool) {
	parts := buildPattern.FindStringSubmatch(name)
	if parts == nil {
		return candidate{}, false
	}

	version, err := ParseVersion(parts[1])
	if err != nil {
		return candidate{}, false
	}

	compiler, err := strconv.Atoi(parts[3])
	if err != nil || compiler < oldestCompiler {
		return candidate{}, false
	}

	return candidate{build: Build{Version: version, Compiler: strings.ToLower(parts[2]), File: name}, compiler: compiler}, true
}

// latestOfEachMinor keeps the highest patch of each minor version, sorted
// by version.
func latestOfEachMinor(patches map[Version]candidate) []Build {
	latest := map[Version]Build{}

	for version, patch := range patches {
		minor := Version{Major: version.Major, Minor: version.Minor}
		if kept, seen := latest[minor]; seen && kept.Version.Compare(version) > 0 {
			continue
		}

		latest[minor] = patch.build
	}

	return slices.SortedFunc(maps.Values(latest), func(a, b Build) int {
		return a.Version.Compare(b.Version)
	})
}
