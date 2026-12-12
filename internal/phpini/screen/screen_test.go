package screen

import (
	"bytes"
	"context"
	"flag"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// testWait bounds every wait of a screen test. A wait runs out only when
// the screen never shows what the test expects, which fails the test.
const testWait = 10 * time.Second

// testBusyWait is how long a test gives a file that another handle holds:
// milliseconds, where production waits 2 seconds.
const testBusyWait = 50 * time.Millisecond

// baseINI is the php.ini-development of the fake builds: a few directives
// and two extensions that it leaves off.
const baseINI = "[PHP]\n\nengine = On\nmemory_limit = 128M\nerror_reporting = E_ALL\n\n;extension=curl\n;extension=gd\n"

// newService returns a Service over a new phpv folder with two fake
// builds installed, 8.4 and 8.5, of which 8.5 is the active one. Both
// have gd and a Zend xdebug; only 8.4 has a Zend opcache.
func newService(t *testing.T) (home.Home, *phpini.Service) {
	t.Helper()

	h := home.New(t.TempDir(), home.Options{LockWait: testWait, BusyWait: testBusyWait})
	fake := phpexectest.Build(t)

	builds := map[string]map[string]platformtest.PE{
		"8.4": {"gd": moduleDLL(), "opcache": zendDLL(), "xdebug": zendDLL()},
		"8.5": {"gd": moduleDLL(), "xdebug": zendDLL()},
	}

	for minor, dlls := range builds {
		dir := versionFolder(t, h, minor)

		writeBuild(t, dir, fake, dlls)
	}

	if err := platform.SetJunction(h.CurrentPath(), versionFolder(t, h, "8.5")); err != nil {
		t.Fatalf("make 8.5 the active version: %v", err)
	}

	return h, phpini.New(h)
}

// moduleDLL returns the DLL of an extension that PHP loads with extension=.
func moduleDLL() platformtest.PE {
	return platformtest.PE{Exports: []string{"get_module"}}
}

// zendDLL returns the DLL of an extension that PHP loads with
// zend_extension=.
func zendDLL() platformtest.PE {
	return platformtest.PE{Exports: []string{"zend_extension_entry"}}
}

// versionFolder returns the folder of minor in h.
func versionFolder(t *testing.T, h home.Home, minor string) string {
	t.Helper()

	dir, err := h.VersionPath(minor)
	if err != nil {
		t.Fatalf("VersionPath(%q) error = %v", minor, err)
	}

	return dir
}

// writeBuild writes a fake build into dir: the fake PHP as php.exe, a
// stand-in php.ini-development, and in ext the DLL of each name of dlls.
func writeBuild(t *testing.T, dir, fake string, dlls map[string]platformtest.PE) {
	t.Helper()

	if err := os.MkdirAll(filepath.Join(dir, "ext"), 0o750); err != nil {
		t.Fatalf("create the folders of %s: %v", dir, err)
	}

	if err := os.Link(fake, filepath.Join(dir, "php.exe")); err != nil {
		data, readErr := os.ReadFile(fake)
		if readErr != nil {
			t.Fatalf("read the fake PHP %s: %v", fake, readErr)
		}

		if err := os.WriteFile(filepath.Join(dir, "php.exe"), data, 0o700); err != nil {
			t.Fatalf("copy the fake PHP into %s: %v", dir, err)
		}
	}

	if err := os.WriteFile(filepath.Join(dir, "php.ini-development"), []byte(baseINI), 0o600); err != nil {
		t.Fatalf("write the base of %s: %v", dir, err)
	}

	for name, dll := range dlls {
		platformtest.WritePE(t, filepath.Join(dir, "ext", "php_"+name+".dll"), dll)
	}
}

// translator returns the translator of lang.
func translator(t *testing.T, lang i18n.Lang) *i18n.Translator {
	t.Helper()

	texts, err := i18n.New(lang)
	if err != nil {
		t.Fatalf("i18n.New(%q) error = %v", lang, err)
	}

	return texts
}

// options returns the options of a screen on service, in lang, with color
// off.
func options(t *testing.T, service *phpini.Service, lang i18n.Lang) Options {
	t.Helper()

	return Options{
		Service:    service,
		Translator: translator(t, lang),
		Errors:     phpini.ErrorTable(),
		Stdin:      bytes.NewReader(nil),
		Stdout:     &bytes.Buffer{},
	}
}

// startScreen starts a screen over a fresh fixture in lang, in a terminal
// of width by height, and returns it once it shows the grid, which it does
// when the head of the first column is on its output.
func startScreen(t *testing.T, lang i18n.Lang, width, height int) *teatest.TestModel {
	t.Helper()

	_, service := newService(t)

	return startProgram(t, options(t, service, lang), width, height)
}

// startProgram starts a screen with opts in a terminal of width by height,
// and returns it once it shows the grid.
func startProgram(t *testing.T, opts Options, width, height int) *teatest.TestModel {
	t.Helper()

	tm := teatest.NewTestModel(t, New(context.Background(), opts), teatest.WithInitialTermSize(width, height))
	waitFor(t, tm, opts.Translator.Text("screen.column_extension"))

	return tm
}

// waitFor waits until the output of the program holds text.
func waitFor(t *testing.T, tm *teatest.TestModel, text string) {
	t.Helper()

	teatest.WaitFor(t, tm.Output(), func(out []byte) bool { return bytes.Contains(out, []byte(text)) }, teatest.WithDuration(testWait))
}

// press returns the key press of name: a letter or a sign as itself, and
// a named key, like tab or ctrl+c, by its name.
func press(name string) tea.KeyPressMsg {
	named := map[string]tea.KeyPressMsg{
		"tab":       {Code: tea.KeyTab},
		"esc":       {Code: tea.KeyEscape},
		"enter":     {Code: tea.KeyEnter},
		"backspace": {Code: tea.KeyBackspace},
		"delete":    {Code: tea.KeyDelete},
		"space":     {Code: tea.KeySpace, Text: " "},
		"up":        {Code: tea.KeyUp},
		"down":      {Code: tea.KeyDown},
		"left":      {Code: tea.KeyLeft},
		"right":     {Code: tea.KeyRight},
		"pgup":      {Code: tea.KeyPgUp},
		"pgdown":    {Code: tea.KeyPgDown},
		"home":      {Code: tea.KeyHome},
		"end":       {Code: tea.KeyEnd},
		"ctrl+c":    {Code: 'c', Mod: tea.ModCtrl},
		"ctrl+s":    {Code: 's', Mod: tea.ModCtrl},
	}

	if msg, found := named[name]; found {
		return msg
	}

	return tea.KeyPressMsg{Code: []rune(name)[0], Text: name}
}

// windowSize returns the message that tells the screen its new size.
func windowSize(width, height int) tea.WindowSizeMsg {
	return tea.WindowSizeMsg{Width: width, Height: height}
}

// quitWhenKeysReturn sends q to the program every few milliseconds until
// the function it returns runs. A screen that applies changes drops the keys
// it gets meanwhile, so the first q that it keeps is the first after its
// keys came back.
func quitWhenKeysReturn(tm *teatest.TestModel) (stop func()) {
	done := make(chan struct{})
	ended := make(chan struct{})

	go func() {
		defer close(ended)

		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()

		for {
			tm.Send(press("q"))

			select {
			case <-ticker.C:
			case <-done:
				return
			}
		}
	}()

	return sync.OnceFunc(func() {
		close(done)
		<-ended
	})
}

// finish waits for the screen to end and returns its last model.
func finish(t *testing.T, tm *teatest.TestModel) model {
	t.Helper()

	final, ok := tm.FinalModel(t, teatest.WithFinalTimeout(testWait)).(model)
	if !ok {
		t.Fatal("the final model is not the model of the screen")
	}

	return final
}

// assertGolden compares got with testdata/<TestName>.golden, and rewrites
// the file instead when the tests run with -update, a flag that teatest
// declares. A subtest has its file
// in the folder of its test.
func assertGolden(t *testing.T, got string) {
	t.Helper()

	name := filepath.Join("testdata", t.Name()+".golden")

	if flag.Lookup("update").Value.String() == "true" {
		if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
			t.Fatalf("create the folder of %s: %v", name, err)
		}

		if err := os.WriteFile(name, []byte(got), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	want, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}

	if got != string(want) {
		t.Errorf("the frame differs from %s\ngot:\n%s\nwant:\n%s", name, got, want)
	}
}
