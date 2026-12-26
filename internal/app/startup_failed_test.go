package app_test

import "github.com/joalvm/phpv/internal/console/consoletest"

// startupFailed is the error that phpv prints when PHP of minor stops with the
// php.ini that a command wrote, in a test whose layer sets phpv_test.startup_error:
// the line that PHP printed stays whole, under the message.
func startupFailed(minor string) string {
	return consoletest.ErrorBlock(
		"PHP "+minor+" does not start with its new php.ini: "+consoletest.Piece("Warning: PHP Startup: broken on purpose in Unknown on line 0"),
		"Fix what PHP names in your settings for every version or for PHP "+minor+", then run the command again")
}

// startupFailedAfterEdit is startupFailed for phpv ini edit, which says where
// the copy that the user saved is kept, as the editor opened it.
func startupFailedAfterEdit(minor, kept string) string {
	return consoletest.ErrorBlock(
		"PHP "+minor+" does not start with its new php.ini: "+consoletest.Piece("Warning: PHP Startup: broken on purpose in Unknown on line 0"),
		"Fix what PHP names in your settings for every version or for PHP "+minor+", then run the command again. What you wrote is in "+kept)
}

// startupFailedImporting is startupFailed for phpv ini import, whose hint names
// the php.ini that it imports.
func startupFailedImporting(minor, ini string) string {
	return consoletest.ErrorBlock(
		"PHP "+minor+" does not start with its new php.ini: "+consoletest.Piece("Warning: PHP Startup: broken on purpose in Unknown on line 0"),
		"Fix what PHP names in "+consoletest.Piece(ini)+", which phpv imports, or in your settings, then run the command again")
}
