package phpexec

import "testing"

func TestExtensionName_ReadsANameAsTheNameOfItsDLL(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"gd":           "gd",
		"GD":           "gd",
		"zend-opcache": "opcache",
		"Zend OPcache": "opcache",
		"pdo_mysql":    "pdo_mysql",
		"Core":         "core",
		"Zend Foo":     "zend-foo",
	}

	for name, want := range tests {
		if got := ExtensionName(name); got != want {
			t.Errorf("ExtensionName(%q) = %q, want %q", name, got, want)
		}
	}
}
