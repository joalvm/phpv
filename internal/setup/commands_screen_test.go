package setup

import (
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

func TestScreen_Setup(t *testing.T) {
	t.Parallel()

	const folder = `C:\Users\ana\AppData\Local\phpv`

	result := Result{
		Path: PathResult{
			Added:   []string{folder + `\bin`, folder + `\current`, folder + `\composer\vendor\bin`},
			Removed: []string{},
		},
		PhpvHome: HomeResult{Value: folder, Saved: true},
		Launcher: LauncherResult{Path: folder + `\bin\composer.exe`, Copied: true},
		OtherPHP: []string{},
	}

	consoletest.Screen(t, "setup", printed(t, consoletest.Look{Lang: "es", Color: true}, result))
}
