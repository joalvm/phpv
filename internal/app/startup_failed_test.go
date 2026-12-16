package app_test

import "github.com/joalvm/phpv/internal/console/consoletest"

// startupFailed is the error that phpv prints when PHP of minor stops with the
// php.ini that a command wrote, in a test whose layer sets phpv_test.startup_error:
// the line that PHP printed stays whole, under the message.
func startupFailed(minor string) string {
	return consoletest.ErrorBlock(
		"PHP "+minor+" does not start with its new php.ini: "+consoletest.Piece("Warning: PHP Startup: broken on purpose in Unknown on line 0"),
		"Fix what PHP names in the global layer or in the layer of PHP "+minor+", then run the command again")
}
