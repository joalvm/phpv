package versions

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// remoteBuilds are the builds of a fake downloads.php.net that publishes
// 7.4.33, 8.4.16 and 8.5.13.
func remoteBuilds() []phpbuildtest.Build {
	return []phpbuildtest.Build{
		{Version: "7.4.33", Compiler: "vc15", Archived: true},
		{Version: "8.4.16", Compiler: "vs17"},
		{Version: "8.5.13", Compiler: "vs17"},
	}
}

// remoteServer is a fake downloads.php.net that publishes remoteBuilds.
func remoteServer(t *testing.T) *phpbuildtest.Server {
	t.Helper()

	return phpbuildtest.NewServer(t, remoteBuilds()...)
}

// remoteService returns what builds the Service of a phpv folder with the
// installed patches of installed, which reads the builds and the support
// from sources, without a retry of a failed request.
func remoteService(t *testing.T, installed map[string]string, sources phpbuild.Sources) func() (*Service, error) {
	t.Helper()

	return remoteServiceOf(newFolder(t, installed), sources)
}

// remoteServiceOf is remoteService over the phpv folder h.
func remoteServiceOf(h home.Home, sources phpbuild.Sources) func() (*Service, error) {
	opts := Options{ProductVersion: readPatch, Client: download.New(download.Options{Retries: -1}), Sources: sources}

	return serviceOf(h, opts)
}

// manyBuilds is a fake downloads.php.net that publishes 7.4.33, 8.0.30 and
// 8.1.31, which end their life, then 8.4.16 and 8.5.13.
func manyBuilds() []phpbuildtest.Build {
	return []phpbuildtest.Build{
		{Version: "7.4.33", Compiler: "vc15", Archived: true},
		{Version: "8.0.30", Compiler: "vs16", Archived: true},
		{Version: "8.1.31", Compiler: "vs16"},
		{Version: "8.4.16", Compiler: "vs17"},
		{Version: "8.5.13", Compiler: "vs17"},
	}
}

// remoteScene returns the setup of a golden test of phpv list --remote over
// a fake downloads.php.net that publishes builds, with the support of each
// minor version in support, or with a document that fails when support is
// nil. The phpv folder has the patches of installed, and active is the
// version that current points at, when it is not empty.
func remoteScene(builds []phpbuildtest.Build, support, installed map[string]string, active string) func(t *testing.T) scene {
	return sceneOver(builds, installed, active, func(t *testing.T, server *phpbuildtest.Server) {
		t.Helper()

		if support == nil {
			server.Fail(phpbuildtest.BranchesPath, phpbuildtest.ServerError)
		} else {
			server.SetSupport(t, support)
		}
	})
}

// datedScene is remoteScene with a support document that gives the day that
// each support of branches ends.
func datedScene(builds []phpbuildtest.Build, branches []phpbuildtest.Branch, installed map[string]string, active string) func(t *testing.T) scene {
	return sceneOver(builds, installed, active, func(t *testing.T, server *phpbuildtest.Server) {
		t.Helper()

		server.SetBranches(t, branches...)
	})
}

// sceneOver is remoteScene with the support document that serve sets on the
// server.
func sceneOver(
	builds []phpbuildtest.Build, installed map[string]string, active string, serve func(*testing.T, *phpbuildtest.Server),
) func(t *testing.T) scene {
	return func(t *testing.T) scene {
		t.Helper()

		server := phpbuildtest.NewServer(t, builds...)
		serve(t, server)

		h := newFolder(t, installed)
		if active != "" {
			activate(t, h, active)
		}

		return scene{service: remoteServiceOf(h, sourcesOf(server))}
	}
}

// sourcesOf returns the sources of a fake server, with its support
// document.
func sourcesOf(server *phpbuildtest.Server) phpbuild.Sources {
	return phpbuild.Sources{Downloads: server.URL, Branches: server.BranchesURL()}
}

func TestCommands_ListRemoteMarksWhatIsOnTheMachineAndSuggestsTheUpdates(t *testing.T) {
	t.Parallel()

	support := map[string]string{"7.4": "eol", "8.4": "security", "8.5": "stable"}
	installed := map[string]string{"7.4": "7.4.33", "8.4": "8.4.10", "8.5": "8.5.1"}

	assertLooks(t, remoteScene(remoteBuilds(), support, installed, "8.4"), "list", "--remote")
}

func TestCommands_ListRemoteListsEveryVersionAndNamesTheNewestSupportedOneThatIsMissing(t *testing.T) {
	t.Parallel()

	support := map[string]string{"7.4": "eol", "8.0": "eol", "8.1": "eol", "8.4": "security", "8.5": "stable"}

	assertLooks(t, remoteScene(manyBuilds(), support, map[string]string{"8.5": "8.5.13"}, "8.5"), "list", "--remote")
}

