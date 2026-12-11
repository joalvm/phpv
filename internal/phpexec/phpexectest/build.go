// Package phpexectest builds the fake PHP that phpv's tests run in place
// of php.exe.
package phpexectest

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeSource holds the Go files of the fake PHP, its tests included.
//
//go:embed fakephp/*.go
var fakeSource embed.FS

// Build returns the path of the fake PHP of package fakephp: php.exe on
// Windows and php elsewhere. It builds the fake once for each version of
// its source, into a folder of the system temp folder named after the
// SHA-256 of that source, which later calls and other test binaries
// reuse.
func Build(tb testing.TB) string {
	tb.Helper()

	exe, err := fakePHP(tb.Context(), os.TempDir())
	if err != nil {
		tb.Fatalf("build the fake PHP: %v", err)
	}

	return exe
}

// fakePHP returns the path of the fake PHP under root, and builds it there
// first when no build of its source is there yet. It builds in a temp
// folder of its own and puts the result in place with a hard link, which
// fails when the name is taken: the first whole build that lands is the
// one every process uses, and a fake in place is never replaced. No test
// runs half a build, and none reads a file that a later build replaces,
// which Windows refuses to do while a process reads it.
func fakePHP(ctx context.Context, root string) (string, error) {
	return buildFake(ctx, root, compile)
}

// compiler builds the fake PHP from files into the folder work.
type compiler func(ctx context.Context, files map[string][]byte, work string) error

// buildFake is fakePHP with the compiler that builds the fake, so a test
// decides when a build ends.
func buildFake(ctx context.Context, root string, build compiler) (string, error) {
	files, err := sources()
	if err != nil {
		return "", err
	}

	dir := filepath.Join(root, "phpv-fakephp-"+digest(files))
	exe := filepath.Join(dir, executable)

	if _, err := os.Stat(exe); err == nil {
		return exe, nil
	}

	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", fmt.Errorf("create the folder of the fake PHP: %w", err)
	}

	work, err := os.MkdirTemp(dir, "build-")
	if err != nil {
		return "", fmt.Errorf("create a folder to build the fake PHP in: %w", err)
	}

	defer func() { _ = os.RemoveAll(work) }()

	if err := build(ctx, files, work); err != nil {
		return "", err
	}

	// A build that lost the race finds the name taken. The fake there
	// comes from the same source, so it serves as well as this build.
	if err := os.Link(filepath.Join(work, executable), exe); err != nil {
		if _, statErr := os.Stat(exe); statErr != nil {
			return "", fmt.Errorf("put the fake PHP in place with a hard link: %w", err)
		}
	}

	return exe, nil
}

// sources returns the Go files of the fake PHP by name, without their
// tests.
func sources() (map[string][]byte, error) {
	entries, err := fakeSource.ReadDir("fakephp")
	if err != nil {
		return nil, fmt.Errorf("read the source of the fake PHP: %w", err)
	}

	files := map[string][]byte{}

	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}

		data, err := fakeSource.ReadFile("fakephp/" + entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read the source of the fake PHP: %w", err)
		}

		files[entry.Name()] = data
	}

	return files, nil
}

// digest returns the SHA-256 of files, their names and their contents, in
// hex.
func digest(files map[string][]byte) string {
	hash := sha256.New()

	for _, name := range slices.Sorted(maps.Keys(files)) {
		hash.Write([]byte(name + "\x00"))
		hash.Write(files[name])
		hash.Write([]byte{0})
	}

	return hex.EncodeToString(hash.Sum(nil))
}

// compile writes files into work and builds them there into the fake PHP.
// The fake imports only the standard library, so its files build outside
// any module, and without cgo, which the race detector turns on.
func compile(ctx context.Context, files map[string][]byte, work string) error {
	names := slices.Sorted(maps.Keys(files))

	for _, name := range names {
		if err := os.WriteFile(filepath.Join(work, name), files[name], 0o600); err != nil {
			return fmt.Errorf("write the source of the fake PHP: %w", err)
		}
	}

	cmd := exec.CommandContext(ctx, "go", append([]string{"build", "-o", executable}, names...)...)
	cmd.Dir = work
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")

	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("build the fake PHP: %w\n%s", err, output)
	}

	return nil
}
