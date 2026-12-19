package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// pharPath returns the path of the composer.phar of m.
func (m machine) pharPath() string {
	return filepath.Join(m.root, "composer", "composer.phar")
}

// withActivePHP makes the fake PHP the PHP of version minor of m, and
// activates it, as phpv use does. It links the fake, never copies it: a
// program that is written and run at once fails with "text file busy" on
// Linux.
func withActivePHP(t *testing.T, m machine, minor string) machine {
	t.Helper()

	folder := m.version(minor)
	if err := os.MkdirAll(folder, 0o750); err != nil {
		t.Fatal(err)
	}

	fake := phpexectest.Build(t)

	if err := os.Link(fake, filepath.Join(folder, filepath.Base(fake))); err != nil {
		t.Fatalf("link the fake PHP into %s: %v", folder, err)
	}

	m.activate(t, minor)

	return m
}

// scriptOf returns lines as a script that the fake PHP runs, one
// directive for each line.
func scriptOf(lines ...string) string {
	return strings.Join(lines, "\n") + "\n"
}

// writePharOf writes content as the composer.phar of m.
func writePharOf(t *testing.T, m machine, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(m.pharPath()), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(m.pharPath(), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// versionPhar returns the lines of a composer.phar that prints what
// composer --version --no-ansi prints for version.
func versionPhar(version string) []string {
	return []string{"stdout Composer version " + version + " 2026-12-10 12:00:00", "stdout PHP version 8.5.13 (cli)"}
}

// updateMachine returns a machine with an active PHP, and the fake
// getcomposer.org of composerMachine, which lists 2.2.34 and 2.11.4, and
// a composer.phar whose lines are those given: no composer.phar when none.
func updateMachine(t *testing.T, phar ...string) (machine, *composertest.Server) {
	t.Helper()

	m, server := composerMachine(t)
	m = withActivePHP(t, m, "8.5")

	if len(phar) > 0 {
		writePharOf(t, m, scriptOf(phar...))
	}

	return m, server
}
