package platform

import (
	"debug/pe"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestReadArchitecture_NamesTheMachineOfTheFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		file platformtest.PE
		want string
	}{
		{name: "amd64", file: platformtest.PE{}, want: "amd64"},
		{name: "arm64", file: platformtest.PE{Machine: pe.IMAGE_FILE_MACHINE_ARM64}, want: "arm64"},
		{name: "386", file: platformtest.PE{PE32: true}, want: "386"},
		{name: "arm32_has_no_name", file: platformtest.PE{Machine: pe.IMAGE_FILE_MACHINE_ARMNT}, want: "0x01c4"},
		{name: "a_number_debug_pe_refuses", file: platformtest.PE{Machine: 0x1234}, want: "0x1234"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := writePE(t, tc.file)

			if got, err := ReadArchitecture(path); err != nil || got != tc.want {
				t.Errorf("ReadArchitecture(%q) = %q, %v, want %q, nil", path, got, err, tc.want)
			}
		})
	}
}

func FuzzReadArchitecture(f *testing.F) {
	f.Add(platformtest.PE{}.Bytes("phpv.exe"))
	f.Add(platformtest.PE{Machine: 0x1234, PE32: true}.Bytes("phpv.exe"))
	f.Add([]byte("MZ"))
	f.Add([]byte(strings.Repeat("<?php echo 'phpv';\n", 10)))

	f.Fuzz(func(t *testing.T, data []byte) {
		path := filepath.Join(t.TempDir(), "phpv.exe")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}

		arch, err := ReadArchitecture(path)
		if err != nil && !errors.Is(err, ErrNotPE) {
			t.Errorf("ReadArchitecture of %d bytes = %q, %v, want a name or ErrNotPE", len(data), arch, err)
		}

		if err == nil && arch == "" {
			t.Errorf("ReadArchitecture of %d bytes = %q, nil, want a name", len(data), arch)
		}
	})
}
