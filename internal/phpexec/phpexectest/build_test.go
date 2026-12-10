package phpexectest

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sync"
	"testing"
)

func TestBuild_GivesAFakePHPThatRuns(t *testing.T) {
	t.Parallel()

	exe := Build(t)

	scan := t.TempDir()
	broken := filepath.Join(scan, "broken.ini")

	if err := os.WriteFile(broken, []byte("x = )\n"), 0o600); err != nil {
		t.Fatalf("write %s: %v", broken, err)
	}

	cmd := exec.CommandContext(t.Context(), exe, "-c", filepath.Join(scan, "php.ini"), "-r", "echo 1;")
	cmd.Env = append(os.Environ(), "PHP_INI_SCAN_DIR="+scan)

	var stdout, stderr bytes.Buffer

	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	err := cmd.Run()

	want := "PHP:  syntax error, unexpected ')' in " + broken + " on line 1\n"
	if err != nil || stdout.String() != "1" || stderr.String() != want {
		t.Errorf(`%s -c php.ini -r "echo 1;" with PHP_INI_SCAN_DIR = %q, stderr %q, %v; want "1", stderr %q, no error`,
			exe, stdout.String(), stderr.String(), err, want)
	}
}

func TestBuild_BuildsIntoTheTempFolderByItsSource(t *testing.T) {
	t.Parallel()

	exe := Build(t)
	folder := filepath.Dir(exe)

	if filepath.Base(exe) != executable || filepath.Dir(folder) != filepath.Clean(os.TempDir()) {
		t.Errorf("Build(t) = %s, want %s in a folder of %s", exe, executable, os.TempDir())
	}

	if name := filepath.Base(folder); !regexp.MustCompile(`^phpv-fakephp-[0-9a-f]{64}$`).MatchString(name) {
		t.Errorf("Build(t) builds into %s, want a folder named phpv-fakephp- and the SHA-256 of the source", name)
	}
}

func TestBuild_ParallelBuildsGiveOnePath(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	paths := make([]string, 2)
	errs := make([]error, 2)

	var group sync.WaitGroup

	for i := range paths {
		group.Go(func() { paths[i], errs[i] = fakePHP(t.Context(), root) })
	}

	group.Wait()

	if errs[0] != nil || errs[1] != nil || paths[0] != paths[1] {
		t.Fatalf("two parallel builds under %s = %q, %v and %q, %v; want one path, no error", root, paths[0], errs[0], paths[1], errs[1])
	}

	if info, err := os.Stat(paths[0]); err != nil || !info.Mode().IsRegular() {
		t.Errorf("the fake PHP that both builds give: %v, %v; want a file", info, err)
	}
}

func TestBuild_ReusesItsBuild(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	first, err := fakePHP(t.Context(), root)
	if err != nil {
		t.Fatalf("build the fake PHP under %s: %v", root, err)
	}

	before, err := os.Stat(first)
	if err != nil {
		t.Fatalf("the fake PHP the first build gives: %v", err)
	}

	second, err := fakePHP(t.Context(), root)
	if err != nil {
		t.Fatalf("build the fake PHP again under %s: %v", root, err)
	}

	after, err := os.Stat(second)
	if err != nil || second != first || !os.SameFile(before, after) {
		t.Errorf("the second build under %s = %s, %v; want the first build %s, untouched", root, second, err, first)
	}
}
