package phpexec

import "strings"

// ExtensionName returns name, the name of an extension as PHP or Composer
// names it, like the one that php -m prints or the key of a requirement
// without its ext-, as the name of its DLL: in lowercase, with spaces as -,
// and zend-opcache as opcache.
func ExtensionName(name string) string {
	name = strings.ReplaceAll(strings.ToLower(name), " ", "-")

	if name == "zend-opcache" {
		return "opcache"
	}

	return name
}
