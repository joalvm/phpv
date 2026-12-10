//go:build !windows

package platform

import "testing"

func TestUserUILanguage_IsEmptyOutsideWindows(t *testing.T) {
	t.Parallel()

	if got := UserUILanguage(); got != "" {
		t.Errorf("UserUILanguage() = %q, want an empty string outside Windows", got)
	}
}
