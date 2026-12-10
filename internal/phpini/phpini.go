// Package phpini derives the php.ini of every installed PHP version from
// TOML layers: the global layer, config/global.toml, and the layer of each
// version, like config/8.5.toml, laid over the php.ini-development of its
// build. The layers are the source of truth; a php.ini is only ever
// generated from them.
package phpini

import "github.com/joalvm/phpv/internal/home"

// Service changes the layers of one phpv folder and generates the php.ini
// of its versions. app builds it once and hands it to every command and
// to the screen.
type Service struct {
	home home.Home
}

// New returns the Service that works in the phpv folder h.
func New(h home.Home) *Service {
	return &Service{home: h}
}
