package phpini

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// editFunc is one call of the line editor on the text of the layer file at
// path.
type editFunc func(path string, text []byte) ([]byte, error)

// readEditFixture returns the path and the text of testdata/edit/<name>.
func readEditFixture(t *testing.T, name string) (string, []byte) {
	t.Helper()

	path := filepath.Join("testdata", "edit", name)

	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	return path, text
}

func TestLayerEdit_KeepsCommentsAndOrder(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		before string
		edit   editFunc
	}{
		{
			name:   "replace_keeps_comments",
			before: "commented.toml",
			edit: func(path string, text []byte) ([]byte, error) {
				return setSetting(path, text, "memory_limit", "1G")
			},
		},
		{
			name:   "add_at_table_end",
			before: "spec.toml",
			edit: func(path string, text []byte) ([]byte, error) {
				return setExtension(path, text, "zip", true)
			},
		},
		{
			name:   "dotted_directive",
			before: "spec.toml",
			edit: func(path string, text []byte) ([]byte, error) {
				return setSetting(path, text, "xdebug.start_with_request", "yes")
			},
		},
		{
			name:   "add_missing_table",
			before: "extensions_only.toml",
			edit: func(path string, text []byte) ([]byte, error) {
				return setSetting(path, text, "memory_limit", "-1")
			},
		},
		{
			name:   "remove_last_key",
			before: "one_setting.toml",
			edit: func(path string, text []byte) ([]byte, error) {
				return removeSetting(path, text, "memory_limit")
			},
		},
		{
			name:   "backslash_value",
			before: "one_setting.toml",
			edit: func(path string, text []byte) ([]byte, error) {
				return setSetting(path, text, "error_log", `C:\php\error.log`)
			},
		},
		{
			name:   "crlf_line_endings",
			before: "crlf.toml",
			edit: func(path string, text []byte) ([]byte, error) {
				return setSetting(path, text, "memory_limit", "-1")
			},
		},
		{
			name:   "quoted_key",
			before: "quoted.toml",
			edit: func(path string, text []byte) ([]byte, error) {
				return setExtension(path, text, "gd", false)
			},
		},
		{
			name:   "remove_quoted_key",
			before: "quoted.toml",
			edit: func(path string, text []byte) ([]byte, error) {
				return removeExtension(path, text, "zip")
			},
		},
		{
			name:   "empty_file",
			before: "empty.toml",
			edit: func(path string, text []byte) ([]byte, error) {
				return setExtension(path, text, "gd", true)
			},
		},
		{
			name:   "no_final_newline",
			before: "no_final_newline.toml",
			edit: func(path string, text []byte) ([]byte, error) {
				return setExtension(path, text, "zip", true)
			},
		},
		{
			name:   "byte_order_mark_set",
			before: "bom.toml",
			edit: func(path string, text []byte) ([]byte, error) {
				return setExtension(path, text, "gd", false)
			},
		},
		{
			name:   "byte_order_mark_remove",
			before: "bom.toml",
			edit: func(path string, text []byte) ([]byte, error) {
				return removeExtension(path, text, "gd")
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path, text := readEditFixture(t, tc.before)

			got, err := tc.edit(path, text)
			if err != nil {
				t.Fatalf("edit of %s error = %v", path, err)
			}

			assertGolden(t, got)
		})
	}
}

func TestLayerEdit_KeepsTheByteOrderMarkOfAnEmptyLayer(t *testing.T) {
	t.Parallel()

	got, err := setExtension("global.toml", []byte("\ufeff"), "gd", true)
	if err != nil {
		t.Fatalf("setExtension of a byte order mark alone error = %v", err)
	}

	if want := "\ufeff[extensions]\ngd = true\n"; string(got) != want {
		t.Errorf("setExtension(%q) = %q, want %q", "\ufeff", got, want)
	}
}

