//go:build !windows

package platform

// UserUILanguage returns an empty string: only Windows gives phpv a user
// UI language to read.
func UserUILanguage() string {
	return ""
}
