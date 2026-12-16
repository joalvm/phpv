package conventions

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/google/go-cmp/cmp"
)

// drawingPackage is the only package that may write an escape sequence.
const drawingPackage = "internal/console/"

// escapeCharacter starts every escape sequence of a terminal.
const escapeCharacter = '\x1b'

// textPunctuation is the punctuation outside ASCII that the languages of
// phpv write in a sentence.
const textPunctuation = "¿¡«»"

// terminalSymbols returns the symbols outside ASCII that phpv may show: the
// ones between backticks in the first column of the table of "Symbols" in
// the spec at path.
func terminalSymbols(path string) (string, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}

	_, section, _ := strings.Cut(string(text), "\n### Symbols\n")
	section, _, _ = strings.Cut(section, "\n### ")

	var symbols strings.Builder

	for line := range strings.Lines(section) {
		cell, isRow := strings.CutPrefix(line, "| ")
		if !isRow {
			continue
		}

		cell, _, _ = strings.Cut(cell, " | ")

		for _, r := range cell {
			if r > unicode.MaxASCII {
				symbols.WriteRune(r)
			}
		}
	}

	if symbols.Len() == 0 {
		return "", errors.New("no table of symbols in " + path)
	}

	return symbols.String(), nil
}

// isSymbolOutside reports whether r is a symbol or a punctuation mark
// outside ASCII that is not in allowed. A letter is no symbol, and neither
// is a character that shows nothing, like a byte order mark, nor the one
// that stands for bytes that are no text.
func isSymbolOutside(r rune, allowed string) bool {
	if r <= unicode.MaxASCII || r == unicode.ReplacementChar {
		return false
	}

	return (unicode.IsSymbol(r) || unicode.IsPunct(r)) && !strings.ContainsRune(allowed, r)
}

// productLiterals calls visit with the value of every string and character
// of the Go code under root that ends up in phpv, and where it is: tests and
// the test doubles of a <package>test folder are left out.
func productLiterals(root string, visit func(file, where, value string)) error {
	found, err := walkTree(root)
	if err != nil {
		return err
	}

	for _, rel := range found.goFiles {
		if strings.HasSuffix(rel, "_test.go") || strings.Contains(rel, "test/") {
			continue
		}

		files := token.NewFileSet()

		parsed, err := parser.ParseFile(files, filepath.Join(root, filepath.FromSlash(rel)), nil, parser.SkipObjectResolution)
		if err != nil {
			return fmt.Errorf("read the Go code of %s: %w", rel, err)
		}

		ast.Inspect(parsed, func(node ast.Node) bool {
			if literal, ok := node.(*ast.BasicLit); ok {
				if value, err := strconv.Unquote(literal.Value); err == nil {
					visit(rel, fmt.Sprintf("%s:%d", rel, files.Position(literal.Pos()).Line), value)
				}
			}

			return true
		})
	}

	return nil
}

// strayEscapes returns where the Go code under root writes an escape
// sequence outside the package that draws.
func strayEscapes(root string) ([]string, error) {
	var stray []string

	err := productLiterals(root, func(file, where, value string) {
		if !strings.HasPrefix(file, drawingPackage) && strings.ContainsRune(value, escapeCharacter) {
			stray = append(stray, where)
		}
	})

	return stray, err
}

// strayCodeSymbols returns where the Go code under root has a symbol that is
// not in allowed, with the symbol.
func strayCodeSymbols(root, allowed string) ([]string, error) {
	var stray []string

	err := productLiterals(root, func(_, where, value string) {
		for _, r := range value {
			if isSymbolOutside(r, allowed) {
				stray = append(stray, fmt.Sprintf("%s %c", where, r))
			}
		}
	})

	return stray, err
}

// strayTextSymbols returns where a translation file under root has a symbol
// that is not in allowed, with the symbol. Comments do not count: phpv never
// shows them.
func strayTextSymbols(root, allowed string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(root, "*", "*.toml"))
	if err != nil || len(files) == 0 {
		return nil, errors.Join(err, errors.New("no translation file under "+root))
	}

	var stray []string

	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}

		name := filepath.Base(filepath.Dir(file)) + "/" + filepath.Base(file)
		for _, symbol := range strayInText(string(text), allowed+textPunctuation) {
			stray = append(stray, name+":"+symbol)
		}
	}

	return stray, nil
}

