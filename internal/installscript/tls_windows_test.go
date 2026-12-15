package installscript

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/selfupdate/selfupdatetest"
)

// tlsProtocols is what a shell runs before the script: it sets the
// protocols the shell allows to the value of PHPV_TEST_TLS, and it records
// the protocols in force at each download, since the fake release speaks
// plain HTTP and cannot tell them. The function takes every parameter the
// script gives Invoke-WebRequest and passes them on as they came.
const tlsProtocols = `[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]$env:PHPV_TEST_TLS; ` +
	`$global:Tls = @(); ` +
	`function Invoke-WebRequest { [CmdletBinding()] param([switch]$UseBasicParsing, $Uri, $OutFile, [switch]$PassThru, ` +
	`$MaximumRedirection, [switch]$SkipHttpErrorCheck, [switch]$AllowInsecureRedirect); ` +
	`$global:Tls += [string][Net.ServicePointManager]::SecurityProtocol; ` +
	`Microsoft.PowerShell.Utility\Invoke-WebRequest @PSBoundParameters }; `

// tlsLines are the lines that tell the protocols at each download and the
// protocols the shell has once the script ends.
const tlsLines = `'TLS-DOWNLOADS=' + ($global:Tls -join '|'); ` +
	`'TLS-AFTER=' + [string][Net.ServicePointManager]::SecurityProtocol; `

// runWithProtocols runs the script in a shell that allows protocols, and
// returns the output, the protocols at each download and the protocols
// after the script.
func (s *scenario) runWithProtocols(t *testing.T, protocols string) (output string, downloads []string, after string) {
	t.Helper()

	s.env["PHPV_TEST_TLS"] = protocols

	output, _ = s.command(t, tlsProtocols+wrapperBody+tlsLines+`exit 0`)

	for line := range strings.SplitSeq(output, "\n") {
		line = strings.TrimSpace(line)

		if list, found := strings.CutPrefix(line, "TLS-DOWNLOADS="); found {
			downloads = strings.Split(list, "|")
		}

		if value, found := strings.CutPrefix(line, "TLS-AFTER="); found {
			after = value
		}
	}

	return output, downloads, after
}

// tlsCase is a shell that allows start, and what the downloads of the script
// must see.
type tlsCase struct {
	name   string
	start  string
	during string

	// fail makes the script fail after its downloads.
	fail bool
}

// tlsCases returns the shells that the script must treat well.
func tlsCases() []tlsCase {
	return []tlsCase{
		// SystemDefault lets the system choose, TLS 1.2 and later among
		// them: adding TLS 1.2 to it would pin the shell to TLS 1.2 alone.
		{name: "a shell on the system default", start: "SystemDefault", during: "SystemDefault"},
		{name: "a shell on the old protocols", start: "Tls, Tls11", during: "Tls, Tls11, Tls12"},
		{name: "a shell on TLS 1.2 already", start: "Tls12", during: "Tls12"},
		{name: "a script that fails", start: "Tls, Tls11", during: "Tls, Tls11, Tls12", fail: true},
	}
}

// check runs the script in sh and fails the test unless every download saw
// during, and the shell has start again once the script ends.
func (c tlsCase) check(t *testing.T, sh shell) {
	t.Helper()

	s := newScenario(t, sh, zipsOf(t, "amd64"))
	if c.fail {
		s.server.Fail(s.release.ZipPath("amd64"), selfupdatetest.WrongChecksum)
	}

	_, downloads, after := s.runWithProtocols(t, c.start)

	if len(downloads) == 0 {
		t.Fatal("the script made no download, so nothing shows its protocols")
	}

	for _, got := range downloads {
		if got != c.during {
			t.Errorf("protocols of a download = %q, want %q", got, c.during)
		}
	}

	if diff := cmp.Diff(c.start, after); diff != "" {
		t.Errorf("protocols of the shell after the script (-want +got):\n%s", diff)
	}
}

func TestInstall_AddsTLS12ToTheProtocolsTheShellAllowsAndGivesThemBack(t *testing.T) {
	t.Parallel()

	for _, tc := range tlsCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			eachShell(t, func(t *testing.T, sh shell) {
				t.Helper()

				tc.check(t, sh)
			})
		})
	}
}
