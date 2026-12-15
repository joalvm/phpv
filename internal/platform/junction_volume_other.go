//go:build !windows

package platform

// CheckJunctionVolume returns nil: outside Windows the switch is a symbolic
// link, which every volume of a Unix file system holds.
func CheckJunctionVolume(dir string) error {
	return nil
}
