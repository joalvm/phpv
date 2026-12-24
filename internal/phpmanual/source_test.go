package phpmanual

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// entry is the entry of one directive, or of several that share their text.
type entry struct {
	names []string
	body  *element
}

// entries returns the entries of the directives under e, in their order.
func entries(e *element) []entry {
	var found []entry

	for _, item := range e.all("varlistentry") {
		if !strings.HasPrefix(item.id, "ini.") {
			continue
		}

		one := entry{body: &element{}}

		for _, term := range item.all("term") {
			for _, parameter := range term.all("parameter") {
				one.names = append(one.names, parameter.plain())
			}
		}

		for _, body := range item.children {
			if body.name == "listitem" {
				one.body = body
			}
		}

		found = append(found, one)
	}

	return found
}

// chosen refuses a text that still holds an entity or an empty reference.
func chosen(path, text string) (string, error) {
	if reference := regexp.MustCompile(`&[A-Za-z][A-Za-z0-9._-]*;`).FindString(text); reference != "" {
		return "", fmt.Errorf("%s: the text %q needs %s, which the tool cannot write", path, text, reference)
	}

	return text, nil
}

// manualReader reads the data of one language. The English manual decides
// which file has each directive, its section and its order.
type manualReader struct {
	english string
	dir     string
	data    catalog
	seen    map[string]bool
}

// readManual returns what the manual in dir says, laid out as the English
// manual in english.
func readManual(english, dir string) (catalog, error) {
	r := &manualReader{english: english, dir: dir, seen: map[string]bool{}}
	r.data.Directives = map[string]string{}
	r.data.Extensions = map[string]string{}

	if err := r.readCore(); err != nil {
		return catalog{}, err
	}

	folders, err := os.ReadDir(filepath.Join(english, "reference"))
	if err != nil {
		return catalog{}, err
	}

	for _, folder := range folders {
		if err := r.readFolder(folder.Name()); err != nil {
			return catalog{}, err
		}
	}

	return r.data, nil
}

// read parses path, a file of the manual in dir. A file that a language
// does not have reads as an empty one.
func (r *manualReader) read(dir, path string) (*element, error) {
	root, err := parseXML(filepath.Join(dir, filepath.FromSlash(path)))
	if errors.Is(err, fs.ErrNotExist) && dir != r.english {
		return &element{}, nil
	}

	return root, err
}

func (r *manualReader) readCore() error {
	const path = "appendices/ini.core.xml"

	english, err := r.read(r.english, path)
	if err != nil {
		return err
	}

	translated, err := r.read(r.dir, path)
	if err != nil {
		return err
	}

	lines := entries(translated)

	for _, group := range english.all("section") {
		if !strings.HasPrefix(group.id, "ini.sect.") {
			continue
		}

		title, err := chosen(path, sectionTitle(translated, group))
		if err != nil {
			return err
		}

		names, err := r.addEntries(path, entries(group), lines)
		if err != nil {
			return err
		}

		r.data.Core = append(r.data.Core, Section{Title: title, Directives: names})
	}

	return nil
}

// sectionTitle returns the title that translated gives to the section group
// of the English manual, or the English one when it has no such section.
func sectionTitle(translated *element, group *element) string {
	for _, other := range translated.all("section") {
		if other.id == group.id {
			return title(other)
		}
	}

	return title(group)
}

// title returns the title of e itself, not one of a part of it.
func title(e *element) string {
	for _, child := range e.children {
		if child.name == "title" {
			return child.plain()
		}
	}

	return ""
}

// addEntries returns the directives of english, the entries of the file at
// path, and keeps the line that the entries of the language, translated,
// give to each one.
func (r *manualReader) addEntries(path string, english, translated []entry) ([]string, error) {
	var names []string

	for _, one := range english {
		if len(one.names) == 0 {
			return nil, fmt.Errorf("%s: an entry of a directive has no name", path)
		}

		for _, name := range one.names {
			if r.seen[name] {
				return nil, fmt.Errorf("%s: %s has a second entry", path, name)
			}

			r.seen[name] = true
			names = append(names, name)

			if err := r.addLine(path, name, translated); err != nil {
				return nil, err
			}
		}
	}

	return names, nil
}

