package platform

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// CreatePrivateFolder creates the folder path, with its missing parents,
// when it does not exist. Each folder it creates gets its own access list,
// which takes nothing from its parent: full control for the user who runs
// phpv, SYSTEM and Administrators, and nothing for anyone else. A folder at
// the root of a drive would otherwise let every other user change what phpv
// runs, since the root passes Modify down to Authenticated Users. A parent
// has the list too, because whoever can rename it can put a folder of their
// own in its place, with another phpv inside. The access list is set as the
// folder is created, so no moment exists when another user can write in it.
// A folder that exists keeps its access list: the user chose it. A file at
// path is an error.
func CreatePrivateFolder(path string) error {
	info, err := os.Stat(path)
	if err == nil && !info.IsDir() {
		return fmt.Errorf("create the folder %s: %w", path, windows.ERROR_DIRECTORY)
	}

	if err == nil {
		return nil
	}

	if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("create the folder %s: %w", path, err)
	}

	if parent := filepath.Dir(path); parent != path {
		if err := CreatePrivateFolder(parent); err != nil {
			return err
		}
	}

	if err := makePrivateFolder(path); err != nil {
		return fmt.Errorf("create the folder %s: %w", path, err)
	}

	return nil
}

// makePrivateFolder creates path, whose parent exists, with the access list
// of a private folder. Another phpv may create it first: the one that
// exists stays.
func makePrivateFolder(path string) error {
	attributes, err := privateAttributes()
	if err != nil {
		return err
	}

	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}

	if err := windows.CreateDirectory(name, attributes); err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return err
	}

	return nil
}

// privateAttributes returns the security attributes of a private folder:
// a protected access list, inherited by what the folder holds, that gives
// full control to the user of this process, SYSTEM and Administrators.
func privateAttributes() (*windows.SecurityAttributes, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, fmt.Errorf("read the user of this process: %w", err)
	}

	descriptor, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		return nil, fmt.Errorf("build the access list of a private folder: %w", err)
	}

	attributes := &windows.SecurityAttributes{SecurityDescriptor: descriptor}
	attributes.Length = uint32(unsafe.Sizeof(*attributes))

	return attributes, nil
}
