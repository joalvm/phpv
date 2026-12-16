package platform

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// These tests hold the contract of SetJunction and ReadJunction, which is
// the same with a junction on Windows and a symbolic link elsewhere, so
// they run on every system.

func TestSetJunction_CreatesThenSwitchesThreeTimes(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	link := filepath.Join(root, "current")

	for _, minor := range []string{"8.3", "8.4", "8.5", "8.3"} {
		target := versionFolder(t, root, minor)

		if err := SetJunction(link, target); err != nil {
			t.Fatalf("SetJunction(%q, %q) error = %v", link, target, err)
		}

		assertJunction(t, link, target)
	}
}

func TestSetJunction_TargetWithSpacesAndNonASCIILetters(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "Program Files", "phpv ñandú")
	target := versionFolder(t, root, "versión 8.5 ü")
	link := filepath.Join(root, "current")

	if err := SetJunction(link, target); err != nil {
		t.Fatalf("SetJunction(%q, %q) error = %v", link, target, err)
	}

	assertJunction(t, link, target)
}

func TestSetJunction_RefusesABadTargetAndChangesNothing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		target func(root string) string
	}{
		{name: "relative", target: func(string) string { return filepath.Join("versions", "8.5") }},
		{name: "missing", target: func(root string) string { return filepath.Join(root, "missing") }},
		{name: "file", target: func(root string) string { return filepath.Join(root, "php.ini") }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			writeFile(t, filepath.Join(root, "php.ini"), "memory_limit = -1")
			target := tc.target(root)

			fresh := filepath.Join(root, "fresh")
			if err := SetJunction(fresh, target); err == nil {
				t.Errorf("SetJunction(%q, %q) error = nil, want an error", fresh, target)
			}

			if _, err := os.Lstat(fresh); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("Lstat(%q) after a refused SetJunction error = %v, want it missing", fresh, err)
			}

			current := filepath.Join(root, "current")
			kept := versionFolder(t, root, "8.4")

			if err := SetJunction(current, kept); err != nil {
				t.Fatalf("SetJunction(%q, %q) error = %v", current, kept, err)
			}

			if err := SetJunction(current, target); err == nil {
				t.Errorf("SetJunction(%q, %q) error = nil, want an error", current, target)
			}

			assertJunction(t, current, kept)
		})
	}
}

func TestSetJunction_LeavesWhatIsNotAJunctionUntouched(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// build puts the thing at link, and returns the file whose content
		// must survive.
		build func(link string) (string, error)
	}{
		{
			name: "real_folder_with_a_file",
			build: func(link string) (string, error) {
				if err := os.Mkdir(link, 0o750); err != nil {
					return "", err
				}

				kept := filepath.Join(link, "php.ini")

				return kept, os.WriteFile(kept, []byte("keep"), 0o600)
			},
		},
		{
			name: "file",
			build: func(link string) (string, error) {
				return link, os.WriteFile(link, []byte("keep"), 0o600)
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			link := filepath.Join(root, "current")

			kept, err := tc.build(link)
			if err != nil {
				t.Fatalf("put a %s at %s: %v", tc.name, link, err)
			}

			before := modeType(t, link)
			target := versionFolder(t, root, "8.5")

			assertNotJunction(t, link, SetJunction(link, target))

			_, err = ReadJunction(link)
			assertNotJunction(t, link, err)

			if after := modeType(t, link); after != before {
				t.Errorf("type of %s after SetJunction = %v, want %v untouched", link, after, before)
			}

			assertContent(t, kept, "keep")
		})
	}
}

func TestSetJunction_TakesOverAnEmptyFolder(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	link := filepath.Join(root, "current")
	first, second := versionFolder(t, root, "8.4"), versionFolder(t, root, "8.5")

	// A phpv that ends between the two steps of a new junction leaves this.
	if err := os.Mkdir(link, 0o750); err != nil {
		t.Fatal(err)
	}

	_, err := ReadJunction(link)
	assertNotJunction(t, link, err)

	for _, target := range []string{first, second} {
		if err := SetJunction(link, target); err != nil {
			t.Fatalf("SetJunction(an empty folder, %q) error = %v", target, err)
		}

		assertJunction(t, link, target)
	}
}

