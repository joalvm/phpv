package config

import (
	"context"

	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/phpmanual"
)

// LoadedMsg is what the read of the layers returns: what every installed
// version has and the manual, or the error that stopped it. Update takes it.
type LoadedMsg struct {
	Err        error
	Extensions phpini.LoadedExtensions
	Settings   phpini.SettingList
	Manual     *phpmanual.Manual

	// Behind are the installed versions whose php.ini does not have the
	// layers yet.
	Behind []string

	// saved is true for the read that follows a save, whose changes are in
	// the layers from then on.
	saved bool
}

// SaveMsg asks the screen to save the changes that wait, as the one change
// that runs: Run saves them, and the screen gives the tabs what it returns.
type SaveMsg struct {
	Run func(ctx context.Context) SavedMsg
}

// SavedMsg is what a save returns: the versions whose php.ini it regenerated,
// or the error that stopped it. A failed rename returns both.
type SavedMsg struct {
	Result phpini.ApplyResult
	Err    error

	// wrote is true when the save had changes to write in the layers.
	wrote bool
}

// ChangedMsg is what the tabs tell the screen after a save that wrote
// something: a layer or a php.ini. What the screen shows of the machine may be
// out of date from then on.
type ChangedMsg struct{}
