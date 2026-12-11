package phpexectest

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sync"
	"testing"
	"time"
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

// watchFake reads the fake PHP at exe again and again until done is closed,
// and says on ready that it has seen the file. It sends to problems the first
// thing wrong that it sees: a file that cannot be read, that is not the one
// it saw first, or that is not whole.
func watchFake(exe string, ready *sync.WaitGroup, done <-chan struct{}, problems chan<- string) {
	first, err := os.Stat(exe)

	ready.Done()

	if err != nil {
		problems <- fmt.Sprintf("the fake PHP is not in place: %v", err)

		return
	}

	// A reader that never lets go of the file would keep a build from
	// replacing it, so each one rests between two reads.
	for finished := false; !finished; {
		select {
		case <-done:
			finished = true
		case <-time.After(time.Millisecond):
		}

		data, err := os.ReadFile(exe)
		if err != nil {
			problems <- fmt.Sprintf("read the fake PHP in place: %v", err)

			return
		}

		now, err := os.Stat(exe)
		if err != nil || !os.SameFile(first, now) || int64(len(data)) != first.Size() {
			problems <- fmt.Sprintf("the fake PHP in place changed: %v, %d bytes read of %d, same file %t", err, len(data), first.Size(), err == nil && os.SameFile(first, now))

			return
		}
	}
}

func TestBuild_ABuildThatLandsLaterNeverReplacesTheFakeInPlace(t *testing.T) {
	t.Parallel()

	// An empty root, as a fresh machine has: every build finds no fake and
	// compiles. One lands first, and the others land after readers use it.
	root := t.TempDir()

	const losers, readers = 6, 4

	var entered, watching, building, reading sync.WaitGroup

	entered.Add(losers)
	watching.Add(readers)

	landed := make(chan struct{})
	done := make(chan struct{})
	problems := make(chan string, losers+readers)

	first := func(ctx context.Context, files map[string][]byte, work string) error {
		entered.Wait()

		return compile(ctx, files, work)
	}
	later := func(ctx context.Context, files map[string][]byte, work string) error {
		entered.Done()

		select {
		case <-landed:
		case <-ctx.Done():
			return ctx.Err()
		}

		return compile(ctx, files, work)
	}

	for range losers {
		building.Go(func() {
			if _, err := buildFake(t.Context(), root, later); err != nil {
				problems <- fmt.Sprintf("build the fake PHP under %s that lands later: %v", root, err)
			}
		})
	}

	exe, err := buildFake(t.Context(), root, first)
	if err != nil {
		t.Fatalf("build the fake PHP under %s that lands first: %v", root, err)
	}

	for range readers {
		reading.Go(func() { watchFake(exe, &watching, done, problems) })
	}

	watching.Wait()
	close(landed)
	building.Wait()
	close(done)
	reading.Wait()
	close(problems)

	for problem := range problems {
		t.Error(problem)
	}
}
