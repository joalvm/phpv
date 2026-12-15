package selfupdatetest

import (
	"debug/pe"
	"testing"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// PhpvExe returns the content of a phpv.exe for arch, one of the names that
// GOARCH uses: amd64, arm64 or 386. It is a PE file of that machine, which
// the program that updates phpv checks before it puts the file in place,
// followed by marker, so that two builds that differ in marker differ in
// their bytes. The file does not run.
func PhpvExe(tb testing.TB, arch, marker string) string {
	tb.Helper()

	var file platformtest.PE

	switch arch {
	case "amd64":
	case "arm64":
		file.Machine = pe.IMAGE_FILE_MACHINE_ARM64
	case "386":
		file.PE32 = true
	default:
		tb.Fatalf("no phpv.exe for the architecture %q: use amd64, arm64 or 386", arch)
	}

	return string(file.Bytes("phpv.exe")) + marker
}
