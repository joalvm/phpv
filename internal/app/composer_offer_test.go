package app_test

import (
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/console/consoletest"
)

// composerQuestion is what phpv install prints on stderr to ask whether to
// install Composer, with the line of the arrow that waits for the answer.
func composerQuestion() string {
	return consoletest.Question("Composer is not installed; install it now?", "[yes/no]")
}

// firstInstallMachine returns a machine with no PHP, served a build of
// 8.5.13 by a fake downloads.php.net, and a fake getcomposer.org of
// composerMachine, with the build's download line and its notice of the
// intl extension that stands before anything about Composer.
func firstInstallMachine(t *testing.T) (m machine, composerServer *composertest.Server, phpLines string) {
	t.Helper()

	m, composerServer = composerMachine(t)

	build := fakeBuild(t, "8.5.13", "")
	m, server := m.serve(t, build)

	phpLines = "Downloading " + server.URL + build.Path() + ".\n" +
		"PHP 8.5 skips intl, which the global layer turns on: its build has no php_intl.dll.\n"

	return m, composerServer, phpLines
}

func TestInstall_OffersComposerAfterTheVersionAndInstallsItOnYes(t *testing.T) {
	t.Parallel()

	m, server, phpLines := firstInstallMachine(t)
	m.typed = typed("y\n")

	install := []string{"install", "8.5"}
	assertOutput(t, install, m.run(install...), run{
		stdout: "Installed PHP 8.5.13 in " + m.version("8.5") + ".\nPHP 8.5 is the active version now.\nInstalled Composer 2.11.4.\n",
		stderr: phpLines + composerQuestion() + "Downloading " + server.URL + "/download/2.11.4/composer.phar.\n",
	})

	if content := pharOf(t, m); content != string(composertest.Release{Version: "2.11.4"}.Content()) {
		t.Errorf("composer.phar = %q, want the file of 2.11.4", content)
	}
}

func TestInstall_ComposerAnsweredNoIsLeftAloneAndAskedAgainNextTime(t *testing.T) {
	t.Parallel()

	m, server, phpLines := firstInstallMachine(t)
	m.typed = typed("n\n")

	install := []string{"install", "8.5"}
	assertOutput(t, install, m.run(install...), run{
		stdout: "Installed PHP 8.5.13 in " + m.version("8.5") + ".\nPHP 8.5 is the active version now.\n",
		stderr: phpLines + composerQuestion(),
	})

	again := m.run(install...)
	if again.code != 0 || again.stderr != composerQuestion() {
		t.Errorf("phpv install 8.5 again = exit %d, stderr %q, want exit 0 and the question %q", again.code, again.stderr, composerQuestion())
	}

	if requests := server.Requests(); len(requests) != 0 {
		t.Errorf("the server got %v, want no request: the user said no", requests)
	}
}

func TestInstall_YesInstallsComposerWithoutAskingAndAJSONResultSaysSo(t *testing.T) {
	t.Parallel()

	m, _, phpLines := firstInstallMachine(t)

	// The first line of phpLines announces the URL that serves the build.
	source := strings.TrimPrefix(strings.SplitN(phpLines, ".\n", 2)[0], "Downloading ")

	assertJSON(t, m, []string{"install", "8.5", "--yes"}, 0, map[string]any{
		"minor": "8.5", "patch": "8.5.13", "path": m.version("8.5"), "already_installed": false, "active": true, "source": source,
		"notices":    []any{map[string]any{"code": "missing_dll", "extension": "intl"}},
		"vc_runtime": servedRuntime(),
		"composer":   map[string]any{"outcome": "installed", "version": "2.11.4"},
	})

	if content := pharOf(t, m); content != string(composertest.Release{Version: "2.11.4"}.Content()) {
		t.Errorf("composer.phar = %q, want the file of 2.11.4", content)
	}
}

func TestInstall_ComposerThatCannotBeInstalledOnlyWarns(t *testing.T) {
	t.Parallel()

	m, server, phpLines := firstInstallMachine(t)
	m.typed = typed("y\n")
	server.Fail("/versions", composertest.ServerError)

	install := []string{"install", "8.5"}
	assertOutput(t, install, m.run(install...), run{
		stdout: "Installed PHP 8.5.13 in " + m.version("8.5") + ".\nPHP 8.5 is the active version now.\n",
		stderr: phpLines + composerQuestion() +
			"\n  ERROR  Could not download " + server.URL + "/versions.\n" +
			"phpv left Composer as it was. Run phpv composer install to try again.\n",
	})
}

func TestUpdate_UpdatesComposerOnlyWhenNoVersionIsNamed(t *testing.T) {
	t.Parallel()

	m, phpServer, builds := outdatedMachine(t)

	composerServer := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	m.composerURL = composerServer.URL
	writePharOf(t, m, "a composer.phar of a version that phpv cannot read")

	assertOutput(t, []string{"update", "8.4"}, m.run("update", "8.4"), run{
		stdout: "Updated PHP 8.4 from 8.4.15 to 8.4.16.\n",
		stderr: "Downloading " + phpServer.URL + builds[0].Path() + ".\n",
	})

	if requests := composerServer.Requests(); len(requests) != 0 {
		t.Fatalf("phpv update 8.4 sent %v to getcomposer.org, want no request: it leaves Composer alone", requests)
	}

	assertOutput(t, []string{"update"}, m.run("update"), run{
		stdout: "PHP 8.4 is up to date: 8.4.16.\nUpdated PHP 8.5 from 8.5.12 to 8.5.13.\n" +
			"Replaced composer.phar, whose version phpv could not read, with Composer 2.11.4.\n",
		stderr: "Downloading " + phpServer.URL + builds[1].Path() + ".\n" +
			"Downloading " + composerServer.URL + "/download/2.11.4/composer.phar.\n",
	})
}
