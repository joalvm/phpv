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

// AccessList returns the access list of path in SDDL, like
// D:P(A;OICI;FA;;;SY).
func AccessList(tb testing.TB, path string) string {
	tb.Helper()

	descriptor, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		tb.Fatalf("read the access list of %s: %v", path, err)
	}

	return descriptor.String()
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
