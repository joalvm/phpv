package setup

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
)

func TestMain(m *testing.M) {
	flag.Bool("update", false, "rewrite the golden files of the tests")
	m.Run()
}

// fixture is a phpv folder of a test, with the binary of phpv that runs and
// a count of the broadcasts that a run sends.
type fixture struct {
	home       home.Home
	exe        string
	env        map[string]string
	broadcasts *int
	options    Options
}

// newFixture returns a fixture whose phpv folder has a space and non-ASCII
// letters in its path, whose binary is a file of its own and whose process
// environment has an empty PATH. The user environment is the key that the
// test gives, "" for none.
func newFixture(t *testing.T, userEnvKey string) fixture {
	t.Helper()

	return newFixtureAt(t, filepath.Join(t.TempDir(), "phpv ñandú"), userEnvKey)
}

// newFixtureAt is newFixture with the phpv folder at root, for a test that
// needs it beside or inside another folder.
func newFixtureAt(t *testing.T, root, userEnvKey string) fixture {
	t.Helper()

	h := home.New(root, home.Options{})

	exe := filepath.Join(t.TempDir(), "phpv.exe")
	if err := os.WriteFile(exe, []byte("the phpv binary"), 0o700); err != nil {
		t.Fatal(err)
	}

	f := fixture{home: h, exe: exe, env: map[string]string{}, broadcasts: new(int)}
	f.options = Options{
		Composer:   composer.New(h, download.New(download.Options{}), ""),
		UserEnvKey: userEnvKey,
		Broadcast: func() error {
			*f.broadcasts++

			return nil
		},
		Executable: exe,
		Version:    "v0.1.0",
		Getenv:     func(name string) string { return f.env[name] },
	}

	return f
}

// service returns the Service of the fixture.
func (f fixture) service() *Service {
	return New(f.home, f.options)
}

// installComposer writes composer.phar in the folder of Composer, as phpv
// install composer leaves it: a run of phpv setup copies the launcher of
// Composer only then.
func (f fixture) installComposer(t *testing.T) {
	t.Helper()

	if err := os.MkdirAll(f.home.ComposerDir(), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(f.home.ComposerPharPath(), []byte("composer.phar"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// phpvFolders returns the entries that phpv setup puts in the user PATH, as
// they stand in it: bin, current and the commands of the global packages.
func phpvFolders(h home.Home) []string {
	return []string{h.BinDir(), h.CurrentPath(), h.ComposerBinDir()}
}

// phpvPath returns phpvFolders joined as a PATH.
func phpvPath(h home.Home) string {
	return strings.Join(phpvFolders(h), ";")
}
