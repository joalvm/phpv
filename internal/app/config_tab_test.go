package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/screen"
)

func TestStartingTab_IsProjectInsideAProjectAndVersionsAnywhereElse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		files []string
		want  screen.Tab
	}{
		{name: "composer_json", files: []string{"composer.json"}, want: screen.Project},
		{name: "composer_lock_alone", files: []string{"composer.lock"}, want: screen.Project},
		{name: "both", files: []string{"composer.json", "composer.lock"}, want: screen.Project},
		{name: "a_folder_that_is_no_project", files: []string{"index.php"}, want: screen.Versions},
		{name: "an_empty_folder", want: screen.Versions},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()

			for _, name := range test.files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0o600); err != nil {
					t.Fatalf("write %s: %v", name, err)
				}
			}

			deps := Deps{Getwd: func() (string, error) { return dir, nil }}
			if got := startingTab(deps); got != test.want {
				t.Errorf("startingTab() in a folder with %v = %v, want %v", test.files, got, test.want)
			}
		})
	}
}

func TestStartingTab_IsVersionsWhenTheFolderCannotBeRead(t *testing.T) {
	t.Parallel()

	deps := Deps{Getwd: func() (string, error) { return "", errors.New("the folder is gone") }}

	if got := startingTab(deps); got != screen.Versions {
		t.Errorf("startingTab() with no folder = %v, want %v", got, screen.Versions)
	}
}
