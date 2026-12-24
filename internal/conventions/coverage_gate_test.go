package conventions

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// coverageGate is the script of the coverage gate that ci.yml runs,
// relative to this package.
const coverageGate = "../../.github/scripts/coverage-gate.sh"

// modulePackage is what go test prints before the name of each package
// under internal.
const modulePackage = "github.com/joalvm/phpv/internal/"

// runCoverageGate runs the coverage gate with a POSIX shell in root, with
// args, and returns its exit code and what it printed. It skips the test
// where no sh is installed.
func runCoverageGate(t *testing.T, root string, args ...string) (code int, output string) {
	t.Helper()

	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh to run the coverage gate with")
	}

	script, err := filepath.Abs(filepath.FromSlash(coverageGate))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(script); err != nil {
		t.Fatalf("the coverage gate: %v", err)
	}

	command := exec.CommandContext(t.Context(), sh, append([]string{filepath.ToSlash(script)}, args...)...)
	command.Dir = root

	out, err := command.CombinedOutput()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return exit.ExitCode(), string(out)
	}

	if err != nil {
		t.Fatalf("run the coverage gate: %v", err)
	}

	return 0, string(out)
}

// gatedTree returns a repository whose gated packages are composer,
// phpbuild and platform, which always are, and doctor and project, for
// their commands. app has only the test of a commands file.
func gatedTree(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	writeFiles(t, root,
		"internal/app/commands_test.go",
		"internal/console/console.go",
		"internal/doctor/commands_windows.go",
		"internal/project/commands.go",
		"internal/project/commands_sync.go",
	)

	return root
}

// testOutput returns what go test -cover prints when each package of
// coverages covers what its value says. A package with no value has no
// test files.
func testOutput(coverages map[string]string) string {
	var output strings.Builder

	for _, name := range slices.Sorted(maps.Keys(coverages)) {
		if coverages[name] == "" {
			output.WriteString("?   \t" + modulePackage + name + "\t[no test files]\n")

			continue
		}

		output.WriteString("ok  \t" + modulePackage + name + "\t1.2s\tcoverage: " + coverages[name] + " of statements\n")
	}

	return output.String()
}

func TestCoverageGate_FailsOnlyWhenAGatedPackageFallsShort(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// change replaces the coverage of packages that pass, and drop
		// takes their line out of the output.
		change map[string]string
		drop   string
		// failed is the package that the gate has to name, if it fails.
		failed string
	}{
		{name: "every_package_covered"},
		{name: "exactly_the_threshold", change: map[string]string{"project": "85.0%"}},
		{name: "a_command_package_under", change: map[string]string{"project": "84.9%"}, failed: "project"},
		{name: "a_package_of_windows_commands_under", change: map[string]string{"doctor": "10.0%"}, failed: "doctor"},
		{name: "a_package_always_gated_under", change: map[string]string{"platform": "0.0%"}, failed: "platform"},
		{name: "a_gated_package_with_no_line", drop: "project", failed: "project"},
		{name: "a_gated_package_with_no_test_files", change: map[string]string{"composer": ""}, failed: "composer"},
		{name: "a_gated_package_with_no_statements", change: map[string]string{"phpbuild": "[no statements]"}, failed: "phpbuild"},
		{name: "a_package_without_a_gate_under", change: map[string]string{"console": "10.0%"}},
		{name: "a_package_with_only_the_test_of_commands_under", change: map[string]string{"app": "10.0%"}},
		{name: "a_package_without_a_gate_with_no_test_files", change: map[string]string{"console": ""}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			coverages := map[string]string{
				"app": "90.0%", "composer": "90.0%", "console": "90.0%", "doctor": "90.0%",
				"phpbuild": "90.0%", "platform": "90.0%", "project": "90.0%",
			}
			maps.Copy(coverages, tc.change)
			delete(coverages, tc.drop)

			root := gatedTree(t)
			file := filepath.Join(root, "go-test.txt")

			if err := os.WriteFile(file, []byte(testOutput(coverages)), 0o600); err != nil {
				t.Fatal(err)
			}

			code, output := runCoverageGate(t, root, "go-test.txt")

			want := 0
			if tc.failed != "" {
				want = 1
			}

			if code != want {
				t.Errorf("coverage-gate.sh of %q exited %d, want %d:\n%s", testOutput(coverages), code, want, output)
			}

			assertGateErrors(t, output, tc.failed)
		})
	}
}

// assertGateErrors fails the test unless output has one ::error:: line, that
// names failed, or none when failed is empty.
func assertGateErrors(t *testing.T, output, failed string) {
	t.Helper()

	var found []string

	for line := range strings.Lines(output) {
		if strings.HasPrefix(line, "::error::") {
			found = append(found, strings.TrimSpace(line))
		}
	}

	if failed == "" {
		if len(found) > 0 {
			t.Errorf("coverage-gate.sh printed the errors %q, want none", found)
		}

		return
	}

	if len(found) != 1 || !strings.HasPrefix(found[0], "::error::"+modulePackage+failed+" ") {
		t.Errorf("coverage-gate.sh printed the errors %q, want one that names %s:\n%s", found, failed, output)
	}
}

func TestCoverageGate_RefusesToRunWithoutItsFile(t *testing.T) {
	t.Parallel()

	for name, args := range map[string][]string{"no_argument": nil, "missing_file": {"go-test.txt"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if code, output := runCoverageGate(t, gatedTree(t), args...); code != 2 {
				t.Errorf("coverage-gate.sh %q exited %d, want 2:\n%s", args, code, output)
			}
		})
	}
}
