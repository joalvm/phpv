package syncwindow

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
	"github.com/joalvm/phpv/internal/project"
	"github.com/joalvm/phpv/internal/versions"
)

// productVersionFile is the file beside a fake php.exe that holds its patch,
// which stands for the version resource of a real one.
const productVersionFile = "product-version.txt"

// The packages that ask for the most of the approved screens.
const (
	laravel = "laravel/framework"
	office  = "phpoffice/phpspreadsheet"
)

// machine is a PHP 8.5.13, the active one, and a project for it: the DLLs of
// its ext folder, the extensions that it builds in, the ones that the global
// layer turns on, the ones that Composer sees, the composer.json and
// composer.lock of the project, and what else the machine and the fake
// downloads.php.net have.
type machine struct {
	dlls, builtIn, on, seen []string
	manifest, lock          string

	// stand is what the box of PHP reads and changes, and bare leaves the
	// machine without the PHP 8.5.13, so without an active one.
	stand stand
	bare  bool
}

// site is what a test opens the window over.
type site struct {
	h      home.Home
	ini    *phpini.Service
	report project.Report

	projects *project.Service
	versions *versions.Service
	dir      string
}

// look is how a test draws the window: its language, color and size.
type look struct {
	lang          i18n.Lang
	color         bool
	width, height int
}

// spanish is the look of the approved screens, which are height rows.
func spanish(height int) look {
	return look{lang: "es", color: true, width: 80, height: height}
}

// plain is English without color, on a terminal of 80 by 40.
func plain() look {
	return look{lang: i18n.English, width: 80, height: 40}
}

// build installs the PHP of m and writes its project, and returns what a
// window of it opens over.
func (m machine) build(t *testing.T) site {
	t.Helper()

	h := home.New(t.TempDir(), home.Options{
		LockWait:       5 * time.Second,
		BusyWait:       50 * time.Millisecond,
		ProductVersion: readProductVersion,
	})
	if !m.bare {
		install(t, h, m)
	}

	m.stand.put(t, h)

	ini := phpini.New(h)

	if len(m.on) > 0 {
		req := phpini.ExtensionRequest{Names: m.on, State: phpini.ExtensionOn}
		if _, err := ini.SetExtensions(t.Context(), req); err != nil {
			t.Fatalf("turn on %v: %v", m.on, err)
		}
	}

	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "composer.json"), m.manifest)

	if m.lock != "" {
		writeFile(t, filepath.Join(dir, "composer.lock"), m.lock)
	}

	composerService := composer.New(h, download.New(download.Options{}), "http://127.0.0.1:1")

	projects := project.New(h, ini, composerService)

	report, err := projects.Inspect(t.Context(), project.Request{Dir: dir, AllowNone: true})
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}

	return site{h: h, ini: ini, report: report, projects: projects, versions: m.stand.versionsOf(t, h, composerService), dir: dir}
}

// readProductVersion reads the patch of the php.exe at path from the file
// beside it.
func readProductVersion(path string) (string, error) {
	data, err := os.ReadFile(filepath.Join(filepath.Dir(path), productVersionFile))

	return string(data), err
}

// install writes the fake PHP of m in h, makes it the active one, and gives it
// a composer.phar that answers with what m says that Composer sees.
func install(t *testing.T, h home.Home, m machine) {
	t.Helper()

	dir, err := h.VersionPath("8.5")
	if err != nil {
		t.Fatalf("VersionPath() error = %v", err)
	}

	for _, folder := range []string{filepath.Join(dir, "ext"), h.ComposerDir()} {
		if err := os.MkdirAll(folder, 0o750); err != nil {
			t.Fatalf("create %s: %v", folder, err)
		}
	}

	// Composer runs php, the name of PHP on every system but Windows.
	for _, name := range []string{"php.exe", "php"} {
		if err := os.Link(phpexectest.Build(t), filepath.Join(dir, name)); err != nil && !errors.Is(err, fs.ErrExist) {
			t.Fatalf("link the fake PHP: %v", err)
		}
	}

	writeFile(t, filepath.Join(dir, "php.ini-development"), "[PHP]\nmemory_limit = 128M\n")
	writeFile(t, filepath.Join(dir, productVersionFile), "8.5.13")
	writeFile(t, h.ComposerPharPath(), composerAnswer(m.seen))

	for _, name := range m.dlls {
		path := filepath.Join(dir, "ext", "php_"+name+".dll")
		platformtest.WritePE(t, path, platformtest.PE{Exports: []string{"get_module"}})
	}

	if len(m.builtIn) > 0 {
		phpexectest.BuildIn(t, dir, m.builtIn...)
	}

	if err := platform.SetJunction(h.CurrentPath(), dir); err != nil {
		t.Fatalf("make 8.5 the active version: %v", err)
	}
}

