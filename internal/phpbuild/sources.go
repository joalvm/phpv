package phpbuild

import (
	"fmt"
	"strings"
)

// ReleasesJSONURL is the copy of releases/releases.json that www.php.net
// serves through another pull zone of the CDN: the index phpv reads when
// the listings of downloads.php.net fail.
const ReleasesJSONURL = "https://www.php.net/backend/win-releases.json"

// BranchesURL is the document where the PHP project says, for each minor
// version, whether it is supported: the one phpv list --remote reads.
const BranchesURL = "https://www.php.net/releases/branches.php"

// Mirror is a host outside the PHP project that keeps copies of the
// builds under their own names. phpv downloads from it only a build whose
// SHA-256 it read from the PHP project.
type Mirror struct {
	// BaseURL is the folder the copies hang from.
	BaseURL string

	// PerMinor puts each copy in a folder of its minor version, named
	// php<major>.<minor>, as the releases of php-builder-windows on GitHub
	// do.
	PerMinor bool
}

// Sources says where the index and the builds come from.
type Sources struct {
	// Downloads is the base URL of the builds, the folder that holds
	// releases/, like DownloadsURL.
	Downloads string

	// ReleasesJSON is the URL of the index phpv reads when the listings
	// under Downloads fail, like ReleasesJSONURL. Empty means none.
	ReleasesJSON string

	// Branches is the URL of the document that says which minor versions
	// the PHP project supports, like BranchesURL. It has no mirror.
	Branches string

	// Mirrors are tried in order after the official URLs of a build.
	Mirrors []Mirror
}

// DefaultSources returns the sources of the release: downloads.php.net,
// the index and the support document of www.php.net, and the copies of
// php-builder-windows on GitHub and on Cloudsmith.
func DefaultSources() Sources {
	return Sources{
		Downloads:    DownloadsURL,
		ReleasesJSON: ReleasesJSONURL,
		Branches:     BranchesURL,
		Mirrors: []Mirror{
			{BaseURL: "https://github.com/shivammathur/php-builder-windows/releases/download/", PerMinor: true},
			{BaseURL: "https://dl.cloudsmith.io/public/shivammathur/php-builder-windows/raw/files/"},
		},
	}
}

// SourceURLs returns the URLs the zip of b downloads from, in the order
// phpv tries them: where the index found it, then its copy in
// releases/archives/, then each mirror, but the mirrors only when b has a
// SHA-256 from the PHP project.
func (b Build) SourceURLs(mirrors []Mirror) []string {
	urls := []string{b.URL}

	if b.ArchiveURL != "" {
		urls = append(urls, b.ArchiveURL)
	}

	if b.SHA256 == "" {
		return urls
	}

	for _, mirror := range mirrors {
		urls = append(urls, mirror.urlOf(b))
	}

	return urls
}

// urlOf returns the URL of the copy of b on m.
func (m Mirror) urlOf(b Build) string {
	base := strings.TrimSuffix(m.BaseURL, "/") + "/"
	if m.PerMinor {
		base += fmt.Sprintf("php%d.%d/", b.Version.Major, b.Version.Minor)
	}

	return base + b.File
}
