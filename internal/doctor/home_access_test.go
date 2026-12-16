package doctor

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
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
	if diff := cmp.Diff(want, f.service().homeAccess(), ignoringTheScreen()); diff != "" {
		t.Errorf("home_access over a phpv folder that does not exist (-want +got):\n%s", diff)
	}
}

func TestHomeAccess_IsOkWhenNoOtherAccountCanChangeTheFolder(t *testing.T) {
	t.Parallel()

	f := newFixture(t).withAccess(&accessList{})

	want := Result{ID: "home_access", Status: StatusOK, Message: Text{Key: "doctor.home_access_ok"}}
	if diff := cmp.Diff(want, f.service().homeAccess(), ignoringTheScreen()); diff != "" {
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
		Hint:    Text{Key: "doctor.home_access_open_hint", Args: []any{folder, folder, userSID}},
		Items:   []string{"Everyone (S-1-1-0)", "S-1-9-4242-9"},
	}
	if diff := cmp.Diff(want, f.service().homeAccess(), ignoringTheScreen()); diff != "" {
		t.Errorf("home_access over a folder that two accounts can change (-want +got):\n%s", diff)
	}
}

func TestHomeAccess_TheHintAndTheStepsHoldTheSameTwoCommandsInEveryLanguageWithTheFolderQuoted(t *testing.T) {
	t.Parallel()

	f := newFixture(t).withAccess(&accessList{others: []platform.Account{everyone(), stranger()}})
	folder := f.home.Root()

	if !strings.Contains(folder, " ") {
		t.Fatalf("the phpv folder of the fixture is %q, want a path with a space", folder)
	}

	want := []string{
		`icacls "` + folder + `" /reset`,
		`icacls "` + folder + `" /inheritance:r /grant:r "*` + userSID + `:(OI)(CI)F" "*S-1-5-18:(OI)(CI)F" "*S-1-5-32-544:(OI)(CI)F"`,
	}

	result := f.service().homeAccess()

	for _, lang := range []i18n.Lang{i18n.English, "es"} {
		if diff := cmp.Diff(want, commandsOf(t, lang, result.Hint)); diff != "" {
			t.Errorf("the commands in the hint in %s (-want +got):\n%s", lang, diff)
		}

		if len(result.Steps) != len(want) {
			t.Fatalf("the steps of the fix = %d, want one for each command: %d", len(result.Steps), len(want))
		}

		for i, step := range result.Steps {
			if diff := cmp.Diff(want[i:i+1], commandsOf(t, lang, step)); diff != "" {
				t.Errorf("the commands in step %d in %s (-want +got):\n%s", i+1, lang, diff)
			}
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

// icaclsCommand is an icacls command in a text: the quoted folder, and then
// switches and quoted accounts up to the first plain word. A period or a
// comma that touches the command is part of what a user would copy, so it
// is part of the match.
var icaclsCommand = regexp.MustCompile(`icacls "[^"]*"(?: /\S+| "[^"]*"\S*)+`)

// commandsOf renders text in lang, without the backticks that mark a command
// on a screen, and returns the icacls commands that it holds, in order.
func commandsOf(t *testing.T, lang i18n.Lang, text Text) []string {
	t.Helper()

	translator, err := i18n.New(lang)
	if err != nil {
		t.Fatal(err)
	}

	return icaclsCommand.FindAllString(strings.ReplaceAll(translator.Text(text.Key, text.Args...), "`", ""), -1)
}
