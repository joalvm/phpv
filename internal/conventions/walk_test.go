package conventions

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// tree is what a walk finds: the Go files and the folders of a tree, as
// slash-separated paths relative to its root.
type tree struct {
	goFiles []string
	dirs    []string
}

// walkTree lists the Go files and folders under root. It skips what is
// not phpv's code: version control, the agent links, build output and
// test fixtures, which break the rules on purpose. The root itself is
// always walked, so a rule can run on a fixture tree under testdata.
func walkTree(root string) (tree, error) {
	var found tree

	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || name == root {
			return err
		}

		if entry.IsDir() && isSkippedDir(entry.Name()) {
			return filepath.SkipDir
		}

		rel, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}

		rel = filepath.ToSlash(rel)
		if entry.IsDir() {
			found.dirs = append(found.dirs, rel)

			return nil
		}

		if filepath.Ext(rel) == ".go" {
			found.goFiles = append(found.goFiles, rel)
		}

		return nil
	})
	if err != nil {
		return tree{}, fmt.Errorf("walk %s: %w", root, err)
	}

	return found, nil
}

func isSkippedDir(name string) bool {
	switch name {
	case ".git", ".claude", ".agents", "dist", "testdata":
		return true
	}

	return false
}

func TestWalkTree_SkipsWhatIsNotPhpvCode(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeFiles(t, root,
		"cmd/phpv/main.go",
		"internal/home/paths.go",
		"internal/home/testdata/utils.go",
		".git/hooks/pre_commit.go",
		".claude/skills/helpers.go",
		".agents/skills/helpers.go",
		"dist/phpv.go",
		"README.md",
	)

	got, err := walkTree(root)
	if err != nil {
		t.Fatalf("walkTree(%q) error = %v", root, err)
	}

	wantFiles := []string{"cmd/phpv/main.go", "internal/home/paths.go"}
	if diff := cmp.Diff(wantFiles, got.goFiles); diff != "" {
		t.Errorf("walkTree(%q) Go files (-want +got):\n%s", root, diff)
	}

	wantDirs := []string{"cmd", "cmd/phpv", "internal", "internal/home"}
	if diff := cmp.Diff(wantDirs, got.dirs); diff != "" {
		t.Errorf("walkTree(%q) folders (-want +got):\n%s", root, diff)
	}
}

func TestWalkTree_WalksARootNamedTestdata(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "testdata")
	writeFiles(t, root, "utils.go")

	got, err := walkTree(root)
	if err != nil {
		t.Fatalf("walkTree(%q) error = %v", root, err)
	}

	if diff := cmp.Diff([]string{"utils.go"}, got.goFiles); diff != "" {
		t.Errorf("walkTree(%q) Go files (-want +got):\n%s", root, diff)
	}
}

func TestWalkTree_FailsOnAMissingRoot(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "missing")

	if _, err := walkTree(root); err == nil {
		t.Errorf("walkTree(%q) error = nil, want an error", root)
	}
}

// writeFiles creates each slash-separated path under root, with a
// package clause as its content.
func writeFiles(t *testing.T, root string, paths ...string) {
	t.Helper()

	for _, rel := range paths {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatalf("create the folder of %s: %v", rel, err)
		}

		if err := os.WriteFile(path, []byte("package fixture\n"), 0o600); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
}
