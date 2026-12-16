package phpini

import (
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

func TestReadIni_ReadsDirectivesAsPHPDoes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
		want map[string]string
	}{
		{name: "a_bare_value_as_written", text: "memory_limit = 128M\nerror_reporting = E_ALL & ~E_NOTICE\ndisplay_errors=On\n",
			want: map[string]string{"memory_limit": "128M", "error_reporting": "E_ALL & ~E_NOTICE", "display_errors": "On"}},
		{name: "spaces_around_both_sides", text: "  memory_limit   =    1G   \n", want: map[string]string{"memory_limit": "1G"}},
		{name: "tabs_around_the_value", text: "memory_limit\t=\t1G\t\n", want: map[string]string{"memory_limit": "1G"}},
		{name: "tabs_around_an_operator", text: "error_reporting = E_ALL\t& ~E_NOTICE\n", want: map[string]string{"error_reporting": "E_ALL & ~E_NOTICE"}},
		{name: "an_empty_value", text: "error_log =\nopen_basedir = \"\"\n", want: map[string]string{"error_log": "", "open_basedir": ""}},
		{name: "double_quotes_are_dropped", text: `error_log = "C:\php logs\err.log"` + "\n", want: map[string]string{"error_log": `C:\php logs\err.log`}},
		{name: "double_quoted_escapes", text: `a = "say \"hi\""` + "\n" + `b = "a\\b"` + "\n" + `c = "cost \$5"` + "\n" + `d = "keep \n here"` + "\n",
			want: map[string]string{"a": `say "hi"`, "b": `a\b`, "c": "cost $5", "d": `keep \n here`}},
		{name: "single_quotes_are_dropped_and_keep_everything_else", text: `a = 'C:\php\$x "q" \n'` + "\n", want: map[string]string{"a": `C:\php\$x "q" \n`}},
		{name: "a_comment_after_a_bare_value", text: "memory_limit = 1G ; the limit\n", want: map[string]string{"memory_limit": "1G"}},
		{name: "a_comment_after_a_quoted_value_that_holds_a_semicolon", text: `a = "x;y" ; note` + "\n" + `b = 'p;q' ; note` + "\n",
			want: map[string]string{"a": "x;y", "b": "p;q"}},
		{name: "a_commented_directive", text: ";memory_limit = 1G\n  ; display_errors = On\n", want: map[string]string{}},
		{name: "the_last_value_wins", text: "memory_limit = 1G\nmemory_limit = 2G\n", want: map[string]string{"memory_limit": "2G"}},
		{name: "a_dotted_name", text: "xdebug.mode = debug\n", want: map[string]string{"xdebug.mode": "debug"}},
		{name: "crlf_lines", text: "memory_limit = 1G\r\ndisplay_errors = Off\r\n", want: map[string]string{"memory_limit": "1G", "display_errors": "Off"}},
		{name: "a_byte_order_mark", text: "\ufeffmemory_limit = 1G\n", want: map[string]string{"memory_limit": "1G"}},
		{name: "blank_lines_and_a_line_with_no_equal_sign", text: "\n   \nnothing here\nmemory_limit = 1G\n", want: map[string]string{"memory_limit": "1G"}},
		{name: "a_quoted_value_that_goes_on_in_the_next_lines_as_written", text: "a = \"one\nb = 2\nthree\" ; note\nc = 'x\ny'\nd = 4\n",
			want: map[string]string{"a": "\"one", "c": "'x", "d": "4"}},
		{name: "a_quoted_value_that_goes_on_after_its_quotes_as_written", text: `a = "one" "two"` + "\n" + `b = 'one' two` + "\n",
			want: map[string]string{"a": `"one" "two"`, "b": `'one' two`}},
		{name: "a_quote_that_never_closes_takes_the_rest", text: "a = \"open\nb = 2\n", want: map[string]string{"a": `"open`}},
		{name: "an_equal_sign_inside_the_value", text: "a = b=c\n", want: map[string]string{"a": "b=c"}},
		{name: "a_section_header_is_skipped_and_its_entries_apply", text: "[PHP]\nmemory_limit = 1G\n[Date]\ndate.timezone = UTC\n",
			want: map[string]string{"memory_limit": "1G", "date.timezone": "UTC"}},
		{name: "an_unclosed_header_says_nothing", text: "[PHP\nmemory_limit = 1G\n", want: map[string]string{"memory_limit": "1G"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(tc.want, readIni([]byte(tc.text)).directives, cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("readIni(%q) directives (-want +got):\n%s", tc.text, diff)
			}
		})
	}
}

