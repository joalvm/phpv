package i18n

import (
	"cmp"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// issue says what is wrong in the translation files.
type issue string

// The issues check reports.
const (
	noFolder       issue = "no folder for a language of the list"
	unlistedFolder issue = "a folder of a language that is not in the list"
	missingFile    issue = "a file of English is missing"
	extraFile      issue = "a file that English does not have"
	missingKey     issue = "a key of English is missing"
	extraKey       issue = "a key that English does not have"
	otherArguments issue = "the text takes other arguments than the English text"
	invalidTOML    issue = "the file is not valid TOML"
	notAString     issue = "the value is not a string"
)

// problem is one way the translation files disagree with English.
type problem struct {
	// path is the folder or the file, like es or es/app.toml.
	path string

	// key is the key of the text, like app.root_short, or empty when the
	// problem is a whole folder or file.
	key string

	what issue
}

// folder maps each translation file of one language, like app.toml, to
// its values by key, like app.root_short. A file that is not valid TOML
// maps to nil: it is reported once, and compared with nothing.
type folder map[string]map[string]any

// check reports every way the translation files in fsys disagree with
// English, sorted by path, then key. fsys is the locales folder: one
// folder per language, with one <package>.toml file per package. Each
// language of langs is compared with English file by file and key by
// key; a folder outside langs is reported and never read. An error means
// that fsys could not be read, not that a file is wrong.
func check(fsys fs.FS, langs []Lang) ([]problem, error) {
	folders, err := languageFolders(fsys)
	if err != nil {
		return nil, err
	}

	listed := map[Lang]bool{}
	for _, lang := range langs {
		listed[lang] = true
	}

	problems := listProblems(folders, listed)

	read, readProblems, err := readListed(fsys, folders, listed)
	if err != nil {
		return nil, err
	}

	problems = append(problems, readProblems...)

	for lang, files := range read {
		if lang != English {
			problems = append(problems, compareFolders(lang, files, read[English])...)
		}
	}

	slices.SortFunc(problems, byPathAndKey)

	return problems, nil
}

// languageFolders returns the languages that have a folder in fsys. A
// file beside the folders belongs to no language.
func languageFolders(fsys fs.FS) (map[Lang]bool, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read the locales folder: %w", err)
	}

	folders := map[Lang]bool{}

	for _, entry := range entries {
		if entry.IsDir() {
			folders[Lang(entry.Name())] = true
		}
	}

	return folders, nil
}

// listProblems reports each language of the list with no folder, and
// each folder whose language is not in the list.
func listProblems(folders, listed map[Lang]bool) []problem {
	var problems []problem

	for lang := range listed {
		if !folders[lang] {
			problems = append(problems, problem{path: string(lang), what: noFolder})
		}
	}

	for lang := range folders {
		if !listed[lang] {
			problems = append(problems, problem{path: string(lang), what: unlistedFolder})
		}
	}

	return problems
}

// readListed reads the folder of every language of the list that has
// one, and reports what is wrong inside its files.
func readListed(fsys fs.FS, folders, listed map[Lang]bool) (map[Lang]folder, []problem, error) {
	read := map[Lang]folder{}

	var problems []problem

	for lang := range listed {
		if !folders[lang] {
			continue
		}

		files, fileProblems, err := readFolder(fsys, lang)
		if err != nil {
			return nil, nil, err
		}

		read[lang] = files
		problems = append(problems, fileProblems...)
	}

	return read, problems, nil
}

// readFolder decodes every translation file in the folder of lang. Only
// a <package>.toml file is a translation file: anything else in the
// folder is never read.
func readFolder(fsys fs.FS, lang Lang) (folder, []problem, error) {
	entries, err := fs.ReadDir(fsys, string(lang))
	if err != nil {
		return nil, nil, fmt.Errorf("read the folder of %s: %w", lang, err)
	}

	files := folder{}

	var problems []problem

	for _, entry := range entries {
		if !entry.Type().IsRegular() || path.Ext(entry.Name()) != ".toml" {
			continue
		}

		file := path.Join(string(lang), entry.Name())

		data, err := fs.ReadFile(fsys, file)
		if err != nil {
			return nil, nil, fmt.Errorf("read %s: %w", file, err)
		}

		values, fileProblems := decode(file, data)
		files[entry.Name()] = values
		problems = append(problems, fileProblems...)
	}

	return files, problems, nil
}

// decode reads the values of a translation file, like es/app.toml, each
// under the key code reads it by: root_short in app.toml is
// app.root_short. A file that is not valid TOML has nil values, and a
// value that is not a string, like a table, an array or a number, is
// reported.
func decode(file string, data []byte) (map[string]any, []problem) {
	var raw map[string]any
	if err := toml.Unmarshal(data, &raw); err != nil {
		return nil, []problem{{path: file, what: invalidTOML}}
	}

	pkg := strings.TrimSuffix(path.Base(file), ".toml")
	values := make(map[string]any, len(raw))

	var problems []problem

	for name, value := range raw {
		key := pkg + "." + name

		if _, ok := value.(string); !ok {
			problems = append(problems, problem{path: file, key: key, what: notAString})
		}

		values[key] = value
	}

	return values, problems
}

// compareFolders reports each file that the folder of lang and the
// English folder do not share, and what differs inside the files they
// share.
func compareFolders(lang Lang, files, english folder) []problem {
	var problems []problem

	for name, want := range english {
		file := path.Join(string(lang), name)

		got, found := files[name]
		if !found {
			problems = append(problems, problem{path: file, what: missingFile})

			continue
		}

		problems = append(problems, compareFiles(file, got, want)...)
	}

	for name := range files {
		if _, found := english[name]; !found {
			problems = append(problems, problem{path: path.Join(string(lang), name), what: extraFile})
		}
	}

	return problems
}

// compareFiles reports each key that a file and its English file do not
// share, and each text whose arguments differ from the English text. A
// file that is not valid TOML, on either side, was reported when it was
// read, so it is compared with nothing.
func compareFiles(file string, values, english map[string]any) []problem {
	if values == nil || english == nil {
		return nil
	}

	var problems []problem

	for key, want := range english {
		got, found := values[key]

		switch {
		case !found:
			problems = append(problems, problem{path: file, key: key, what: missingKey})
		case argumentsDiffer(got, want):
			problems = append(problems, problem{path: file, key: key, what: otherArguments})
		}
	}

	for key := range values {
		if _, found := english[key]; !found {
			problems = append(problems, problem{path: file, key: key, what: extraKey})
		}
	}

	return problems
}

// argumentsDiffer reports whether a text takes other arguments than the
// English text. Each argument keeps its verb, and explicit indexes, like
// %[2]s, may reorder them. A value that is not a string has no
// arguments: it was reported when its file was read.
func argumentsDiffer(text, english any) bool {
	got, gotText := text.(string)
	want, wantText := english.(string)

	if !gotText || !wantText {
		return false
	}

	return !maps.Equal(arguments(got), arguments(want))
}

// byPathAndKey orders problems by path, then key. What is wrong breaks
// a tie, like a file English lacks that is not valid TOML either.
func byPathAndKey(a, b problem) int {
	return cmp.Or(
		strings.Compare(a.path, b.path),
		strings.Compare(a.key, b.key),
		strings.Compare(string(a.what), string(b.what)),
	)
}
