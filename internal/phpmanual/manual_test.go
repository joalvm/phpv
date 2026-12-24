package phpmanual

import (
	"regexp"
	"strings"
	"testing"
	"unicode"

	"github.com/google/go-cmp/cmp"
)

func open(t *testing.T, language string) *Manual {
	t.Helper()

	manual, err := Open(language)
	if err != nil {
		t.Fatalf("Open(%q) error = %v", language, err)
	}

	return manual
}

func TestManual_Directive(t *testing.T) {
	t.Parallel()

	cases := []struct{ name, directive, en, es string }{
		{
			name:      "first_sentence",
			directive: "memory_limit",
			en:        "This sets the maximum amount of memory in bytes that a script is allowed to allocate.",
			es:        "Esta opción determina la memoria límite, en bytes, que un script está permitido asignar.",
		},
		{
			name:      "after_the_version",
			directive: "memory_hard_limit_percent",
			en:        "Sets a hard memory limit, expressed as a percentage of memory_limit.",
			es:        "Establece un límite estricto de memoria, expresado como porcentaje de memory_limit.",
		},
		{
			name:      "after_the_default",
			directive: "ignore_user_abort",
			en:        "If changed to true scripts will not be terminated after a client has aborted their connection.",
			es:        "Si se cambia a true los scripts no se terminarán después de que el cliente anule su conexión.",
		},
		{name: "only_see_another", directive: "docref_ext"},
		{name: "only_sentences_before_a_list", directive: "opcache.jit"},
		{name: "no_entry", directive: "report_zend_debug"},
	}

	en, es := open(t, "en"), open(t, "es")

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := en.Directive(tc.directive); got != tc.en {
				t.Errorf("en Directive(%q) = %q, want %q", tc.directive, got, tc.en)
			}

			if got := es.Directive(tc.directive); got != tc.es {
				t.Errorf("es Directive(%q) = %q, want %q", tc.directive, got, tc.es)
			}
		})
	}
}

func TestManual_Extension(t *testing.T) {
	t.Parallel()

	cases := []struct{ name, extension, en, es string }{
		{name: "title", extension: "gd", en: "Image Processing and GD", es: "Procesamiento de imágenes y GD"},
		{
			name:      "one_word_title",
			extension: "zip",
			en:        "This extension enables you to transparently read or write ZIP compressed archives and the files inside them.",
			es:        "Esta extensión permite leer o escribir de forma transparente archivos comprimidos ZIP y los ficheros que hay dentro.",
		},
		{name: "driver_without_book", extension: "pdo_pgsql", en: "PostgreSQL PDO Driver (PDO_PGSQL)", es: "Funciones del controlador PDO PostgreSQL (PDO_PGSQL)"},
		{name: "built_without_a_folder", extension: "core"},
		{name: "outside_the_manual", extension: "redis"},
		{name: "invented", extension: "no_such_extension"},
		{name: "introduction_says_nothing", extension: "libxml"},
	}

	en, es := open(t, "en"), open(t, "es")

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := en.Extension(tc.extension); got != tc.en {
				t.Errorf("en Extension(%q) = %q, want %q", tc.extension, got, tc.en)
			}

			if got := es.Extension(tc.extension); got != tc.es {
				t.Errorf("es Extension(%q) = %q, want %q", tc.extension, got, tc.es)
			}
		})
	}
}

func TestManual_Sections(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		directives []string
		want       []Section
	}{
		{name: "none", want: []Section{}},
		{
			name:       "repeated_directive",
			directives: []string{"memory_limit", "memory_limit"},
			want:       []Section{{Title: "Resource Limits", Directives: []string{"memory_limit"}}},
		},
		{
			name: "core_first_then_titles_then_others",
			directives: []string{
				"report_zend_debug", "xdebug.mode", "zlib.output_compression", "mail.cr_lf_mode",
				"xdebug.client_port", "mail.add_x_header", "memory_limit", "short_open_tag",
			},
			want: []Section{
				{Title: "Language Options", Directives: []string{"short_open_tag"}},
				{Title: "Resource Limits", Directives: []string{"memory_limit"}},
				{Title: "Mail", Directives: []string{"mail.add_x_header", "mail.cr_lf_mode"}},
				{Title: "xdebug", Directives: []string{"xdebug.client_port", "xdebug.mode"}},
				{Title: "Zlib Compression", Directives: []string{"zlib.output_compression"}},
				{Title: "Other directives", Directives: []string{"report_zend_debug"}},
			},
		},
	}

	manual := open(t, "en")

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := manual.Sections(tc.directives, "Other directives")
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("Sections(%q) (-want +got):\n%s", tc.directives, diff)
			}
		})
	}
}

// An accented title sorts with its plain letter, not after z.
func TestManual_SectionsSortsAccentedTitlesByLetter(t *testing.T) {
	t.Parallel()

	manual := &Manual{data: catalog{Sections: []Section{
		{Title: "Zip", Directives: []string{"zip.one"}},
		{Title: "Índice", Directives: []string{"index.one"}},
		{Title: "apache", Directives: []string{"apache.one"}},
	}}}

	var titles []string
	for _, section := range manual.Sections([]string{"zip.one", "index.one", "apache.one"}, "Otras") {
		titles = append(titles, section.Title)
	}

	if diff := cmp.Diff([]string{"apache", "Índice", "Zip"}, titles); diff != "" {
		t.Errorf("section titles (-want +got):\n%s", diff)
	}
}

func TestOpen_LanguageWithoutDataReadsEnglish(t *testing.T) {
	t.Parallel()

	got := open(t, "fr").Extension("gd")
	if want := "Image Processing and GD"; got != want {
		t.Errorf("Open(fr).Extension(gd) = %q, want %q", got, want)
	}
}

func directivesOf(sections []Section) [][]string {
	directives := make([][]string, len(sections))
	for i, section := range sections {
		directives[i] = section.Directives
	}

	return directives
}

func TestData_LanguagesShareDirectivesAndSections(t *testing.T) {
	t.Parallel()

	en, es := open(t, "en").data, open(t, "es").data

	if diff := cmp.Diff(directivesOf(en.Core), directivesOf(es.Core)); diff != "" {
		t.Errorf("core sections (-en +es):\n%s", diff)
	}

	if diff := cmp.Diff(directivesOf(en.Sections), directivesOf(es.Sections)); diff != "" {
		t.Errorf("extension sections (-en +es):\n%s", diff)
	}
}

func TestData_LinesAreCleanText(t *testing.T) {
	t.Parallel()

	// A line may say <? of PHP's open tag: only the shape of an element is
	// markup.
	markup := regexp.MustCompile(`</[a-z]|<[a-z]+[ />]|<!|&[#A-Za-z][A-Za-z0-9._-]*;|  `)

	for _, language := range []string{"en", "es"} {
		data := open(t, language).data

		for _, lines := range []map[string]string{data.Directives, data.Extensions} {
			for name, line := range lines {
				dirty := markup.MatchString(line) || strings.ContainsFunc(line, unicode.IsControl)
				if dirty || line == "" || line != strings.TrimSpace(line) {
					t.Errorf("%s line of %s = %q, want clean text", language, name, line)
				}
			}
		}
	}
}
