package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// notLoadingProjectDoctor is a machine whose working folder is a project that
// asks for an extension that the php.ini of its PHP turns on and that PHP
// fails to load, and for one that has no DLL.
func notLoadingProjectDoctor(t *testing.T) machine {
	t.Helper()

	m := withProject(t, healthyDoctor(t), `{"require": {"ext-json": "*", "ext-pdo_firebird": "*", "ext-redis": "*"}}`)

	layer := filepath.Join(m.root, "config", "8.5.toml")
	if err := os.MkdirAll(filepath.Dir(layer), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(layer, []byte("[extensions]\npdo_firebird = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	ext := filepath.Join(m.root, "versions", "8.5", "ext")
	if err := os.MkdirAll(ext, 0o750); err != nil {
		t.Fatal(err)
	}

	platformtest.WritePE(t, filepath.Join(ext, "php_pdo_firebird.dll"), platformtest.PE{Exports: []string{"get_module"}})
	phpexectest.CannotLoad(t, filepath.Dir(ext), "pdo_firebird")

	ini := filepath.Join(m.root, "versions", "8.5", "php.ini")
	if err := os.WriteFile(ini, []byte(generatedIni("extension_dir = \"ext\"\nextension = php_pdo_firebird.dll\n")), 0o600); err != nil {
		t.Fatal(err)
	}

	return m
}
