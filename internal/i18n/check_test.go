package i18n

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/google/go-cmp/cmp"
)

// completePair returns a locales folder whose English and Spanish files
// share every file, key and argument.
func completePair() fstest.MapFS {
	return fstest.MapFS{
		"en/app.toml": tomlFile(`
# %s is the name of the user.
greeting = "hello %s"
count = "versions installed: %d"
`),
		"en/console.toml": tomlFile(`unexpected = "something went wrong"`),
		"es/app.toml": tomlFile(`
greeting = "hola %s"
count = "versiones instaladas: %d"
`),
		"es/console.toml": tomlFile(`unexpected = "algo salió mal"`),
	}
}

func tomlFile(text string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(text)}
}

func diffProblems(want, got []problem) string {
	return cmp.Diff(want, got, cmp.AllowUnexported(problem{}))
}

func TestCheck_CompleteFoldersReportNothing(t *testing.T) {
	t.Parallel()

	threeLanguages := completePair()
	threeLanguages["fr/app.toml"] = tomlFile(`
greeting = "bonjour %s"
count = "versions installées : %d"
`)
	threeLanguages["fr/console.toml"] = tomlFile(`unexpected = "une erreur inattendue"`)

	tests := []struct {
		name  string
		fsys  fstest.MapFS
		langs []Lang
	}{
		{name: "pair", fsys: completePair(), langs: []Lang{English, "es"}},
		{name: "three_languages", fsys: threeLanguages, langs: []Lang{English, "es", "fr"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := check(tc.fsys, tc.langs)
			if err != nil {
				t.Fatalf("check(%v) error = %v", tc.langs, err)
			}

			if len(got) != 0 {
				t.Errorf("check(%v) = %+v, want no problem", tc.langs, got)
			}
		})
	}
}

