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

func TestHomeAccess_AnAccountWithoutANameIsAProblemThatNamesItsSID(t *testing.T) {
	t.Parallel()

	f := newFixture(t).realAccess().openFolder(t, strangerSID)

	got := f.service().homeAccess()
	if got.Status != StatusProblem || got.Err != nil || !cmp.Equal(got.Items, []string{strangerSID}) {
		t.Errorf("home_access over a folder that %s can change = %+v, want a problem that names that SID", strangerSID, got)
	}
}

func TestHomeAccess_TheCommandOfTheHintMakesAFolderThatEveryoneCouldChangePrivate(t *testing.T) {
	t.Parallel()

	f := newFixture(t).realAccess().openFolder(t, platformtest.Everyone)

	problem := f.service().homeAccess()
	if problem.Status != StatusProblem || problem.Err != nil || len(problem.Items) != 1 || !strings.HasSuffix(problem.Items[0], " ("+platformtest.Everyone+")") {
		t.Fatalf("home_access over a folder that Everyone can change = %+v, want a problem that names Everyone with its SID", problem)
	}

	args, err := windows.DecomposeCommandLine(commandLine(t, i18n.English, problem.Hint))
	if err != nil {
		t.Fatal(err)
	}

	icacls := filepath.Join(os.Getenv("SystemRoot"), "System32", "icacls.exe")
	if out, err := exec.CommandContext(t.Context(), icacls, args[1:]...).CombinedOutput(); err != nil {
		t.Fatalf("%s %q = %v, output:\n%s", icacls, args[1:], err, out)
	}

	want := Result{ID: "home_access", Status: StatusOK, Message: Text{Key: "doctor.home_access_ok"}}
	if diff := cmp.Diff(want, f.service().homeAccess()); diff != "" {
		t.Errorf("home_access after the command of its hint (-want +got):\n%s", diff)
	}
}

func TestHomeAccess_AFolderThatPhpvCreatedIsOk(t *testing.T) {
	t.Parallel()

	f := newFixture(t).realAccess()

	if err := platform.CreatePrivateFolder(f.home.Root()); err != nil {
		t.Fatal(err)
	}

	want := Result{ID: "home_access", Status: StatusOK, Message: Text{Key: "doctor.home_access_ok"}}
	if diff := cmp.Diff(want, f.service().homeAccess()); diff != "" {
		t.Errorf("home_access over a folder that phpv created (-want +got):\n%s", diff)
	}
}

func TestHomeAccess_IsSkippedForAFolderThatIsNotThere(t *testing.T) {
	t.Parallel()

	f := newFixture(t).realAccess()

	want := Result{ID: "home_access", Status: StatusSkipped, Message: Text{Key: "doctor.no_home"}}
	if diff := cmp.Diff(want, f.service().homeAccess()); diff != "" {
		t.Errorf("home_access over a phpv folder that does not exist (-want +got):\n%s", diff)
	}
}