func TestCommands_ListRemoteSaysTheDayThatEachSupportEnds(t *testing.T) {
	t.Parallel()

	installed := map[string]string{"7.4": "7.4.33", "8.4": "8.4.10"}
	branches := []phpbuildtest.Branch{
		{Branch: "7.4", State: "eol", SecuritySupportEnd: "2022-11-28T00:00:00+00:00"},
		{Branch: "8.4", State: "security", SecuritySupportEnd: "2028-12-31T00:00:00+00:00"},
		{Branch: "8.5", State: "stable", ActiveSupportEnd: "2027-12-31T00:00:00+00:00"},
	}

	assertLooks(t, datedScene(remoteBuilds(), branches, installed, "8.4"), "list", "--remote")
}

func TestCommands_ListRemoteNamesAnInstallOnlyForAMissingVersionThatMayHaveSupport(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		support   map[string]string
		installed map[string]string
		want      string
	}{
		{
			name:    "no_version_installed",
			support: map[string]string{"7.4": "eol", "8.4": "security", "8.5": "stable"},
			want:    "Install: phpv install 8.5",
		},
		{
			name:      "every_version_installed",
			support:   map[string]string{"7.4": "eol", "8.4": "security", "8.5": "stable"},
			installed: map[string]string{"7.4": "7.4.33", "8.4": "8.4.16", "8.5": "8.5.13"},
		},
		{
			name:      "only_one_without_support_missing",
			support:   map[string]string{"7.4": "eol", "8.4": "security", "8.5": "stable"},
			installed: map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"},
		},
		{
			name:      "one_that_the_document_does_not_name",
			support:   map[string]string{"7.4": "eol", "8.5": "stable"},
			installed: map[string]string{"8.5": "8.5.13"},
			want:      "Install: phpv install 8.4",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			machine := remoteScene(remoteBuilds(), tc.support, tc.installed, "")(t)
			got := collapsed(runCommand(t, i18n.English, machine.service, "list", "--remote").stdout)

			if named := strings.Contains(got, "Install: "); named != (tc.want != "") || !strings.Contains(got, tc.want) {
				t.Errorf("phpv list --remote = %q, want the install line %q", got, tc.want)
			}
		})
	}
}

func TestCommands_ListRemoteShowsNoSupportForAStateThatIsUnknown(t *testing.T) {
	t.Parallel()

	builds := []phpbuildtest.Build{
		{Version: "8.3.28", Compiler: "vs16"},
		{Version: "8.4.16", Compiler: "vs17"},
		{Version: "8.5.13", Compiler: "vs17"},
	}
	// 8.3 is not in the document, and 8.4 has a state that phpv does not know.
	support := map[string]string{"8.4": "future", "8.5": "stable"}

	assertLooks(t, remoteScene(builds, support, map[string]string{"8.4": "8.4.16"}, ""), "list", "--remote")
}

func TestCommands_ListRemoteWarnsAndShowsNoSupportWhenItCannotBeRead(t *testing.T) {
	t.Parallel()

	installed := map[string]string{"8.4": "8.4.16", "8.5": "8.5.1"}

	assertLooks(t, remoteScene(remoteBuilds(), nil, installed, "8.5"), "list", "--remote")
}

func TestCommands_ListRemoteWarnsWhenTheSourcesHaveNoSupportDocument(t *testing.T) {
	t.Parallel()

	failing := remoteServer(t)
	failing.Fail(phpbuildtest.BranchesPath, phpbuildtest.ServerError)

	withoutDocument := runCommand(t, i18n.English, remoteService(t, nil, phpbuild.Sources{Downloads: remoteServer(t).URL}), "list", "--remote")
	documentDown := runCommand(t, i18n.English, remoteService(t, nil, sourcesOf(failing)), "list", "--remote")

	if withoutDocument != documentDown || withoutDocument.code != 0 {
		t.Errorf("phpv list --remote without a support document = %+v, want what it prints when the document is down: %+v", withoutDocument, documentDown)
	}
}

