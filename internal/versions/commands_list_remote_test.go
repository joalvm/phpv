package versions

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// remoteServer is a fake downloads.php.net that publishes 7.4.33, 8.4.16
// and 8.5.13.
func remoteServer(t *testing.T) *phpbuildtest.Server {
	t.Helper()

	return phpbuildtest.NewServer(t,
		phpbuildtest.Build{Version: "7.4.33", Compiler: "vc15", Archived: true},
		phpbuildtest.Build{Version: "8.4.16", Compiler: "vs17"},
		phpbuildtest.Build{Version: "8.5.13", Compiler: "vs17"},
	)
}

// remoteService returns what builds the Service of a phpv folder with the
// installed patches of installed, which reads the builds and the support
// from sources, without a retry of a failed request.
func remoteService(t *testing.T, installed map[string]string, sources phpbuild.Sources) func() (*Service, error) {
	t.Helper()

	opts := Options{ProductVersion: readPatch, Client: download.New(download.Options{Retries: -1}), Sources: sources}

	return serviceOf(newFolder(t, installed), opts)
}

// sourcesOf returns the sources of a fake server, with its support
// document.
func sourcesOf(server *phpbuildtest.Server) phpbuild.Sources {
	return phpbuild.Sources{Downloads: server.URL, Branches: server.BranchesURL()}
}

