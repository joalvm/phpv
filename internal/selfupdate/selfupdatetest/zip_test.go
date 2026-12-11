package selfupdatetest

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// unzip returns the content of each file of data, by name, and the names in
// the order of the zip.
func unzip(t *testing.T, data []byte) (map[string]string, []string) {
	t.Helper()

	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("read the zip: %v", err)
	}

	files := map[string]string{}
	names := []string{}

	for _, file := range reader.File {
		opened, err := file.Open()
		if err != nil {
			t.Fatalf("open %s of the zip: %v", file.Name, err)
		}

		content, err := io.ReadAll(opened)
		if err != nil {
			t.Fatalf("read %s of the zip: %v", file.Name, err)
		}

		files[file.Name] = string(content)
		names = append(names, file.Name)
	}

	return files, names
}

func TestZip_HoldsEachFileInTheOrderOfItsName(t *testing.T) {
	t.Parallel()

	files, names := unzip(t, Zip(t, map[string]string{"b.txt": "second", "a.txt": "first", "empty": ""}))

	if diff := cmp.Diff(map[string]string{"a.txt": "first", "b.txt": "second", "empty": ""}, files); diff != "" {
		t.Errorf("files of the zip (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff([]string{"a.txt", "b.txt", "empty"}, names); diff != "" {
		t.Errorf("names of the zip (-want +got):\n%s", diff)
	}
}

func TestPhpvZip_HoldsWhatGoReleaserPuts(t *testing.T) {
	t.Parallel()

	files, _ := unzip(t, PhpvZip(t, "the phpv binary"))

	if files["phpv.exe"] != "the phpv binary" || files["LICENSE"] == "" || files["NOTICE"] == "" || len(files) != 3 {
		t.Errorf("PhpvZip(%q) holds %v, want phpv.exe with that content, LICENSE and NOTICE", "the phpv binary", files)
	}
}
