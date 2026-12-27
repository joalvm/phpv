package syncwindow

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
	"github.com/joalvm/phpv/internal/versions"
)

// stand is what the box of PHP reads and changes: the patches of the other
// versions that are installed, the ones that downloads.php.net publishes, with
// the state of the support of their minor versions, and how a test makes a
// change fail.
type stand struct {
	installed []string
	published []string
	support   map[string]string

	// damaged are installed versions without their php.exe.
	damaged []string

	// server gives the address that stands for downloads.php.net, so a test
	// stands between the window and it; nil is the fake server itself.
	server func(*phpbuildtest.Server) string

	// options changes what the versions of the window are made of.
	options func(*versions.Options)
}

// put installs the versions of st in h besides the active one.
func (st stand) put(t *testing.T, h home.Home) {
	t.Helper()

	for _, patch := range slices.Concat(st.installed, st.damaged) {
		dir, err := h.VersionPath(minorOf(patch))
		if err != nil {
			t.Fatalf("VersionPath() error = %v", err)
		}

		if err := os.MkdirAll(filepath.Join(dir, "ext"), 0o750); err != nil {
			t.Fatalf("create the folders of %s: %v", dir, err)
		}

		writeFile(t, filepath.Join(dir, "php.ini-development"), "[PHP]\n")
		writeFile(t, filepath.Join(dir, productVersionFile), patch)

		if !slices.Contains(st.damaged, patch) {
			linkPHP(t, dir)
		}
	}
}

// versionsOf returns the versions of h over a fake downloads.php.net that
// publishes the patches of st, each with a zip that installs.
func (st stand) versionsOf(t *testing.T, h home.Home, phar *composer.Service) *versions.Service {
	t.Helper()

	program, err := os.ReadFile(phpexectest.Build(t))
	if err != nil {
		t.Fatalf("read the fake PHP: %v", err)
	}

	builds := make([]phpbuildtest.Build, 0, len(st.published))
	for _, patch := range st.published {
		files := map[string][]byte{
			"php.ini-development": []byte("[PHP]\n\nengine = On\n"),
			productVersionFile:    []byte(patch),
			"ext/php_gd.dll":      platformtest.PE{Exports: []string{"get_module"}}.Bytes("php_gd.dll"),
		}
		for _, name := range slices.Compact([]string{"php.exe", "php"}) {
			files[name] = program
		}

		builds = append(builds, phpbuildtest.Build{Version: patch, Compiler: "vs17", Files: files})
	}

	server := phpbuildtest.NewServer(t, builds...)

	server.SetSupport(t, st.support)

	downloads := server.URL
	if st.server != nil {
		downloads = st.server(server)
	}

	options := versions.Options{
		ProductVersion: readProductVersion,
		CheckVCRuntime: enoughRuntime,
		Client:         download.New(download.Options{Backoff: time.Millisecond}),
		Sources:        phpbuild.Sources{Downloads: downloads, Branches: server.BranchesURL()},
		Composer:       phar,
	}
	if st.options != nil {
		st.options(&options)
	}

	return versions.New(h, options)
}

// enoughRuntime is a VC++ runtime that serves every PHP.
func enoughRuntime(string) (platform.VCRuntime, error) {
	return platform.VCRuntime{
		Needed:    platform.LinkerVersion{Major: 14, Minor: 40},
		Installed: platform.LinkerVersion{Major: 14, Minor: 44},
		Enough:    true,
	}, nil
}

// linkPHP puts the fake PHP in dir.
func linkPHP(t *testing.T, dir string) {
	t.Helper()

	for _, name := range []string{"php.exe", "php"} {
		if err := os.Link(phpexectest.Build(t), filepath.Join(dir, name)); err != nil {
			t.Fatalf("link the fake PHP: %v", err)
		}
	}
}

// minorOf returns the minor version of patch, like 8.5 of 8.5.13.
func minorOf(patch string) string {
	v, err := phpbuild.ParseVersion(patch)
	if err != nil {
		return patch
	}

	return fmt.Sprintf("%d.%d", v.Major, v.Minor)
}

// unreachable stands for downloads.php.net when there is no network.
func unreachable(*phpbuildtest.Server) string {
	return "http://127.0.0.1:1"
}
