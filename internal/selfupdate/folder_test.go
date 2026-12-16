package selfupdate

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
)

func TestRun_AFolderThatRefusesANewFileStopsTheUpdateBeforeAnyZip(t *testing.T) {
	t.Parallel()

	u := newUpdate(t, "v0.1.0", "v0.1.1").withLauncher(t, "v0.1.0")
	dir := filepath.Dir(u.exe)
	refuseNewFiles(t, dir)

	got, err := u.run(t)

	refused, ok := errAsFolderNotWritable(err)
	if !ok || refused.folder != dir || refused.err == nil {
		t.Fatalf("Run() = %+v, %v, want a *folderNotWritableError for %s with its cause", got, err, dir)
	}

	if got.Updated {
		t.Errorf("Run() = %+v, want no update", got)
	}

	if diff := cmp.Diff(u.checksumRequests(), u.server.Requests()); diff != "" {
		t.Errorf("requests of the run (-want +got):\n%s", diff)
	}

	u.assertUntouched(t)
	assertContent(t, u.home.LauncherPath(), "the old launcher")
}

func TestRun_TheNewestReleaseInAFolderThatRefusesANewFileSaysSo(t *testing.T) {
	t.Parallel()

	u := newUpdate(t, "v0.1.1", "v0.1.1")
	refuseNewFiles(t, filepath.Dir(u.exe))

	got, err := u.run(t)

	want := Result{Current: "v0.1.1", Latest: ptr("v0.1.1")}
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(Result{}), ignoreDownload()); err != nil || diff != "" {
		t.Errorf("Run() with no newer release = %+v, %v, want %+v (-want +got):\n%s", got, err, want, diff)
	}

	u.assertUntouched(t)
}

func TestCommands_AFolderThatRefusesANewFileIsAnErrorWithItsCodeAndTexts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		lang    i18n.Lang
		message string
		hint    string
	}{
		{
			name: "english", lang: i18n.English,
			message: "phpv cannot create files in %s, the folder of phpv.exe, so it cannot update itself there",
			hint:    "Run phpv self-update from a terminal that may write in that folder, or install phpv with the install script, which puts it in the phpv folder",
		},
		{
			name: "spanish", lang: i18n.Lang("es"),
			message: "phpv no puede crear archivos en %s, la carpeta de phpv.exe, así que no puede actualizarse allí",
			hint:    "Ejecuta phpv self-update desde una terminal que pueda escribir en esa carpeta, o instala phpv con el script de instalación, que lo pone en la carpeta de phpv",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			u := newUpdate(t, "v0.1.0", "v0.1.1")
			dir := filepath.Dir(u.exe)
			refuseNewFiles(t, dir)

			service := func() (*Service, error) { return New(testClient(), u.opts), nil }

			got := runCommand(t, tc.lang, service, "self-update")
			if want := (commandRun{stderr: consoletest.ErrorBlock(strings.ReplaceAll(tc.message, "%s", dir), tc.hint), code: 1}); got != want {
				t.Errorf("phpv self-update in a folder that refuses new files = %+v, want %+v", got, want)
			}

			if json := runCommand(t, tc.lang, service, "self-update", "--json"); json.code != 1 || !strings.Contains(json.stdout, `"code": "folder_not_writable"`) {
				t.Errorf("phpv self-update --json in a folder that refuses new files = %+v, want exit 1 and the code folder_not_writable", json)
			}

			u.assertUntouched(t)
		})
	}
}
