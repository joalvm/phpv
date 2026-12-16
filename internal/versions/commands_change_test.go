package versions

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// changerOf returns the Changer over a phpv folder with no version, which reads
// its builds and their support from server.
func changerOf(t *testing.T, server *phpbuildtest.Server) Changer {
	t.Helper()

	translator, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatal(err)
	}

	service := remoteService(t, nil, sourcesOf(server))

	return NewChanger(translator, console.New(console.Options{Translator: translator}), service, ErrorTable())
}

func TestChanger_ReleasesGivesTheNewestBuildOfEachMinorVersionNewestFirst(t *testing.T) {
	t.Parallel()

	server := remoteServer(t)
	server.SetSupport(t, map[string]string{"7.4": "eol", "8.4": "security", "8.5": "stable"})

	got, err := changerOf(t, server).Releases(t.Context())
	if err != nil {
		t.Fatalf("Releases() error = %v", err)
	}

	want := []Release{
		{Minor: "8.5", Patch: phpbuild.Version{Major: 8, Minor: 5, Patch: 13}, Support: phpbuild.SupportSupported},
		{Minor: "8.4", Patch: phpbuild.Version{Major: 8, Minor: 4, Patch: 16}, Support: phpbuild.SupportSecurity},
		{Minor: "7.4", Patch: phpbuild.Version{Major: 7, Minor: 4, Patch: 33}, Support: phpbuild.SupportEOL},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Releases() (-want +got):\n%s", diff)
	}
}

func TestChanger_ReleasesCarriesOnWithTheSupportUnknownWhenTheDocumentCannotBeRead(t *testing.T) {
	t.Parallel()

	server := remoteServer(t)
	server.SetSupport(t, map[string]string{"8.5": "stable"})
	server.Fail(phpbuildtest.BranchesPath, phpbuildtest.ServerError)

	got, err := changerOf(t, server).Releases(t.Context())
	if err != nil || len(got) != 3 {
		t.Fatalf("Releases() = %d releases, error %v, want 3 and no error", len(got), err)
	}

	for _, release := range got {
		if release.Support != phpbuild.SupportUnknown {
			t.Errorf("the support of %s = %q, want %q", release.Minor, release.Support, phpbuild.SupportUnknown)
		}
	}
}

func TestChanger_ReleasesFailsWhenTheIndexCannotBeRead(t *testing.T) {
	t.Parallel()

	server := remoteServer(t)
	server.Fail("releases/", phpbuildtest.ServerError)

	if _, err := changerOf(t, server).Releases(t.Context()); err == nil || !strings.Contains(err.Error(), "releases/") {
		t.Errorf("Releases() with the index down: error = %v, want one that names the list that failed", err)
	}
}
