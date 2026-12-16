//go:build !windows

package platform

// ReadFolderAccess returns an empty FolderAccess and no error: access lists
// of this kind exist only on Windows, so no other account is known to change
// the folder.
func ReadFolderAccess(_ string) (FolderAccess, error) {
	return FolderAccess{}, nil
}
