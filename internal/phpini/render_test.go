package phpini

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// testExtensionDir is the extension_dir of the rendering tests, with a
// space and a letter beyond ASCII in the name of its user.
const testExtensionDir = `C:\Users\Zoë Doe\AppData\Local\phpv\versions\8.5\ext`

// readBase returns testdata/render/php.ini-development, a short stand-in
// for the base of a build, with LF line endings and a final one.
func readBase(t *testing.T) []byte {
	t.Helper()

	path := filepath.Join("testdata", "render", "php.ini-development")

	base, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	return base
}

// renderedConfig is what the rendering tests give a version: an
// extension of each kind, a value with a ; and an expression.
func renderedConfig() mergeResult {
	return mergeResult{
		extensions: map[string]extensionKind{
			"xdebug":  zendExtension,
			"gd":      normalExtension,
			"opcache": zendExtension,
			"curl":    normalExtension,
		},
		settings: map[string]string{
			"xdebug.mode":     "debug",
			"memory_limit":    "-1",
			"include_path":    `.;C:\php\pear`,
			"error_reporting": "E_ALL & ~E_DEPRECATED",
		},
	}
}

// baseVariants returns base with LF and with CRLF line endings, each with
// and without a final line ending.
func baseVariants(base []byte) map[string][]byte {
	crlf := bytes.ReplaceAll(base, []byte("\n"), []byte("\r\n"))

	return map[string][]byte{
		"lf":                         base,
		"lf_without_final_newline":   bytes.TrimSuffix(base, []byte("\n")),
		"crlf":                       crlf,
		"crlf_without_final_newline": bytes.TrimSuffix(crlf, []byte("\r\n")),
	}
}

func TestRender_AddsTheBlockAfterTheBase(t *testing.T) {
	t.Parallel()

	for name, base := range baseVariants(readBase(t)) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := render(base, testExtensionDir, renderedConfig())

			if !bytes.HasPrefix(got, base) {
				t.Errorf("render(%q) = %q, want the base unchanged at its start", base, got)
			}

			assertGolden(t, got)
		})
	}
}