func TestCommands_ListRemoteAsJSONGivesEachSupportWithTheDayItEnds(t *testing.T) {
	t.Parallel()

	server := remoteServer(t)
	server.SetBranches(t,
		phpbuildtest.Branch{Branch: "7.4", State: "eol", SecuritySupportEnd: "2022-11-28T00:00:00+00:00"},
		phpbuildtest.Branch{Branch: "8.4", State: "security"},
		phpbuildtest.Branch{Branch: "8.5", State: "stable", ActiveSupportEnd: "2027-12-31T00:00:00+00:00"},
	)

	service := remoteService(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.1"}, sourcesOf(server))

	want := map[string]any{"versions": []any{
		map[string]any{"minor": "7.4", "patch": "7.4.33", "installed_patch": "", "support": "eol", "support_until": nil, "damaged": false},
		map[string]any{"minor": "8.4", "patch": "8.4.16", "installed_patch": "8.4.16", "support": "security", "support_until": nil, "damaged": false},
		map[string]any{"minor": "8.5", "patch": "8.5.13", "installed_patch": "8.5.1", "support": "supported", "support_until": "2027-12-31", "damaged": false},
	}}

	got := runCommand(t, i18n.English, service, "list", "--remote", "--json")
	if diff := cmp.Diff(want, decodeJSON(t, got)); diff != "" || got.stderr != "" || got.code != 0 {
		t.Errorf("phpv list --remote --json = exit %d, stderr %q, (-want +got):\n%s", got.code, got.stderr, diff)
	}

	if asked := server.Asked(phpbuildtest.BranchesPath); asked != 1 {
		t.Errorf("phpv list --remote asked the support document %d times, want once", asked)
	}
}

func TestCommands_ListRemoteAsJSONHasNoSupportWhenItCannotBeRead(t *testing.T) {
	t.Parallel()

	server := remoteServer(t)
	server.Fail(phpbuildtest.BranchesPath, phpbuildtest.ServerError)

	got := runCommand(t, i18n.English, remoteService(t, map[string]string{"8.4": "8.4.16"}, sourcesOf(server)), "list", "--remote", "--json")

	want := map[string]any{"versions": []any{
		map[string]any{"minor": "7.4", "patch": "7.4.33", "installed_patch": "", "support": "unknown", "support_until": nil, "damaged": false},
		map[string]any{"minor": "8.4", "patch": "8.4.16", "installed_patch": "8.4.16", "support": "unknown", "support_until": nil, "damaged": false},
		map[string]any{"minor": "8.5", "patch": "8.5.13", "installed_patch": "", "support": "unknown", "support_until": nil, "damaged": false},
	}}
	if diff := cmp.Diff(want, decodeJSON(t, got)); diff != "" || got.stderr != "" || got.code != 0 {
		t.Errorf("phpv list --remote --json = exit %d, stderr %q, (-want +got):\n%s", got.code, got.stderr, diff)
	}
}

func TestCommands_ListRemoteShowsWhyTheSupportCannotBeReadWithVerbose(t *testing.T) {
	t.Parallel()

	server := remoteServer(t)
	server.Fail(phpbuildtest.BranchesPath, phpbuildtest.ServerError)

	service := remoteService(t, nil, sourcesOf(server))
	quiet := runCommand(t, i18n.English, service, "list", "--remote")
	got := runCommand(t, i18n.English, service, "list", "--remote", "--verbose")

	wantTrace := consoletest.Detail("read the support of each PHP version from \"" + server.BranchesURL() + "\": get " +
		server.BranchesURL() + ": status 500")
	if quiet.stderr != "" || got.code != 0 || got.stdout != quiet.stdout || got.stderr != wantTrace {
		t.Errorf("phpv list --remote --verbose = exit %d, stderr %q, want the same list as without it and the detail %q on stderr", got.code, got.stderr, wantTrace)
	}
}

func TestCommands_ListRemoteWithNoPublishedVersionPrintsOnlyItsTopicAndAsksNoSupport(t *testing.T) {
	t.Parallel()

	server := phpbuildtest.NewServer(t)
	server.Fail(phpbuildtest.BranchesPath, phpbuildtest.ServerError)

	service := remoteService(t, nil, sourcesOf(server))

	assertRun(t, runCommand(t, i18n.English, service, "list", "--remote"), "\n  PHP  Published on downloads.php.net\n")

	want := map[string]any{"versions": []any{}}
	if diff := cmp.Diff(want, decodeJSON(t, runCommand(t, i18n.English, service, "list", "--remote", "--json"))); diff != "" {
		t.Errorf("phpv list --remote --json (-want +got):\n%s", diff)
	}

	if asked := server.Asked(phpbuildtest.BranchesPath); asked != 0 {
		t.Errorf("phpv list --remote with no published version asked the support document %d times, want none", asked)
	}
}

func TestCommands_ListRemoteAsksNoSupportWhenTheIndexCannotBeRead(t *testing.T) {
	t.Parallel()

	server := remoteServer(t)
	server.Fail("releases/", phpbuildtest.ServerError)

	got := runCommand(t, i18n.English, remoteService(t, nil, sourcesOf(server)), "list", "--remote")
	if got.code != 1 || got.stdout != "" {
		t.Errorf("phpv list --remote = exit %d, stdout %q, want exit 1 and no output", got.code, got.stdout)
	}

	if asked := server.Asked(phpbuildtest.BranchesPath); asked != 0 {
		t.Errorf("phpv list --remote asked the support document %d times after the index failed, want none", asked)
	}
}

func TestCommands_ListWithoutRemoteAsksNoSupport(t *testing.T) {
	t.Parallel()

	server := remoteServer(t)
	server.SetSupport(t, map[string]string{"8.5": "stable"})

	service := remoteService(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.1"}, sourcesOf(server))

	got := runCommand(t, i18n.English, service, "list")
	consoletest.Golden(t, printed(got, nil))

	if again := runCommand(t, i18n.English, service, "list", "--remote=false"); again != got {
		t.Errorf("phpv list --remote=false = %+v, want what phpv list prints: %+v", again, got)
	}

	for _, path := range []string{phpbuildtest.BranchesPath, "releases/"} {
		if asked := server.Asked(path); asked != 0 {
			t.Errorf("phpv list asked %s %d times, want none", path, asked)
		}
	}
}
