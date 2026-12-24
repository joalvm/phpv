package conventions

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// unreachableFuzzTargets returns, as "file: Name", each fuzz target under
// root that CI could not run: CI fuzzes on Linux, amd64 and no build tag, so
// a target in a file that this build leaves out does not exist there, and
// nothing says so.
func unreachableFuzzTargets(root string) ([]string, error) {
	found, err := walkTree(root)
	if err != nil {
		return nil, err
	}

	linux := build.Default
	linux.GOOS, linux.GOARCH, linux.BuildTags = "linux", "amd64", nil

	var unreachable []string

	for _, rel := range found.goFiles {
		if !strings.HasSuffix(rel, "_test.go") {
			continue
		}

		path := filepath.Join(root, filepath.FromSlash(rel))

		built, err := linux.MatchFile(filepath.Split(path))
		if err != nil {
			return nil, fmt.Errorf("read the build constraints of %s: %w", rel, err)
		}

		if built {
			continue
		}

		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", rel, err)
		}

		for _, name := range fuzzTargets(file) {
			unreachable = append(unreachable, rel+": "+name)
		}
	}

	return unreachable, nil
}

// fuzzTargets returns the names of the fuzz targets that file declares:
// the functions Fuzz…(f *testing.F).
func fuzzTargets(file *ast.File) []string {
	var names []string

	for _, decl := range file.Decls {
		function, ok := decl.(*ast.FuncDecl)
		if !ok || function.Recv != nil || !strings.HasPrefix(function.Name.Name, "Fuzz") {
			continue
		}

		params := function.Type.Params.List
		if len(params) == 1 && types.ExprString(params[0].Type) == "*testing.F" {
			names = append(names, function.Name.Name)
		}
	}

	return names
}

func TestUnreachableFuzzTargets_ReportsTargetsThatLinuxDoesNotBuild(t *testing.T) {
	t.Parallel()

	const (
		target = "package fixture\n\nimport \"testing\"\n\nfunc FuzzRead(f *testing.F) {}\n"
		lookup = "package fixture\n\nimport \"testing\"\n\nfunc FuzzyMatch(t *testing.T) {}\n"
	)

	tests := []struct {
		name    string
		file    string
		content string
		want    []string
	}{
		{name: "plain_test_file", file: "x_test.go", content: target},
		{name: "windows_test_file", file: "x_windows_test.go", content: target, want: []string{"x_windows_test.go: FuzzRead"}},
		{name: "file_of_another_system", file: "x_darwin_test.go", content: target, want: []string{"x_darwin_test.go: FuzzRead"}},
		{name: "file_of_another_architecture", file: "x_arm64_test.go", content: target, want: []string{"x_arm64_test.go: FuzzRead"}},
		{name: "build_line_that_linux_meets", file: "x_test.go", content: "//go:build linux || windows\n\n" + target},
		{name: "build_line", file: "x_test.go", content: "//go:build windows\n\n" + target, want: []string{"x_test.go: FuzzRead"}},
		{
			name:    "build_line_after_a_comment",
			file:    "x_test.go",
			content: "// About the file.\n\n//go:build e2e\n\n" + target,
			want:    []string{"x_test.go: FuzzRead"},
		},
		{name: "build_line_below_the_package_clause", file: "x_test.go", content: target + "\n//go:build windows\n"},
		{name: "test_that_only_starts_like_a_target", file: "x_windows_test.go", content: lookup},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			writeFiles(t, root, tc.file)

			if err := os.WriteFile(filepath.Join(root, tc.file), []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}

			got, err := unreachableFuzzTargets(root)
			if err != nil {
				t.Fatalf("unreachableFuzzTargets(%q) error = %v", root, err)
			}

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("unreachableFuzzTargets of %s holding %q (-want +got):\n%s", tc.file, tc.content, diff)
			}
		})
	}
}

func TestRepository_EveryFuzzTargetRunsOnLinux(t *testing.T) {
	t.Parallel()

	got, err := unreachableFuzzTargets(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("unreachableFuzzTargets() error = %v", err)
	}

	if len(got) > 0 {
		t.Errorf("fuzz targets that CI, which fuzzes on Linux, cannot run: %v", got)
	}
}
