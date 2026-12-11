package screen

import "github.com/joalvm/phpv/internal/phpini"

// applyMsg is what the apply returns: the versions whose php.ini it
// regenerated, or the error that stopped it. A failed rename returns both.
type applyMsg struct {
	result phpini.ApplyResult
	err    error
}

// loadedMsg is what the read of the layers returns: both matrices, with
// every installed version in the columns, or the error that stopped it.
type loadedMsg struct {
	err        error
	extensions phpini.ExtensionMatrix
	settings   phpini.SettingMatrix
}
