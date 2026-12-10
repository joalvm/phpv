package phpini

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestMain(m *testing.M) {
	flag.Bool("update", false, "rewrite the golden files of the tests")
	m.Run()
}

// assertGolden compares got with testdata/<TestName>.golden, byte for
// byte, and rewrites the file instead when the tests run with -update. A
// subtest's golden file sits in a folder named after its test.
func assertGolden(t *testing.T, got []byte) {
	t.Helper()

	name := filepath.Join("testdata", filepath.FromSlash(t.Name())+".golden")

	if flag.Lookup("update").Value.String() == "true" {
		if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
			t.Fatalf("create the folder of %s: %v", name, err)
		}

		if err := os.WriteFile(name, got, 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	want, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}

	if !bytes.Equal(got, want) {
		t.Errorf("output differs from %s (-want +got):\n%s", name, cmp.Diff(string(want), string(got)))
	}
}
