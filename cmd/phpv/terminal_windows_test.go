package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// The keys of a terminal that the tests type.
const (
	arrowDown = "\x1b[B"
	ctrlS     = "\x13"
)

// inProject returns phpv with args, to run in a project that asks for gd and
// intl, and its phpv folder, whose active PHP 8.5 has both and turns neither
// on. It reaches no network: its proxy is closed.
func inProject(t *testing.T, args ...string) (phpv *exec.Cmd, root string) {
	t.Helper()

	dir := t.TempDir()
	bin := filepath.Join(dir, "phpv.exe")

	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	root = filepath.Join(dir, "phpv home")
	version := filepath.Join(root, "versions", "8.5")
	project := filepath.Join(dir, "shop-api")

	if err := os.MkdirAll(filepath.Join(version, "ext"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.Link(phpexectest.Build(t), filepath.Join(version, "php.exe")); err != nil {
		t.Fatalf("link the fake PHP: %v", err)
	}

	for _, name := range []string{"gd", "intl"} {
		platformtest.WritePE(t, filepath.Join(version, "ext", "php_"+name+".dll"), platformtest.PE{Exports: []string{"get_module"}})
	}

	writeFile(t, filepath.Join(version, "php.ini-development"), "[PHP]\n")
	writeFile(t, filepath.Join(project, "composer.json"), `{"name": "acme/shop-api", "require": {"php": "^8.5", "ext-gd": "*", "ext-intl": "*"}}`)

	if err := platform.SetJunction(filepath.Join(root, "current"), version); err != nil {
		t.Fatalf("make 8.5 the active version: %v", err)
	}

	phpv = exec.CommandContext(t.Context(), bin, args...)
	phpv.Dir = project
	phpv.Env = append(os.Environ(), "PHPV_HOME="+root, "PHPV_LANG=en", "HTTPS_PROXY=http://127.0.0.1:1", "NO_PROXY=")

	return phpv, root
}

// writeFile writes text at path, with the folders that it needs.
func writeFile(t *testing.T, path, text string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestMain_SyncTurnsOnInARealTerminalWhatTheUserMarks(t *testing.T) {
	t.Parallel()

	phpv, root := inProject(t, "sync")
	terminal := platformtest.StartInConsole(t, phpv, 100, 24)

	// Both extensions are marked. The user takes the mark off intl, with the
	// window narrower than when it opened.
	terminal.WaitFor("acme/shop-api")
	terminal.WaitFor("intl")
	terminal.Resize(60, 24)
	terminal.WaitFor("intl")
	terminal.Type(arrowDown + " ")
	terminal.WaitFor("□")
	terminal.Type(ctrlS)
	terminal.WaitFor("DONE")

	// The window reads its lists again after a save, and q asks while it does:
	// y answers that, and does nothing once q alone was enough.
	terminal.Type("qy")
	terminal.WaitFor("INFO")

	if code := terminal.ExitCode(); code != 0 {
		t.Errorf("phpv sync in a terminal = exit %d, want 0, after it wrote:\n%q", code, terminal.Written())
	}

	layer, err := os.ReadFile(filepath.Join(root, "config", "8.5.toml"))
	if err != nil || !strings.Contains(string(layer), "gd = true") || strings.Contains(string(layer), "intl = true") {
		t.Errorf("the layer of 8.5 after phpv sync holds %q, %v, want gd on and intl not", layer, err)
	}
}