func TestReadIni_ReadsEachFormOfAnExtensionLine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		text  string
		names []string
		paths []string
	}{
		{name: "the_three_forms_of_one_name", text: "extension=gd\nextension=php_gd.dll\nextension = php_gd\n", names: []string{"gd"}},
		{name: "a_dll_that_is_not_the_one_of_gd", text: "extension = gd.dll\n", names: []string{"gd.dll"}},
		{name: "zend_extension", text: "zend_extension=opcache\nzend_extension=php_xdebug.dll\n", names: []string{"opcache", "xdebug"}},
		{name: "a_name_in_another_case", text: "extension=GD\nextension=PHP_Curl.DLL\n", names: []string{"curl", "gd"}},
		{name: "the_line_in_another_case", text: "Extension=gd\nZEND_EXTENSION=opcache\n", names: []string{"gd", "opcache"}},
		{name: "quotes_around_the_name", text: "extension=\"mbstring\"\nextension='php_zip.dll'\n", names: []string{"mbstring", "zip"}},
		{name: "a_comment_after_the_name", text: "extension=gd ; images\n", names: []string{"gd"}},
		{name: "a_path_with_backslashes", text: `extension=C:\php\ext\php_x.dll` + "\n", paths: []string{`C:\php\ext\php_x.dll`}},
		{name: "a_path_with_slashes", text: "extension=/opt/php/ext/x.so\nextension=../ext/php_y.dll\n", paths: []string{"/opt/php/ext/x.so", "../ext/php_y.dll"}},
		{name: "a_path_with_only_a_colon", text: "extension=D:php_z.dll\n", paths: []string{"D:php_z.dll"}},
		{name: "a_path_once", text: "extension=C:\\x\\a.dll\nextension=C:\\x\\a.dll\n", paths: []string{`C:\x\a.dll`}},
		{name: "a_commented_extension", text: ";extension=gd\n; zend_extension=opcache\n"},
		{name: "an_empty_extension", text: "extension=\nextension=\"\"\n"},
		{name: "a_name_and_a_path_together", text: "extension=gd\nextension=C:\\x\\a.dll\n", names: []string{"gd"}, paths: []string{`C:\x\a.dll`}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := readIni([]byte(tc.text))

			want := map[string]bool{}
			for _, name := range tc.names {
				want[name] = true
			}

			if diff := cmp.Diff(want, got.extensions, cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("readIni(%q) extensions (-want +got):\n%s", tc.text, diff)
			}

			if diff := cmp.Diff(tc.paths, got.paths, cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("readIni(%q) paths (-want +got):\n%s", tc.text, diff)
			}

			if len(got.directives) != 0 {
				t.Errorf("readIni(%q) directives = %v, want none: an extension line is no directive", tc.text, got.directives)
			}
		})
	}
}

func TestReadIni_ReadsAConditionalSectionApart(t *testing.T) {
	t.Parallel()

	text := "memory_limit = 1G\n" +
		"[PATH=C:\\www]\nmemory_limit = 2G\nextension=gd\n" +
		"[host=a.test]\ndisplay_errors = On\n" +
		"[Date]\ndate.timezone = UTC\n" +
		"[PATH=D:\\app]\nzend_extension=C:\\x\\y.dll\n"

	got := readIni([]byte(text))

	wantDirectives := map[string]string{"memory_limit": "1G", "date.timezone": "UTC"}
	if diff := cmp.Diff(wantDirectives, got.directives); diff != "" {
		t.Errorf("readIni() directives (-want +got):\n%s", diff)
	}

	wantConditional := []conditionalEntry{
		{section: `PATH=C:\www`, name: "memory_limit", value: "2G"},
		{section: `PATH=C:\www`, name: "extension=gd", value: "gd"},
		{section: "host=a.test", name: "display_errors", value: "On"},
		{section: `PATH=D:\app`, name: `zend_extension=C:\x\y.dll`, value: `C:\x\y.dll`},
	}
	if diff := cmp.Diff(wantConditional, got.conditional, cmp.AllowUnexported(conditionalEntry{})); diff != "" {
		t.Errorf("readIni() conditional entries (-want +got):\n%s", diff)
	}

	if len(got.extensions) != 0 || len(got.paths) != 0 {
		t.Errorf("readIni() extensions = %v, paths = %v, want none: an extension in a conditional section is conditional", got.extensions, got.paths)
	}
}

