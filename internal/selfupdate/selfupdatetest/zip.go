package selfupdatetest

import (
	"archive/zip"
	"bytes"
	"maps"
	"slices"
	"testing"
)

// Zip returns a zip that holds files, a content for each name, in the order
// of the names.
func Zip(tb testing.TB, files map[string]string) []byte {
	tb.Helper()

	var buf bytes.Buffer

	writer := zip.NewWriter(&buf)

	for _, name := range slices.Sorted(maps.Keys(files)) {
		entry, err := writer.Create(name)
		if err != nil {
			tb.Fatalf("add %s to the zip: %v", name, err)
		}

		if _, err := entry.Write([]byte(files[name])); err != nil {
			tb.Fatalf("write %s in the zip: %v", name, err)
		}
	}

	if err := writer.Close(); err != nil {
		tb.Fatalf("close the zip: %v", err)
	}

	return buf.Bytes()
}

// PhpvZip returns the zip of a release of phpv: phpv.exe with the content
// phpv, then LICENSE and NOTICE, as GoReleaser builds it.
func PhpvZip(tb testing.TB, phpv string) []byte {
	tb.Helper()

	return Zip(tb, map[string]string{"phpv.exe": phpv, "LICENSE": "the license", "NOTICE": "the notice"})
}
