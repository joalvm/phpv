package download

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func sha(content string) string {
	sum := sha256.Sum256([]byte(content))

	return hex.EncodeToString(sum[:])
}

// writeFolder writes each file of content, by name, into dir.
func writeFolder(t *testing.T, dir string, content map[string]string) {
	t.Helper()

	for name, data := range content {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
}

// names returns the name of every entry of dir, files and folders.
func names(t *testing.T, dir string) []string {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read the folder %s: %v", dir, err)
	}

	var found []string
	for _, entry := range entries {
		found = append(found, entry.Name())
	}

	return found
}

// files returns the name and the content of every file in dir.
func files(t *testing.T, dir string) map[string]string {
	t.Helper()

	found := map[string]string{}

	for _, name := range names(t, dir) {
		content, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}

		found[name] = string(content)
	}

	return found
}

func TestFile_SavesABodyWhoseSumMatches(t *testing.T) {
	t.Parallel()

	const build = "the bytes of a PHP build"

	tests := []struct {
		name string
		sum  string
	}{
		{name: "lowercase_sum", sum: sha(build)},
		{name: "uppercase_sum", sum: strings.ToUpper(sha(build))},
		{name: "no_sum", sum: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server, _ := serve(t, text(t, build))

			dir := filepath.Join(t.TempDir(), "carpeta con espacios ñandú")
			if err := os.Mkdir(dir, 0o750); err != nil {
				t.Fatalf("create %s: %v", dir, err)
			}

			dest := filepath.Join(dir, "php 8.5 – año.zip")

			if err := New(fast()).File(t.Context(), server.URL, dest, tc.sum); err != nil {
				t.Fatalf("File(%s, %q) error = %v", server.URL, dest, err)
			}

			want := map[string]string{"php 8.5 – año.zip": build}
			if diff := cmp.Diff(want, files(t, dir)); diff != "" {
				t.Errorf("File(%s, %q) left (-want +got):\n%s", server.URL, dest, diff)
			}
		})
	}
}

func TestFile_WrongSumLeavesTheDestinationAsItWas(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		before map[string]string
	}{
		{name: "no_destination", before: map[string]string{}},
		{name: "older_destination", before: map[string]string{"php.zip": "the old build"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server, requests := serve(t, text(t, "a tampered build"))
			dir := t.TempDir()
			writeFolder(t, dir, tc.before)
			published := sha("the published build")

			err := New(fast()).File(t.Context(), server.URL, filepath.Join(dir, "php.zip"), published)

			sumErr, ok := errors.AsType[*ChecksumError](err)
			if !ok {
				t.Fatalf("File(%s) error = %v, want a *ChecksumError", server.URL, err)
			}

			want := ChecksumError{URL: server.URL, Expected: published, Actual: sha("a tampered build"), Size: int64(len("a tampered build"))}
			if diff := cmp.Diff(want, *sumErr); diff != "" {
				t.Errorf("File(%s) error (-want +got):\n%s", server.URL, diff)
			}

			if got := requests.Load(); got != 1 {
				t.Errorf("File(%s) sent %d requests, want 1: a mismatch is never retried", server.URL, got)
			}

			if diff := cmp.Diff(tc.before, files(t, dir)); diff != "" {
				t.Errorf("File(%s) changed the folder (-before +after):\n%s", server.URL, diff)
			}
		})
	}
}

func TestFile_BodyAlwaysCutLeavesNothing(t *testing.T) {
	t.Parallel()

	server, requests := serve(t, cut(t))
	dir := t.TempDir()
	opts := fast()
	opts.Retries = 1

	err := New(opts).File(t.Context(), server.URL, filepath.Join(dir, "php.zip"), "")
	if !errors.Is(err, io.ErrUnexpectedEOF) || requests.Load() != 2 {
		t.Fatalf("File(%s) error = %v after %d requests, want io.ErrUnexpectedEOF after 2", server.URL, err, requests.Load())
	}

	if got := files(t, dir); len(got) != 0 {
		t.Errorf("File(%s) left %v, want an empty folder", server.URL, got)
	}
}

func TestFile_LocalFailureIsNotRetried(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		prepare func(t *testing.T, dir string) string
		want    []string
	}{
		{
			name: "missing_folder",
			prepare: func(_ *testing.T, dir string) string {
				return filepath.Join(dir, "missing", "php.zip")
			},
			want: nil,
		},
		{
			name: "destination_is_a_folder",
			prepare: func(t *testing.T, dir string) string {
				t.Helper()

				dest := filepath.Join(dir, "php.zip")
				if err := os.Mkdir(dest, 0o750); err != nil {
					t.Fatalf("create %s: %v", dest, err)
				}

				return dest
			},
			want: []string{"php.zip"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server, requests := serve(t, text(t, "a build"))
			dir := t.TempDir()
			dest := tc.prepare(t, dir)

			if err := New(fast()).File(t.Context(), server.URL, dest, ""); err == nil || requests.Load() != 1 {
				t.Fatalf("File(%s, %q) error = %v after %d requests, want an error after 1", server.URL, dest, err, requests.Load())
			}

			if diff := cmp.Diff(tc.want, names(t, dir)); diff != "" {
				t.Errorf("File(%s, %q) left (-want +got):\n%s", server.URL, dest, diff)
			}
		})
	}
}

func TestFile_MissingFolderIsANotExistError(t *testing.T) {
	t.Parallel()

	server, _ := serve(t, text(t, "a build"))
	dest := filepath.Join(t.TempDir(), "missing", "php.zip")

	if err := New(fast()).File(t.Context(), server.URL, dest, ""); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("File(%s, %q) error = %v, want fs.ErrNotExist", server.URL, dest, err)
	}
}

func TestFile_AFileThatCannotTakeItsPlaceIsAReplaceErrorAndLeavesTheDestinationAsItWas(t *testing.T) {
	t.Parallel()

	server, _ := serve(t, text(t, "a build"))
	dir := t.TempDir()

	// A folder is something no file replaces, on any system.
	dest := filepath.Join(dir, "php.zip")
	if err := os.Mkdir(dest, 0o750); err != nil {
		t.Fatal(err)
	}

	err := New(fast()).File(t.Context(), server.URL, dest, "")

	replace, ok := errors.AsType[*ReplaceError](err)
	if !ok || replace.URL != server.URL || replace.Dest != dest || replace.Err == nil {
		t.Fatalf("File(%s, %q) error = %v, want a *ReplaceError of that URL and destination", server.URL, dest, err)
	}

	if diff := cmp.Diff([]string{"php.zip"}, names(t, dir)); diff != "" {
		t.Errorf("File(%s, %q) left (-want +got):\n%s", server.URL, dest, diff)
	}
}

func TestFile_AFailureBeforeTheRenameIsNoReplaceError(t *testing.T) {
	t.Parallel()

	server, _ := serve(t, text(t, "a build"))
	dest := filepath.Join(t.TempDir(), "php.zip")

	err := New(fast()).File(t.Context(), server.URL, dest, sha("another build"))
	if _, ok := errors.AsType[*ReplaceError](err); ok || err == nil {
		t.Errorf("File(%s, %q) with a wrong sum error = %v, want an error that is no *ReplaceError", server.URL, dest, err)
	}

	missing := filepath.Join(t.TempDir(), "missing", "php.zip")
	if _, ok := errors.AsType[*ReplaceError](New(fast()).File(t.Context(), server.URL, missing, "")); ok {
		t.Errorf("File(%s, %q) in a missing folder, want an error that is no *ReplaceError", server.URL, missing)
	}
}
