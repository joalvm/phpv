package app

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

// anArgument stands for a text between < and >, like <version>. It is a minor
// version, which every command that takes one argument accepts.
const anArgument = "8.5"

// mention is a command of phpv that a README names, at its line.
type mention struct {
	line  int
	words []string
}

func (m mention) String() string {
	return strings.Join(append([]string{"phpv"}, m.words...), " ")
}

// readme is what these tests read of a README: the commands it names, outside
// the section of what does not exist yet, and the levels of its titles.
type readme struct {
	name     string
	mentions []mention
	levels   []int
}

// readReadme reads the commands of the Markdown text of the file name: the
// lines of its code blocks and the texts between backticks that start with
// phpv and a space.
func readReadme(name, text string) readme {
	doc := readme{name: name}
	fenced, upcoming := false, false

	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.HasPrefix(strings.TrimLeft(line, " "), "```") {
			fenced = !fenced
			continue
		}

		if level := len(line) - len(strings.TrimLeft(line, "#")); level > 0 && !fenced {
			doc.levels = append(doc.levels, level)
			upcoming = comesLater(line, level, upcoming)
		}

		if upcoming {
			continue
		}

		candidates := backticked(line)
		if fenced {
			candidates = []string{line}
		}

		for _, candidate := range candidates {
			if words, ok := commandWords(candidate); ok {
				doc.mentions = append(doc.mentions, mention{line: i + 1, words: words})
			}
		}
	}

	return doc
}

// comesLater reports whether what follows the title is about what does not
// exist yet: the sections Roadmap and Lo que viene, with their subtitles.
func comesLater(title string, level int, before bool) bool {
	return title == "## Roadmap" || title == "## Lo que viene" || (before && level > 2)
}

// backticked returns the texts of line between backticks.
func backticked(line string) []string {
	var spans []string

	for i, part := range strings.Split(line, "`") {
		if i%2 == 1 {
			spans = append(spans, part)
		}
	}

	return spans
}

// commandWords returns the words after phpv of the command that text starts
// with, or false when it starts with none. The command ends before two spaces,
// before a pipe, before a comment or at the end.
func commandWords(text string) ([]string, bool) {
	rest, ok := strings.CutPrefix(strings.TrimPrefix(text, "$ "), "phpv ")
	if !ok {
		return nil, false
	}

	for _, end := range []string{"  ", " | ", " #"} {
		rest, _, _ = strings.Cut(rest, end)
	}

	placeholder := regexp.MustCompile(`<[^<>]*>`)

	return strings.Fields(placeholder.ReplaceAllString(rest, anArgument)), true
}

// phpvRoot returns the root command of phpv, a new one for each command
// that a test reads, since reading its flags changes it.
func phpvRoot(t *testing.T) *cobra.Command {
	t.Helper()

	translator, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatalf("i18n.New(English) error = %v", err)
	}

	return newRoot(translator, console.New(console.Options{Translator: translator}), Deps{})
}

// wrongWith returns why phpv would not run the command of words over root, or
// "" when it would. It runs nothing.
func wrongWith(root *cobra.Command, words []string) string {
	cmd, rest, err := root.Find(words)
	if err != nil {
		return err.Error()
	}

	for up := cmd; up != nil; up = up.Parent() {
		if up.Hidden {
			return "the command is hidden"
		}
	}

	if err := cmd.ParseFlags(rest); err != nil {
		return err.Error()
	}

	return wrongArguments(cmd)
}

// wrongArguments returns why cmd, with its flags read, refuses them or its
// arguments, or "" when it takes them.
func wrongArguments(cmd *cobra.Command) string {
	hidden := ""

	cmd.Flags().Visit(func(flag *pflag.Flag) {
		if flag.Hidden {
			hidden = "the option --" + flag.Name + " is hidden"
		}
	})

	// --help prints the help whatever the arguments are.
	if hidden != "" || cmd.Flags().Changed("help") {
		return hidden
	}

	args := cmd.Flags().Args()
	if err := cmd.ValidateArgs(args); err != nil {
		return err.Error()
	}

	if !cmd.HasSubCommands() {
		return ""
	}

	// A group takes no argument, and says so only when it runs.
	if err := console.GroupArguments(cmd.CommandPath(), args, cmd.SuggestionsFor); err != nil {
		return err.Error()
	}

	return ""
}

// wrongMentions returns a fault for each command of doc that phpv would not
// run, over the tree that tree returns.
func wrongMentions(tree func() *cobra.Command, doc readme) []string {
	var faults []string

	for _, m := range doc.mentions {
		if why := wrongWith(tree(), m.words); why != "" {
			faults = append(faults, fmt.Sprintf("%s:%d: %s: %s", doc.name, m.line, m, why))
		}
	}

	return faults
}

// unnamed returns a fault for each command of listed, paths from phpv, that doc
// does not name.
func unnamed(tree func() *cobra.Command, doc readme, listed []string) []string {
	named := map[string]bool{}

	for _, m := range doc.mentions {
		if cmd, _, err := tree().Find(m.words); err == nil {
			named[cmd.CommandPath()] = true
		}
	}

	var faults []string

	for _, path := range listed {
		if !named["phpv "+path] {
			faults = append(faults, fmt.Sprintf("%s: phpv %s: the help of phpv shows it, and the file does not name it", doc.name, path))
		}
	}

	return faults
}

// apart returns how two READMEs differ in the commands they name, in their
// order, or in the levels of their titles; "" when they do not.
func apart(first, second readme) string {
	for i := range max(len(first.mentions), len(second.mentions)) {
		a, b := at(first, i), at(second, i)
		if a.String() != b.String() {
			return fmt.Sprintf("%s:%d names %q, and %s:%d names %q", first.name, a.line, a, second.name, b.line, b)
		}
	}

	if !slices.Equal(first.levels, second.levels) {
		return fmt.Sprintf("the titles of %s have the levels %v, and those of %s %v", first.name, first.levels, second.name, second.levels)
	}

	return ""
}