func TestSetJunction_SwitchesALinkWhoseTargetWasDeleted(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	link := filepath.Join(root, "current")
	deleted := versionFolder(t, root, "8.4")

	if err := SetJunction(link, deleted); err != nil {
		t.Fatalf("SetJunction(%q, %q) error = %v", link, deleted, err)
	}

	if err := os.RemoveAll(deleted); err != nil {
		t.Fatalf("remove %s: %v", deleted, err)
	}

	if got, err := ReadJunction(link); err != nil || got != deleted {
		t.Errorf("ReadJunction(%q) = %q, %v, want %q", link, got, err, deleted)
	}

	next := versionFolder(t, root, "8.5")
	if err := SetJunction(link, next); err != nil {
		t.Fatalf("SetJunction(%q, %q) error = %v", link, next, err)
	}

	assertJunction(t, link, next)
}

func TestSetJunction_LinkNeverGoesMissingWhileSwitching(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	link := filepath.Join(root, "current")
	targets := []string{versionFolder(t, root, "8.4"), versionFolder(t, root, "8.5")}

	if err := SetJunction(link, targets[0]); err != nil {
		t.Fatalf("SetJunction(%q, %q) error = %v", link, targets[0], err)
	}

	done := make(chan struct{})

	go func() {
		defer close(done)

		for i := range 200 {
			if err := SetJunction(link, targets[i%2]); err != nil {
				t.Errorf("SetJunction(%q, %q) while another goroutine reads error = %v", link, targets[i%2], err)

				return
			}
		}
	}()

	// Only a missing link fails: on macOS, a stat that follows a symbolic
	// link while a new one is renamed over it can fail with EINVAL, and the
	// link is still there.
	var statErr error
	for !errors.Is(statErr, fs.ErrNotExist) {
		select {
		case <-done:
			return
		default:
		}

		_, statErr = os.Stat(link)
	}

	<-done
	t.Errorf("Stat(%q) while another goroutine switches it error = %v, want the link never missing", link, statErr)
}

func TestReadJunction_MissingLinkMatchesErrNotExist(t *testing.T) {
	t.Parallel()

	link := filepath.Join(t.TempDir(), "current")

	if _, err := ReadJunction(link); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadJunction(%q) error = %v, want one that matches fs.ErrNotExist", link, err)
	}
}

// versionFolder creates the folder name under parent, with a version.txt
// that holds name, so a test can tell which folder a link reaches.
func versionFolder(t *testing.T, parent, name string) string {
	t.Helper()

	folder := filepath.Join(parent, name)
	if err := os.MkdirAll(folder, 0o750); err != nil {
		t.Fatalf("create %s: %v", folder, err)
	}

	writeFile(t, filepath.Join(folder, "version.txt"), name)

	return folder
}

func writeFile(t *testing.T, name, content string) {
	t.Helper()

	if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

// assertJunction fails unless link reads as a link to target and reaches
// the version.txt of target through it.
func assertJunction(t *testing.T, link, target string) {
	t.Helper()

	got, err := ReadJunction(link)
	if err != nil {
		t.Fatalf("ReadJunction(%q) error = %v", link, err)
	}

	if got != target {
		t.Errorf("ReadJunction(%q) = %q, want %q", link, got, target)
	}

	assertContent(t, filepath.Join(link, "version.txt"), filepath.Base(target))
}

func assertContent(t *testing.T, name, want string) {
	t.Helper()

	content, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", name, err)
	}

	if string(content) != want {
		t.Errorf("ReadFile(%q) = %q, want %q", name, content, want)
	}
}

// assertNotJunction fails unless err is a *NotJunctionError for link.
func assertNotJunction(t *testing.T, link string, err error) {
	t.Helper()

	got, ok := errors.AsType[*NotJunctionError](err)
	if !ok || got.Path != link {
		t.Errorf("error = %v, want a *NotJunctionError for %s", err, link)
	}
}

func modeType(t *testing.T, name string) fs.FileMode {
	t.Helper()

	info, err := os.Lstat(name)
	if err != nil {
		t.Fatalf("Lstat(%q) error = %v", name, err)
	}

	return info.Mode().Type()
}
