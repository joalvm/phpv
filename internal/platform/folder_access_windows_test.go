package platform

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/sys/windows"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

const (
	// nameless and namelessToo are SIDs that no account of the machine has,
	// so Windows names neither of them, whatever its language.
	nameless    = "S-1-9-4242-9"
	namelessToo = "S-1-9-4242-10"

	// modify is the right to read, write, execute and delete: the Modify of
	// the Security tab of Explorer.
	modify = "0x1301bf"

	// trustedInstaller is the SID of NT SERVICE\TrustedInstaller.
	trustedInstaller = "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464"
)

// folderWith returns a new folder below t.TempDir() whose access list takes
// nothing from its parent and holds full control for the user of this
// process, so the test can delete it, and entries.
func folderWith(t *testing.T, entries ...string) string {
	t.Helper()

	folder := filepath.Join(t.TempDir(), "phpv")
	if err := os.Mkdir(folder, 0o750); err != nil {
		t.Fatal(err)
	}

	setAccess(t, folder, protectedList(t, entries...))

	return folder
}

// protectedList returns the access list that holds full control for the user
// of this process and entries, each written in SDDL, and takes nothing from
// a parent.
func protectedList(t *testing.T, entries ...string) *windows.ACL {
	t.Helper()

	descriptor, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;" + platformtest.UserSID(t) + ")" + strings.Join(entries, ""))
	if err != nil {
		t.Fatalf("build an access list from %q: %v", entries, err)
	}

	acl, _, err := descriptor.DACL()
	if err != nil {
		t.Fatalf("read the access list built from %q: %v", entries, err)
	}

	return acl
}

// setAccess replaces the access list of the folder with acl, which a nil acl
// leaves with no list at all, and takes nothing from the parent.
func setAccess(t *testing.T, folder string, acl *windows.ACL) {
	t.Helper()

	info := windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION
	if err := windows.SetNamedSecurityInfo(folder, windows.SE_FILE_OBJECT, windows.SECURITY_INFORMATION(info), nil, nil, acl, nil); err != nil {
		t.Fatalf("set the access list of %s: %v", folder, err)
	}
}

// allow is an entry of an SDDL access list that grants mask to the account
// with sid, to the folder and to what it holds.
func allow(sid, mask string) string {
	return fmt.Sprintf("(A;OICI;%s;;;%s)", mask, sid)
}

// accounts returns the accounts of a folder whose names are not known.
func accounts(sids ...string) []Account {
	var found []Account
	for _, sid := range sids {
		found = append(found, Account{SID: sid})
	}

	return found
}

func readAccess(t *testing.T, folder string) FolderAccess {
	t.Helper()

	got, err := ReadFolderAccess(folder)
	if err != nil {
		t.Fatalf("ReadFolderAccess(%q) error = %v", folder, err)
	}

	if want := platformtest.UserSID(t); got.User != want {
		t.Errorf("ReadFolderAccess(%q).User = %q, want the user of this process, %q", folder, got.User, want)
	}

	return got
}

func TestReadFolderAccess_APrivateFolderHasNoOtherAccount(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(t.TempDir(), "phpv")
	if err := CreatePrivateFolder(folder); err != nil {
		t.Fatal(err)
	}

	if got := readAccess(t, folder); len(got.Others) != 0 {
		t.Errorf("ReadFolderAccess of a private folder = %+v, want no other account", got)
	}
}

func TestReadFolderAccess_EachRightOfTheListCounts(t *testing.T) {
	t.Parallel()

	rights := map[string]string{
		"FILE_ADD_FILE":         "0x2",
		"FILE_ADD_SUBDIRECTORY": "0x4",
		"FILE_DELETE_CHILD":     "0x40",
		"DELETE":                "0x10000",
		"WRITE_DAC":             "0x40000",
		"WRITE_OWNER":           "0x80000",
		"GENERIC_WRITE":         "0x40000000",
		"GENERIC_ALL":           "0x10000000",
	}

	for name, mask := range rights {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := readAccess(t, folderWith(t, allow(nameless, mask)))
			if diff := cmp.Diff(accounts(nameless), got.Others); diff != "" {
				t.Errorf("ReadFolderAccess with %s granted to %s: others (-want +got):\n%s", name, nameless, diff)
			}
		})
	}
}

func TestReadFolderAccess_RightsThatDoNotChangeTheFolderDoNotCount(t *testing.T) {
	t.Parallel()

	rights := map[string]string{
		"read_and_execute":                  "0x1200a9",
		"list_and_read_control":             "0x20001",
		"write_attributes_and_write_extras": "0x110",
	}

	for name, mask := range rights {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := readAccess(t, folderWith(t, allow(nameless, mask))); len(got.Others) != 0 {
				t.Errorf("ReadFolderAccess with %s granted to %s: others = %+v, want none", name, nameless, got.Others)
			}
		})
	}
}

func TestReadFolderAccess_AnEntryForWhatTheFolderHoldsCounts(t *testing.T) {
	t.Parallel()

	got := readAccess(t, folderWith(t, "(A;OICIIO;"+modify+";;;"+nameless+")"))
	if diff := cmp.Diff(accounts(nameless), got.Others); diff != "" {
		t.Errorf("ReadFolderAccess with an inherit-only entry: others (-want +got):\n%s", diff)
	}
}