// at returns the i-th mention of doc, or an empty one past the last.
func at(doc readme, i int) mention {
	if i < len(doc.mentions) {
		return doc.mentions[i]
	}

	return mention{}
}

// shownCommands returns the commands that the help of phpv shows, by their path
// from phpv, without phpv itself: a README names it with no space after it.
func shownCommands() []string {
	var paths []string

	for _, group := range helpGroups() {
		paths = append(paths, group.commands...)
	}

	return slices.DeleteFunc(paths, func(path string) bool { return path == "" })
}

func TestReadmes_NameOnlyCommandsThatExistAndEveryOneThatTheHelpShows(t *testing.T) {
	t.Parallel()

	tree := func() *cobra.Command { return phpvRoot(t) }

	var docs []readme

	for _, name := range []string{"README.md", "README.es.md"} {
		text, err := os.ReadFile("../../" + name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}

		docs = append(docs, readReadme(name, string(text)))
	}

	for _, doc := range docs {
		for _, fault := range append(wrongMentions(tree, doc), unnamed(tree, doc, shownCommands())...) {
			t.Error(fault)
		}
	}

	if difference := apart(docs[0], docs[1]); difference != "" {
		t.Error(difference)
	}
}

func TestWrongMentions_FindsWhatPhpvWouldNotRun(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, text string
		// want is a part of the only fault, or "" for none.
		want string
	}{
		{"no_such_command", "Run `phpv frobnicate`.", `x.md:1: phpv frobnicate: usage:`},
		{"no_such_command_of_a_group", "```\nphpv ext frobnicate\n```", `x.md:2: phpv ext frobnicate:`},
		{"no_such_option", "`phpv sync --dry-run`", "unknown flag: --dry-run"},
		{"one_argument_too_many", "`phpv current 8.4`", "takes 0 arguments, got 1"},
		{"one_argument_too_few", "`phpv use`", "takes 1 arguments, got 0"},
		{"hidden_command", "`phpv secret`", "the command is hidden"},
		{"hidden_option", "`phpv current --secret`", "the option --secret is hidden"},
		{"pipe", "```powershell\nphpv completion powershell | Out-String | Invoke-Expression\n```", ""},
		{"prompt_and_explanation", "```text\n$ phpv use 8.4              switch to 8.4\nphpv current # the patch\n```", ""},
		{"placeholders", "`phpv update <versión>` and `phpv ini set memory_limit 1G --php <version>`", ""},
		{"help_takes_any_arguments", "`phpv completion --help`", ""},
		{"not_a_command", "`phpv` or `scoop update phpv`, and phpv frobnicate in plain text", ""},
		{"what_comes", "## Roadmap\n\n- `phpv ext install xdebug`\n\n### More\n\n`phpv frobnicate`", ""},
		{"lo_que_viene", "## Lo que viene\n\n- `phpv ext install xdebug`", ""},
		{"after_what_comes", "## Roadmap\n\n## Sponsor\n\n`phpv frobnicate`", "x.md:5:"},
	}

	tree := func() *cobra.Command {
		root := phpvRoot(t)
		root.AddCommand(&cobra.Command{Use: "secret", Hidden: true, Run: func(*cobra.Command, []string) {}})

		current, _, err := root.Find([]string{"current"})
		if err != nil {
			t.Fatalf("find phpv current: %v", err)
		}

		current.Flags().Bool("secret", false, "")
		if err := current.Flags().MarkHidden("secret"); err != nil {
			t.Fatalf("hide --secret: %v", err)
		}

		return root
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			faults := wrongMentions(tree, readReadme("x.md", tc.text))
			got := strings.Join(faults, "\n")

			if tc.want == "" && got != "" || tc.want != "" && (len(faults) != 1 || !strings.Contains(got, tc.want)) {
				t.Errorf("the faults of %q = %q, want one with %q", tc.text, got, tc.want)
			}
		})
	}
}

func TestUnnamed_NamesTheCommandThatAReadmeLeavesOut(t *testing.T) {
	t.Parallel()

	doc := readReadme("x.md", "`phpv ext enable gd` and `phpv doctor`")
	got := unnamed(func() *cobra.Command { return phpvRoot(t) }, doc, []string{"doctor", "ext enable", "ext list"})
	want := []string{"x.md: phpv ext list: the help of phpv shows it, and the file does not name it"}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("unnamed() (-want +got):\n%s", diff)
	}
}

func TestApart_TellsTwoReadmesWithOneCommandOrTitleOfDifference(t *testing.T) {
	t.Parallel()

	const english = "# phpv\n\n`phpv use <version>`\n\n## Usage\n\n`phpv list`\n"

	tests := []struct {
		name, spanish, want string
	}{
		{"same", "# phpv\n\n`phpv use <versión>`\n\n## Uso\n\n`phpv list`\n", ""},
		{"one_command_less", "# phpv\n\n`phpv use <versión>`\n\n## Uso\n", `en.md:7 names "phpv list", and es.md:0 names "phpv"`},
		{"another_order", "# phpv\n\n`phpv list`\n\n## Uso\n\n`phpv use 8.4`\n", `en.md:3 names "phpv use 8.5", and es.md:3 names "phpv list"`},
		{"another_level", "# phpv\n\n`phpv use <versión>`\n\n### Uso\n\n`phpv list`\n", "have the levels [1 2], and those of es.md [1 3]"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := apart(readReadme("en.md", english), readReadme("es.md", tc.spanish))
			if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
				t.Errorf("apart() = %q, want %q", got, tc.want)
			}
		})
	}
}
