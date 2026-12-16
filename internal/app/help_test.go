package app

import (
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

// unlistedCommands are the commands that the help of phpv does not list,
// though they work: their own help says what they are.
func unlistedCommands() []string {
	return []string{"current", "composer", "completion"}
}

func TestHelpGroups_ListEveryCommandOfPhpvOnceExceptTheOnesItLeavesOut(t *testing.T) {
	t.Parallel()

	translator, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatalf("i18n.New(English) error = %v", err)
	}

	root := newRoot(translator, console.New(console.Options{Translator: translator}), Deps{})

	var available []string

	for _, sub := range root.Commands() {
		if sub.IsAvailableCommand() {
			available = append(available, sub.Name())
		}
	}

	// phpv sync has its line before the command exists: drop this exception
	// when the command comes.
	listed := slices.Clone(unlistedCommands())

	for _, group := range helpGroups() {
		for _, entry := range group.entries {
			listed = append(listed, slices.DeleteFunc(slices.Clone(entry.names), func(name string) bool { return name == "sync" })...)
		}
	}

	slices.Sort(available)
	slices.Sort(listed)

	if diff := cmp.Diff(available, listed); diff != "" {
		t.Errorf("the help of phpv lists, or leaves out, the commands it has (-commands +help):\n%s", diff)
	}
}

func TestHelpGroups_HaveTheirTextsInEveryLanguage(t *testing.T) {
	t.Parallel()

	var keys []string

	for _, group := range helpGroups() {
		keys = append(keys, group.titleKey)

		for _, entry := range group.entries {
			if entry.aboutKey != "" {
				keys = append(keys, entry.aboutKey)
			}
		}
	}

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

	head := helpFor(root, translator, "0.3.0").Head
	if got, want := head[0].Text+head[1].Text+head[2].Text+head[3].Text, "phpv 0.3.0   "+translator.Text("app.root_short"); got != want {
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
