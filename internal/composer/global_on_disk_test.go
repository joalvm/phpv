package composer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestOnDisk_ReadsWhatInstalledJSONHoldsOfAPackage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		packages string
		want     onDiskPackage
	}{
		{
			name:     "the_package",
			packages: `{"name": "a/b", "version": "v7.3.0", "bin": ["bin/one"]}`,
			want:     onDiskPackage{version: "7.3.0", commands: []string{"one"}},
		},
		{name: "a_package_that_is_missing", packages: `{"name": "a/c", "version": "1.0.0"}`},
		{
			name:     "nothing_to_trust",
			packages: `{"name": "a/b", "version": "1.0\u001b[31m", "bin": ["bin/\u0007bell", "bin/año", "bin/ok.php", "other/ok", ".", ".."]}`,
			want:     onDiskPackage{commands: []string{"ok"}},
		},
		{name: "no_commands", packages: `{"name": "a/b", "version": "dev-main"}`, want: onDiskPackage{version: "dev-main"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newHome(t)
			writeInstalled(t, h, tc.packages)

			got, err := newService(h, "").onDisk("a/b")
			if err != nil {
				t.Fatalf("onDisk of %s error = %v, want none", tc.packages, err)
			}

			if diff := cmp.Diff(tc.want, got, cmp.AllowUnexported(onDiskPackage{})); diff != "" {
				t.Errorf("onDisk of %s (-want +got):\n%s", tc.packages, diff)
			}
		})
	}
}

func TestOnDisk_HasNothingWithoutTheFileAndNamesOneThatIsNotOfComposer(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	s := newService(h, "")

	got, err := s.onDisk("a/b")
	if err != nil || got.version != "" || got.commands != nil {
		t.Errorf("onDisk without the file = %+v, %v, want nothing", got, err)
	}

	path := filepath.Join(h.ComposerDir(), "vendor", "composer", "installed.json")

	for _, content := range []string{`{"packages": [`, `[]`, `{}`, `{"packages": {}}`} {
		writeInstalled(t, h, "")

		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}

		if _, err := s.onDisk("a/b"); err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("onDisk of %q error = %v, want one that names %s", content, err, path)
		}
	}
}

func FuzzReadOnDisk(f *testing.F) {
	f.Add(`{"packages": [{"name": "a/b", "version": "v1.0.0", "bin": ["bin/x.phar"]}]}`)
	f.Add(`{"packages": [null, {"name": "a/b", "bin": [1, "", "/", "\\"]}]}`)
	f.Add(`{"packages": null}`)
	f.Add(`{`)

	f.Fuzz(func(t *testing.T, document string) {
		got, _ := readOnDisk([]byte(document), "a/b")

		for _, text := range append(got.commands, got.version) {
			if !isPrintable(text) {
				t.Errorf("readOnDisk(%q) holds %q, want only printable ASCII", document, text)
			}
		}
	})
}
