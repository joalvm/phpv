package platformtest

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenFolder_PassesEveryoneDownToWhatItHolds(t *testing.T) {
	t.Parallel()

	open := filepath.Join(t.TempDir(), "abierta ñandú")
	OpenFolder(t, open)

	if got := AccessList(t, open); !strings.Contains(got, "(A;OICI;0x1301bf;;;WD)") || !strings.Contains(got, ";;;"+UserSID(t)+")") {
		t.Errorf("AccessList(%q) = %s, want Everyone and the user, passed down", open, got)
	}
}
