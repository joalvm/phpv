package screen

import "github.com/joalvm/phpv/internal/phpini"

// loadedMsg is what the read of the layers returns: both matrices, with
// every installed version in the columns, or the error that stopped it.
type loadedMsg struct {
	err        error
	extensions phpini.ExtensionMatrix
	settings   phpini.SettingMatrix
}
