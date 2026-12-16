package phpini

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/pelletier/go-toml/v2"
)

// threeLayersExample is the layer of the spec's section The three layers.
const threeLayersExample = `[extensions]
gd = true
pdo_mysql = false      # false turns it off; a missing key inherits

[settings]
memory_limit = "-1"
"xdebug.mode" = "debug"
`

// firstGlobalLayerExample is the layer of the spec's section First global
// layer.
const firstGlobalLayerExample = `[extensions]
curl = true
fileinfo = true
intl = true
mbstring = true
openssl = true
sodium = true
zip = true

[settings]
memory_limit = "-1"
`

// writeLayer writes text as a layer file in a new temporary folder, and
// returns its path.
func writeLayer(t *testing.T, text string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "global.toml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}

	return path
}

func TestReadLayer_ReadsTheSpecExamples(t *testing.T) {
	t.Parallel()

	threeLayers := Layer{
		Extensions: map[string]bool{"gd": true, "pdo_mysql": false},
		Settings:   map[string]string{"memory_limit": "-1", "xdebug.mode": "debug"},
	}

	tests := []struct {
		name string
		text string
		want Layer
	}{
		{name: "three_layers", text: threeLayersExample, want: threeLayers},
		{
			name: "three_layers_with_crlf",
			text: strings.ReplaceAll(threeLayersExample, "\n", "\r\n"),
			want: threeLayers,
		},
		{
			name: "first_global_layer",
			text: firstGlobalLayerExample,
			want: Layer{
				Extensions: map[string]bool{
					"curl": true, "fileinfo": true, "intl": true, "mbstring": true,
					"openssl": true, "sodium": true, "zip": true,
				},
				Settings: map[string]string{"memory_limit": "-1"},
			},
		},
		{name: "empty_file", text: "", want: Layer{}},
		{name: "only_comments", text: "# nothing yet\n", want: Layer{}},
		{name: "byte_order_mark", text: "\ufeff" + threeLayersExample, want: threeLayers},
		{name: "only_a_byte_order_mark", text: "\ufeff", want: Layer{}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := writeLayer(t, tc.text)

			got, err := ReadLayer(path)
			if err != nil {
				t.Fatalf("ReadLayer(%q) error = %v", tc.text, err)
			}

			if diff := cmp.Diff(tc.want, got, cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("ReadLayer(%q) (-want +got):\n%s", tc.text, diff)
			}
		})
	}
}

func TestReadLayer_GivesSettingsAsPHPIniGetsThem(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value string
		want  string
	}{
		{name: "integer", value: "512", want: "512"},
		{name: "float", value: "1.5", want: "1.5"},
		{name: "true", value: "true", want: "On"},
		{name: "false", value: "false", want: "Off"},
		{name: "negative", value: "-1", want: "-1"},
		{name: "hexadecimal", value: "0x1F", want: "31"},
		{name: "underscores", value: "1_000", want: "1000"},
		{name: "exponent", value: "1e3", want: "1000"},
		{name: "small_exponent", value: "1e-7", want: "0.0000001"},
		{name: "expression", value: `"E_ALL & ~E_DEPRECATED"`, want: "E_ALL & ~E_DEPRECATED"},
		{name: "literal_string", value: `'C:\php\tmp'`, want: `C:\php\tmp`},
		{name: "semicolon", value: `"a;b"`, want: "a;b"},
		{name: "empty_string", value: `""`, want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			text := "[settings]\nmemory_limit = " + tc.value + "\n"
			path := writeLayer(t, text)

			got, err := ReadLayer(path)
			if err != nil {
				t.Fatalf("ReadLayer(%q) error = %v", text, err)
			}

			if got.Settings["memory_limit"] != tc.want {
				t.Errorf("ReadLayer(%q) memory_limit = %q, want %q", text, got.Settings["memory_limit"], tc.want)
			}
		})
	}
}

