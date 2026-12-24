package phpmanual

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

func TestMain(m *testing.M) {
	flag.String("manual-en", "", "folder of a clone of github.com/php/doc-en")
	flag.String("manual-es", "", "folder of a clone of github.com/php/doc-es")
	flag.Bool("update", false, "rewrite the data with what the two manuals say")
	flag.Parse()
	os.Exit(m.Run())
}

const howToRun = "go test ./internal/phpmanual -run TestData_MatchesTheManual " +
	"-manual-en=<folder of php/doc-en> -manual-es=<folder of php/doc-es> -update"

// render returns the data file of a language: the header that says where it
// comes from, and what its manual says.
func render(language, commit string, data catalog) ([]byte, error) {
	var file bytes.Buffer

	fmt.Fprintf(&file, `# What the PHP manual says about directives and extensions.
# Source: https://github.com/php/doc-%s, commit %s.
# License: Creative Commons Attribution 3.0.
# Copyright: the PHP Documentation Group.
# Do not edit it by hand. This rewrites it:
# %s

`, language, commit, howToRun)

	encoder := toml.NewEncoder(&file)
	encoder.SetArraysMultiline(true)
	err := encoder.Encode(data)

	return file.Bytes(), err
}

// headCommit returns the commit that the clone in dir has checked out.
func headCommit(t *testing.T, dir string) string {
	t.Helper()

	out, err := exec.CommandContext(t.Context(), "git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatalf("read the commit of %s: %v", dir, err)
	}

	return strings.TrimSpace(string(out))
}

// The data is what the manual says. The manual is not in the repository, so
// this runs only for someone who has both clones.
func TestData_MatchesTheManual(t *testing.T) {
	t.Parallel()

	english := flag.Lookup("manual-en").Value.String()

	for _, language := range []string{"en", "es"} {
		t.Run(language, func(t *testing.T) {
			t.Parallel()

			dir := flag.Lookup("manual-" + language).Value.String()
			if english == "" || dir == "" {
				t.Skip("needs both manuals: " + howToRun)
			}

			data, err := readManual(english, dir)
			if err != nil {
				t.Fatalf("readManual(%s) error = %v", language, err)
			}

			want, err := render(language, headCommit(t, dir), data)
			if err != nil {
				t.Fatalf("render(%s) error = %v", language, err)
			}

			compareData(t, "manual_"+language+".toml", want)
		})
	}
}

// compareData fails when the file at name is not want, or writes it with
// -update.
func compareData(t *testing.T, name string, want []byte) {
	t.Helper()

	if flag.Lookup("update").Value.String() == "true" {
		if err := os.WriteFile(name, want, 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}

		return
	}

	got, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}

	if !bytes.Equal(got, want) {
		t.Errorf("%s is not what the manual says; rewrite it with %s", name, howToRun)
	}
}
