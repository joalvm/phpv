package composer

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestReadProject_TheNameIsTheOneComposerAllows(t *testing.T) {
	t.Parallel()

	long := "a/" + strings.Repeat("b", 9_998)

	tests := []struct {
		name string
		json string
		want string
	}{
		{name: "vendor_and_package", json: `"acme/shop-api"`, want: "acme/shop-api"},
		{name: "one_letter_each", json: `"a/b"`, want: "a/b"},
		{name: "digits", json: `"4cme/shop2"`, want: "4cme/shop2"},
		{name: "every_separator", json: `"a_b.c-d/e_f.g-h"`, want: "a_b.c-d/e_f.g-h"},
		{name: "two_hyphens_in_the_package", json: `"acme/shop--api"`, want: "acme/shop--api"},
		{name: "ten_thousand_characters", json: `"` + long + `"`, want: long},
		{name: "uppercase", json: `"Acme/UPPER"`, want: "folder"},
		{name: "no_slash", json: `"acme"`, want: "folder"},
		{name: "two_slashes", json: `"acme/shop/api"`, want: "folder"},
		{name: "empty_vendor", json: `"/shop"`, want: "folder"},
		{name: "empty_package", json: `"acme/"`, want: "folder"},
		{name: "empty", json: `""`, want: "folder"},
		{name: "three_hyphens_in_the_package", json: `"acme/shop---api"`, want: "folder"},
		{name: "two_hyphens_in_the_vendor", json: `"ac--me/shop"`, want: "folder"},
		{name: "two_underscores_in_the_package", json: `"acme/shop__api"`, want: "folder"},
		{name: "a_separator_at_the_start", json: `"acme/-shop"`, want: "folder"},
		{name: "a_separator_at_the_end", json: `"acme/shop-"`, want: "folder"},
		{name: "a_space", json: `"acme/shop api"`, want: "folder"},
		{name: "a_line_break_at_the_end", json: `"acme/shop\n"`, want: "folder"},
		{name: "an_escape_sequence", json: `"acme/shop\u001b[31m"`, want: "folder"},
		{name: "a_letter_outside_ascii", json: `"acme/ñandú"`, want: "folder"},
		{name: "ten_thousand_characters_that_end_wrong", json: `"` + long + `-"`, want: "folder"},
		{name: "a_number", json: `8`, want: "folder"},
		{name: "a_list", json: `["acme/shop"]`, want: "folder"},
		{name: "null", json: `null`, want: "folder"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := writeProject(t, map[string]string{"composer.json": `{"name": ` + tc.json + `}`})

			project, err := ReadProject(dir, "")
			if err != nil {
				t.Fatalf("ReadProject() error = %v, want none", err)
			}

			want := tc.want
			if want == "folder" {
				want = filepath.Base(dir)
			}

			if project.Name != want {
				t.Errorf("ReadProject(name %s).Name = %q, want %q", tc.json, project.Name, want)
			}
		})
	}
}

func TestReadProject_AProjectWithNoNameOfItsOwnTakesTheNameOfTheFolder(t *testing.T) {
	t.Parallel()

	tests := map[string]map[string]string{
		"composer_json_without_name": {"composer.json": `{"require": {}}`},
		"composer_lock_alone":        {"composer.lock": `{"packages": [{"name": "acme/dep"}]}`},
		"the_name_of_the_lock_only":  {"composer.json": `{}`, "composer.lock": `{"name": "acme/shop"}`},
	}

	for name, files := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			dir := writeProject(t, files)

			project, err := ReadProject(dir, "")
			if err != nil {
				t.Fatalf("ReadProject() error = %v, want none", err)
			}

			if want := filepath.Base(dir); project.Name != want {
				t.Errorf("ReadProject().Name = %q, want the folder %q", project.Name, want)
			}
		})
	}
}

func TestProjectName_TheNameOfAFolderLosesTheCharactersThatATerminalMayNotShow(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		folder string
		want   string
	}{
		"an escape sequence":    {folder: "app\x1b[31m", want: "app[31m"},
		"a bidirectional mark":  {folder: "app\u202eexe", want: "appexe"},
		"a control of the C1":   {folder: "app\u009b2J", want: "app2J"},
		"letters of a language": {folder: "tienda-pequeña", want: "tienda-pequeña"},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := projectName(nil, filepath.Join("projects", tc.folder)); got != tc.want {
				t.Errorf("projectName(nil, folder %q) = %q, want %q", tc.folder, got, tc.want)
			}
		})
	}
}
