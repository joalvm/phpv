package screen

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/phpini/phpinitest"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
	"github.com/joalvm/phpv/internal/versions"
)

// productVersionFile is the file of a fake build that holds its patch, which
// is what the fake product version of the tests reads.
const productVersionFile = "product-version.txt"

// release is a build that the fake downloads.php.net publishes.
type release struct {
	patch string

	// state is the support of its minor version, in the words of the PHP
	// project: stable, security or eol.
	state string

	// active and security are the days that the full support of its minor
	// version and its security fixes end, as the document writes them, or
	// empty when it gives none.
	active, security string

	// zip makes the zip hold a PHP that installs. Any other holds only its
	// product version, since no test downloads it.
	zip bool
}

// scene is the machine that a test of the Versions tab reads: which builds are
// in the phpv folder, which ones the fake downloads.php.net publishes, and
// Composer.
type scene struct {
	// installed maps the minor version of each build in the phpv folder to
	// its patch, and active is the one that current points at, or empty for
	// none.
	installed map[string]string
	active    string

	// published are the builds of the fake downloads.php.net, newest first.
	published []release

	// composer is the release of composer.phar, or empty when there is none,
	// and latest the newest release that the fake getcomposer.org publishes.
	composer, latest string

	// dlls are the extensions that every build has a DLL of, gd and xdebug when
	// there are none named, and global the ones that the global layer turns on.
	dlls, global []string

	// cannotLoad are the extensions that the fake PHP of every build fails to load,
	// though they have a DLL, offIn and onIn map a minor version to the extensions
	// that its own layer turns off and on, and lacking maps a minor version to the
	// extensions of dlls that its build has no DLL of.
	cannotLoad []string
	offIn      map[string][]string
	onIn       map[string][]string
	lacking    map[string][]string
}

// approvedScene is the machine of the screens that the owner approved: 8.5
// active and 8.4 installed, the five versions that PHP supports, six that it
// does not, and a Composer that is up to date.
func approvedScene() scene {
	return scene{
		installed: map[string]string{"8.5": "8.5.13", "8.4": "8.4.28"},
		active:    "8.5",
		published: []release{
			{patch: "8.6.0", state: "stable", active: "2028-12-31", security: "2030-12-31", zip: true},
			{patch: "8.5.13", state: "stable", active: "2027-12-31", security: "2029-12-31"},
			{patch: "8.4.28", state: "stable", active: "2026-12-31", security: "2028-12-31"},
			{patch: "8.3.37", state: "security", security: "2027-12-31"},
			{patch: "8.2.36", state: "security", security: "2026-12-31"},
			{patch: "8.1.34", state: "eol", security: "2025-12-31"},
			{patch: "8.0.30", state: "eol", security: "2023-11-26"},
			{patch: "7.4.33", state: "eol", security: "2022-11-28"},
			{patch: "7.3.33", state: "eol", security: "2021-12-06"},
			{patch: "7.2.34", state: "eol", security: "2020-11-30"},
			{patch: "7.1.33", state: "eol", security: "2019-12-01"},
		},
		composer: "2.11.4",
		latest:   "2.11.4",
	}
}

// machine is a fixture whose Versions tab reads and changes a phpv folder
// through fake servers, so no test goes to the network.
type machine struct {
	fixture

	scene  scene
	feed   *Feed
	server *phpbuildtest.Server
	site   *composertest.Server

	// versionsHome is the phpv folder that the Versions service works on, with
	// a lock that gives up after milliseconds: a test holds that lock through it,
	// as another phpv does.
	versionsHome home.Home
}

// stand is what a test changes of the machine that newMachine builds.
type stand struct {
	// downloads returns the address of downloads.php.net that the screen uses
	// for the fake server, so a test stands between the screen and it. Nil goes
	// straight.
	downloads func(*phpbuildtest.Server) string

	// options changes the options of the Versions service, like the system
	// that it asks about the VC++ runtime.
	options func(*versions.Options)
}

// newMachine returns the options of a screen in lang over the machine that s
// describes, with color off and open on Extensions.
func newMachine(t *testing.T, lang i18n.Lang, s scene) machine {
	t.Helper()

	return newMachineWith(t, lang, s, stand{})
}

