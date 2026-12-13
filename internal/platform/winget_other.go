//go:build !windows

package platform

// UninstallKey is the registry key, below HKEY_CURRENT_USER and below
// HKEY_LOCAL_MACHINE, where Windows lists the programs installed for one
// user and for every user.
const UninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall`

// WinGetPackages stands for the packages of WinGet, which exists only on
// Windows.
type WinGetPackages struct{}

// NewWinGetPackages returns WinGetPackages that find no package.
func NewWinGetPackages(_ string) WinGetPackages {
	return WinGetPackages{}
}

// Of returns "": no WinGet package installs a program outside Windows.
func (WinGetPackages) Of(_ string) (string, error) {
	return "", nil
}
