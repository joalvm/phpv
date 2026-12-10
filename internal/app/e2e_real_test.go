//go:build e2e && windows

// The real end-to-end tests run phpv against downloads.php.net, the real
// PHP builds and the real system functions of this machine. They
// download three builds of 26 to 36 MB each, so they run in e2e-real.yml
// and on purpose, never in ci.yml:
//
//	go test -tags e2e -count=1 -run '^TestRealPHP_' ./internal/app
//
// With PHPV_E2E_ZIPS naming a folder, the zips stay there between runs.

package app_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/app"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/platform"
)

// zipsVariable names the folder where the real end-to-end tests keep the
// zips of the PHP builds between runs. Without it, nothing is cached.
const zipsVariable = "PHPV_E2E_ZIPS"

// realSettings is the [settings] table of the global layer of the real
// end-to-end tests: one setting for each side of the spec's Rendering
// php.ini, Values, each on a string directive that PHP does not check
// when it starts.
const realSettings = `user_agent = "E_ALL & ~(E_NOTICE | E_DEPRECATED)"
"mail.log" = 'C:\Program Files (x86)\php\mail.log'
"session.save_path" = '\\server\share\sessions'
sendmail_from = '$HOME, ${HOME} and C:\$x'
doc_root = 'C:\php\www\'
`

// realExtensions are the extensions of the global layer of the real
// end-to-end tests: those of the first global layer.
func realExtensions() []string {
	return []string{"curl", "fileinfo", "intl", "mbstring", "openssl", "sodium", "zip"}
}

// realBuild is what the real end-to-end tests know of the build of a PHP
// version, as checked on 2026-12-10.
type realBuild struct {
	// allErrors is E_ALL: 32767 in PHP 7.4, and 30719 from 8.4 on, which
	// took E_STRICT out of it.
	allErrors int
	// builtIn are the extensions of the global layer that php.exe has
	// built in, with no DLL in ext: phpv skips them with a notice, and
	// php -m lists them all the same.
	builtIn []string
}

// realBuilds returns what the real end-to-end tests know of the build of
// each version they install.
func realBuilds() map[string]realBuild {
	return map[string]realBuild{
		"7.4": {allErrors: 32767, builtIn: []string{"zip"}},
		"8.4": {allErrors: 30719},
		"8.5": {allErrors: 30719},
	}
}

