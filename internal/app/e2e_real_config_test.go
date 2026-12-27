//go:build e2e && windows

package app_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/screen"
	"github.com/joalvm/phpv/internal/versions"
)

// screenWait bounds each wait of the real screen tests: a read or an
// apply starts the real php.exe of three builds.
const screenWait = 2 * time.Minute

// TestRealPHP_TheScreenAppliesAGridChangeWithCtrlS does not call
// t.Parallel, as the other real tests that share the folder of cached
// zips.
func TestRealPHP_TheScreenSavesAnExtensionWithCtrlS(t *testing.T) {
	root := filepath.Join(t.TempDir(), "phpv José")
	writeRealLayer(t, root)

	installRealVersions(t, realPHPV(t, root, startZipCache(t)), root)
	assertGD(t, root, map[string]bool{"7.4": false, "8.4": false, "8.5": false})

	tm := startRealScreen(t, root)

	// The first row that the search leaves is gd, and the scope starts on
	// every version: space turns gd on there, and ctrl+s saves it.
	tm.Type("/gd")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	tm.Send(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	tm.Send(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})

	// The keys come back when the layers are read again after the apply.
	waitRealOutput(t, tm, func(out []byte) bool {
		at := bytes.Index(out, []byte("php.ini regenerated: "))

		return at >= 0 && bytes.Contains(out[at:], []byte("q quit"))
	})

	tm.Type("q")
	tm.WaitFinished(t, teatest.WithFinalTimeout(screenWait))

	// The global layer reaches every version, and phpv skips gd in the
	// build that has no php_gd.dll.
	assertGD(t, root, map[string]bool{"7.4": false, "8.4": true, "8.5": true})
}

// TestRealPHP_TheScreenWritesNothingWhenPHPRefusesTheChange does not call
// t.Parallel, for the reason of the test above.
func TestRealPHP_TheScreenWritesNothingWhenPHPRefusesTheChange(t *testing.T) {
	root := filepath.Join(t.TempDir(), "phpv José")
	writeRealLayer(t, root)

	installRealVersions(t, realPHPV(t, root, startZipCache(t)), root)

	before := layersAndINIs(t, root)
	tm := startRealScreen(t, root)

	// date.timezone with a zone that does not exist makes PHP print a
	// warning of its startup, and start all the same.
	tm.Send(tea.KeyPressMsg{Code: tea.KeyTab})
	tm.Type("/date.timezone")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	// The editor opens with the value in use, which ctrl+u erases.
	tm.Send(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	tm.Type("Foo/Bar")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	tm.Send(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})

	// The notice shows the line of PHP until the next key, which is the one
	// that quits, so the output is what holds it.
	waitRealOutput(t, tm, func(out []byte) bool {
		return bytes.Contains(out, []byte("PHP Startup")) && bytes.Contains(out, []byte("Invalid date.timezone value 'Foo/Bar'"))
	})
	tm.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})

	if final := tm.FinalModel(t, teatest.WithFinalTimeout(screenWait)).View().Content; !strings.Contains(final, "ctrl+s save 1") {
		t.Errorf("the screen after PHP refused date.timezone = Foo/Bar does not keep the change pending:\n%s", final)
	}

	if diff := cmp.Diff(before, layersAndINIs(t, root)); diff != "" {
		t.Errorf("the layers and the php.ini of each version after a change that PHP refused (-want +got):\n%s", diff)
	}
}

// startRealScreen starts the screen over the phpv folder root, in English
// and in a terminal wide enough that a long line of PHP wraps little, and
// returns it once it shows the extensions.
func startRealScreen(t *testing.T, root string) *teatest.TestModel {
	t.Helper()

	texts, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatalf("i18n.New(English) error = %v", err)
	}

	h := home.New(root, home.Options{})

	model := screen.New(t.Context(), screen.Options{
		Service: phpini.New(h),
		Versions: versions.New(h, versions.Options{
			ProductVersion: platform.ReadProductVersion,
			Client:         download.New(download.Options{}),
		}),
		Translator: texts,
		Errors:     phpini.ErrorTable(),
	})

	tm := teatest.NewTestModel(t, model, teatest.WithInitialTermSize(200, 30))
	tm.Send(tea.KeyPressMsg{Code: '2', Text: "2"})
	waitRealOutput(t, tm, func(out []byte) bool { return bytes.Contains(out, []byte(texts.Text("phpini.header_extension"))) })

	return tm
}

// waitRealOutput waits until the output of the screen satisfies done.
func waitRealOutput(t *testing.T, tm *teatest.TestModel, done func(out []byte) bool) {
	t.Helper()

	teatest.WaitFor(t, tm.Output(), done, teatest.WithDuration(screenWait))
}

// layersAndINIs returns the text of every file of the config folder of
// root and of the php.ini of each installed version, by path.
func layersAndINIs(t *testing.T, root string) map[string]string {
	t.Helper()

	files := map[string]string{}

	layers, err := os.ReadDir(filepath.Join(root, "config"))
	if err != nil {
		t.Fatal(err)
	}

	for _, layer := range layers {
		files[layer.Name()] = readText(t, filepath.Join(root, "config", layer.Name()))
	}

	for _, minor := range []string{"7.4", "8.4", "8.5"} {
		files[minor+"/php.ini"] = readText(t, filepath.Join(root, "versions", minor, "php.ini"))
	}

	return files
}
