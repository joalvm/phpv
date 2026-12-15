package home

import "os"

// IsReadOnly reports whether the file at path is read-only: a file whose
// mode has no write bit for its owner, which on Windows is the read-only
// attribute. A path with no file is not read-only, nor is a folder, nor a
// path that cannot be examined: the write that follows says why it fails.
func IsReadOnly(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}

	return info.Mode().IsRegular() && info.Mode().Perm()&0o200 == 0
}