// strayInText returns the line and the symbol of each one in text, the
// content of a translation file, that is not in allowed.
func strayInText(text, allowed string) []string {
	var stray []string

	for i, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}

		for _, r := range line {
			if isSymbolOutside(r, allowed) {
				stray = append(stray, fmt.Sprintf("%d %c", i+1, r))
			}
		}
	}

	return stray
}

// specSymbols returns the symbols that the terminal spec allows.
func specSymbols(t *testing.T) string {
	t.Helper()

	symbols, err := terminalSymbols(filepath.Join("..", "..", "docs", "specs", "terminal.md"))
	if err != nil {
		t.Fatalf("terminalSymbols() error = %v", err)
	}

	return symbols
}

func TestTerminalSymbols_ReadsTheTableAndNothingElseOfTheSpec(t *testing.T) {
	t.Parallel()

	symbols := specSymbols(t)

	for _, want := range "›■□●○→·┌┐└┘│─═█░↑↓←‹…" {
		if !strings.ContainsRune(symbols, want) {
			t.Errorf("terminalSymbols() = %q, want it to have %c", symbols, want)
		}
	}

	// The spec names these below the table, as symbols that phpv never uses.
	for _, banned := range "✓✗❯⚠" {
		if strings.ContainsRune(symbols, banned) {
			t.Errorf("terminalSymbols() = %q, want it without %c", symbols, banned)
		}
	}

	if got, err := terminalSymbols(filepath.Join("testdata", "terminal", "no_symbols.md")); err == nil {
		t.Errorf("terminalSymbols(a spec without the table) = %q, want an error", got)
	}
}

func TestStrayDrawing_ReportsWhatTheCodeDrawsOnItsOwn(t *testing.T) {
	t.Parallel()

	root := filepath.Join("testdata", "terminal")

	escapes, err := strayEscapes(root)
	if err != nil {
		t.Fatalf("strayEscapes(%q) error = %v", root, err)
	}

	// internal/console may write one, and a test may look for one.
	want := []string{"internal/versions/paint.go:5", "internal/versions/paint.go:6"}
	if diff := cmp.Diff(want, escapes); diff != "" {
		t.Errorf("strayEscapes(%q) (-want +got):\n%s", root, diff)
	}

	symbols, err := strayCodeSymbols(root, "→")
	if err != nil {
		t.Fatalf("strayCodeSymbols(%q) error = %v", root, err)
	}

	// The arrow is allowed, a letter and a byte order mark are no symbols,
	// and an escaped symbol is one all the same.
	want = []string{"internal/versions/paint.go:9 ✓", "internal/versions/paint.go:10 ⚠"}
	if diff := cmp.Diff(want, symbols); diff != "" {
		t.Errorf("strayCodeSymbols(%q) (-want +got):\n%s", root, diff)
	}
}

func TestStrayTextSymbols_ReportsTheSymbolsOfTheTextsAlone(t *testing.T) {
	t.Parallel()

	root := filepath.Join("testdata", "terminal", "locales")

	got, err := strayTextSymbols(root, "→")
	if err != nil {
		t.Fatalf("strayTextSymbols(%q) error = %v", root, err)
	}

	if diff := cmp.Diff([]string{"es/texts.toml:3 ✓"}, got); diff != "" {
		t.Errorf("strayTextSymbols(%q) (-want +got):\n%s", root, diff)
	}

	if _, err := strayTextSymbols(t.TempDir(), ""); err == nil {
		t.Error("strayTextSymbols(an empty folder) error = nil, want an error")
	}
}

func TestTerminalDesign_RepositoryPasses(t *testing.T) {
	t.Parallel()

	root := filepath.Join("..", "..")
	symbols := specSymbols(t)

	escapes, err := strayEscapes(root)
	if err != nil {
		t.Fatalf("strayEscapes(%q) error = %v", root, err)
	}

	inCode, err := strayCodeSymbols(root, symbols)
	if err != nil {
		t.Fatalf("strayCodeSymbols(%q) error = %v", root, err)
	}

	inTexts, err := strayTextSymbols(filepath.Join(root, "internal", "i18n", "locales"), symbols)
	if err != nil {
		t.Fatalf("strayTextSymbols() error = %v", err)
	}

	if len(escapes) != 0 {
		t.Errorf("escape sequences outside %s: %q, want none: console draws, and a command says what each line is", drawingPackage, escapes)
	}

	if stray := slices.Concat(inCode, inTexts); len(stray) != 0 {
		t.Errorf("symbols that the table of docs/specs/terminal.md does not have: %q, want none", stray)
	}
}