func TestCheck_ReportsEachProblemWithItsPathAndKey(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		langs []Lang
		edit  func(fsys fstest.MapFS)
		want  []problem
	}{
		{
			name:  "language_of_the_list_without_a_folder",
			langs: []Lang{English, "es", "fr"},
			edit:  func(fstest.MapFS) {},
			want:  []problem{{path: "fr", what: noFolder}},
		},
		{
			name: "folder_of_a_language_not_in_the_list",
			edit: func(fsys fstest.MapFS) { fsys["fr/app.toml"] = tomlFile(`greeting = "bonjour %s"`) },
			want: []problem{{path: "fr", what: unlistedFolder}},
		},
		{
			name: "file_of_english_missing",
			edit: func(fsys fstest.MapFS) { delete(fsys, "es/console.toml") },
			want: []problem{{path: "es/console.toml", what: missingFile}},
		},
		{
			name: "file_english_lacks",
			edit: func(fsys fstest.MapFS) { fsys["es/extra.toml"] = tomlFile(`text = "de más"`) },
			want: []problem{{path: "es/extra.toml", what: extraFile}},
		},
		{
			name: "key_of_english_missing",
			edit: func(fsys fstest.MapFS) { fsys["es/app.toml"] = tomlFile(`greeting = "hola %s"`) },
			want: []problem{{path: "es/app.toml", key: "app.count", what: missingKey}},
		},
		{
			name: "key_english_lacks",
			edit: func(fsys fstest.MapFS) {
				fsys["es/console.toml"] = tomlFile("unexpected = \"algo salió mal\"\nextra = \"de más\"\n")
			},
			want: []problem{{path: "es/console.toml", key: "console.extra", what: extraKey}},
		},
		{
			name: "other_arguments",
			edit: func(fsys fstest.MapFS) {
				fsys["es/app.toml"] = tomlFile("greeting = \"hola %d\"\ncount = \"versiones instaladas: %d\"\n")
			},
			want: []problem{{path: "es/app.toml", key: "app.greeting", what: otherArguments}},
		},
		{
			name: "file_that_is_not_toml",
			edit: func(fsys fstest.MapFS) { fsys["es/app.toml"] = tomlFile(`greeting = "hola %s`) },
			want: []problem{{path: "es/app.toml", what: invalidTOML}},
		},
		{
			name: "english_file_that_is_not_toml",
			edit: func(fsys fstest.MapFS) { fsys["en/app.toml"] = tomlFile("greeting = \"a\"\ngreeting = \"b\"\n") },
			want: []problem{{path: "en/app.toml", what: invalidTOML}},
		},
		{
			name: "nested_table",
			edit: func(fsys fstest.MapFS) {
				fsys["es/app.toml"] = tomlFile("count = \"versiones instaladas: %d\"\n\n[greeting]\ntext = \"hola %s\"\n")
			},
			want: []problem{{path: "es/app.toml", key: "app.greeting", what: notAString}},
		},
		{
			name: "array",
			edit: func(fsys fstest.MapFS) {
				fsys["es/app.toml"] = tomlFile("greeting = [\"hola %s\"]\ncount = \"versiones instaladas: %d\"\n")
			},
			want: []problem{{path: "es/app.toml", key: "app.greeting", what: notAString}},
		},
		{
			name: "number",
			edit: func(fsys fstest.MapFS) {
				fsys["es/app.toml"] = tomlFile("greeting = \"hola %s\"\ncount = 3\n")
			},
			want: []problem{{path: "es/app.toml", key: "app.count", what: notAString}},
		},
		{
			name: "english_value_that_is_not_a_string",
			edit: func(fsys fstest.MapFS) {
				fsys["en/app.toml"] = tomlFile("greeting = true\ncount = \"versions installed: %d\"\n")
			},
			want: []problem{{path: "en/app.toml", key: "app.greeting", what: notAString}},
		},
		{
			name: "empty_folder_of_a_listed_language",
			edit: func(fsys fstest.MapFS) {
				delete(fsys, "es/app.toml")
				delete(fsys, "es/console.toml")
				fsys["es"] = &fstest.MapFile{Mode: fs.ModeDir}
			},
			want: []problem{
				{path: "es/app.toml", what: missingFile},
				{path: "es/console.toml", what: missingFile},
			},
		},
		{
			name: "file_english_lacks_that_is_not_toml",
			edit: func(fsys fstest.MapFS) { fsys["es/extra.toml"] = tomlFile(`text = "de más`) },
			want: []problem{
				{path: "es/extra.toml", what: extraFile},
				{path: "es/extra.toml", what: invalidTOML},
			},
		},
		{
			name: "text_with_a_backtick_that_closes_nothing",
			edit: func(fsys fstest.MapFS) {
				fsys["es/app.toml"] = tomlFile("greeting = \"hola `%s\"\ncount = \"versiones instaladas: %d\"\n")
			},
			want: []problem{{path: "es/app.toml", key: "app.greeting", what: oddBackticks}},
		},
		{
			name: "english_text_with_a_backtick_that_closes_nothing",
			edit: func(fsys fstest.MapFS) {
				fsys["en/app.toml"] = tomlFile("greeting = \"hello `%s\"\ncount = \"versions installed: %d\"\n")
			},
			want: []problem{{path: "en/app.toml", key: "app.greeting", what: oddBackticks}},
		},
		{
			name: "text_that_marks_less_than_english",
			edit: func(fsys fstest.MapFS) {
				fsys["en/app.toml"] = tomlFile("greeting = \"run `phpv %s` or `phpv use`\"\ncount = \"versions installed: %d\"\n")
				fsys["es/app.toml"] = tomlFile("greeting = \"ejecuta `phpv %s` o phpv use\"\ncount = \"versiones instaladas: %d\"\n")
			},
			want: []problem{{path: "es/app.toml", key: "app.greeting", what: otherCommands}},
		},
		{
			name: "text_that_marks_more_than_english",
			edit: func(fsys fstest.MapFS) {
				fsys["es/app.toml"] = tomlFile("greeting = \"hola `%s`\"\ncount = \"versiones instaladas: %d\"\n")
			},
			want: []problem{{path: "es/app.toml", key: "app.greeting", what: otherCommands}},
		},
		{
			name: "count_with_one_form_in_english",
			edit: func(fsys fstest.MapFS) {
				fsys["en/app.toml"] = tomlFile("greeting = \"hello %s\"\ncount = \"versions installed: %d\"\nvotes_one = \"%d vote\"\n")
				fsys["es/app.toml"] = tomlFile("greeting = \"hola %s\"\ncount = \"versiones instaladas: %d\"\nvotes_one = \"%d voto\"\nvotes_many = \"%d votos\"\n")
			},
			want: []problem{
				{path: "en/app.toml", key: "app.votes_one", what: lonelyForm},
				{path: "es/app.toml", key: "app.votes_many", what: extraKey},
			},
		},
		{
			name: "count_with_its_many_form_alone",
			edit: func(fsys fstest.MapFS) {
				fsys["en/app.toml"] = tomlFile("greeting = \"hello %s\"\ncount = \"versions installed: %d\"\nvotes_many = \"%d votes\"\n")
				fsys["es/app.toml"] = tomlFile("greeting = \"hola %s\"\ncount = \"versiones instaladas: %d\"\nvotes_many = \"%d votos\"\n")
			},
			want: []problem{
				{path: "en/app.toml", key: "app.votes_many", what: lonelyForm},
				{path: "es/app.toml", key: "app.votes_many", what: lonelyForm},
			},
		},
		{
			name: "what_is_not_a_translation_file",
			edit: func(fsys fstest.MapFS) {
				fsys["es/README.md"] = tomlFile("# Spanish\n")
				fsys["es/drafts/app.toml"] = tomlFile(`greeting = "hola %s"`)
				fsys["notes.toml"] = tomlFile(`text = "not a language"`)
			},
		},
		{
			name: "every_problem_sorted_by_path_then_key",
			edit: func(fsys fstest.MapFS) {
				fsys["es/app.toml"] = tomlFile("zeta = \"z\"\nalpha = \"a\"\n")
				delete(fsys, "es/console.toml")
				fsys["fr/app.toml"] = tomlFile(`greeting = "bonjour %s"`)
			},
			want: []problem{
				{path: "es/app.toml", key: "app.alpha", what: extraKey},
				{path: "es/app.toml", key: "app.count", what: missingKey},
				{path: "es/app.toml", key: "app.greeting", what: missingKey},
				{path: "es/app.toml", key: "app.zeta", what: extraKey},
				{path: "es/console.toml", what: missingFile},
				{path: "fr", what: unlistedFolder},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			langs := tc.langs
			if langs == nil {
				langs = []Lang{English, "es"}
			}

			fsys := completePair()
			tc.edit(fsys)

			got, err := check(fsys, langs)
			if err != nil {
				t.Fatalf("check(%v) error = %v", langs, err)
			}

			if diff := diffProblems(tc.want, got); diff != "" {
				t.Errorf("check(%v) (-want +got):\n%s", langs, diff)
			}
		})
	}
}

