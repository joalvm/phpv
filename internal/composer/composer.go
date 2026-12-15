// Package composer manages the composer.phar of the phpv folder: it
// reads the release list of getcomposer.org, installs the newest stable
// release with phpv composer install, and checks every download against
// the checksum that getcomposer.org publishes. Its use cases never print:
// commands.go turns their results and errors into what the user reads.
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

	// phpWait is how long the run of PHP that reads the version of
	// composer.phar may take: zero means the default of phpexec.
	phpWait time.Duration
}

// New returns the Service of the phpv folder of h, which downloads
// through client from the site at baseURL. An empty baseURL is
// DefaultURL, and a final slash of baseURL is dropped, since every path of
// the release list starts with one.
func New(h home.Home, client *download.Client, baseURL string) *Service {
	return &Service{
		home:    h,
		client:  client,
		baseURL: strings.TrimSuffix(cmp.Or(baseURL, DefaultURL), "/"),
	}
}

// WithPHPWait returns a Service like s whose run of PHP, the one that asks
// composer.phar for its version, is stopped after wait. Zero means the
// default of phpexec. The PHP of the launcher has no bound.
func (s *Service) WithPHPWait(wait time.Duration) *Service {
	copied := *s
	copied.phpWait = wait

	return &copied
}

// Present reports whether composer.phar is there, so a command that offers
// Composer when it is missing, like phpv install, can ask before it
// installs.
func (s *Service) Present() (bool, error) {
	return exists(s.home.ComposerPharPath())
}