func TestCommands_ListRemoteHasAHeaderAndTheSupportOfEachVersion(t *testing.T) {
	t.Parallel()

	server := remoteServer(t)
	server.SetSupport(t, map[string]string{"7.4": "eol", "8.4": "security", "8.5": "stable"})

	service := remoteService(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.1"}, sourcesOf(server))

	assertRun(t, runCommand(t, i18n.English, service, "list", "--remote"), ""+
		"VERSION  LATEST  SUPPORT\n"+
		"7.4      7.4.33  end of life\n"+
		"8.4      8.4.16  security fixes only  installed\n"+
		"8.5      8.5.13  supported            8.5.1 installed: run phpv update 8.5\n")

	if asked := server.Asked(phpbuildtest.BranchesPath); asked != 1 {
		t.Errorf("phpv list --remote asked the support document %d times, want once", asked)
	}

	assertRun(t, runCommand(t, "es", service, "list", "--remote"), ""+
		"VERSIÓN  ÚLTIMA  SOPORTE\n"+
		"7.4      7.4.33  fin de vida\n"+
		"8.4      8.4.16  solo correcciones de seguridad  instalada\n"+
		"8.5      8.5.13  soportada                       8.5.1 instalada: ejecuta phpv update 8.5\n")

	want := map[string]any{"versions": []any{
		map[string]any{"minor": "7.4", "patch": "7.4.33", "installed_patch": "", "support": "eol"},
		map[string]any{"minor": "8.4", "patch": "8.4.16", "installed_patch": "8.4.16", "support": "security"},
		map[string]any{"minor": "8.5", "patch": "8.5.13", "installed_patch": "8.5.1", "support": "supported"},
	}}
	if diff := cmp.Diff(want, decodeJSON(t, runCommand(t, i18n.English, service, "list", "--remote", "--json"))); diff != "" {
		t.Errorf("phpv list --remote --json (-want +got):\n%s", diff)
	}
}

func TestCommands_ListRemoteLeavesAnEmptyCellForAStateThatIsUnknown(t *testing.T) {
	t.Parallel()

	server := phpbuildtest.NewServer(t,
		phpbuildtest.Build{Version: "8.3.28", Compiler: "vs16"},
		phpbuildtest.Build{Version: "8.4.16", Compiler: "vs17"},
		phpbuildtest.Build{Version: "8.5.13", Compiler: "vs17"},
	)
	// 8.3 is not in the document, and 8.4 has a state that phpv does not know.
	server.SetSupport(t, map[string]string{"8.4": "future", "8.5": "stable"})

	service := remoteService(t, map[string]string{"8.4": "8.4.16"}, sourcesOf(server))

	assertRun(t, runCommand(t, i18n.English, service, "list", "--remote"), ""+
		"VERSION  LATEST  SUPPORT\n"+
		"8.3      8.3.28\n"+
		"8.4      8.4.16             installed\n"+
		"8.5      8.5.13  supported\n")

	want := map[string]any{"versions": []any{
		map[string]any{"minor": "8.3", "patch": "8.3.28", "installed_patch": "", "support": "unknown"},
		map[string]any{"minor": "8.4", "patch": "8.4.16", "installed_patch": "8.4.16", "support": "unknown"},
		map[string]any{"minor": "8.5", "patch": "8.5.13", "installed_patch": "", "support": "supported"},
	}}
	if diff := cmp.Diff(want, decodeJSON(t, runCommand(t, i18n.English, service, "list", "--remote", "--json"))); diff != "" {
		t.Errorf("phpv list --remote --json (-want +got):\n%s", diff)
	}
}

func TestCommands_ListRemoteWarnsOnceWhenTheSupportCannotBeRead(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		sources func(server *phpbuildtest.Server) phpbuild.Sources
	}{
		{name: "a_document_that_fails", sources: func(server *phpbuildtest.Server) phpbuild.Sources {
			server.Fail(phpbuildtest.BranchesPath, phpbuildtest.ServerError)

			return sourcesOf(server)
		}},
		{name: "sources_without_the_document", sources: func(server *phpbuildtest.Server) phpbuild.Sources {
			return phpbuild.Sources{Downloads: server.URL}
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			service := remoteService(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.1"}, tc.sources(remoteServer(t)))

			wantEnglish := commandRun{
				stdout: "" +
					"VERSION  LATEST  SUPPORT\n" +
					"7.4      7.4.33\n" +
					"8.4      8.4.16           installed\n" +
					"8.5      8.5.13           8.5.1 installed: run phpv update 8.5\n",
				stderr: "Could not read from php.net which versions PHP supports, so the support column is empty.\n",
			}
			if diff := cmp.Diff(wantEnglish, runCommand(t, i18n.English, service, "list", "--remote"), cmp.AllowUnexported(commandRun{})); diff != "" {
				t.Errorf("phpv list --remote (-want +got):\n%s", diff)
			}

			wantSpanish := commandRun{
				stdout: "" +
					"VERSIÓN  ÚLTIMA  SOPORTE\n" +
					"7.4      7.4.33\n" +
					"8.4      8.4.16           instalada\n" +
					"8.5      8.5.13           8.5.1 instalada: ejecuta phpv update 8.5\n",
				stderr: "No se pudo leer de php.net qué versiones soporta PHP, así que la columna de soporte queda vacía.\n",
			}
			if diff := cmp.Diff(wantSpanish, runCommand(t, "es", service, "list", "--remote"), cmp.AllowUnexported(commandRun{})); diff != "" {
				t.Errorf("phpv list --remote in Spanish (-want +got):\n%s", diff)
			}

			got := runCommand(t, i18n.English, service, "list", "--remote", "--json")
			if got.stderr != "" || got.code != 0 {
				t.Errorf("phpv list --remote --json = exit %d, stderr %q, want exit 0 and no warning", got.code, got.stderr)
			}

			want := map[string]any{"versions": []any{
				map[string]any{"minor": "7.4", "patch": "7.4.33", "installed_patch": "", "support": "unknown"},
				map[string]any{"minor": "8.4", "patch": "8.4.16", "installed_patch": "8.4.16", "support": "unknown"},
				map[string]any{"minor": "8.5", "patch": "8.5.13", "installed_patch": "8.5.1", "support": "unknown"},
			}}
			if diff := cmp.Diff(want, decodeJSON(t, got)); diff != "" {
				t.Errorf("phpv list --remote --json (-want +got):\n%s", diff)
			}
		})
	}
}

func TestCommands_ListRemoteShowsWhyTheSupportCannotBeReadWithVerbose(t *testing.T) {
	t.Parallel()

	server := remoteServer(t)
	server.Fail(phpbuildtest.BranchesPath, phpbuildtest.ServerError)

	got := runCommand(t, i18n.English, remoteService(t, nil, sourcesOf(server)), "list", "--remote", "--verbose")

	wantTrace := consoletest.Detail("read the support of each PHP version from \"" + server.BranchesURL() + "\": get " +
		server.BranchesURL() + ": status 500")
	if got.code != 0 || strings.Count(got.stderr, "Could not read from php.net") != 1 || !strings.Contains(got.stderr, wantTrace) {
		t.Errorf("phpv list --remote --verbose = exit %d, stderr %q, want exit 0, the warning once and the detail %q", got.code, got.stderr, wantTrace)
	}
}

func TestCommands_ListRemoteWithNoPublishedVersionPrintsNoHeaderAndAsksNoSupport(t *testing.T) {
	t.Parallel()

	server := phpbuildtest.NewServer(t)
	server.Fail(phpbuildtest.BranchesPath, phpbuildtest.ServerError)

	service := remoteService(t, nil, sourcesOf(server))

	assertRun(t, runCommand(t, i18n.English, service, "list", "--remote"), "\n")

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

	assertRun(t, runCommand(t, i18n.English, service, "list"), "  8.4  8.4.16\n  8.5  8.5.1\n")
	assertRun(t, runCommand(t, i18n.English, service, "list", "--remote=false"), "  8.4  8.4.16\n  8.5  8.5.1\n")

	for _, path := range []string{phpbuildtest.BranchesPath, "releases/"} {
		if asked := server.Asked(path); asked != 0 {
			t.Errorf("phpv list asked %s %d times, want none", path, asked)
		}
	}
}
