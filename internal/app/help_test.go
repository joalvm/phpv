package app

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

// ownCommands returns the path from root of every command of root that does
// something of its own: all but help and the groups of commands, whose help is
// all they do.
func ownCommands(root *cobra.Command) []string {
	paths := []string{""}

	var walk func(cmd *cobra.Command, path []string)

	walk = func(cmd *cobra.Command, path []string) {
		for _, sub := range cmd.Commands() {
			if !sub.IsAvailableCommand() || sub.Name() == "help" {
				continue
			}

			under := append(slices.Clone(path), sub.Name())
			if !sub.HasAvailableSubCommands() {
				paths = append(paths, strings.Join(under, " "))
			}

			walk(sub, under)
		}
	}
	walk(root, nil)

	return paths
}

// unlisted returns how the commands that the groups of the help list differ
// from the ones of root that do something of their own.
func unlisted(root *cobra.Command) string {
	var listed []string

	for _, group := range helpGroups() {
		listed = append(listed, group.commands...)
	}

	available := ownCommands(root)

	slices.Sort(available)
	slices.Sort(listed)

	return cmp.Diff(available, listed)
}

func TestHelpGroups_ListEveryCommandOfPhpvOnce(t *testing.T) {
	t.Parallel()

	translator, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatalf("i18n.New(English) error = %v", err)
	}

	root := newRoot(translator, console.New(console.Options{Translator: translator}), Deps{})

	if diff := unlisted(root); diff != "" {
		t.Errorf("the help of phpv lists, or leaves out, the commands it has (-commands +help):\n%s", diff)
	}

	ext, _, err := root.Find([]string{"ext"})
	if err != nil {
		t.Fatalf("find phpv ext: %v", err)
	}

	ext.AddCommand(&cobra.Command{Use: "invented", Run: func(*cobra.Command, []string) {}})

	if unlisted(root) == "" {
		t.Error("a command that the groups do not list passes")
	}
}

func TestHelpGroups_HaveTheirTextsInEveryLanguage(t *testing.T) {
	t.Parallel()

	var keys []string

	for _, group := range helpGroups() {
		if group.titleKey != "" {
			keys = append(keys, group.titleKey)
		}
	}

	keys = append(keys, "app.help_screen")

	for _, lang := range []i18n.Lang{i18n.English, "es"} {
		translator, err := i18n.New(lang)
		if err != nil {
			t.Fatalf("i18n.New(%s) error = %v", lang, err)
		}

		for _, key := range keys {
			if text := translator.Text(key); text == "" || text == key {
				t.Errorf("the text %s in %s = %q, want a text", key, lang, text)
			}
		}
	}
}

func TestFlagRows_KeepTheNamesOfFlagsWithoutAShorthandUnderThoseWithOneAndNameTheirValue(t *testing.T) {
	t.Parallel()

	translator, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatalf("i18n.New(English) error = %v", err)
	}

	root := newRoot(translator, console.New(console.Options{Translator: translator}), Deps{})

	ext, _, err := root.Find([]string{"ext"})
	if err != nil {
		t.Fatalf("find phpv ext: %v", err)
	}

	tests := []struct {
		name  string
		names []string
		want  []string
	}{
		{
			name:  "phpv",
			names: rowNames(flagRows(root.LocalFlags())),
			want:  []string{"-h, --help", "    --json", "    --no-color", "    --verbose", "    --version", "    --yes"},
		},
		{
			name:  "ext",
			names: rowNames(flagRows(ext.LocalFlags())),
			want:  []string{"    --php minor"},
		},
	}

	for _, tc := range tests {
		if diff := cmp.Diff(tc.want, tc.names); diff != "" {
			t.Errorf("the flag rows of %s (-want +got):\n%s", tc.name, diff)
		}
	}
}

// rowNames returns the name of each of rows.
func rowNames(rows []console.HelpRow) []string {
	var names []string

	for _, row := range rows {
		names = append(names, row.Name)
	}

	return names
}

func TestHelpFor_ShowsTheVersionOfPhpvOnlyInItsOwnHelp(t *testing.T) {
	t.Parallel()

	translator, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatalf("i18n.New(English) error = %v", err)
	}

	root := newRoot(translator, console.New(console.Options{Translator: translator}), Deps{})

	var head strings.Builder
	for _, span := range helpFor(root, translator, "0.3.0").Head {
		head.WriteString(span.Text)
	}

	if got, want := head.String(), "phpv 0.3.0   "+translator.Text("app.root_short"); got != want {
		t.Errorf("the head of the help of phpv = %q, want %q", got, want)
	}

	completion, _, err := root.Find([]string{"completion"})
	if err != nil {
		t.Fatalf("find phpv completion: %v", err)
	}

	if got := helpFor(completion, translator, "0.3.0").Lead; got != completion.Long {
		t.Errorf("the lead of the help of phpv completion = %q, want its long text %q", got, completion.Long)
	}
}
