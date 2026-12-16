package platformtest

import (
	"os"
	"path/filepath"
	"testing"
)

func TestShortPath_SpellsTheSameFolderAnotherWay(t *testing.T) {
	t.Parallel()

	long := filepath.Join(t.TempDir(), "carpeta larga ñandú")
	if err := os.Mkdir(long, 0o700); err != nil {
		t.Fatal(err)
	}

	short := ShortPath(t, long)
	if short == long {
		t.Errorf("ShortPath(%q) = the same text, want another spelling", long)
	}

	longInfo, err := os.Stat(long)
	if err != nil {
		t.Fatal(err)
	}

	shortInfo, err := os.Stat(short)
	if err != nil || !os.SameFile(longInfo, shortInfo) {
		t.Errorf("stat of ShortPath(%q) = %q, %v, want the same folder", long, short, err)
	}
}
