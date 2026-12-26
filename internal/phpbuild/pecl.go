package phpbuild

import (
	_ "embed"
	"slices"
	"strings"
)

// Source says where an extension that a Windows build of PHP does not bring
// comes from.
type Source string

// The sources of an extension.
const (
	// SourcePECL is an extension that PECL publishes a DLL for Windows of.
	SourcePECL Source = "pecl"
	// SourceNotOnWindows is an extension that does not exist on Windows.
	SourceNotOnWindows Source = "not_on_windows"
	// SourceUnknown is an extension that phpv does not know.
	SourceUnknown Source = "unknown"
)

// peclReleasesURL is the folder that holds one folder for each extension that
// PECL publishes a DLL for Windows of.
const peclReleasesURL = "https://downloads.php.net/~windows/pecl/releases/"

//go:embed pecl_windows.txt
var peclWindows string

// SourceOf returns where extension, a name like redis in any case, comes from.
func SourceOf(extension string) Source {
	name := strings.ToLower(extension)

	switch {
	// php-src has a config.m4 for these four and no config.w32.
	case slices.Contains([]string{"pcntl", "posix", "sysvmsg", "sysvsem"}, name):
		return SourceNotOnWindows
	case slices.Contains(peclNames(), name):
		return SourcePECL
	default:
		return SourceUnknown
	}
}

// URL returns the folder that the DLLs of extension are in, for one that
// comes from PECL, and "" for any other source.
func (s Source) URL(extension string) string {
	if s != SourcePECL {
		return ""
	}

	return peclReleasesURL + strings.ToLower(extension) + "/"
}

// peclNames returns the lines of pecl_windows.txt that are not a comment.
func peclNames() []string {
	return slices.DeleteFunc(strings.Split(strings.TrimSpace(peclWindows), "\n"), func(line string) bool {
		return strings.HasPrefix(line, "#")
	})
}
