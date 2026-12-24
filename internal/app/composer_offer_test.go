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
	return consoletest.Question("Composer is not installed. Install it now?", "[yes/no]")
}

// firstInstallMachine returns a machine with no PHP, served a build of
// 8.5.13 by a fake downloads.php.net, and a fake getcomposer.org of
// composerMachine, and the URL that serves the build.
func firstInstallMachine(t *testing.T) (m machine, composerServer *composertest.Server, source string) {
	t.Helper()

	m, composerServer = composerMachine(t)

	build := fakeBuild(t, "8.5.13", "")
	m, server := m.serve(t, build)

	return m, composerServer, server.URL + build.Path()
}

func TestInstall_OffersComposerAfterTheVersionAndInstallsItOnYes(t *testing.T) {
	t.Parallel()

	m, _, _ := firstInstallMachine(t)
	m.typed = typed("y\n")

	install := []string{"install", "8.5"}
	got := m.run(install...)
	assertShows(t, install, got, 0,
		"DONE PHP 8.5.13 is the active version in every terminal.", "Download composer.phar", "DONE Composer 2.11.4 installed.")

	if !strings.HasSuffix(got.stderr, composerQuestion()) {
		t.Errorf("phpv install 8.5 asked %q on stderr, want it to end with the question %q", got.stderr, composerQuestion())
	}

	if content := pharOf(t, m); content != string(composertest.Release{Version: "2.11.4"}.Content()) {
		t.Errorf("composer.phar = %q, want the file of 2.11.4", content)
	}
}

func TestInstall_ComposerAnsweredNoIsLeftAloneAndAskedAgainNextTime(t *testing.T) {
	t.Parallel()

	m, server, _ := firstInstallMachine(t)
	m.typed = typed("n\n")

	install := []string{"install", "8.5"}
	got := m.run(install...)
	assertShows(t, install, got, 0, "DONE PHP 8.5.13 installed.")

	if strings.Contains(got.stdout, "Composer 2.11.4") || !strings.HasSuffix(got.stderr, composerQuestion()) {
		t.Errorf("phpv install 8.5 answered no = %+v, want no Composer and the question %q on stderr", got, composerQuestion())
	}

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

	m, _, source := firstInstallMachine(t)

	assertJSON(t, m, []string{"install", "8.5", "--yes"}, 0, map[string]any{
		"minor": "8.5", "patch": "8.5.13", "path": m.version("8.5"), "already_installed": false, "repaired": false, "backup": nil, "activated": true, "active": true, "source": source,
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

	m, server, _ := firstInstallMachine(t)
	m.typed = typed("y\n")
	server.Fail("/versions", composertest.ServerError)

	install := []string{"install", "8.5"}
	got := m.run(install...)
	assertShows(t, install, got, 0,
		"DONE PHP 8.5.13 is the active version in every terminal.",
		"WARNING Could not download "+server.URL+"/versions.", "→ Try again with phpv install composer")

	if strings.Contains(got.stderr, "ERROR") {
		t.Errorf("phpv install 8.5 with a Composer that fails printed %q on stderr, want the warning on stdout only", got.stderr)
	}
}

func TestUpdate_UpdatesComposerOnlyWhenNoVersionIsNamed(t *testing.T) {
	t.Parallel()

	m, _, _ := outdatedMachine(t)

	composerServer := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	m.composerURL = composerServer.URL
	writePharOf(t, m, "a composer.phar of a version that phpv cannot read")

	one := m.run("update", "8.4")
	assertShows(t, []string{"update", "8.4"}, one, 0, "8.4.15 → 8.4.16 UPDATED", "DONE 1 update installed.")

	if strings.Contains(one.stdout, "Composer") {
		t.Errorf("phpv update 8.4 printed %q, want nothing about Composer", one.stdout)
	}

	if requests := composerServer.Requests(); len(requests) != 0 {
		t.Fatalf("phpv update 8.4 sent %v to getcomposer.org, want no request: it leaves Composer alone", requests)
	}

	assertShows(t, []string{"update"}, m.run("update"), 0,
		"PHP 8.4 8.4.16 UP TO DATE", "PHP 8.5 8.5.12 → 8.5.13 UPDATED", "Composer 2.11.4 UPDATED", "DONE 2 updates installed.")
}