// composerAnswer returns the script of a composer.phar that sees the PHP 8.5.13
// with the extensions seen.
func composerAnswer(seen []string) string {
	entries := []string{`{"name": "composer", "version": "2.11.4"}`, `{"name": "php", "version": "8.5.13"}`}
	for _, name := range seen {
		entries = append(entries, `{"name": `+strconv.Quote("ext-"+name)+`, "version": "8.5.13"}`)
	}

	return `stdout {"platform": [` + strings.Join(entries, ", ") + "]}\n"
}

// writeFile writes text at path, and stops the test when it cannot.
func writeFile(t *testing.T, path, text string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// asker is a package that asks for an extension, and how many others ask too.
type asker struct {
	name, first string
	more        int
}

// lockOf returns a composer.lock whose packages ask for the extensions of
// asked. The others of each sort after every first one.
func lockOf(t *testing.T, asked ...asker) string {
	t.Helper()

	requires := map[string]map[string]string{}
	require := func(pkg, extension string) {
		if requires[pkg] == nil {
			requires[pkg] = map[string]string{}
		}

		requires[pkg]["ext-"+extension] = "*"
	}

	for _, a := range asked {
		require(a.first, a.name)

		for i := range a.more {
			require("symfony/p"+strconv.Itoa(i+1), a.name)
		}
	}

	packages := []map[string]any{}
	for name, require := range requires {
		packages = append(packages, map[string]any{"name": name, "require": require})
	}

	text, err := json.Marshal(map[string]any{"packages": packages})
	if err != nil {
		t.Fatal(err)
	}

	return string(text)
}

// shop is the machine of the approved screen sync: of the 24 extensions of the
// project, gd and intl are off and redis is missing. Its PHP has the DLLs of
// the ones that are on and of off; without the ones of gd and intl, they are
// missing too.
func shop(t *testing.T, off ...string) machine {
	t.Helper()

	on := []string{"fileinfo", "mbstring", "openssl", "sodium", "zip"}
	builtIn := []string{
		"ctype", "dom", "filter", "hash", "iconv", "json", "libxml", "pcre", "pdo", "session", "simplexml", "spl",
		"tokenizer", "xml", "xmlreader", "xmlwriter",
	}
	return machine{
		dlls: slices.Concat(on, off), builtIn: builtIn, on: on, seen: slices.Concat(on, builtIn),
		manifest: `{"name": "acme/tienda-api", "require": {"php": "^8.3", "` + office + `": "^1.0", ` +
			`"ext-intl": "*", "ext-redis": "*"}}`,
		lock: lockOf(t,
			asker{"gd", office, 0}, asker{"gd", "intervention/image", 0},
			asker{"fileinfo", "league/flysystem-local", 2}, asker{"mbstring", laravel, 6},
			asker{"openssl", laravel, 1}, asker{"sodium", "lcobucci/jwt", 0}, asker{"zip", office, 0},
			asker{"ctype", laravel, 3}, asker{"dom", office, 2}, asker{"filter", laravel, 1}, asker{"hash", laravel, 0},
			asker{"iconv", office, 0}, asker{"json", laravel, 9}, asker{"libxml", office, 0},
			asker{"pcre", laravel, 4}, asker{"pdo", laravel, 1}, asker{"session", laravel, 0},
			asker{"simplexml", office, 0}, asker{"spl", laravel, 2}, asker{"tokenizer", laravel, 1},
			asker{"xml", office, 1}, asker{"xmlreader", office, 0}, asker{"xmlwriter", office, 0},
		),
	}
}

// refused is the machine of the approved screen sync-not-met: a project of PHP
// 7.4 that simulates it, on PHP 8.5.
func refused() machine {
	return machine{
		dlls: []string{"mbstring", "bz2"}, builtIn: []string{"bcmath", "calendar"}, on: []string{"mbstring"},
		seen: []string{"json", "mbstring", "ctype"},
		manifest: `{"name": "acme/facturas", "require": {"php": "^7.4", "ext-pcntl": "*", "ext-redis": "*"}, ` +
			`"config": {"platform": {"php": "7.4.33"}}}`,
		lock: `{"platform-overrides": {"php": "7.4.33"}, "packages": [
			{"name": "acme/firma", "require": {"ext-json": "^7.4"}},
			{"name": "laravel/framework", "require": {"ext-mbstring": "*", "ext-ctype": "*"}},
			{"name": "symfony/p1", "require": {"ext-mbstring": "*", "ext-ctype": "*"}},
			{"name": "symfony/p2", "require": {"ext-mbstring": "*", "ext-ctype": "*"}},
			{"name": "symfony/p3", "require": {"ext-mbstring": "*", "ext-ctype": "*"}},
			{"name": "symfony/p4", "require": {"ext-mbstring": "*"}},
			{"name": "symfony/p5", "require": {"ext-mbstring": "*"}},
			{"name": "symfony/p6", "require": {"ext-mbstring": "*"}}]}`,
	}
}

// open returns the window of m in the look l, after its first read.
func open(t *testing.T, m machine, l look) Model {
	t.Helper()

	return openSite(t, m.build(t), l)
}

// openSite returns the window of s in the look l, after its first read.
func openSite(t *testing.T, s site, l look) Model {
	t.Helper()

	window := unread(t, s, l)

	return drain(window, window.Init())
}

// unread returns the window of s in the look l, before any read.
func unread(t *testing.T, s site, l look) Model {
	t.Helper()

	translator, err := i18n.New(l.lang)
	if err != nil {
		t.Fatalf("i18n.New(%q) error = %v", l.lang, err)
	}

	options := Options{
		Config: s.ini, Report: s.report, Projects: s.projects, Dir: s.dir, Versions: s.versions,
		Translator: translator, Color: l.color, Errors: versions.ErrorTable(),
	}

	return send(New(t.Context(), options), tea.WindowSizeMsg{Width: l.width, Height: l.height})
}

// send gives m the message msg and what its command sends back.
func send(m Model, msg tea.Msg) Model {
	next, cmd := m.Update(msg)
	model, _ := next.(Model)

	return drain(model, cmd)
}

// drain gives m what cmd sends, but for the ticks of the spinner, which never
// end.
func drain(m Model, cmd tea.Cmd) Model {
	if cmd == nil {
		return m
	}

	switch msg := cmd().(type) {
	case nil, spinner.TickMsg, tea.QuitMsg:
		return m
	case tea.BatchMsg:
		for _, one := range msg {
			m = drain(m, one)
		}

		return m
	default:
		return send(m, msg)
	}
}

// keyOf returns the press of the key called name, or of its first letter.
func keyOf(name string) tea.KeyPressMsg {
	codes := map[string]tea.Key{
		"up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown},
		"enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape}, "home": {Code: tea.KeyHome},
		"tab": {Code: tea.KeyTab}, "shift+tab": {Code: tea.KeyTab, Mod: tea.ModShift},
		"space": {Code: tea.KeySpace, Text: " "}, "backspace": {Code: tea.KeyBackspace},
		"ctrl+c": {Code: 'c', Mod: tea.ModCtrl}, "ctrl+s": {Code: 's', Mod: tea.ModCtrl},
	}

	if pressed, known := codes[name]; known {
		return tea.KeyPressMsg(pressed)
	}

	r := []rune(name)[0]

	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

// press gives m the keys called names; any other name is typed.
func press(m Model, names ...string) Model {
	for _, name := range names {
		if keyOf(name).Code != []rune(name)[0] {
			m = send(m, keyOf(name))

			continue
		}

		for _, r := range name {
			m = send(m, keyOf(string(r)))
		}
	}

	return m
}

// shown returns what the window draws.
func shown(m Model) string {
	return m.View().Content
}
