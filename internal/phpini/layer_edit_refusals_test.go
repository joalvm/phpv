package phpini

import (
	"bytes"
	"path/filepath"
	"testing"
)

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
