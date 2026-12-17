// Command phpv installs the official PHP builds for Windows, switches the
// active version, and generates each version's php.ini from layers.
//
// main only reads the process: it builds the dependencies of app, runs
// it, and exits with the code it returns.
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/joalvm/phpv/internal/app"
	"github.com/joalvm/phpv/internal/platform"
)

func main() {
	// A program that cannot tell where it runs from is phpv, as no name
	// says otherwise.
	executable, err := os.Executable()
	if err != nil {
		executable = ""
	}

	os.Exit(app.Run(app.Deps{
		Args:               os.Args[1:],
		Executable:         executable,
		Getwd:              os.Getwd,
		Stdout:             os.Stdout,
		Stderr:             os.Stderr,
		Stdin:              os.Stdin,
		StdinIsTerminal:    platform.IsTerminal(os.Stdin),
		StderrIsTerminal:   platform.IsTerminal(os.Stderr),
		StdoutIsTerminal:   platform.IsTerminal(os.Stdout),
		StdoutWidth:        func() int { return platform.TerminalWidth(os.Stdout) },
		StderrWidth:        func() int { return platform.TerminalWidth(os.Stderr) },
		StdoutColor:        platform.EnableColor(os.Stdout),
		StderrColor:        platform.EnableColor(os.Stderr),
		Getenv:             os.Getenv,
		Environ:            os.Environ,
		UILanguage:         platform.UserUILanguage(),
		ProductVersion:     platform.ReadProductVersion,
		CheckVCRuntime:     platform.CheckSystemVCRuntime,
		HoldFile:           platform.HoldFile,
		VerifySignature:    platform.VerifySignature,
		OriginalFilename:   platform.ReadOriginalFilename,
		FolderAccess:       platform.ReadFolderAccess,
		RunElevated:        platform.RunElevated,
		UserEnvKey:         platform.UserEnvironmentKey,
		Broadcast:          platform.BroadcastEnvironmentChange,
		ReleasesURL:        "https://github.com/joalvm/phpv/releases",
		UninstallKey:       platform.UninstallKey,
		ExplainDoubleClick: true,
		Interruptible:      untilCtrlC,
	}))
}

// untilCtrlC returns a context that ends when the user presses Ctrl-C, which
// ends the program again once the function it returns is called.
func untilCtrlC(ctx context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(ctx, os.Interrupt)
}