func TestReadFolderAccess_AnEntryTheFolderInheritsCounts(t *testing.T) {
	t.Parallel()

	parent := folderWith(t, allow(nameless, modify))
	folder := filepath.Join(parent, "phpv")

	if err := os.Mkdir(folder, 0o750); err != nil {
		t.Fatal(err)
	}

	if access := platformtest.ReadAccess(t, folder); access.Protected || !strings.Contains(access.SDDL, "ID;") {
		t.Fatalf("the access list of %s is %s, want entries inherited from its parent", folder, access.SDDL)
	}

	got := readAccess(t, folder)
	if diff := cmp.Diff(accounts(nameless), got.Others); diff != "" {
		t.Errorf("ReadFolderAccess with an inherited entry: others (-want +got):\n%s", diff)
	}
}

func TestReadFolderAccess_AnEntryWithAConditionCounts(t *testing.T) {
	t.Parallel()

	got := readAccess(t, folderWith(t, "(XA;OICI;0x2;;;"+nameless+";(Member_of{SID(BA)}))"))
	if diff := cmp.Diff(accounts(nameless), got.Others); diff != "" {
		t.Errorf("ReadFolderAccess with an allow entry that holds a condition: others (-want +got):\n%s", diff)
	}
}

func TestReadFolderAccess_AnEmptyAccessListLetsNoAccountIn(t *testing.T) {
	t.Parallel()

	folder := folderWith(t)

	// An access list with no entry denies every account. The user gets
	// full control back to let the test delete the folder.
	t.Cleanup(func() { setAccess(t, folder, protectedList(t)) })

	empty, err := windows.SecurityDescriptorFromString("D:P")
	if err != nil {
		t.Fatal(err)
	}

	acl, _, err := empty.DACL()
	if err != nil || acl == nil {
		t.Fatalf("the access list of D:P = %v, %v, want a list with no entry", acl, err)
	}

	setAccess(t, folder, acl)

	if got := readAccess(t, folder); len(got.Others) != 0 {
		t.Errorf("ReadFolderAccess with an empty access list: others = %+v, want none", got.Others)
	}
}

func TestReadFolderAccess_ADenyEntryAloneDoesNotCount(t *testing.T) {
	t.Parallel()

	if got := readAccess(t, folderWith(t, "(D;OICI;FA;;;"+nameless+")")); len(got.Others) != 0 {
		t.Errorf("ReadFolderAccess with a deny entry for %s: others = %+v, want none", nameless, got.Others)
	}
}

func TestReadFolderAccess_TheAccountsOfWindowsAndTheUserNeverCount(t *testing.T) {
	t.Parallel()

	got := readAccess(t, folderWith(t,
		allow("SY", "FA"), allow("BA", "FA"), allow("CO", "FA"), allow(trustedInstaller, "FA"), allow(platformtest.UserSID(t), "FA")))
	if len(got.Others) != 0 {
		t.Errorf("ReadFolderAccess with full control for SYSTEM, Administrators, CREATOR OWNER, TrustedInstaller and the user: others = %+v, want none", got.Others)
	}
}

func TestReadFolderAccess_EveryoneCountsWithItsName(t *testing.T) {
	t.Parallel()

	got := readAccess(t, folderWith(t, allow("WD", modify)))
	if len(got.Others) != 1 || got.Others[0].SID != platformtest.Everyone || got.Others[0].Name == "" {
		t.Errorf("ReadFolderAccess with modify for Everyone: others = %+v, want Everyone, %s, with the name that Windows gives it", got.Others, platformtest.Everyone)
	}
}

func TestReadFolderAccess_AnAccountIsListedOnceAndTheAccountsAreSortedAsText(t *testing.T) {
	t.Parallel()

	// As text, S-1-9-4242-10 comes before S-1-9-4242-9.
	got := readAccess(t, folderWith(t, allow(nameless, "0x2"), allow(namelessToo, modify), allow(nameless, "0x10000")))
	if diff := cmp.Diff(accounts(namelessToo, nameless), got.Others); diff != "" {
		t.Errorf("ReadFolderAccess with two entries of one SID and one of another: others (-want +got):\n%s", diff)
	}
}

func TestReadFolderAccess_AFolderWithNoAccessListIsOpenToEveryone(t *testing.T) {
	t.Parallel()

	folder := folderWith(t)
	setAccess(t, folder, nil)

	got := readAccess(t, folder)
	if len(got.Others) != 1 || got.Others[0].SID != platformtest.Everyone || got.Others[0].Name == "" {
		t.Errorf("ReadFolderAccess with no access list: others = %+v, want Everyone, %s", got.Others, platformtest.Everyone)
	}
}

func TestReadFolderAccess_MissingFolderMatchesErrNotExist(t *testing.T) {
	t.Parallel()

	for name, folder := range map[string]string{
		"folder":           filepath.Join(t.TempDir(), "phpv"),
		"folder_and_above": filepath.Join(t.TempDir(), "above", "phpv"),
	} {
		if _, err := ReadFolderAccess(folder); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("ReadFolderAccess of a missing %s error = %v, want one that matches fs.ErrNotExist", name, err)
		}
	}
}