// readBack is each setting of realSettings as PHP minor must read it: the
// expression as its number, and every other value as written.
func readBack(minor string) map[string]string {
	const eNotice, eDeprecated = 8, 8192

	return map[string]string{
		"user_agent":        strconv.Itoa(realBuilds()[minor].allErrors &^ (eNotice | eDeprecated)),
		"mail.log":          `C:\Program Files (x86)\php\mail.log`,
		"session.save_path": `\\server\share\sessions`,
		"sendmail_from":     `$HOME, ${HOME} and C:\$x`,
		"doc_root":          `C:\php\www\`,
	}
}

func TestRealPHP_InstallsSwitchesUpdatesAndUninstallsVersions(t *testing.T) {
	t.Parallel()

	// A letter beyond ASCII in the phpv folder, as in C:\Users\José.
	root := filepath.Join(t.TempDir(), "phpv José")
	writeRealLayer(t, root)

	phpv := realPHPV(t, root, startZipCache(t))
	patches := map[string]string{
		"8.4": installReal(t, phpv, root, "8.4", true),
		"8.5": installReal(t, phpv, root, "8.5", false),
		"7.4": installReal(t, phpv, root, "7.4", false),
	}

	assertDocument(t, phpv, []string{"use", "8.5"}, map[string]any{"minor": "8.5", "patch": patches["8.5"], "path_warning": "", "other_php": ""})

	if got := phpv("current"); got.code != 0 || got.stdout != patches["8.5"]+"\n" || got.stderr != "" {
		t.Errorf("phpv current = exit %d, stdout %q, stderr %q, want %q and exit 0", got.code, got.stdout, got.stderr, patches["8.5"]+"\n")
	}

	assertDocument(t, phpv, []string{"list"}, map[string]any{"versions": []any{
		map[string]any{"minor": "7.4", "patch": patches["7.4"], "active": false},
		map[string]any{"minor": "8.4", "patch": patches["8.4"], "active": false},
		map[string]any{"minor": "8.5", "patch": patches["8.5"], "active": true},
	}})

	// The active version, through current, and the other ones.
	assertPHPReadsTheLayer(t, filepath.Join(root, "current"), "8.5")
	assertPHPReadsTheLayer(t, filepath.Join(root, "versions", "8.4"), "8.4")
	assertPHPReadsTheLayer(t, filepath.Join(root, "versions", "7.4"), "7.4")

	assertRemote(t, phpv, patches)
	assertUpToDate(t, phpv, patches)

	assertDocument(t, phpv, []string{"uninstall", "8.4"}, map[string]any{"minor": "8.4", "removed": true})

	if _, err := os.Stat(filepath.Join(root, "versions", "8.4")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat of the folder of 8.4 after phpv uninstall 8.4 = %v, want it gone", err)
	}

	assertDocument(t, phpv, []string{"list"}, map[string]any{"versions": []any{
		map[string]any{"minor": "7.4", "patch": patches["7.4"], "active": false},
		map[string]any{"minor": "8.5", "patch": patches["8.5"], "active": true},
	}})
}

// writeRealLayer writes the global layer of the real end-to-end tests to
// root before the first install, which keeps it.
func writeRealLayer(t *testing.T, root string) {
	t.Helper()

	var layer strings.Builder

	layer.WriteString("[extensions]\n")

	for _, extension := range realExtensions() {
		fmt.Fprintf(&layer, "%s = true\n", extension)
	}

	layer.WriteString("\n[settings]\n" + realSettings)

	if err := os.MkdirAll(filepath.Join(root, "config"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, "config", "global.toml"), []byte(layer.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

// realPHPV returns a run of phpv in-process with the real system
// functions of this machine, the phpv folder root, a PATH that holds only
// its current folder, and the PHP builds of downloadsURL. No run answers
// a question with yes: stdin is no terminal and no test passes --yes.
// Even so, the elevated run fails the test instead of starting the VC++
// installer.
func realPHPV(t *testing.T, root, downloadsURL string) func(args ...string) run {
	t.Helper()

	env := map[string]string{"PHPV_HOME": root, "PATH": filepath.Join(root, "current"), "PHPV_LANG": "en"}

	return func(args ...string) run {
		return runDeps(app.Deps{
			Args:            args,
			Stdin:           strings.NewReader(""),
			Getenv:          func(name string) string { return env[name] },
			ProductVersion:  platform.ReadProductVersion,
			CheckVCRuntime:  platform.CheckSystemVCRuntime,
			VerifySignature: platform.VerifySignature,
			RunElevated: func(path string, _ []string) (int, error) {
				t.Errorf("phpv ran %s as administrator: no real end-to-end test runs the VC++ installer", path)

				return 0, errors.New("the real end-to-end tests never run a program as administrator")
			},
			DownloadsURL: downloadsURL,
		})
	}
}

// runJSON runs phpv args --json and returns the object it prints. It
// fails the test unless phpv exits with 0 and prints nothing on stderr.
func runJSON(t *testing.T, phpv func(args ...string) run, args ...string) map[string]any {
	t.Helper()

	got := phpv(slices.Concat(args, []string{"--json"})...)

	var document map[string]any
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil || got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv %s --json = exit %d, stdout %q, stderr %q, want exit 0, a JSON object and nothing on stderr: %v",
			strings.Join(args, " "), got.code, got.stdout, got.stderr, err)
	}

	return document
}

// assertDocument fails the test unless phpv args --json exits with 0 and
// prints want.
func assertDocument(t *testing.T, phpv func(args ...string) run, args []string, want map[string]any) {
	t.Helper()

	if diff := cmp.Diff(want, runJSON(t, phpv, args...)); diff != "" {
		t.Errorf("phpv %s --json (-want +got):\n%s", strings.Join(args, " "), diff)
	}
}

// installReal runs phpv install minor --json, checks what it prints, with
// a notice for each extension that the build has built in, and returns the
// installed patch.
func installReal(t *testing.T, phpv func(args ...string) run, root, minor string, active bool) string {
	t.Helper()

	got := runJSON(t, phpv, "install", minor)
	patch := patchOf(t, minor, got["patch"])
	assertRuntimeServes(t, "install "+minor, got["vc_runtime"])
	t.Logf("phpv install %s installed PHP %s, with the VC++ runtime %v", minor, patch, got["vc_runtime"])

	notices := []any{}
	for _, extension := range realBuilds()[minor].builtIn {
		notices = append(notices, map[string]any{"code": "missing_dll", "extension": extension})
	}

	want := map[string]any{
		"minor": minor, "patch": patch, "path": filepath.Join(root, "versions", minor),
		"already_installed": false, "active": active, "notices": notices, "vc_runtime": got["vc_runtime"],
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("phpv install %s --json (-want +got):\n%s", minor, diff)
	}

	return patch
}

// patchOf returns value as a patch of minor, like 8.5.13, and fails the
// test when it is none.
func patchOf(t *testing.T, minor string, value any) string {
	t.Helper()

	patch, _ := value.(string)
	if !regexp.MustCompile(`^` + regexp.QuoteMeta(minor) + `\.\d+$`).MatchString(patch) {
		t.Fatalf("phpv printed the patch %v of PHP %s, want one like %s.13", value, minor, minor)
	}

	return patch
}

// assertRuntimeServes fails the test unless the vc_runtime of a phpv
// command says that Windows has the VC++ runtime that PHP needs, which a
// real PHP needs to start at all, so phpv offered nothing.
func assertRuntimeServes(t *testing.T, command string, value any) {
	t.Helper()

	vc, _ := value.(map[string]any)
	needed, _ := vc["needed"].(string)
	installed, _ := vc["installed"].(string)
	version := regexp.MustCompile(`^\d+\.\d+$`)

	if !version.MatchString(needed) || !version.MatchString(installed) || vc["enough"] != true || vc["outcome"] != "" {
		t.Errorf("phpv %s --json has the vc_runtime %v, want the runtime that PHP needs, the one Windows has, enough and no outcome", command, value)
	}
}

// assertRemote checks phpv list --remote: the installed versions with
// their patch, and the latest patch of each, which for 7.4, out of
// support, is its last one.
func assertRemote(t *testing.T, phpv func(args ...string) run, patches map[string]string) {
	t.Helper()

	got := map[string]any{}

	entries, _ := runJSON(t, phpv, "list", "--remote")["versions"].([]any)
	for _, entry := range entries {
		fields, _ := entry.(map[string]any)
		if minor, _ := fields["minor"].(string); minor == "7.4" || minor == "8.4" || minor == "8.5" {
			got[minor] = entry
		}
	}

	want := map[string]any{
		"7.4": map[string]any{"minor": "7.4", "patch": "7.4.33", "installed_patch": patches["7.4"]},
		"8.4": map[string]any{"minor": "8.4", "patch": patches["8.4"], "installed_patch": patches["8.4"]},
		"8.5": map[string]any{"minor": "8.5", "patch": patches["8.5"], "installed_patch": patches["8.5"]},
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("phpv list --remote --json, its 7.4, 8.4 and 8.5 (-want +got):\n%s", diff)
	}
}

// assertUpToDate checks that phpv update finds every version at the patch
// that phpv install just put in place.
func assertUpToDate(t *testing.T, phpv func(args ...string) run, patches map[string]string) {
	t.Helper()

	got := runJSON(t, phpv, "update")
	assertRuntimeServes(t, "update", got["vc_runtime"])

	want := map[string]any{
		"versions": []any{
			map[string]any{"minor": "7.4", "from": patches["7.4"], "to": patches["7.4"], "status": "current", "notices": []any{}, "aside_later": ""},
			map[string]any{"minor": "8.4", "from": patches["8.4"], "to": patches["8.4"], "status": "current", "notices": []any{}, "aside_later": ""},
			map[string]any{"minor": "8.5", "from": patches["8.5"], "to": patches["8.5"], "status": "current", "notices": []any{}, "aside_later": ""},
		},
		"vc_runtime": got["vc_runtime"],
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("phpv update --json (-want +got):\n%s", diff)
	}
}

// assertPHPReadsTheLayer runs the php.exe of a folder of PHP minor with
// its php.ini through phpexec: php -m must list each extension of the
// global layer, and PHP must read each setting as readBack says.
func assertPHPReadsTheLayer(t *testing.T, folder, minor string) {
	t.Helper()

	php := phpexec.New(filepath.Join(folder, "php.exe"))
	ini := filepath.Join(folder, "php.ini")

	modules, err := php.Modules(t.Context(), ini)
	if err != nil {
		t.Fatalf("php -m in %s: %v", folder, err)
	}

	for _, extension := range realExtensions() {
		if !slices.Contains(modules, extension) {
			t.Errorf("php -m in %s lists %v, without %s", folder, modules, extension)
		}
	}

	settings, err := php.Settings(t.Context(), ini)
	if err != nil {
		t.Fatalf("read the settings of PHP in %s: %v", folder, err)
	}

	for directive, want := range readBack(minor) {
		if got := settings[directive]; got != want {
			t.Errorf("PHP in %s reads %s as %q, want %q", folder, directive, got, want)
		}
	}
}

// zipCache is a local proxy in front of downloads.php.net. It passes
// every request through, and keeps each zip in dir, when dir is not "",
// so a later run reads it from there. phpv checks a zip from the cache
// against the live sha256sum.txt all the same: the listings and the
// checksums are never cached.
type zipCache struct {
	t     *testing.T
	dir   string
	proxy *httputil.ReverseProxy

	mu   sync.Mutex
	used map[string]bool
	hits int
}

// startZipCache starts the proxy and returns the base URL of the PHP
// builds behind it, as phpbuild.DownloadsURL is the base URL of the real
// ones.
func startZipCache(t *testing.T) string {
	t.Helper()

	upstream, err := url.Parse(phpbuild.DownloadsURL)
	if err != nil {
		t.Fatal(err)
	}

	c := &zipCache{t: t, dir: os.Getenv(zipsVariable), used: map[string]bool{}}
	if c.dir != "" {
		if err := os.MkdirAll(c.dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	c.proxy = &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(&url.URL{Scheme: upstream.Scheme, Host: upstream.Host})
		},
		ModifyResponse: c.keep,
	}

	server := httptest.NewServer(c)

	t.Cleanup(func() {
		server.Close()
		c.tidy()
	})

	return server.URL + upstream.Path
}

func (c *zipCache) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name, ok := zipName(r)
	if !ok {
		c.proxy.ServeHTTP(w, r)

		return
	}

	cached := c.cached(name)
	if cached == "" {
		c.t.Logf("%s comes from downloads.php.net", name)
		c.proxy.ServeHTTP(w, r)

		return
	}

	c.t.Logf("%s comes from the cache", name)
	http.ServeFile(w, r, cached)
}

// zipName returns the name of the zip that r asks for, and whether r asks
// for one: a GET of a plain file name that ends in .zip.
func zipName(r *http.Request) (string, bool) {
	name := path.Base(r.URL.Path)

	return name, r.Method == http.MethodGet && filepath.Ext(name) == ".zip" && filepath.Base(name) == name
}

// cached notes that phpv asked for the zip name, and returns where the
// cache holds it, or "" when it does not.
func (c *zipCache) cached(name string) string {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.used[name] = true

	if c.dir == "" {
		return ""
	}

	cached := filepath.Join(c.dir, name)
	if info, err := os.Stat(cached); err != nil || !info.Mode().IsRegular() {
		return ""
	}

	c.hits++

	return cached
}

// keep makes the body of a whole zip from downloads.php.net go to the
// cache too, as the proxy passes it to phpv.
func (c *zipCache) keep(resp *http.Response) error {
	name, ok := zipName(resp.Request)
	if c.dir == "" || !ok || resp.StatusCode != http.StatusOK {
		return nil
	}

	dest := filepath.Join(c.dir, name)

	part, err := os.Create(dest + ".part")
	if err != nil {
		return fmt.Errorf("start the cached copy of %s: %w", name, err)
	}

	resp.Body = &teeBody{body: resp.Body, part: part, dest: dest, t: c.t}

	return nil
}

// tidy leaves in the cache the zips of a run that passed, and only them.
// After a failure it drops the zips that the run used instead, so one
// that may have caused it comes from downloads.php.net next time.
func (c *zipCache) tidy() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.dir == "" {
		c.t.Logf("%s is not set, so the %d zips came from downloads.php.net", zipsVariable, len(c.used))

		return
	}

	entries, err := os.ReadDir(c.dir)
	if err != nil {
		c.t.Errorf("read the cache of zips: %v", err)

		return
	}

	for _, entry := range entries {
		if c.used[entry.Name()] == c.t.Failed() {
			if err := os.Remove(filepath.Join(c.dir, entry.Name())); err != nil {
				c.t.Errorf("tidy the cache of zips: %v", err)
			}
		}
	}

	c.t.Logf("%d of %d zips came from the cache in %s", c.hits, len(c.used), c.dir)
}

// teeBody writes a zip to part as the proxy reads it, and renames part to
// dest once the whole zip arrived. A cut zip leaves nothing behind.
type teeBody struct {
	body  io.ReadCloser
	part  *os.File
	dest  string
	t     *testing.T
	whole bool
	err   error
}

func (b *teeBody) Read(p []byte) (int, error) {
	n, err := b.body.Read(p)
	if n > 0 && b.err == nil {
		_, b.err = b.part.Write(p[:n])
	}

	if errors.Is(err, io.EOF) {
		b.whole = true
	}

	return n, err
}

func (b *teeBody) Close() error {
	err := errors.Join(b.body.Close(), b.part.Close())

	if b.whole && b.err == nil && err == nil {
		err = os.Rename(b.part.Name(), b.dest)
	} else {
		err = errors.Join(err, b.err, os.Remove(b.part.Name()))
	}

	if err != nil {
		b.t.Errorf("keep %s in the cache of zips: %v", filepath.Base(b.dest), err)
	}

	return err
}
