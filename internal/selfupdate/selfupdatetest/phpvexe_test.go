package selfupdatetest

import (
	"debug/pe"
	"fmt"
	"strings"
	"testing"
)

func TestPhpvExe_IsAPEFileOfTheMachineOfTheArchitecture(t *testing.T) {
	t.Parallel()

	tests := []struct {
		arch string
		want uint16
	}{
		{arch: "amd64", want: pe.IMAGE_FILE_MACHINE_AMD64},
		{arch: "arm64", want: pe.IMAGE_FILE_MACHINE_ARM64},
		{arch: "386", want: pe.IMAGE_FILE_MACHINE_I386},
	}

	for _, tc := range tests {
		t.Run(tc.arch, func(t *testing.T) {
			t.Parallel()

			content := PhpvExe(t, tc.arch, "the new phpv")

			file, err := pe.NewFile(strings.NewReader(content))
			if err != nil {
				t.Fatalf("PhpvExe(%q) is no PE file: %v", tc.arch, err)
			}

			if file.Machine != tc.want {
				t.Errorf("PhpvExe(%q) is a file of the machine %#x, want %#x", tc.arch, file.Machine, tc.want)
			}

			if !strings.HasSuffix(content, "the new phpv") {
				t.Errorf("PhpvExe(%q) does not end with its marker", tc.arch)
			}
		})
	}
}

func TestPhpvExe_TheMarkerMakesTwoBuildsDiffer(t *testing.T) {
	t.Parallel()

	if PhpvExe(t, "amd64", "the new phpv") == PhpvExe(t, "amd64", "another phpv") {
		t.Error("PhpvExe with two markers returned the same bytes")
	}
}

func TestPhpvExe_AnArchitectureItDoesNotKnowStopsTheTest(t *testing.T) {
	t.Parallel()

	recorder := &fatalRecorder{}

	PhpvExe(recorder, "riscv64", "the new phpv")

	if !strings.Contains(recorder.message, "riscv64") {
		t.Errorf("PhpvExe(%q) stopped the test with %q, want a message that names the architecture", "riscv64", recorder.message)
	}
}

// fatalRecorder stands in for the testing.TB of a test, and records the
// message of Fatalf instead of stopping.
type fatalRecorder struct {
	testing.TB

	message string
}

func (r *fatalRecorder) Helper() {}

func (r *fatalRecorder) Fatalf(format string, args ...any) {
	r.message = fmt.Sprintf(format, args...)
}
