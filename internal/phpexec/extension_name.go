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

// ExtensionNames returns the names of modules, as php -m lists them, each as
// ExtensionName reads it.
func ExtensionNames(modules []string) map[string]bool {
	names := make(map[string]bool, len(modules))
	for _, module := range modules {
		names[ExtensionName(module)] = true
	}

	return names
}
