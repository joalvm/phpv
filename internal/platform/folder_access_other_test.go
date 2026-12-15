//go:build !windows

package platform

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestReadFolderAccess_IsEmptyOutsideWindows(t *testing.T) {
	t.Parallel()

	got, err := ReadFolderAccess(t.TempDir())
	if diff := cmp.Diff(FolderAccess{}, got); err != nil || diff != "" {
		t.Errorf("ReadFolderAccess = %+v, %v, want an empty FolderAccess and no error (-want +got):\n%s", got, err, diff)
	}
}
