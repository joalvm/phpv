package phpini

import (
	"bytes"
	"errors"
	"maps"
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
			name:   "extension_in_another_case",
			before: "capitals.toml",
			edit: func(path string, text []byte) ([]byte, error) {
				return setExtension(path, text, "gd", false)
			},
		},
		{
			name:   "remove_extension_in_another_case",
			before: "capitals.toml",
			edit: func(path string, text []byte) ([]byte, error) {
				return removeExtension(path, text, "gd")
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

func FuzzSetSetting(f *testing.F) {
	f.Add("[settings]\nmemory_limit = \"128M\"\n", "memory_limit", "1G")
	f.Add("[extensions]\ngd = true\n", "xdebug.mode", "debug")
	f.Add("", "error_log", `C:\php\"error".log`)
	f.Add("[settings]\r\nmemory_limit = \"1G\"\r\n", "memory_limit", "a\nb")
	f.Add("\ufeff[settings]\nprecision = 14 # digits\n", "precision", "-1")
	f.Add("[settings]\n\"xdebug.mode\" = \"off\"\n", "xdebug.mode", "debug,develop")
	f.Add("[settings]\nmemory_limit = \"1G\"\n[settings]\n", "memory_limit", "2G")
	f.Add("settings = { memory_limit = \"1G\" }\n", "memory_limit", "2G")
	f.Add("[settings]\nextension_dir = \"ext\"\n", "extension_dir", "ext")

	for _, text := range seedTexts(f, filepath.Join("testdata", "edit", "*.toml")) {
		f.Add(text, "memory_limit", "1G")
		f.Add(text, "xdebug.mode", "debug")
	}

	f.Fuzz(func(t *testing.T, text, directive, value string) {
		const path = "layer.toml"

		edited, err := setSetting(path, []byte(text), directive, value)
		if err != nil {
			return
		}

		before, err := parseLayer(path, []byte(text))
		if err != nil {
			t.Fatalf("setSetting(%q, %q) of %q edited a layer that does not read: %v", directive, value, text, err)
		}

		after, err := parseLayer(path, edited)
		if err != nil {
			t.Fatalf("parseLayer() of the edited layer %q error = %v", edited, err)
		}

		if got, ok := after.Settings[directive]; !ok || got != value {
			t.Errorf("setSetting(%q, %q) of %q gives %q, where the setting reads %q, want %q", directive, value, text, edited, got, value)
		}

		// The edit changes that setting and nothing else.
		maps.DeleteFunc(before.Settings, func(key, _ string) bool { return key == directive })
		maps.DeleteFunc(after.Settings, func(key, _ string) bool { return key == directive })

		if !maps.Equal(after.Extensions, before.Extensions) || !maps.Equal(after.Settings, before.Settings) {
			t.Errorf("setSetting(%q, %q) of %q gives %q, which changes more than that setting: %+v before, %+v after", directive, value, text, edited, before, after)
		}
	})
}