func (r *manualReader) addLine(path, name string, translated []entry) error {
	// A translation may write a name in other letters, like smtp for SMTP.
	at := slices.IndexFunc(translated, func(e entry) bool {
		return slices.ContainsFunc(e.names, func(other string) bool { return strings.EqualFold(other, name) })
	})
	if at < 0 {
		return nil
	}

	line, err := chosen(path, firstLine(translated[at].body.paragraphs()))
	if err != nil || line == "" {
		return err
	}

	r.data.Directives[name] = line

	return nil
}

// readFolder reads the folder of one extension: its title, its line and the
// section of its directives.
func (r *manualReader) readFolder(folder string) error {
	path := "reference/" + folder
	file := path + "/book.xml"

	if _, err := os.Stat(filepath.Join(r.english, filepath.FromSlash(file))); errors.Is(err, fs.ErrNotExist) {
		file = path + "/reference.xml"
	}

	if _, err := os.Stat(filepath.Join(r.english, filepath.FromSlash(file))); errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	english, translated, err := r.books(file)
	if err != nil {
		return err
	}

	if err := r.addExtension(extensionOf(folder), file, translated); err != nil {
		return err
	}

	return r.addSection(path, english, translated)
}

// books returns the title file of an extension in English and in the
// language.
func (r *manualReader) books(file string) (english, translated *element, err error) {
	english, err = r.read(r.english, file)
	if err != nil {
		return nil, nil, err
	}

	translated, err = r.read(r.dir, file)

	return english, translated, err
}

// extensionOf returns the extension that the folder documents: the manual
// names a few folders unlike their DLL.
func extensionOf(folder string) string {
	names := map[string]string{
		"bc": "bcmath", "bzip2": "bz2", "com": "com_dotnet", "datetime": "date",
		"image": "gd", "uodbc": "odbc", "sem": "sysvshm",
	}

	if name, ok := names[folder]; ok {
		return name
	}

	return folder
}

func bookTitle(book *element) string {
	for _, root := range book.children {
		if root.name == "book" || root.name == "reference" {
			return title(root)
		}
	}

	return ""
}

// saysNothing has the extensions whose introduction does not say what they
// do, so they have no line.
func saysNothing(extension string) bool {
	reasons := map[string]string{
		"libxml":    "its introduction lists the extensions that rely on it",
		"pgsql":     "its introduction says that the database is free, not what it does",
		"xmlwriter": "its introduction names itself and the library it wraps, not what it does",
	}

	_, found := reasons[extension]

	return found
}

// addExtension keeps the line of an extension: the title of its book, or,
// when that is a single word, the first sentence of its introduction.
func (r *manualReader) addExtension(name, path string, book *element) error {
	if saysNothing(name) {
		return nil
	}

	line := bookTitle(book)
	if len(strings.Fields(line)) == 1 {
		introductions := append(book.all("preface"), book.all("partintro")...)
		line = ""

		if len(introductions) > 0 {
			line = firstLine(introductions[0].paragraphs())
		}
	}

	line, err := chosen(path, line)
	if err != nil || line == "" {
		return err
	}

	r.data.Extensions[name] = line

	return nil
}

// addSection adds the section of the directives of the folder at path,
// which has them in up to three files. An extension with none has no
// section.
func (r *manualReader) addSection(path string, english, translated *element) error {
	var names []string

	for _, file := range []string{"config.xml", "ini.xml", "setup.xml"} {
		found, err := r.readEntries(path + "/" + file)
		if err != nil {
			return err
		}

		names = append(names, found...)
	}

	if len(names) == 0 {
		return nil
	}

	heading := bookTitle(translated)
	if heading == "" {
		heading = bookTitle(english)
	}

	heading, err := chosen(path, heading)
	r.data.Sections = append(r.data.Sections, Section{Title: heading, Directives: names})

	return err
}

