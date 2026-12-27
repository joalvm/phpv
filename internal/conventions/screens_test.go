package conventions

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/go-cmp/cmp"
)

// screenWidth is how many columns an approved screen takes at most.
const screenWidth = 79

// screenTones are the letters of the tones of an approved screen, as
// "Approved screens" of terminal.md names them, and the space of no tone.
const screenTones = " SgGrRyYcCfF.tidwe"

// screenTest finds in a test the name of the approved screen that it compares
// with what phpv prints.
var screenTest = regexp.MustCompile(`[sS]creen\(\w+, "([a-z0-9-]+)"`)

// approvedScreens returns what each file of the folder at path holds, by the
// name of its screen.
func approvedScreens(path string) (map[string]string, error) {
	files, err := filepath.Glob(filepath.Join(path, "*.txt"))
	if err != nil {
		return nil, err
	}

	screens := map[string]string{}

	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}

		screens[strings.TrimSuffix(filepath.Base(file), ".txt")] = strings.ReplaceAll(string(content), "\r\n", "\n")
	}

	return screens, nil
}

// untestedScreens returns the names of screens that no test under root
// compares with what phpv prints.
func untestedScreens(root string, screens map[string]string) ([]string, error) {
	found, err := walkTree(root)
	if err != nil {
		return nil, err
	}

	untested := maps.Clone(screens)

	for _, rel := range found.goFiles {
		// The tests of the comparison and of this rule name screens too.
		if !strings.HasSuffix(rel, "_test.go") || strings.HasPrefix(rel, "internal/console/consoletest/") || strings.HasPrefix(rel, "internal/conventions/") {
			continue
		}

		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return nil, err
		}

		for _, match := range screenTest.FindAllStringSubmatch(string(content), -1) {
			delete(untested, match[1])
		}
	}

	return slices.Sorted(maps.Keys(untested)), nil
}

// screenMistakes returns what is wrong in the file of an approved screen: it
// is the command, an empty line, the screen, and the tones of its lines.
func screenMistakes(content string) []string {
	reads, tones, found := strings.Cut(content, "\n--- tones ---\n")
	if !found {
		return []string{"it has no tones"}
	}

	var mistakes []string

	shows, letters := strings.Split(reads, "\n"), strings.Split(tones, "\n")
	if !strings.HasPrefix(shows[0], "> ") {
		mistakes = append(mistakes, "it does not start with the command")
	}

	if len(letters) != len(shows)-1 {
		mistakes = append(mistakes, fmt.Sprintf("it has %d lines and the tones of %d", len(shows)-1, len(letters)))
	}

	// The first line is the command, which is not printed.
	for i, show := range shows[1:] {
		if width := utf8.RuneCountInString(show); width > screenWidth {
			mistakes = append(mistakes, fmt.Sprintf("line %d is %d columns wide", i+2, width))
		}
	}

	if at := strings.IndexFunc(strings.Join(letters, ""), func(r rune) bool { return !strings.ContainsRune(screenTones, r) }); at >= 0 {
		mistakes = append(mistakes, "a letter of its tones is none of "+screenTones[1:])
	}

	return mistakes
}

func TestApprovedScreens_EachOneIsWhatATestComparesWithTheOutput(t *testing.T) {
	t.Parallel()

	root := filepath.Join("..", "..")

	screens, err := approvedScreens(filepath.Join(root, "docs", "specs", "screens"))
	if err != nil || len(screens) == 0 {
		t.Fatalf("the approved screens: %d files, %v", len(screens), err)
	}

	for name, content := range screens {
		for _, mistake := range screenMistakes(content) {
			t.Errorf("docs/specs/screens/%s.txt: %s", name, mistake)
		}
	}

	untested, err := untestedScreens(root, screens)
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range untested {
		t.Errorf("no test compares the output with docs/specs/screens/%s.txt: call consoletest.Screen with %q", name, name)
	}
}

func TestUntestedScreens_NamesTheOnesThatNoTestCompares(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	for name, text := range map[string]string{
		"internal/versions/screens_test.go":              `assertScreen(t, "list", scene)`,
		"internal/console/screens_test.go":               `consoletest.Screen(t, "install", out)`,
		"internal/console/consoletest/screen_test.go":    `consoletest.Screen(t, "use", out)`,
		"internal/conventions/screens_test.go":           `consoletest.Screen(t, "use", out)`,
		"internal/versions/commands.go":                  `// Screen(t, "update", out)`,
		"internal/versions/testdata/fixture/old_test.go": `assertScreen(t, "help", scene)`,
	} {
		writeFiles(t, root, name)

		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	screens := map[string]string{"list": "", "install": "", "use": "", "update": "", "help": ""}

	got, err := untestedScreens(root, screens)
	if diff := cmp.Diff([]string{"help", "update", "use"}, got); diff != "" || err != nil {
		t.Errorf("untestedScreens() error = %v, (-want +got):\n%s", err, diff)
	}
}

func TestScreenMistakes_NamesWhatIsWrong(t *testing.T) {
	t.Parallel()

	wide := strings.Repeat("x", 80)

	for content, want := range map[string][]string{
		"> phpv use 8.4\n\n  a\n--- tones ---\n\n  S": nil,
		"> phpv use 8.4\n\n  a\n":                     {"it has no tones"},
		"phpv use 8.4\n\n  a\n--- tones ---\n\n  S":   {"it does not start with the command"},
		"> phpv\n\n  a\n--- tones ---\n  S":           {"it has 2 lines and the tones of 1"},
		"> phpv\n" + wide + "\n--- tones ---\n":       {"line 2 is 80 columns wide"},
		// The command of a screen is not printed, so it may be wider.
		"> " + wide + "\n  a\n--- tones ---\n  S": nil,
		"> phpv\n  a\n--- tones ---\n  Z":         {"a letter of its tones is none of SgGrRyYcCfF.tidwe"},
	} {
		if diff := cmp.Diff(want, screenMistakes(content)); diff != "" {
			t.Errorf("screenMistakes(%q) (-want +got):\n%s", content, diff)
		}
	}
}
