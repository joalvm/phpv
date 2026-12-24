// Package composer manages the composer.phar of the phpv folder: it
// reads the release list of getcomposer.org, installs the newest stable
// release with phpv install composer, and checks every download against
// the checksum that getcomposer.org publishes. Its use cases never print:
// the commands of the versions package turn their results and errors into
// what the user reads.
package composer

import (
	"cmp"
	"strings"
	"time"

	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
)

// DefaultURL is the base URL of getcomposer.org, which a Service takes
// when no other is given.
const DefaultURL = "https://getcomposer.org"

// Service runs the use cases of the composer commands in one phpv folder.
type Service struct {
	home    home.Home
	client  *download.Client
	baseURL string

	// packagist is the base URL of packagist.org, which the search asks.
	packagist string

	// phpWait is how long the run of PHP that reads the version of
	// composer.phar may take: zero means the default of phpexec.
	phpWait time.Duration

	// phpvExe is the phpv binary that Install and Update copy to
	// bin\composer.exe when it is missing, and phpvVersion the version that
	// they write beside it. phpvExe is empty for a Service that copies none.
	phpvExe     string
	phpvVersion string

	// now is the clock that measures a download.
	now func() time.Time
}

// New returns the Service of the phpv folder of h, which downloads
// through client from the site at baseURL. An empty baseURL is
// DefaultURL, and a final slash of baseURL is dropped, since every path of
// the release list starts with one.
func New(h home.Home, client *download.Client, baseURL string) *Service {
	return &Service{
		home:      h,
		client:    client,
		baseURL:   strings.TrimSuffix(cmp.Or(baseURL, DefaultURL), "/"),
		packagist: packagistURL,
		now:       time.Now,
	}
}

// WithPackagist returns a Service like s whose search asks the site at url,
// which a test sets to its fake server. An empty url is packagist.org, and a
// final slash of url is dropped.
func (s *Service) WithPackagist(url string) *Service {
	copied := *s
	copied.packagist = strings.TrimSuffix(cmp.Or(url, packagistURL), "/")

	return &copied
}

// WithClock returns a Service like s whose downloads are measured with now,
// which a test sets to know the time a download took. A nil now is the
// clock of the system.
func (s *Service) WithClock(now func() time.Time) *Service {
	copied := *s

	copied.now = now
	if now == nil {
		copied.now = time.Now
	}

	return &copied
}

// WithPHPWait returns a Service like s whose run of PHP, the one that asks
// composer.phar for its version, and the one of GlobalStates are stopped
// after wait. Zero means the default of each. The PHP of the launcher has no
// bound.
func (s *Service) WithPHPWait(wait time.Duration) *Service {
	copied := *s
	copied.phpWait = wait

	return &copied
}

// WithLauncher returns a Service like s whose Install and Update copy the
// phpv binary at exe to bin\composer.exe, as CopyLauncher does with
// version, when that file does not exist once composer.phar is in place, so
// composer works as soon as Composer is installed. An existing composer.exe
// stays as it is: only RefreshLauncher replaces it. An empty exe copies
// nothing, which is what a Service without this option does.
func (s *Service) WithLauncher(exe, version string) *Service {
	copied := *s
	copied.phpvExe, copied.phpvVersion = exe, version

	return &copied
}

// Present reports whether composer.phar is there, so a command that offers
// Composer when it is missing, like phpv install, can ask before it
// installs.
func (s *Service) Present() (bool, error) {
	return exists(s.home.ComposerPharPath())
}