func TestReadLayer_RejectsWhatTheFormatForbids(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		text    string
		wantKey string
		wantErr error
	}{
		{name: "nested_table", text: "[settings.xdebug]\nmode = \"debug\"\n", wantKey: "xdebug", wantErr: ErrNestedTable},
		{name: "nested_table_in_extensions", text: "[extensions.gd]\non = true\n", wantKey: "gd", wantErr: ErrNestedTable},
		{name: "bare_dotted_key", text: "[settings]\nxdebug.mode = \"x\"\n", wantKey: "xdebug", wantErr: ErrNestedTable},
		{name: "inline_table", text: "[settings]\nxdebug = { mode = \"x\" }\n", wantKey: "xdebug", wantErr: ErrNestedTable},
		{name: "array", text: "[settings]\nopen_basedir = [\"a\", \"b\"]\n", wantKey: "open_basedir", wantErr: ErrArray},
		{name: "array_of_tables", text: "[[extensions]]\ngd = true\n", wantKey: "extensions", wantErr: ErrArray},
		{name: "other_table", text: "[php]\nmemory_limit = \"1G\"\n", wantKey: "php", wantErr: ErrTable},
		{name: "key_outside_tables", text: "memory_limit = \"1G\"\n", wantKey: "memory_limit", wantErr: ErrTable},
		{name: "table_as_a_value", text: "extensions = true\n", wantKey: "extensions", wantErr: ErrTable},
		{name: "extension_dir", text: "[settings]\nextension_dir = \"ext\"\n", wantKey: "extension_dir", wantErr: ErrExtensionDir},
		{name: "extension", text: "[settings]\nextension = \"gd\"\n", wantKey: "extension", wantErr: ErrExtensionDirective},
		{name: "zend_extension_in_another_case", text: "[settings]\nZend_Extension = \"xdebug\"\n", wantKey: "Zend_Extension", wantErr: ErrExtensionDirective},
		{name: "line_break", text: "[settings]\nerror_log = \"a\\nb\"\n", wantKey: "error_log", wantErr: ErrLineBreak},
		{name: "carriage_return", text: "[settings]\nerror_log = \"a\\rb\"\n", wantKey: "error_log", wantErr: ErrLineBreak},
		{name: "multiline_string", text: "[settings]\nerror_log = '''\na\nb'''\n", wantKey: "error_log", wantErr: ErrLineBreak},
		{name: "double_quote", text: "[settings]\nerror_log = \"a\\\"b\"\n", wantKey: "error_log", wantErr: ErrDoubleQuote},
		{name: "double_quote_in_literal", text: "[settings]\nerror_log = 'a\"b'\n", wantKey: "error_log", wantErr: ErrDoubleQuote},
		{name: "string_in_extensions", text: "[extensions]\ngd = \"on\"\n", wantKey: "gd", wantErr: ErrExtensionValue},
		{name: "extension_twice", text: "[extensions]\nGD = true\ngd = false\n", wantKey: "gd", wantErr: ErrExtensionTwice},
		{name: "integer_in_extensions", text: "[extensions]\ngd = 1\n", wantKey: "gd", wantErr: ErrExtensionValue},
		{name: "date", text: "[settings]\ndate.timezone = 1979-05-27\n", wantKey: "date", wantErr: ErrNestedTable},
		{name: "quoted_date", text: "[settings]\n\"date.timezone\" = 1979-05-27\n", wantKey: "date.timezone", wantErr: ErrSettingValue},
		{name: "infinity", text: "[settings]\nprecision = inf\n", wantKey: "precision", wantErr: ErrSettingValue},
		{name: "not_a_number", text: "[settings]\nprecision = nan\n", wantKey: "precision", wantErr: ErrSettingValue},
		{name: "extension_name", text: "[extensions]\n\"php gd\" = true\n", wantKey: "php gd", wantErr: ErrName},
		{name: "directive_name", text: "[settings]\n\"memory=limit\" = \"1G\"\n", wantKey: "memory=limit", wantErr: ErrName},
		{name: "empty_name", text: "[settings]\n\"\" = \"1G\"\n", wantKey: "", wantErr: ErrName},
		{name: "syntax_error", text: "[settings]\nmemory_limit = \n", wantKey: "", wantErr: ErrSyntax},
		{name: "duplicate_key", text: "[settings]\nmemory_limit = \"1\"\nmemory_limit = \"2\"\n", wantKey: "memory_limit", wantErr: ErrSyntax},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := writeLayer(t, tc.text)

			_, err := ReadLayer(path)

			layerErr, ok := errors.AsType[*LayerError](err)
			if !ok {
				t.Fatalf("ReadLayer(%q) error = %v, want a *LayerError", tc.text, err)
			}

			if layerErr.Path != path || layerErr.Key != tc.wantKey {
				t.Errorf("ReadLayer(%q) error at %q, key %q; want %q, key %q", tc.text, layerErr.Path, layerErr.Key, path, tc.wantKey)
			}

			if !errors.Is(err, tc.wantErr) {
				t.Errorf("ReadLayer(%q) error = %v, want %v", tc.text, err, tc.wantErr)
			}
		})
	}
}