// newMachineWith is newMachine with what with changes.
func newMachineWith(t *testing.T, lang i18n.Lang, s scene, with stand) machine {
	t.Helper()

	h := phpinitest.NewHome(t)
	buildPHPFolders(t, h, s)

	mach := machine{scene: s, feed: &Feed{}}
	mach.server = publish(t, s)
	mach.site = composertest.NewServer(t,
		composertest.Release{Version: "2.2.34", Path: "/lts/composer.phar"},
		composertest.Release{Version: cmp.Or(s.latest, "2.11.4"), File: []byte(pharOf(cmp.Or(s.latest, "2.11.4")))},
	)

	if s.composer != "" {
		writeComposer(t, h, s.composer)
	}

	downloads := mach.server.URL
	if with.downloads != nil {
		downloads = with.downloads(mach.server)
	}

	mach.versionsHome = home.New(h.Root(), home.Options{LockWait: 50 * time.Millisecond})
	client := download.New(download.Options{Backoff: time.Millisecond, Progress: mach.feed.Report})

	service := versions.Options{
		ProductVersion: readPatchOf,
		CheckVCRuntime: enoughRuntime,
		Client:         client,
		Sources:        phpbuild.Sources{Downloads: downloads, Branches: mach.server.BranchesURL()},
		Composer:       composer.New(mach.versionsHome, client, mach.site.URL).WithClock(steppingNow()),
	}
	if with.options != nil {
		with.options(&service)
	}

	mach.fixture = fixture{home: h, openOn: Extensions, options: Options{
		Service:    phpini.New(h),
		Versions:   versions.New(mach.versionsHome, service),
		Composer:   service.Composer,
		Translator: translator(t, lang),
		Doctor:     finding(soundReport()),
		Errors:     errorsOfScreen(),
		Feed:       mach.feed,
		Pause:      atOnce,
	}}

	turnOn(t, mach.options.Service, s.global)

	for minor, names := range s.offIn {
		turnOff(t, mach.options.Service, minor, names)
	}

	for minor, names := range s.onIn {
		turnOnIn(t, mach.options.Service, minor, names)
	}

	return mach
}

// errorsOfScreen returns the table that maps the errors of every feature
// that the screen calls, as the table of the command line does.
func errorsOfScreen() console.Table {
	return slices.Concat(versions.ErrorTable(), phpini.ErrorTable(), composer.ErrorTable())
}

// steppingNow returns a clock that moves a second at each call, so the steps
// of a change measure a time that does not depend on the machine.
func steppingNow() func() time.Time {
	start := time.Date(2026, time.December, 15, 10, 0, 0, 0, time.UTC)
	calls := 0

	return func() time.Time {
		calls++

		return start.Add(time.Duration(calls) * time.Second)
	}
}

// enoughRuntime is a VC++ runtime that serves every PHP.
func enoughRuntime(string) (platform.VCRuntime, error) {
	return platform.VCRuntime{
		Needed:    platform.LinkerVersion{Major: 14, Minor: 40},
		Installed: platform.LinkerVersion{Major: 14, Minor: 44},
		Enough:    true,
	}, nil
}

// readPatchOf reads the patch that the fake build of the php.exe at path
// holds.
func readPatchOf(path string) (string, error) {
	data, err := os.ReadFile(filepath.Join(filepath.Dir(path), productVersionFile))
	if err != nil {
		return "", err
	}

	return string(data), nil
}

// buildPHPFolders installs in h the builds of s, and makes s.active the
// active one.
func buildPHPFolders(t *testing.T, h home.Home, s scene) {
	t.Helper()

	fake := phpexectest.Build(t)

	for minor, patch := range s.installed {
		dir := phpinitest.VersionFolder(t, h, minor)
		if err := os.MkdirAll(filepath.Join(dir, "ext"), 0o750); err != nil {
			t.Fatalf("create the folder of %s: %v", minor, err)
		}

		linkPHP(t, fake, dir)
		writeText(t, filepath.Join(dir, productVersionFile), patch)
		writeText(t, filepath.Join(dir, "php.ini-development"), "[PHP]\n\nengine = On\n")

		for _, name := range dllsOf(s, "gd", "xdebug") {
			if slices.Contains(s.lacking[minor], name) {
				continue
			}

			platformtest.WritePE(t, filepath.Join(dir, "ext", "php_"+name+".dll"), platformtest.PE{Exports: []string{"get_module"}})
		}

		if len(s.cannotLoad) > 0 {
			phpexectest.CannotLoad(t, dir, s.cannotLoad...)
		}
	}

	if s.active != "" {
		if err := platform.SetJunction(h.CurrentPath(), phpinitest.VersionFolder(t, h, s.active)); err != nil {
			t.Fatalf("make %s the active version: %v", s.active, err)
		}
	}
}

