package selfupdate

import (
	"errors"
	"runtime"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/selfupdate/selfupdatetest"
)

// newPhpv returns the phpv.exe that the zip of a release holds in these
// tests: a program of this machine, which the update checks before it puts
// the file in place.
func newPhpv(t *testing.T) string {
	t.Helper()

	return selfupdatetest.PhpvExe(t, runtime.GOARCH, "the new phpv")
}

func asNotARelease(err error) (*notAReleaseError, bool) {
	return errors.AsType[*notAReleaseError](err)
}

func asNoReleaseBuild(err error) (*noReleaseBuildError, bool) {
	return errors.AsType[*noReleaseBuildError](err)
}

// assertChecksumError fails unless err is a download that failed on its
// checksum.
func assertChecksumError(t *testing.T, err error) {
	t.Helper()

	if _, ok := errors.AsType[*download.ChecksumError](err); !ok {
		t.Errorf("Run() = %v, want a *download.ChecksumError", err)
	}

	if _, ok := errors.AsType[*downloadError](err); !ok {
		t.Errorf("Run() = %v, want a *downloadError", err)
	}
}

// assertDownloadError fails unless err is a download that the server
// answered with a failing status.
func assertDownloadError(t *testing.T, err error) {
	t.Helper()

	if _, ok := errors.AsType[*download.StatusError](err); !ok {
		t.Errorf("Run() = %v, want a *download.StatusError", err)
	}

	if _, ok := errors.AsType[*downloadError](err); !ok {
		t.Errorf("Run() = %v, want a *downloadError", err)
	}
}

// nameOf turns text into a subtest name made of letters, digits and
// underscores.
func nameOf(text string) string {
	var name strings.Builder

	for _, r := range text {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			name.WriteRune(r)
		default:
			name.WriteByte('_')
		}
	}

	return name.String()
}

func errAsFolderNotWritable(err error) (*folderNotWritableError, bool) {
	return errors.AsType[*folderNotWritableError](err)
}
