package doctor

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/platform"
)

// userSID is the SID of the user of the fake Windows of these tests.
const userSID = "S-1-5-21-1111111111-2222222222-3333333333-1001"

// privateFolder stands in for a Windows whose phpv folder, once it exists,
// no account but the user can change.
func privateFolder(folder string) (platform.FolderAccess, error) {
	if _, err := os.Stat(folder); err != nil {
		return platform.FolderAccess{}, err
	}

	return platform.FolderAccess{User: userSID}, nil
}

// accessList is a fake Windows: what ReadFolderAccess says of the phpv
// folder, and the folders that it was asked about, in order.
type accessList struct {
	others []platform.Account
	err    error
	asked  []string
}

// read stands in for platform.ReadFolderAccess.
func (a *accessList) read(folder string) (platform.FolderAccess, error) {
	a.asked = append(a.asked, folder)

	if a.err != nil {
		return platform.FolderAccess{}, a.err
	}

	return platform.FolderAccess{User: userSID, Others: a.others}, nil
}

// withAccess returns the fixture whose Windows is a.
func (f fixture) withAccess(a *accessList) fixture {
	f.options.FolderAccess = a.read

	return f
}

// strangerSID is a SID that no account of any machine has, so Windows names
// none.
const strangerSID = "S-1-9-4242-9"

// everyone is Everyone, which Windows names.
func everyone() platform.Account {
	return platform.Account{Name: "Everyone", SID: "S-1-1-0"}
}

// stranger is an account that Windows has no name for.
func stranger() platform.Account {
	return platform.Account{SID: strangerSID}
}

func TestHomeAccess_AsksForTheFolderOfThePhpvFolder(t *testing.T) {
	t.Parallel()

	a := &accessList{}
	f := newFixture(t).withAccess(a)

	f.service().homeAccess()

	if diff := cmp.Diff([]string{f.home.Root()}, a.asked); diff != "" {
		t.Errorf("the folders that home_access asked about (-want +got):\n%s", diff)
	}
}

func TestHomeAccess_IsSkippedWhenThePhpvFolderDoesNotExist(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	missing := fmt.Errorf("read the access list of %s: %w", f.home.Root(), fs.ErrNotExist)
	f = f.withAccess(&accessList{err: missing})

	want := Result{ID: "home_access", Status: StatusSkipped, Message: Text{Key: "doctor.no_home"}}
	if diff := cmp.Diff(want, f.service().homeAccess()); diff != "" {
		t.Errorf("home_access over a phpv folder that does not exist (-want +got):\n%s", diff)
	}
}

func TestHomeAccess_IsOkWhenNoOtherAccountCanChangeTheFolder(t *testing.T) {
	t.Parallel()

	f := newFixture(t).withAccess(&accessList{})

	want := Result{ID: "home_access", Status: StatusOK, Message: Text{Key: "doctor.home_access_ok"}}
	if diff := cmp.Diff(want, f.service().homeAccess()); diff != "" {
		t.Errorf("home_access over a folder that no other account can change (-want +got):\n%s", diff)
	}
}

func TestHomeAccess_ANamedAccountAndOneWithoutANameAreTwoItemsInOrder(t *testing.T) {
	t.Parallel()

	f := newFixture(t).withAccess(&accessList{others: []platform.Account{everyone(), stranger()}})
	folder := f.home.Root()

	want := Result{
		ID:      "home_access",
		Status:  StatusProblem,
		Message: Text{Key: "doctor.home_access_open", Args: []any{folder, "Everyone (S-1-1-0), S-1-9-4242-9"}},
		Hint:    Text{Key: "doctor.home_access_open_hint", Args: []any{folder, userSID, `"*S-1-1-0" "*S-1-9-4242-9"`}},
		Items:   []string{"Everyone (S-1-1-0)", "S-1-9-4242-9"},
	}
	if diff := cmp.Diff(want, f.service().homeAccess()); diff != "" {
		t.Errorf("home_access over a folder that two accounts can change (-want +got):\n%s", diff)
	}
}

func TestHomeAccess_TheHintIsTheSameCommandInEveryLanguageAndTheFolderIsOneArgument(t *testing.T) {
	t.Parallel()

	f := newFixture(t).withAccess(&accessList{others: []platform.Account{everyone(), stranger()}})
	folder := f.home.Root()

	if !strings.Contains(folder, " ") {
		t.Fatalf("the phpv folder of the fixture is %q, want a path with a space", folder)
	}

	want := []string{
		"icacls", folder, "/inheritance:r",
		"/grant:r", "*" + userSID + ":(OI)(CI)F", "*S-1-5-18:(OI)(CI)F", "*S-1-5-32-544:(OI)(CI)F",
		"/remove:g", "*S-1-1-0", "*S-1-9-4242-9",
	}

	hint := f.service().homeAccess().Hint

	for _, lang := range []i18n.Lang{i18n.English, "es"} {
		got := splitCommand(commandLine(t, lang, hint))
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("the arguments of the command in the hint in %s (-want +got):\n%s", lang, diff)
		}
	}
}

func TestHomeAccess_AFolderThatCannotBeReadIsAProblemOfACheckThatCannotRun(t *testing.T) {
	t.Parallel()

	denied := fmt.Errorf("read the access list of a folder: %w", fs.ErrPermission)
	f := newFixture(t).withAccess(&accessList{err: denied})

	got := f.service().homeAccess()
	if got.ID != "home_access" || got.Status != StatusProblem || !errors.Is(got.Err, fs.ErrPermission) {
		t.Errorf("home_access over a folder whose list cannot be read = %+v, want a problem with the error of the read", got)
	}
}

// commandLine renders the hint in lang and returns the icacls command that it
// holds, which runs to the end of the text.
func commandLine(t *testing.T, lang i18n.Lang, hint Text) string {
	t.Helper()

	translator, err := i18n.New(lang)
	if err != nil {
		t.Fatal(err)
	}

	text := translator.Text(hint.Key, hint.Args...)

	_, command, found := strings.Cut(text, "icacls ")
	if !found {
		t.Fatalf("the hint in %s is %q, want it to hold an icacls command", lang, text)
	}

	return "icacls " + command
}

// splitCommand splits a command line into its arguments, where a double
// quote opens and closes a part of an argument that may hold spaces.
func splitCommand(line string) []string {
	var (
		args    []string
		current strings.Builder
		quoted  bool
		started bool
	)

	for _, r := range line {
		switch {
		case r == '"':
			quoted = !quoted
			started = true
		case r == ' ' && !quoted:
			if started {
				args = append(args, current.String())
				current.Reset()

				started = false
			}
		default:
			current.WriteRune(r)

			started = true
		}
	}

	if started {
		args = append(args, current.String())
	}

	return args
}