// readEntries reads the directives of the file at path, which English may
// not have.
func (r *manualReader) readEntries(path string) ([]string, error) {
	english, err := parseXML(filepath.Join(r.english, filepath.FromSlash(path)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	translated, err := r.read(r.dir, path)
	if err != nil {
		return nil, err
	}

	return r.addEntries(path, entries(english), entries(translated))
}

func testManual(language string) string {
	return filepath.Join("testdata", "manual", language)
}

func TestReadManual(t *testing.T) {
	t.Parallel()

	cases := []struct {
		language string
		want     catalog
	}{
		{language: "en", want: catalog{
			Core: []Section{
				{Title: "Resource Limits", Directives: []string{"memory_limit"}},
				{Title: "Language Options", Directives: []string{"highlight.bg", "highlight.html", "docref_ext"}},
			},
			Sections: []Section{
				{Title: "Mail", Directives: []string{"mail.log", "SMTP"}},
				{Title: "Session Handling", Directives: []string{"session.name"}},
			},
			Directives: map[string]string{
				"memory_limit":   "This sets the maximum amount of memory, like <1M> & more, in php.ini.",
				"highlight.bg":   "Colors for syntax highlighting mode.",
				"highlight.html": "Colors for syntax highlighting mode.",
				"mail.log":       "The path of a log file.",
				"SMTP":           "The host of the mail server.",
				"session.name":   "The name of the session.",
			},
			Extensions: map[string]string{
				"gd":        "Image Processing and GD",
				"mail":      "The mail function sends mail.",
				"pdo_pgsql": "PostgreSQL PDO Driver",
				"session":   "Session Handling",
				"zip":       "This extension reads ZIP archives.",
			},
		}},
		{language: "es", want: catalog{
			Core: []Section{
				{Title: "Límites de los recursos", Directives: []string{"memory_limit"}},
				{Title: "Opciones del lenguaje", Directives: []string{"highlight.bg", "highlight.html", "docref_ext"}},
			},
			// The Spanish manual has no folder of session: its title stays
			// in English and it has no line.
			Sections: []Section{
				{Title: "Correo", Directives: []string{"mail.log", "SMTP"}},
				{Title: "Session Handling", Directives: []string{"session.name"}},
			},
			Directives: map[string]string{
				"memory_limit":   "Esta opción determina la memoria límite.",
				"highlight.bg":   "Colores para el modo de resaltado.",
				"highlight.html": "Colores para el modo de resaltado.",
				"mail.log":       "La ruta de un archivo de registro.",
				// The Spanish manual writes this name in small letters.
				"SMTP": "El host del servidor de correo.",
			},
			Extensions: map[string]string{
				"gd":        "Procesamiento de imágenes y GD",
				"mail":      "La función mail envía correo.",
				"pdo_pgsql": "Controlador PDO para PostgreSQL",
				"zip":       "Esta extensión lee archivos ZIP.",
			},
		}},
	}

	for _, tc := range cases {
		t.Run(tc.language, func(t *testing.T) {
			t.Parallel()

			got, err := readManual(testManual("en"), testManual(tc.language))
			if err != nil {
				t.Fatalf("readManual(%s) error = %v", tc.language, err)
			}

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("readManual(%s) (-want +got):\n%s", tc.language, diff)
			}
		})
	}
}

func TestReadManual_Refuses(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, manual string
		want         []string
	}{
		{name: "unknown_entity", manual: "unknown", want: []string{"ini.core.xml", "&unknown.entity;"}},
		{name: "second_entry", manual: "repeated", want: []string{"ini.core.xml", "one has a second entry"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			english := filepath.Join("testdata", tc.manual, "en")

			_, err := readManual(english, english)
			if err == nil {
				t.Fatalf("readManual(%s) error = nil, want one", english)
			}

			for _, part := range tc.want {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("readManual(%s) error = %q, want it to hold %q", english, err, part)
				}
			}
		})
	}
}
