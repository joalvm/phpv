package platformtest

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// UserSID returns the SID of the user of this process, like S-1-5-21-….
func UserSID(tb testing.TB) string {
	tb.Helper()

	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		tb.Fatalf("read the user of this process: %v", err)
	}

	return user.User.Sid.String()
}

// Everyone is the SID of Everyone, which SDDL writes WD.
const Everyone = "S-1-1-0"

// Access is what the access list of a folder says. SDDL writes some SIDs
// as short names, like LA for the built-in Administrator account, so the
// tests compare SIDs in full instead.
type Access struct {
	// SDDL is the access list as text, for the messages of a test.
	SDDL string

	// Protected reports that the list takes nothing from the parent.
	Protected bool

	// Allowed maps the SID of each allow entry, like S-1-5-18, to the
	// rights it grants.
	Allowed map[string]windows.ACCESS_MASK
}

// ReadAccess returns what the access list of path says.
func ReadAccess(tb testing.TB, path string) Access {
	tb.Helper()

	descriptor, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		tb.Fatalf("read the access list of %s: %v", path, err)
	}

	control, _, err := descriptor.Control()
	if err != nil {
		tb.Fatalf("read the control of the access list of %s: %v", path, err)
	}

	acl, _, err := descriptor.DACL()
	if err != nil {
		tb.Fatalf("read the access list of %s: %v", path, err)
	}

	access := Access{SDDL: descriptor.String(), Protected: control&windows.SE_DACL_PROTECTED != 0, Allowed: map[string]windows.ACCESS_MASK{}}

	for i := range uint32(acl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &ace); err != nil {
			tb.Fatalf("read entry %d of the access list of %s: %v", i, path, err)
		}

		if ace.Header.AceType == windows.ACCESS_ALLOWED_ACE_TYPE {
			sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
			access.Allowed[sid.String()] |= ace.Mask
		}
	}

	return access
}

// OpenFolder creates the folder path with an access list that lets
// Everyone change what it holds, and passes that down, as the root of a
// drive does for Authenticated Users.
func OpenFolder(tb testing.TB, path string) {
	tb.Helper()

	descriptor, err := windows.SecurityDescriptorFromString("D:(A;OICI;FA;;;" + UserSID(tb) + ")(A;OICI;0x1301bf;;;WD)")
	if err != nil {
		tb.Fatalf("build an open access list: %v", err)
	}

	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		tb.Fatal(err)
	}

	attributes := &windows.SecurityAttributes{SecurityDescriptor: descriptor}
	attributes.Length = uint32(unsafe.Sizeof(*attributes))

	if err := windows.CreateDirectory(name, attributes); err != nil {
		tb.Fatalf("create the open folder %s: %v", path, err)
	}
}

// DenyNewFiles changes the access list of the folder at path so that the
// user of this process cannot create a file in it, as in a folder that
// needs administrator rights to write. The user keeps every other right:
// to read, change and delete what the folder holds, and to remove the
// folder, so a test cleans up after itself without administrator rights.
// The access list is protected, and passes full control of the user down to
// what the folder holds, and none of the refusal: a folder inside it takes
// new files.
func DenyNewFiles(tb testing.TB, path string) {
	tb.Helper()

	sid := UserSID(tb)

	descriptor, err := windows.SecurityDescriptorFromString("D:P(D;;" + addFileMask + ";;;" + sid + ")(A;OICI;FA;;;" + sid + ")")
	if err != nil {
		tb.Fatalf("build an access list that refuses new files: %v", err)
	}

	acl, _, err := descriptor.DACL()
	if err != nil {
		tb.Fatalf("read the access list that refuses new files: %v", err)
	}

	var info windows.SECURITY_INFORMATION = windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION

	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, info, nil, nil, acl, nil); err != nil {
		tb.Fatalf("refuse new files in %s: %v", path, err)
	}
}

// addFileMask is the right to create a file in a folder, FILE_ADD_FILE,
// which SDDL writes in hexadecimal.
const addFileMask = "0x2"
