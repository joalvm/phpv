package doctor

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/sys/windows"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// realAccess returns the fixture whose Windows is the real one.
func (f fixture) realAccess() fixture {
	f.options.FolderAccess = platform.ReadFolderAccess

	return f
}

// openFolder returns the fixture whose phpv folder exists and lets the
// account with sid change what it holds.
func (f fixture) openFolder(t *testing.T, sid string) fixture {
	t.Helper()

	if err := os.MkdirAll(f.home.Root(), 0o750); err != nil {
		t.Fatal(err)
	}

	platformtest.ShareFolder(t, f.home.Root(), sid)

	return f
}

// openParent returns the fixture whose phpv folder exists and takes from its
// parent that the account with sid can change what it holds, as a folder in
// the root of a drive does.
func (f fixture) openParent(t *testing.T, sid string) fixture {
	t.Helper()

	parent := filepath.Dir(f.home.Root())
	if err := os.MkdirAll(parent, 0o750); err != nil {
		t.Fatal(err)
	}

	platformtest.ShareFolder(t, parent, sid)

	if err := os.Mkdir(f.home.Root(), 0o750); err != nil {
		t.Fatal(err)
	}

	return f
}

func TestHomeAccess_TheCommandsOfTheHintMakeAnOpenFolderPrivate(t *testing.T) {
	t.Parallel()

	// Windows names Everyone, and has no name for the stranger, whose entry
	// icacls cannot remove by its SID.
	tests := []struct {
		name string
		open func(f fixture, t *testing.T, sid string) fixture
		sid  string
	}{
		{name: "a_named_account", open: fixture.openFolder, sid: platformtest.Everyone},
		{name: "an_account_without_a_name", open: fixture.openFolder, sid: strangerSID},
		{name: "an_account_that_the_parent_lets_in", open: fixture.openParent, sid: platformtest.Everyone},
		{name: "an_account_without_a_name_that_the_parent_lets_in", open: fixture.openParent, sid: strangerSID},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := tc.open(newFixture(t).realAccess(), t, tc.sid)

			problem := f.service().homeAccess()
			if problem.Status != StatusProblem || problem.Err != nil || len(problem.Items) != 1 || !strings.Contains(problem.Items[0], tc.sid) {
				t.Fatalf("home_access over a folder that %s can change = %+v, want a problem that names its SID", tc.sid, problem)
			}

			for _, command := range commandsOf(t, i18n.English, problem.Hint) {
				runIcacls(t, command)
			}

			want := Result{ID: "home_access", Status: StatusOK, Message: Text{Key: "doctor.home_access_ok"}}
			if diff := cmp.Diff(want, f.service().homeAccess(), ignoringTheScreen()); diff != "" {
				t.Errorf("home_access after the commands of its hint (-want +got):\n%s", diff)
			}

			assertPrivate(t, f.home.Root())
		})
	}
}

// assertPrivate fails unless the access list of folder lets in the user and
// two more accounts, SYSTEM and Administrators, and takes nothing from its
// parent.
func assertPrivate(t *testing.T, folder string) {
	t.Helper()

	access := platformtest.ReadAccess(t, folder)
	if _, ok := access.Allowed[platformtest.UserSID(t)]; !ok || !access.Protected || len(access.Allowed) != 3 {
		t.Errorf("the access list of %s = %s, want the user, SYSTEM and Administrators, and nothing from the parent", folder, access.SDDL)
	}
}

// runIcacls runs command, an icacls command as a user pastes it.
func runIcacls(t *testing.T, command string) {
	t.Helper()

	args, err := windows.DecomposeCommandLine(command)
	if err != nil {
		t.Fatal(err)
	}

	icacls := filepath.Join(os.Getenv("SystemRoot"), "System32", "icacls.exe")
	if out, err := exec.CommandContext(t.Context(), icacls, args[1:]...).CombinedOutput(); err != nil {
		t.Fatalf("%s = %v, output:\n%s", command, err, out)
	}
}

func TestHomeAccess_AFolderThatPhpvCreatedIsOk(t *testing.T) {
	t.Parallel()

	f := newFixture(t).realAccess()

	if err := platform.CreatePrivateFolder(f.home.Root()); err != nil {
		t.Fatal(err)
	}

	want := Result{ID: "home_access", Status: StatusOK, Message: Text{Key: "doctor.home_access_ok"}}
	if diff := cmp.Diff(want, f.service().homeAccess(), ignoringTheScreen()); diff != "" {
		t.Errorf("home_access over a folder that phpv created (-want +got):\n%s", diff)
	}
}

func TestHomeAccess_IsSkippedForAFolderThatIsNotThere(t *testing.T) {
	t.Parallel()

	f := newFixture(t).realAccess()

	want := Result{ID: "home_access", Status: StatusSkipped, Message: Text{Key: "doctor.no_home"}}
	if diff := cmp.Diff(want, f.service().homeAccess(), ignoringTheScreen()); diff != "" {
		t.Errorf("home_access over a phpv folder that does not exist (-want +got):\n%s", diff)
	}
}