func TestCheck_ACompleteCountAndATextWithCommandsReportNothing(t *testing.T) {
	t.Parallel()

	fsys := completePair()
	fsys["en/app.toml"] = tomlFile("greeting = \"run `phpv %s`\"\ncount = \"versions installed: %d\"\nvotes_one = \"%d vote\"\nvotes_many = \"%d votes\"\n")
	fsys["es/app.toml"] = tomlFile("greeting = \"ejecuta `phpv %s`\"\ncount = \"versiones instaladas: %d\"\nvotes_one = \"%d voto\"\nvotes_many = \"%d votos\"\n")

	got, err := check(fsys, []Lang{English, "es"})
	if err != nil || len(got) != 0 {
		t.Errorf("check() = %+v, %v, want no problem", got, err)
	}
}

func TestCheck_ComparesArgumentsAsFmtReadsThem(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		english string
		spanish string
		differ  bool
	}{
		{name: "explicit_indexes_reorder_them", english: "%d of %s", spanish: "%[2]s %[1]d"},
		{name: "percent_sign_is_no_argument", english: "100%% of %s", spanish: "el 100%% de %s"},
		{name: "flags_and_width_keep_the_verb", english: "%-10s %5.2f", spanish: "%s %f"},
		{name: "string_against_integer", english: "%s versions", spanish: "%d versiones", differ: true},
		{name: "percent_sign_against_a_verb", english: "100%%", spanish: "100%d", differ: true},
		{name: "same_verbs_on_other_arguments", english: "%s then %d", spanish: "%d y luego %s", differ: true},
		{name: "one_argument_more", english: "%s", spanish: "%s %s", differ: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// Literal strings keep every byte of the text, with no escapes.
			fsys := fstest.MapFS{
				"en/app.toml": tomlFile("text = '" + tc.english + "'"),
				"es/app.toml": tomlFile("text = '" + tc.spanish + "'"),
			}

			got, err := check(fsys, []Lang{English, "es"})
			if err != nil {
				t.Fatalf("check() error = %v", err)
			}

			var want []problem
			if tc.differ {
				want = []problem{{path: "es/app.toml", key: "app.text", what: otherArguments}}
			}

			if diff := diffProblems(want, got); diff != "" {
				t.Errorf("check(%q against %q) (-want +got):\n%s", tc.spanish, tc.english, diff)
			}
		})
	}
}

// failingFS fails to open one name, and serves every other name from its
// files.
type failingFS struct {
	files fstest.MapFS
	name  string
}

func (f failingFS) Open(name string) (fs.File, error) {
	if name == f.name {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
	}

	return f.files.Open(name)
}

func TestCheck_ReturnsAFolderOrFileItCannotRead(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		unreadable string
	}{
		{name: "locales_folder", unreadable: "."},
		{name: "english_folder", unreadable: "en"},
		{name: "spanish_folder", unreadable: "es"},
		{name: "spanish_file", unreadable: "es/app.toml"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := check(failingFS{files: completePair(), name: tc.unreadable}, []Lang{English, "es"})
			if !errors.Is(err, fs.ErrPermission) {
				t.Errorf("check() with %s unreadable error = %v, want fs.ErrPermission", tc.unreadable, err)
			}
		})
	}
}
