package conventions

import (
	"fmt"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// testFileCeiling is the most lines of code a _test.go file holds, per
// go-code-style. revive checks the ceiling of the other files.
const testFileCeiling = 400

// oversizedTestFiles returns the _test.go files under root that hold more
// lines of code than testFileCeiling.
func oversizedTestFiles(root string) ([]string, error) {
	found, err := walkTree(root)
	if err != nil {
		return nil, err
	}

	var oversized []string

	for _, rel := range found.goFiles {
		if !strings.HasSuffix(rel, "_test.go") {
			continue
		}

		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", rel, err)
		}

		lines, err := codeLines(src)
		if err != nil {
			return nil, fmt.Errorf("count the lines of code of %s: %w", rel, err)
		}

		if lines > testFileCeiling {
			oversized = append(oversized, rel)
		}
	}

	return oversized, nil
}

// codeLines counts the lines of src that hold Go code. A line with only a
// comment, or nothing, does not count, so the count reads the Go
// tokenizer instead of guessing from the text. A token over several
// lines, like a raw string, counts every line it covers.
func codeLines(src []byte) (int, error) {
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(src))

	var (
		errs scanner.ErrorList
		scan scanner.Scanner
	)

	scan.Init(file, src, errs.Add, 0)

	lines := map[int]bool{}

	for {
		pos, tok, lit := scan.Scan()
		if tok == token.EOF {
			break
		}

		// The tokenizer inserts a semicolon at each line end; it is not
		// code anyone wrote.
		if tok == token.SEMICOLON && lit == "\n" {
			continue
		}

		first := file.Line(pos)
		for line := first; line <= first+strings.Count(lit, "\n"); line++ {
			lines[line] = true
		}
	}

	if err := errs.Err(); err != nil {
		return 0, err
	}

	return len(lines), nil
}

func TestOversizedTestFiles_ReportsOnlyFilesOverTheCeiling(t *testing.T) {
	t.Parallel()

	root := filepath.Join("testdata", "length")

	got, err := oversizedTestFiles(root)
	if err != nil {
		t.Fatalf("oversizedTestFiles(%q) error = %v", root, err)
	}

	want := []string{"over_ceiling/over_test.go"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("oversizedTestFiles(%q) (-want +got):\n%s", root, diff)
	}
}

func TestOversizedTestFiles_RepositoryPasses(t *testing.T) {
	t.Parallel()

	root := filepath.Join("..", "..")

	got, err := oversizedTestFiles(root)
	if err != nil {
		t.Fatalf("oversizedTestFiles(%q) error = %v", root, err)
	}

	if len(got) != 0 {
		t.Errorf("oversizedTestFiles(%q) = %q, want none over %d lines of code", root, got, testFileCeiling)
	}
}

func TestCodeLines_SkipsCommentsAndBlankLines(t *testing.T) {
	t.Parallel()

	name := filepath.Join("testdata", "lines", "mixed.go")

	src, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}

	got, err := codeLines(src)
	if err != nil {
		t.Fatalf("codeLines(%s) error = %v", name, err)
	}

	if want := 7; got != want {
		t.Errorf("codeLines(%s) = %d, want %d", name, got, want)
	}
}

func TestCodeLines_FailsOnSourceThatIsNotGo(t *testing.T) {
	t.Parallel()

	src := []byte("package broken\n\nvar s = `a raw string that never ends\n")

	if _, err := codeLines(src); err == nil {
		t.Errorf("codeLines(%q) error = nil, want an error", src)
	}
}
