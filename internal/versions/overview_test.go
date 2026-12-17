package versions

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// overviewOf returns the Service of a phpv folder with the installed patches
// of installed, whose downloads.php.net is server and whose getcomposer.org is
// site, and activates active when it is not empty.
func overviewOf(t *testing.T, installed map[string]string, active string, server *phpbuildtest.Server, site *composertest.Server) *Service {
	t.Helper()

	h := newFolder(t, installed)
	if active != "" {
		activate(t, h, active)
	}

	opts := composerOptions(h, site)
	opts.Sources = sourcesOf(server)

	return New(h, opts)
}

func TestOverview_ListsThePublishedAndTheInstalledVersionsNewestFirst(t *testing.T) {
	t.Parallel()

	server := remoteServer(t)
	server.SetSupport(t, map[string]string{"7.4": "eol", "8.4": "security", "8.5": "stable"})

	_, site := composerFolder(t)
	s := overviewOf(t, map[string]string{"8.3": "8.3.9", "8.4": "8.4.15", "8.5": "8.5.13"}, "8.5", server, site)

	got, err := s.Overview(t.Context())
	if err != nil {
		t.Fatalf("Overview() error = %v", err)
	}

	want := []Version{
		{Minor: "8.5", Patch: "8.5.13", Latest: "8.5.13", Support: phpbuild.SupportSupported, Installed: true, Active: true, Folder: filepath.Join("versions", "8.5")},
		{Minor: "8.4", Patch: "8.4.15", Latest: "8.4.16", Support: phpbuild.SupportSecurity, Installed: true, Behind: true, Folder: filepath.Join("versions", "8.4")},
		{Minor: "8.3", Patch: "8.3.9", Support: phpbuild.SupportUnknown, Installed: true, Folder: filepath.Join("versions", "8.3")},
		{Minor: "7.4", Patch: "7.4.33", Latest: "7.4.33", Support: phpbuild.SupportEOL},
	}

	if diff := cmp.Diff(want, got.Versions); diff != "" || got.Unread != nil {
		t.Errorf("Overview() = %+v, (-want +got versions):\n%s", got, diff)
	}
}

func TestOverview_TellsComposer(t *testing.T) {
	t.Parallel()

	server := remoteServer(t)
	h, site := composerFolder(t)

	installedComposer(t, h, "2.10.1")

	opts := composerOptions(h, site)
	opts.Sources = sourcesOf(server)

	got, err := New(h, opts).Overview(t.Context())
	if err != nil {
		t.Fatalf("Overview() error = %v", err)
	}

	want := composer.Status{Installed: true, Version: "2.10.1", Latest: "2.11.4", Behind: true}
	if diff := cmp.Diff(want, got.Composer); diff != "" {
		t.Errorf("Overview().Composer (-want +got):\n%s", diff)
	}
}

func TestOverview_AComposerThatDoesNotAnswerLeavesTheVersionsAndSaysWhy(t *testing.T) {
	t.Parallel()

	server := remoteServer(t)
	h, site := composerFolder(t)

	installedComposer(t, h, "2.10.1")
	phpexectest.Hang(t, h.CurrentPath())

	opts := composerOptions(h, site)
	opts.Sources = sourcesOf(server)
	opts.Composer = opts.Composer.WithPHPWait(50 * time.Millisecond)

	got, err := New(h, opts).Overview(t.Context())
	if err != nil {
		t.Fatalf("Overview() error = %v, want the versions", err)
	}

	if _, timeout := errors.AsType[*phpexec.TimeoutError](got.Unread); !timeout || len(got.Versions) == 0 {
		t.Errorf("Overview() has %d versions and Unread = %v, want them and the time that ran out", len(got.Versions), got.Unread)
	}

	if diff := cmp.Diff(composer.Status{Installed: true}, got.Composer); diff != "" {
		t.Errorf("Overview().Composer (-want +got):\n%s", diff)
	}
}

func TestOverview_WithoutTheIndexItHasTheInstalledVersionsAndSaysWhy(t *testing.T) {
	t.Parallel()

	server := remoteServer(t)
	server.Fail("releases/", phpbuildtest.ServerError)

	_, site := composerFolder(t)
	s := overviewOf(t, map[string]string{"8.4": "8.4.15", "8.5": "8.5.13"}, "8.4", server, site)

	got, err := s.Overview(t.Context())
	if err != nil {
		t.Fatalf("Overview() error = %v, want the installed versions", err)
	}

	want := []Version{
		{Minor: "8.5", Patch: "8.5.13", Support: phpbuild.SupportUnknown, Installed: true, Folder: filepath.Join("versions", "8.5")},
		{Minor: "8.4", Patch: "8.4.15", Support: phpbuild.SupportUnknown, Installed: true, Active: true, Folder: filepath.Join("versions", "8.4")},
	}

	if diff := cmp.Diff(want, got.Versions); diff != "" || got.Unread == nil {
		t.Errorf("Overview() = %+v, (-want +got versions):\n%s\nwant Unread to say why", got, diff)
	}
}

func TestOverview_WithoutTheSupportDocumentTheSupportIsUnknown(t *testing.T) {
	t.Parallel()

	server := remoteServer(t)
	server.Fail(phpbuildtest.BranchesPath, phpbuildtest.ServerError)

	_, site := composerFolder(t)
	s := overviewOf(t, map[string]string{"8.5": "8.5.13"}, "8.5", server, site)

	got, err := s.Overview(t.Context())
	if err != nil || got.Unread != nil {
		t.Fatalf("Overview() = %+v, %v, want every version and nothing unread", got, err)
	}

	for _, version := range got.Versions {
		if version.Support != phpbuild.SupportUnknown {
			t.Errorf("support of %s = %v, want unknown", version.Minor, version.Support)
		}
	}

	if len(got.Versions) != 3 {
		t.Errorf("Overview() has %d versions, want the 3 that downloads.php.net publishes", len(got.Versions))
	}
}
