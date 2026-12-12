package installscript

import (
	"bytes"
	"os"
	"regexp"
	"testing"
)

func readScript(t *testing.T) []byte {
	t.Helper()

	data, err := os.ReadFile("install.ps1")
	if err != nil {
		t.Fatalf("read install.ps1: %v", err)
	}

	return data
}

func TestScript_IsPlainASCII(t *testing.T) {
	t.Parallel()

	// Windows PowerShell 5.1 reads a file without a BOM in the code page of
	// the machine, so a character beyond ASCII reads differently on each.
	for i, b := range readScript(t) {
		if b >= 0x80 {
			t.Fatalf("install.ps1 has the byte 0x%02x at %d, want only ASCII", b, i)
		}
	}
}

func TestScript_NeverCallsExit(t *testing.T) {
	t.Parallel()

	// irm | iex runs the script in the shell of the user: exit closes it.
	// A failure throws instead.
	exit := regexp.MustCompile(`(?im)(^|[;{(])\s*exit\b`)

	if found := exit.Find(readScript(t)); found != nil {
		t.Errorf("install.ps1 calls exit near %q, want it to throw", bytes.TrimSpace(found))
	}
}