func TestLayerEdit_SetsANewTableApartWithOneBlankLine(t *testing.T) {
	t.Parallel()

	want := "[extensions]\ngd = true\n\n[settings]\nmemory_limit = \"-1\"\n"

	tests := []struct {
		name string
		text string
	}{
		{name: "final_line_ending", text: "[extensions]\ngd = true\n"},
		{name: "final_blank_line", text: "[extensions]\ngd = true\n\n"},
		{name: "no_final_line_ending", text: "[extensions]\ngd = true"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := setSetting("global.toml", []byte(tc.text), "memory_limit", "-1")
			if err != nil {
				t.Fatalf("setSetting(%q) error = %v", tc.text, err)
			}

			if string(got) != want {
				t.Errorf("setSetting(%q) = %q, want %q", tc.text, got, want)
			}
		})
	}
}

func TestLayerEdit_RemovingAMissingKeyChangesNothing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		edit editFunc
	}{
		{
			name: "missing_extension",
			edit: func(path string, text []byte) ([]byte, error) {
				return removeExtension(path, text, "xdebug")
			},
		},
		{
			name: "missing_setting",
			edit: func(path string, text []byte) ([]byte, error) {
				return removeSetting(path, text, "max_execution_time")
			},
		},
		{
			name: "setting_of_another_table",
			edit: func(path string, text []byte) ([]byte, error) {
				return removeSetting(path, text, "gd")
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path, text := readEditFixture(t, "spec.toml")

			got, err := tc.edit(path, text)
			if err != nil {
				t.Fatalf("edit of %s error = %v", path, err)
			}

			if !bytes.Equal(got, text) {
				t.Errorf("edit of %s = %q, want the text unchanged, %q", path, got, text)
			}
		})
	}
}

func TestLayerEdit_RefusesWhatALayerCannotHold(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		edit    editFunc
		wantKey string
		wantErr error
	}{
		{
			name: "double_quote",
			edit: func(path string, text []byte) ([]byte, error) {
				return setSetting(path, text, "error_log", `C:\php\"error".log`)
			},
			wantKey: "error_log",
			wantErr: ErrDoubleQuote,
		},
		{
			name: "line_break",
			edit: func(path string, text []byte) ([]byte, error) {
				return setSetting(path, text, "error_log", "a\nb")
			},
			wantKey: "error_log",
			wantErr: ErrLineBreak,
		},
		{
			name: "extension_dir",
			edit: func(path string, text []byte) ([]byte, error) {
				return setSetting(path, text, "extension_dir", "ext")
			},
			wantKey: "extension_dir",
			wantErr: ErrExtensionDir,
		},
		{
			name: "zend_extension",
			edit: func(path string, text []byte) ([]byte, error) {
				return setSetting(path, text, "Zend_Extension", "xdebug")
			},
			wantKey: "Zend_Extension",
			wantErr: ErrExtensionDirective,
		},
		{
			name: "directive_name",
			edit: func(path string, text []byte) ([]byte, error) {
				return setSetting(path, text, "memory limit", "1G")
			},
			wantKey: "memory limit",
			wantErr: ErrName,
		},
		{
			name: "extension_name",
			edit: func(path string, text []byte) ([]byte, error) {
				return setExtension(path, text, `php_gd.dll"`, true)
			},
			wantKey: `php_gd.dll"`,
			wantErr: ErrName,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path, text := readEditFixture(t, "spec.toml")
			before := bytes.Clone(text)

			got, err := tc.edit(path, text)

			assertLayerError(t, err, path, tc.wantKey, tc.wantErr)

			if got != nil {
				t.Errorf("refused edit of %s returned %q, want no text", path, got)
			}

			if !bytes.Equal(text, before) {
				t.Errorf("refused edit of %s changed its text to %q, want %q", path, text, before)
			}
		})
	}
}

