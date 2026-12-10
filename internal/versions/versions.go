// Package versions manages the versions of PHP in the phpv folder: it
// installs the builds that downloads.php.net publishes, each with a
// php.ini generated from the layers, lists the installed versions with
// their patch and the published ones, tells the active version, and
// switches it. Its use cases never print: commands.go turns their results
// and errors into what the user reads.
package versions

import (
	"cmp"

	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpini"
)

// Options holds what a Service takes from the system, so a test can
// stand in for it.
type Options struct {
	// ProductVersion reads the product version of an executable, like
	// 8.5.13 for a php.exe, as platform.ReadProductVersion does.
	ProductVersion func(path string) (string, error)

	// Client downloads the index of the PHP builds and the builds.
	Client *download.Client

	// DownloadsURL is the base URL of the PHP builds. Empty means
	// phpbuild.DownloadsURL.
	DownloadsURL string

	// SearchPath is the PATH, as the environment of phpv holds it, where
	// phpv use looks for the php.exe that a terminal runs.
	SearchPath string
}

// Service runs the use cases of the version commands in one phpv folder.
type Service struct {
	home           home.Home
	ini            *phpini.Service
	productVersion func(path string) (string, error)
	client         *download.Client
	downloadsURL   string
	searchPath     string
}

// New returns the Service of the phpv folder of h.
func New(h home.Home, opts Options) *Service {
	return &Service{
		home:           h,
		ini:            phpini.New(h),
		productVersion: opts.ProductVersion,
		client:         opts.Client,
		downloadsURL:   cmp.Or(opts.DownloadsURL, phpbuild.DownloadsURL),
		searchPath:     opts.SearchPath,
	}
}