// writeText writes text as the file at path.
func writeText(t *testing.T, path, text string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// pharOf returns the file of a composer.phar that the fake PHP runs: it prints the
// version of the release.
func pharOf(version string) string {
	return "stdout Composer version " + version + " 2026-12-09 16:36:26\n"
}

// writeComposer writes a composer.phar that the fake PHP runs, and that
// prints the release version.
func writeComposer(t *testing.T, h home.Home, version string) {
	t.Helper()

	if err := os.MkdirAll(h.ComposerDir(), 0o750); err != nil {
		t.Fatalf("create the folder of Composer: %v", err)
	}

	writeText(t, h.ComposerPharPath(), pharOf(version))
}

// publish starts the fake downloads.php.net of s: the builds that it
// publishes and the support of their minor versions.
func publish(t *testing.T, s scene) *phpbuildtest.Server {
	t.Helper()

	fake := phpexectest.Build(t)

	program, err := os.ReadFile(fake)
	if err != nil {
		t.Fatalf("read the fake PHP: %v", err)
	}

	builds := make([]phpbuildtest.Build, 0, len(s.published))
	branches := make([]phpbuildtest.Branch, 0, len(s.published))

	for _, one := range s.published {
		files := map[string][]byte{productVersionFile: []byte(one.patch)}
		if one.zip {
			files = installable(one.patch, dllsOf(s, "gd"))
			for _, name := range executablesOf(fake) {
				files[name] = program
			}
		}

		builds = append(builds, phpbuildtest.Build{Version: one.patch, Compiler: "vs17", Files: files})
		branches = append(branches, phpbuildtest.Branch{
			Branch: minorOf(one.patch), State: one.state,
			ActiveSupportEnd: dateOf(one.active), SecuritySupportEnd: dateOf(one.security),
		})
	}

	server := phpbuildtest.NewServer(t, builds...)
	server.SetBranches(t, branches...)

	return server
}

// dateOf returns the date that the support document writes for day, or ""
// for no day.
func dateOf(day string) string {
	if day == "" {
		return ""
	}

	return day + "T00:00:00+00:00"
}

// linkPHP makes fake, the fake PHP, the PHP of the build in dir.
func linkPHP(t *testing.T, fake, dir string) {
	t.Helper()

	for _, name := range executablesOf(fake) {
		if err := os.Link(fake, filepath.Join(dir, name)); err != nil {
			t.Fatalf("link the fake PHP as %s in %s: %v", name, dir, err)
		}
	}
}

// executablesOf returns the names that a build has fake, the fake PHP, under:
// php.exe, which every build has, and the one that phpv runs Composer with, which
// is another one only where the tests run outside Windows.
func executablesOf(fake string) []string {
	return slices.Compact([]string{"php.exe", filepath.Base(fake)})
}

// installable returns the files of a zip that installs, but for its PHP: what
// says that its patch is patch, and the DLL of each of dlls.
func installable(patch string, dlls []string) map[string][]byte {
	files := map[string][]byte{
		"php.ini-development": []byte("[PHP]\n\nengine = On\n"),
		productVersionFile:    []byte(patch),
	}

	for _, name := range dlls {
		files["ext/php_"+name+".dll"] = platformtest.PE{Exports: []string{"get_module"}}.Bytes("php_" + name + ".dll")
	}

	return files
}

// dllsOf returns the extensions that the builds of s have a DLL of, or fallback
// when it names none.
func dllsOf(s scene, fallback ...string) []string {
	if len(s.dlls) > 0 {
		return s.dlls
	}

	return fallback
}

// turnOn turns the extensions on in the global layer, as phpv ext enable does.
func turnOn(t *testing.T, service *phpini.Service, names []string) {
	t.Helper()

	if len(names) == 0 {
		return
	}

	if _, err := service.SetExtensions(t.Context(), phpini.ExtensionRequest{Names: names, State: phpini.ExtensionOn}); err != nil {
		t.Fatalf("turn on %v in the global layer: %v", names, err)
	}
}

// minorOf returns the minor version of patch, like 8.5 for 8.5.13.
func minorOf(patch string) string {
	return patch[:strings.LastIndex(patch, ".")]
}

// unpack takes away the php.exe of the build of minor in the phpv folder of m,
// which leaves that version damaged.
func unpack(t *testing.T, m machine, minor string) {
	t.Helper()

	if err := os.Remove(filepath.Join(m.home.VersionsDir(), minor, "php.exe")); err != nil {
		t.Fatalf("take php.exe away from %s: %v", minor, err)
	}
}

// behindScene is the approved machine with 8.4 and Composer one release behind
// what is published, which an update brings.
func behindScene() scene {
	s := approvedScene()
	s.installed = map[string]string{"8.5": "8.5.13", "8.4": "8.4.27"}
	s.published[2].zip = true
	s.composer = "2.10.1"

	return s
}

// turnOnIn turns the extensions on in the layer of the minor version, as
// phpv ext enable --php does.
func turnOnIn(t *testing.T, service *phpini.Service, minor string, names []string) {
	t.Helper()

	request := phpini.ExtensionRequest{Version: minor, Names: names, State: phpini.ExtensionOn}
	if _, err := service.SetExtensions(t.Context(), request); err != nil {
		t.Fatalf("turn on %v in the layer of %s: %v", names, minor, err)
	}
}

// turnOff turns the extensions off in the layer of the version minor, as phpv ext
// disable --php does.
func turnOff(t *testing.T, service *phpini.Service, minor string, names []string) {
	t.Helper()

	request := phpini.ExtensionRequest{Version: minor, Names: names, State: phpini.ExtensionOff}
	if _, err := service.SetExtensions(t.Context(), request); err != nil {
		t.Fatalf("turn off %v in the layer of %s: %v", names, minor, err)
	}
}
