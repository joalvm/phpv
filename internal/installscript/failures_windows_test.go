package installscript

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/selfupdate/selfupdatetest"
)

// failureCase is a way the install fails, where the script must stop before
// it writes anything under the phpv folder.
type failureCase struct {
	name string

	// archs are the architectures the release has a zip for. A bare
	// release has zips without a phpv.exe.
	archs   []string
	bare    bool
	prepare func(s *scenario)
	wants   []string
}

// failureCases returns the ways the install fails before it writes.
func failureCases() []failureCase {
	return []failureCase{
		{
			name:  "the zip does not match its checksum",
			archs: []string{"amd64"},
			wants: []string{"phpv_0.1.1_windows_amd64.zip does not match its SHA-256 checksum"},
			prepare: func(s *scenario) {
				s.server.Fail(s.release.ZipPath("amd64"), selfupdatetest.WrongChecksum)
			},
		},
		{
			name:  "the release has no zip for the machine",
			archs: []string{"arm64"},
			wants: []string{"no zip for amd64"},
		},
		{
			name:  "checksums.txt lists no zip",
			archs: []string{"amd64"},
			wants: []string{"no zip for amd64"},
			prepare: func(s *scenario) {
				s.server.Serve(s.release.ChecksumsPath(), "no checksums here\n")
			},
		},
		{
			name:  "a checksum that is too short",
			archs: []string{"amd64"},
			wants: []string{"no zip for amd64"},
			prepare: func(s *scenario) {
				s.server.Serve(s.release.ChecksumsPath(), "abc123  "+s.release.ZipName("amd64")+"\n")
			},
		},
		{
			name:  "checksums.txt does not download",
			archs: []string{"amd64"},
			wants: []string{"Could not download", selfupdatetest.LatestChecksumsPath, "500"},
			prepare: func(s *scenario) {
				s.server.Fail(selfupdatetest.LatestChecksumsPath, selfupdatetest.ServerError)
			},
		},
		{
			name:  "the zip does not download",
			archs: []string{"amd64"},
			wants: []string{"Could not download", "phpv_0.1.1_windows_amd64.zip", "500"},
			prepare: func(s *scenario) {
				s.server.Fail(s.release.ZipPath("amd64"), selfupdatetest.ServerError)
			},
		},
		{
			name:  "the zip holds no phpv.exe",
			archs: []string{"amd64"},
			bare:  true,
			wants: []string{"phpv_0.1.1_windows_amd64.zip holds no phpv.exe"},
		},
		{
			name:  "a 32-bit machine",
			archs: []string{"amd64"},
			wants: []string{"64-bit Windows", "'x86'"},
			prepare: func(s *scenario) {
				s.env["PROCESSOR_ARCHITECTURE"] = "x86"
			},
		},
	}
}

// check runs the script in sh with the failure and fails the test unless the
// script stops with an error that holds wants, and leaves the phpv folder,
// the temporary folder and phpv as they were.
func (c failureCase) check(t *testing.T, sh shell) {
	t.Helper()

	zips := zipsOf(t, c.archs...)
	if c.bare {
		zips["amd64"] = selfupdatetest.Zip(t, map[string]string{"LICENSE": "the license"})
	}

	s := newScenario(t, sh, zips)
	s.installPhpv(t, []byte("the older phpv"))

	before := s.files(t)

	if c.prepare != nil {
		c.prepare(s)
	}

	assertFailed(t, s.run(t), c.wants...)

	if diff := cmp.Diff(before, s.files(t)); diff != "" {
		t.Errorf("files of the phpv folder (-before +after):\n%s", diff)
	}

	if got := s.standInLog(t); got != nil {
		t.Errorf("phpv ran with %q, want it not to run", got)
	}

	s.assertClean(t)
}

func TestInstall_AFailureStopsBeforeItWritesUnderThePhpvFolder(t *testing.T) {
	t.Parallel()

	for _, tc := range failureCases() {
		t.Run(tc.name, func(t *testing.T) {
			eachShell(t, func(t *testing.T, sh shell) {
				t.Helper()

				tc.check(t, sh)
			})
		})
	}
}
