package phpini

import (
	"bytes"
	"testing"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
)

// The screen has the files from a phpv folder that no test can create, so
// the paths go to the printer as the command would pass them.
func TestScreen_IniPath(t *testing.T) {
	t.Parallel()

	const folder = `C:\Users\ana\AppData\Local\phpv`

	translator, err := i18n.New("es")
	if err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer

	c := commands{texts: translator, out: console.New(console.Options{Stdout: &stdout, Translator: translator, Color: true})}

	paths := Paths{
		GlobalLayer:  folder + `\config\global.toml`,
		Version:      new("8.5"),
		VersionLayer: new(folder + `\config\8.5.toml`),
		PHPIni:       new(folder + `\versions\8.5\php.ini`),
	}
	if err := c.printPaths(folder, paths); err != nil {
		t.Fatalf("printPaths() error = %v", err)
	}

	consoletest.Screen(t, "ini-path", stdout.String())
}
