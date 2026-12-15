package app_test

import (
	"os"
	"path/filepath"
	"testing"
)

// notLoadingProjectDoctor is a machine whose working folder is a project that
// asks for an extension that the php.ini of its PHP turns on and that PHP
// fails to load, and for one that has no DLL.
func notLoadingProjectDoctor(t *testing.T) machine {
	t.Helper()

	m := withProject(t, healthyDoctor(t), `{"require": {"ext-json": "*", "ext-pdo_firebird": "*", "ext-redis": "*"}}`)

	ini := filepath.Join(m.root, "versions", "8.5", "php.ini")
	if err := os.WriteFile(ini, []byte(generatedIni("extension_dir = \"ext\"\nextension = php_pdo_firebird.dll\n")), 0o600); err != nil {
		t.Fatal(err)
	}

	return m
}
