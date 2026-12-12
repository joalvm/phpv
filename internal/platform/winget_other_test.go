//go:build !windows

package platform

import "testing"

func TestWinGetPackages_FindNoPackageOutsideWindows(t *testing.T) {
	t.Parallel()

	got, err := NewWinGetPackages(UninstallKey).Of("/opt/phpv/bin/phpv")
	if got != "" || err != nil {
		t.Errorf(`Of("/opt/phpv/bin/phpv") = %q, %v, want "" and no error`, got, err)
	}
}
