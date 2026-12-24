package phpini

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetDirective_GoesOnWithoutAVersionThatAProgramHolds(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	previous := interrupt(t, h, "8.5")

	// An open file makes Windows refuse to rename its folder back.
	held, err := os.Open(filepath.Join(previous, "php.exe"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = held.Close() })

	if _, err := s.SetDirective(t.Context(), DirectiveRequest{Directive: "memory_limit", Value: "1G"}); err != nil {
		t.Fatalf("SetDirective(memory_limit) with 8.5 held error = %v", err)
	}

	if text := string(readFile(t, iniPath(t, h, "8.4"))); !strings.Contains(text, "\nmemory_limit = 1G\n") {
		t.Errorf("php.ini of 8.4 = %q, want memory_limit = 1G", text)
	}

	if _, err := os.Stat(previous); err != nil {
		t.Errorf("stat %s = %v, want the held folder where it was", previous, err)
	}
}
