package platform

import (
	"os"
	"path/filepath"
	"testing"
)

// microsoftSigned returns a file of the system folder that carries an
// Authenticode signature of its own from Microsoft Corporation. Windows
// signs most of its files through catalogs, which VerifySignature does
// not read; the copies of the VC++ runtime that .NET Framework 4.8 keeps
// in System32 carry their own signature, on Windows 10, 11 and Server.
func microsoftSigned(t *testing.T) string {
	t.Helper()

	dir, err := SystemDir()
	if err != nil {
		t.Fatalf("SystemDir() error = %v", err)
	}

	for _, name := range []string{"vcruntime140_clr0400.dll", "msvcp140_clr0400.dll", "ucrtbase_clr0400.dll"} {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}

	t.Fatalf("%s holds no copy of the VC++ runtime of .NET Framework", dir)

	return ""
}

func TestVerifySignature_AcceptsAFileThatMicrosoftSigned(t *testing.T) {
	t.Parallel()

	path := microsoftSigned(t)

	if err := VerifySignature(path, "Microsoft Corporation"); err != nil {
		t.Errorf("VerifySignature(%q, Microsoft Corporation) = %v, want nil", path, err)
	}
}

func TestVerifySignature_RefusesAFileThatSignerDidNotSign(t *testing.T) {
	t.Parallel()

	signed := microsoftSigned(t)

	// The go tool builds the test binary without a signature.
	unsigned, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable() error = %v", err)
	}

	content, err := os.ReadFile(signed)
	if err != nil {
		t.Fatalf("read %s: %v", signed, err)
	}

	// A byte in the middle of the file is code or data, which the
	// signature covers.
	content[len(content)/2]++

	changed := filepath.Join(t.TempDir(), "vc_redist.x64.exe")
	if err := os.WriteFile(changed, content, 0o600); err != nil {
		t.Fatalf("write %s: %v", changed, err)
	}

	tests := []struct {
		name   string
		path   string
		signer string
	}{
		{name: "unsigned_test_binary", path: unsigned, signer: "Microsoft Corporation"},
		{name: "another_signer", path: signed, signer: "Google LLC"},
		{name: "signed_file_changed_later", path: changed, signer: "Microsoft Corporation"},
		{name: "missing_file", path: filepath.Join(t.TempDir(), "vc_redist.x64.exe"), signer: "Microsoft Corporation"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if err := VerifySignature(tc.path, tc.signer); err == nil {
				t.Errorf("VerifySignature(%q, %q) = nil, want an error", tc.path, tc.signer)
			}
		})
	}
}
