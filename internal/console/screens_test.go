package console_test

import (
	"bytes"
	"testing"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
)

// onScreen returns a console in Spanish on a terminal with color, and the
// screen that shows what it prints.
func onScreen(t *testing.T) (*console.Console, *bytes.Buffer) {
	t.Helper()

	texts, err := i18n.New("es")
	if err != nil {
		t.Fatal(err)
	}

	var screen bytes.Buffer

	return console.New(console.Options{
		Stdout: &screen, Stderr: &screen, Translator: texts,
		Color: true, StderrColor: true, StderrIsTerminal: true,
	}), &screen
}

func TestScreens_InstallWhileItDownloads(t *testing.T) {
	t.Parallel()

	out, screen := onScreen(t)

	if err := out.Info("versions.install_info", "8.6.0"); err != nil {
		t.Fatal(err)
	}

	const size = 34_288_435 // 32.7 MB

	for _, received := range []int64{0, size / 2, size * 64 / 100, size*64/100 + 1000} {
		out.Progress("php-8.6.0-nts-Win32-vs17-x64.zip", received, size)
	}

	consoletest.Screen(t, "install-download", screen.String())
}

func TestScreens_TheDownloadLeavesNothingBehind(t *testing.T) {
	t.Parallel()

	out, screen := onScreen(t)
	quiet, want := onScreen(t)

	for _, c := range []*console.Console{out, quiet} {
		if err := c.Info("versions.install_info", "8.6.0"); err != nil {
			t.Fatal(err)
		}

		if c == out {
			c.Progress("php.zip", 1, 2)
			c.Progress("php.zip", 2, 2)
		}

		if err := c.Done("versions.install_done", "8.6.0"); err != nil {
			t.Fatal(err)
		}
	}

	if got := consoletest.Shown(screen.String()); got != consoletest.Shown(want.String()) {
		t.Errorf("a download left on the screen:\n%s\nwant what a run without it shows:\n%s", got, consoletest.Shown(want.String()))
	}
}