func TestLayerEdit_StopsOnTextItCannotEditSafely(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		text    string
		edit    editFunc
		wantKey string
		wantErr error
	}{
		{
			name: "table_phpv_does_not_know",
			text: "[php]\nmemory_limit = \"1G\"\n",
			edit: func(path string, text []byte) ([]byte, error) {
				return setSetting(path, text, "memory_limit", "2G")
			},
			wantKey: "php",
			wantErr: ErrTable,
		},
		{
			name: "nested_table",
			text: "[settings.xdebug]\nmode = \"debug\"\n",
			edit: func(path string, text []byte) ([]byte, error) {
				return setSetting(path, text, "xdebug.mode", "off")
			},
			wantKey: "xdebug",
			wantErr: ErrNestedTable,
		},
		{
			name: "text_that_is_not_toml",
			text: "[settings]\n\"memory_limit = 1G\n",
			edit: func(path string, text []byte) ([]byte, error) {
				return removeSetting(path, text, "memory_limit")
			},
			wantKey: "",
			wantErr: ErrSyntax,
		},
		{
			// A dotted key at the top of the file defines the table, so the
			// header the editor adds defines it a second time.
			name: "table_from_dotted_keys",
			text: "extensions.gd = true\n",
			edit: func(path string, text []byte) ([]byte, error) {
				return setExtension(path, text, "zip", true)
			},
			wantKey: "zip",
			wantErr: ErrUnsafeEdit,
		},
		{
			name: "value_over_two_lines",
			text: "[settings]\nerror_log = \"\"\"\nphp.log\"\"\"\n",
			edit: func(path string, text []byte) ([]byte, error) {
				return setSetting(path, text, "error_log", "other.log")
			},
			wantKey: "error_log",
			wantErr: ErrUnsafeEdit,
		},
		{
			// The editor does not decode escapes in a key, so it misses this
			// one, and the read back finds gd still on.
			name: "key_with_an_escape",
			text: "[extensions]\n\"g\\u0064\" = true\n",
			edit: func(path string, text []byte) ([]byte, error) {
				return removeExtension(path, text, "gd")
			},
			wantKey: "gd",
			wantErr: ErrUnsafeEdit,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join("config", "global.toml")

			got, err := tc.edit(path, []byte(tc.text))

			assertLayerError(t, err, path, tc.wantKey, tc.wantErr)

			if got != nil {
				t.Errorf("failed edit of %q returned %q, want no text", tc.text, got)
			}
		})
	}
}

func TestTomlString_ReadsBackAsTheSameString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "plain", in: "E_ALL & ~E_DEPRECATED", want: `"E_ALL & ~E_DEPRECATED"`},
		{name: "backslash", in: `C:\php\tmp`, want: `"C:\\php\\tmp"`},
		{name: "double_quote", in: `a"b`, want: `"a\"b"`},
		{name: "tab", in: "a\tb", want: "\"a\tb\""},
		{name: "control_character", in: "a\x01b", want: `"a\u0001b"`},
		{name: "delete", in: "a\x7fb", want: `"a\u007Fb"`},
		{name: "letters_beyond_ascii", in: "año", want: `"año"`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := tomlString(tc.in)
			if got != tc.want {
				t.Errorf("tomlString(%q) = %q, want %q", tc.in, got, tc.want)
			}

			var doc map[string]string
			if err := toml.Unmarshal([]byte("v = "+got), &doc); err != nil {
				t.Fatalf("TOML of tomlString(%q) = %q, error = %v", tc.in, got, err)
			}

			if doc["v"] != tc.in {
				t.Errorf("TOML of tomlString(%q) reads back as %q", tc.in, doc["v"])
			}
		})
	}
}

// assertLayerError checks that err is a *LayerError of path and key that
// matches want.
func assertLayerError(t *testing.T, err error, path, key string, want error) {
	t.Helper()

	layerErr, ok := errors.AsType[*LayerError](err)
	if !ok {
		t.Fatalf("error = %v, want a *LayerError", err)
	}

	if layerErr.Path != path || layerErr.Key != key {
		t.Errorf("error at %q, key %q; want %q, key %q", layerErr.Path, layerErr.Key, path, key)
	}

	if !errors.Is(err, want) {
		t.Errorf("error = %v, want %v", err, want)
	}
}
