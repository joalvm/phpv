package platform

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The rights of a folder that x/sys/windows does not name.
const (
	// fileAddFile is FILE_ADD_FILE, the right to create a file in a folder.
	fileAddFile = 0x2

	// fileAddSubdirectory is FILE_ADD_SUBDIRECTORY, the right to create a
	// folder in a folder.
	fileAddSubdirectory = 0x4

	// fileDeleteChild is FILE_DELETE_CHILD, the right to delete what a folder
	// holds, whatever the access list of the item says.
	fileDeleteChild = 0x40

	// changesFolder is every right that lets an account change a folder or
	// what it holds.
	changesFolder = fileAddFile | fileAddSubdirectory | fileDeleteChild |
		windows.DELETE | windows.WRITE_DAC | windows.WRITE_OWNER | windows.GENERIC_WRITE | windows.GENERIC_ALL
)

// accessAllowedCallbackACEType is the type of an allow entry that holds a
// condition, as ACCESS_ALLOWED_ACE_TYPE is the type of one that holds none.
// The two lay out their rights and their SID the same way.
const accessAllowedCallbackACEType = 9

// The accounts that never count as another account, besides the user of the
// process.
const (
	systemSID = "S-1-5-18"

	administratorsSID = "S-1-5-32-544"

	trustedInstallerSID = "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464"

	// creatorOwnerSID stands for whoever creates a file in the folder.
	creatorOwnerSID = "S-1-3-0"

	// everyoneSID is Everyone, which a folder with no access list lets in.
	everyoneSID = "S-1-1-0"
)

// ReadFolderAccess returns who may change the folder at path, from its
// access list alone: not the owner, not an entry that denies, and not the
// access list of what the folder holds or of its parents. An account counts
// when an allow entry grants it a right that creates, deletes or rewrites
// the folder or what it holds. An entry that the folder inherits counts, so
// does one that applies only to what the folder holds, and so does one with a
// condition, since the access list does not say whether the condition holds.
// A folder with no access list lets every account in, so it gives Everyone.
// A folder that does not exist gives an error that matches fs.ErrNotExist.
func ReadFolderAccess(path string) (FolderAccess, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return FolderAccess{}, fmt.Errorf("read the user of this process: %w", err)
	}

	access := FolderAccess{User: user.User.Sid.String()}

	acl, err := readAccessList(path)
	if err != nil {
		return FolderAccess{}, err
	}

	// Windows reports a folder with no access list as a missing one or as a
	// null one, and either lets every account do anything.
	if acl == nil {
		access.Others = []Account{accountOf(everyoneSID)}

		return access, nil
	}

	granted, err := sidsGrantingChange(acl)
	if err != nil {
		return FolderAccess{}, fmt.Errorf("read the access list of %s: %w", path, err)
	}

	access.Others = othersOf(granted, access.User)

	return access, nil
}

// readAccessList returns the access list of the folder at path, or nil when
// the folder has none.
func readAccessList(path string) (*windows.ACL, error) {
	descriptor, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return nil, fmt.Errorf("read the access list of %s: %w", path, err)
	}

	acl, _, err := descriptor.DACL()
	if err != nil && !errors.Is(err, windows.ERROR_OBJECT_NOT_FOUND) {
		return nil, fmt.Errorf("read the access list of %s: %w", path, err)
	}

	return acl, nil
}

// othersOf returns each of sids once, as an account sorted by SID as text,
// but for the user and the accounts of Windows.
func othersOf(sids []string, user string) []Account {
	var others []Account

	for _, sid := range sids {
		if sid == user || isAccountOfWindows(sid) || slices.ContainsFunc(others, func(a Account) bool { return a.SID == sid }) {
			continue
		}

		others = append(others, accountOf(sid))
	}

	slices.SortFunc(others, func(a, b Account) int { return cmp.Compare(a.SID, b.SID) })

	return others
}

// sidsGrantingChange returns the SID of each allow entry of acl that grants a
// right of changesFolder, in the order of the list.
func sidsGrantingChange(acl *windows.ACL) ([]string, error) {
	var sids []string

	for i := range uint32(acl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &ace); err != nil {
			return nil, fmt.Errorf("read entry %d: %w", i, err)
		}

		allows := ace.Header.AceType == windows.ACCESS_ALLOWED_ACE_TYPE || ace.Header.AceType == accessAllowedCallbackACEType
		if allows && ace.Mask&changesFolder != 0 {
			sids = append(sids, (*windows.SID)(unsafe.Pointer(&ace.SidStart)).String())
		}
	}

	return sids, nil
}

// isAccountOfWindows reports whether sid is one of the accounts that Windows
// itself runs as, which never count as another account.
func isAccountOfWindows(sid string) bool {
	switch sid {
	case systemSID, administratorsSID, trustedInstallerSID, creatorOwnerSID:
		return true
	default:
		return false
	}
}

// accountOf returns the account with sid, with the name that Windows gives
// it, or none when Windows has no name for it. A lookup that fails for any
// other reason leaves the name empty too: it changes who counts for nothing.
func accountOf(sid string) Account {
	account := Account{SID: sid}

	parsed, err := windows.StringToSid(sid)
	if err != nil {
		return account
	}

	name, domain, _, err := parsed.LookupAccount("")
	if err != nil {
		return account
	}

	account.Name = name
	if domain != "" {
		account.Name = domain + `\` + name
	}

	return account
}
