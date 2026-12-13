package platformtest

import (
	"path/filepath"
	"testing"
)

func TestOpenFolder_PassesEveryoneDownToWhatItHolds(t *testing.T) {
	t.Parallel()

	open := filepath.Join(t.TempDir(), "abierta ñandú")
	OpenFolder(t, open)

	inside := filepath.Join(open, "dentro")
	OpenFolder(t, inside)

	got := ReadAccess(t, inside)
	if _, ok := got.Allowed[Everyone]; !ok {
		t.Errorf("ReadAccess(%q) = %s, want Everyone let in", inside, got.SDDL)
	}

	if _, ok := got.Allowed[UserSID(t)]; !ok {
		t.Errorf("ReadAccess(%q) = %s, want the user let in", inside, got.SDDL)
	}
}