func TestReadIni_TellsAConditionalSectionByItsFirstFourCharacters(t *testing.T) {
	t.Parallel()

	// PHP tells a section of a path or a host by the first four characters
	// of its header, in any case: it needs no =, and it skips no space
	// before them. A directive of an ordinary section applies everywhere.
	tests := []struct {
		header      string
		conditional bool
	}{
		{header: `PATH=C:\www`, conditional: true},
		{header: `path=C:\www`, conditional: true},
		{header: "HOST=a.test", conditional: true},
		{header: "HoSt=a.test", conditional: true},
		{header: "PATHOLOGY", conditional: true},
		{header: "hostile", conditional: true},
		{header: "PATH", conditional: true},
		{header: `PAT`},
		{header: "HOS"},
		{header: "PHP"},
		{header: "Date"},
		{header: "Other PATH=x"},
		{header: ` PATH=C:\www`},
		{header: "\tHOST=a.test"},
	}

	for _, tc := range tests {
		t.Run(tc.header, func(t *testing.T) {
			t.Parallel()

			got := readIni([]byte("[" + tc.header + "]\nmemory_limit = 2G\n"))

			if tc.conditional {
				want := []conditionalEntry{{section: tc.header, name: "memory_limit", value: "2G"}}
				if diff := cmp.Diff(want, got.conditional, cmp.AllowUnexported(conditionalEntry{})); diff != "" || len(got.directives) != 0 {
					t.Errorf("readIni([%s]) = directives %v, conditional (-want +got):\n%s", tc.header, got.directives, diff)
				}

				return
			}

			if want := map[string]string{"memory_limit": "2G"}; !cmp.Equal(want, got.directives) || len(got.conditional) != 0 {
				t.Errorf("readIni([%s]) = directives %v, conditional %v, want an ordinary section: memory_limit applies everywhere", tc.header, got.directives, got.conditional)
			}
		})
	}
}

func TestReadIni_ReadsWhatAGeneratedPHPIniSays(t *testing.T) {
	t.Parallel()

	base := []byte("[PHP]\nengine = On\nmemory_limit = 128M\n;extension=gd\n")
	text := render(base, mergeResult{
		extensions: map[string]extensionKind{"gd": normalExtension, "opcache": zendExtension},
		settings:   map[string]string{"memory_limit": "-1", "error_log": `C:\Program Files (x86)\php\a $c.log`, "date.timezone": "UTC"},
	})

	got := readIni(text)

	wantDirectives := map[string]string{
		"engine": "On", "extension_dir": "ext", "memory_limit": "-1", "date.timezone": "UTC",
		"error_log": `C:\Program Files (x86)\php\a $c.log`,
	}
	if diff := cmp.Diff(wantDirectives, got.directives); diff != "" {
		t.Errorf("readIni(render()) directives (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff(map[string]bool{"gd": true, "opcache": true}, got.extensions); diff != "" {
		t.Errorf("readIni(render()) extensions (-want +got):\n%s", diff)
	}
}

func FuzzReadIni(f *testing.F) {
	f.Add("memory_limit = 128M\nerror_reporting = E_ALL & ~E_NOTICE\ndisplay_errors=On\n")
	f.Add("a = \"say \\\"hi\\\"\"\nb = 'C:\\php\\$x \"q\" \\n'\n")
	f.Add("memory_limit = 1G ; the limit\na = \"x;y\" ; note\n")
	f.Add("[PATH=C:\\www]\nmemory_limit = 2G\n[HOST=a.test]\ndate.timezone = UTC\n[PHP\n")
	f.Add("extension=gd\nextension=php_gd.dll\nzend_extension=opcache\nextension=C:\\php\\ext\\php_x.dll\n")
	f.Add("\ufeffmemory_limit = 1G\r\nExtension=GD\r\n")
	f.Add("a = \"open\n=\n =x\n[\n]\n;extension=gd\n")

	for _, text := range seedTexts(f, filepath.Join("testdata", "render", "php.ini*")) {
		f.Add(text)
	}

	f.Fuzz(func(t *testing.T, text string) {
		readIni([]byte(text))
	})
}