func TestReadLayer_SyntaxErrorKeepsTheParserPosition(t *testing.T) {
	t.Parallel()

	text := "[settings]\nmemory_limit = \n"
	path := writeLayer(t, text)

	_, err := ReadLayer(path)

	decodeErr, ok := errors.AsType[*toml.DecodeError](err)
	if !ok {
		t.Fatalf("ReadLayer(%q) error = %v, want the parser's error in its chain", text, err)
	}

	if line, _ := decodeErr.Position(); line != 2 {
		t.Errorf("ReadLayer(%q) error at line %d, want line 2", text, line)
	}
}

func TestReadLayer_ReadsPastAByteOrderMark(t *testing.T) {
	t.Parallel()

	path, text := readEditFixture(t, "bom.toml")

	without, found := bytes.CutPrefix(text, []byte("\ufeff"))
	if !found {
		t.Fatalf("%s starts with %q, want a byte order mark", path, text[:min(3, len(text))])
	}

	want, err := parseLayer(path, without)
	if err != nil {
		t.Fatalf("parseLayer of %s without its byte order mark error = %v", path, err)
	}

	got, err := ReadLayer(path)
	if err != nil {
		t.Fatalf("ReadLayer(%q) error = %v", path, err)
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("ReadLayer(%q) (-want +got):\n%s", path, diff)
	}
}

func TestReadLayer_MissingFileIsEmpty(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "8.5.toml")

	got, err := ReadLayer(path)
	if err != nil {
		t.Fatalf("ReadLayer(%q) error = %v", path, err)
	}

	if diff := cmp.Diff(Layer{}, got); diff != "" {
		t.Errorf("ReadLayer(%q) (-want +got):\n%s", path, diff)
	}
}

func TestReadLayer_FolderIsAnErrorNotALayerError(t *testing.T) {
	t.Parallel()

	path := t.TempDir()

	_, err := ReadLayer(path)
	if err == nil {
		t.Fatalf("ReadLayer(%q) error = nil, want an error", path)
	}

	if _, ok := errors.AsType[*LayerError](err); ok {
		t.Errorf("ReadLayer(%q) error = %v, want a read error, not a *LayerError", path, err)
	}
}

// seedTexts returns the text of each file that matches pattern, for a fuzz
// test to seed its corpus with.
func seedTexts(f *testing.F, pattern string) []string {
	f.Helper()

	paths, err := filepath.Glob(pattern)
	if err != nil || len(paths) == 0 {
		f.Fatalf("find the seeds %s: %v, want some files", pattern, err)
	}

	texts := make([]string, 0, len(paths))

	for _, path := range paths {
		text, err := os.ReadFile(path)
		if err != nil {
			f.Fatalf("read the seed %s: %v", path, err)
		}

		texts = append(texts, string(text))
	}

	return texts
}

// serializeLayer returns the text of layer as phpv writes it: through its editor,
// one key at a time, from an empty file.
func serializeLayer(path string, layer Layer) ([]byte, error) {
	var (
		written []byte
		err     error
	)

	for _, name := range slices.Sorted(maps.Keys(layer.Extensions)) {
		if written, err = setExtension(path, written, name, layer.Extensions[name]); err != nil {
			return nil, fmt.Errorf("setExtension(%q): %w", name, err)
		}
	}

	for _, directive := range slices.Sorted(maps.Keys(layer.Settings)) {
		if written, err = setSetting(path, written, directive, layer.Settings[directive]); err != nil {
			return nil, fmt.Errorf("setSetting(%q): %w", directive, err)
		}
	}

	return written, nil
}

func FuzzParseLayer(f *testing.F) {
	f.Add(threeLayersExample)
	f.Add(firstGlobalLayerExample)
	f.Add("\ufeff" + threeLayersExample)
	f.Add("[settings]\nmemory_limit = 512\nprecision = 1.5\ndisplay_errors = true\n")
	f.Add("[settings]\n\"error_log\" = \"C:\\\\php\\\\err.log\"\n")
	f.Add("[extensions]\ngd = true\n[extensions.gd]\n")

	for _, text := range seedTexts(f, filepath.Join("testdata", "edit", "*.toml")) {
		f.Add(text)
	}

	f.Fuzz(func(t *testing.T, text string) {
		const path = "layer.toml"

		layer, err := parseLayer(path, []byte(text))
		if err != nil {
			return
		}

		written, err := serializeLayer(path, layer)
		if err != nil {
			t.Fatalf("write the accepted layer %q: %v", text, err)
		}

		again, err := parseLayer(path, written)
		if err != nil {
			t.Fatalf("parseLayer() of the written layer %q error = %v", written, err)
		}

		if !maps.Equal(again.Extensions, layer.Extensions) || !maps.Equal(again.Settings, layer.Settings) {
			t.Errorf("the layer %q written as %q reads back as %+v, want %+v", text, written, again, layer)
		}
	})
}
