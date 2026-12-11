// Command phpv installs the official PHP builds for Windows, switches the
// active version, and generates each version's php.ini from layers.
//
// main only reads the process: it builds the dependencies of app, runs
// it, and exits with the code it returns.
package main

import (
	"os"

	"github.com/joalvm/phpv/internal/app"
	"github.com/joalvm/phpv/internal/platform"
)

func main() {
	os.Exit(app.Run(app.Deps{
		Args:             os.Args[1:],
		Stdout:           os.Stdout,
		Stderr:           os.Stderr,
		Stdin:            os.Stdin,
		StdinIsTerminal:  platform.IsTerminal(os.Stdin),
		StdoutIsTerminal: platform.IsTerminal(os.Stdout),
		StdoutColor:      platform.EnableColor(os.Stdout),
		Getenv:           os.Getenv,
		UILanguage:       platform.UserUILanguage(),
		ProductVersion:   platform.ReadProductVersion,
		CheckVCRuntime:   platform.CheckSystemVCRuntime,
		VerifySignature:  platform.VerifySignature,
		RunElevated:      platform.RunElevated,
	}))
}
