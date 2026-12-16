package phpini

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
)

func TestKeepIni_NeverWritesOverABackup(t *testing.T) {
	t.Parallel()

	b := build{minor: "8.5", dir: t.TempDir()}
	path := func(name string) string { return filepath.Join(b.dir, name) }

	steps := []struct {
		text string
		want keptIni
	}{
		{text: "first", want: keptIni{path: path("php.ini.phpv-bak"), created: true}},
		{text: "second", want: keptIni{path: path("php.ini.phpv-bak.2"), created: true}},
		{text: "third", want: keptIni{path: path("php.ini.phpv-bak.3"), created: true}},
		// A text that a backup holds already needs no other file.
		{text: "second", want: keptIni{path: path("php.ini.phpv-bak.2")}},
	}

	for _, step := range steps {
		got, err := keepIni(home.Home{}, b, []byte(step.text))
		if err != nil {
			t.Fatalf("keepIni(%q) error = %v", step.text, err)
		}

		if got != step.want {
			t.Errorf("keepIni(%q) = %+v, want %+v", step.text, got, step.want)
		}
	}

	kept := map[string]string{}
	for _, name := range []string{"php.ini.phpv-bak", "php.ini.phpv-bak.2", "php.ini.phpv-bak.3"} {
		kept[name] = string(readFile(t, path(name)))
	}

	want := map[string]string{"php.ini.phpv-bak": "first", "php.ini.phpv-bak.2": "second", "php.ini.phpv-bak.3": "third"}
	if diff := cmp.Diff(want, kept); diff != "" {
		t.Errorf("the backups (-want +got):\n%s", diff)
	}
}

func TestKeepIni_StopsAtABackupItCannotRead(t *testing.T) {
	t.Parallel()

	b := build{minor: "8.5", dir: t.TempDir()}
	if err := os.Mkdir(backupPath(b, 1), 0o750); err != nil {
		t.Fatal(err)
	}

	if got, err := keepIni(home.Home{}, b, []byte("text")); err == nil {
		t.Errorf("keepIni over a folder = %+v, want an error", got)
	}
}

func TestIsBackup_TellsTheBackupsFromThePHPIni(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]bool{
		"php.ini.phpv-bak": true, "php.ini.phpv-bak.12": true, "php.ini": false, "php.ini-development": false,
	} {
		if got := IsBackup(name); got != want {
			t.Errorf("IsBackup(%q) = %t, want %t", name, got, want)
		}
	}
}
