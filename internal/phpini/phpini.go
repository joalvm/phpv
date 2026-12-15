// Package phpini derives the php.ini of every installed PHP version from
// TOML layers: the global layer, config/global.toml, and the layer of each
// version, like config/8.5.toml, laid over the php.ini-development of its
// build. The layers are the source of truth; a php.ini is only ever
// generated from them.
package phpini

import (
	"time"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/platform"
)

// Service changes the layers of one phpv folder and generates the php.ini
// of its versions. app builds it once and hands it to every command and
// to the screen.
type Service struct {
	home home.Home
	// editor opens the copy of a layer that Edit gives the user.
	editor Editor
	// phpWait is how long a run of PHP that the Service starts may take:
	// zero means the default of phpexec.
	phpWait time.Duration
}

// New returns the Service that works in the phpv folder h. Its text
// editor is the default one of the system.
func New(h home.Home) *Service {
	return &Service{home: h, editor: platform.Editor{}}
}

// WithEditor returns a Service like s that opens the copy of a layer in
// editor, which app builds from the EDITOR environment variable.
func (s *Service) WithEditor(editor Editor) *Service {
	copied := *s
	copied.editor = editor

	return &copied
}

// WithPHPWait returns a Service like s whose runs of PHP, which read the
// modules and the settings of a version and check a new php.ini, are
// stopped after wait. Zero means the default of phpexec.
func (s *Service) WithPHPWait(wait time.Duration) *Service {
	copied := *s
	copied.phpWait = wait

	return &copied
}
