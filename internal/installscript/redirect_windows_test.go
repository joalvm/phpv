package installscript

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/selfupdate/selfupdatetest"
)

// trustCertificate is what a shell runs to trust the certificate of the
// httptest servers, which PHPV_TEST_CERT holds in base64. PowerShell 7 skips
// the certificate check of Invoke-WebRequest, through its default
// parameters, so the script needs no parameter for it. Windows PowerShell 5.1
// checks the certificate in a callback that Add-Type compiles, since a
// script block cannot run in the thread that the callback runs in.
const trustCertificate = `if ($PSVersionTable.PSEdition -eq 'Core') { ` +
	`$PSDefaultParameterValues['Invoke-WebRequest:SkipCertificateCheck'] = $true } else { ` +
	`Add-Type -TypeDefinition 'using System; using System.Net.Security; public static class PhpvTestTrust { ` +
	`public static string Expected; public static RemoteCertificateValidationCallback Callback = ` +
	`(sender, cert, chain, errors) => Convert.ToBase64String(cert.GetRawCertData()) == Expected; }'; ` +
	`[PhpvTestTrust]::Expected = $env:PHPV_TEST_CERT; ` +
	`[Net.ServicePointManager]::ServerCertificateValidationCallback = [PhpvTestTrust]::Callback }; `

// trust makes the shell of the scenario trust the certificate of server,
// which every httptest TLS server shares.
func (s *scenario) trust(server *httptest.Server) {
	s.env["PHPV_TEST_CERT"] = base64.StdEncoding.EncodeToString(server.Certificate().Raw)
	s.prelude = trustCertificate
}

// page is a release page that serves files and redirects, each by its path.
type page struct {
	files     map[string][]byte
	redirects map[string]string
}

func (p page) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if target, found := p.redirects[r.URL.Path]; found {
		http.Redirect(w, r, target, http.StatusFound)

		return
	}

	data, found := p.files[r.URL.Path]
	if !found {
		http.NotFound(w, r)

		return
	}

	_, _ = w.Write(data)
}

// servePlain serves p on http until the test ends.
func servePlain(t *testing.T, p page) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(p)
	t.Cleanup(server.Close)

	return server
}

// serveSecure serves p on https until the test ends, and makes the shell of
// s trust its certificate.
func serveSecure(t *testing.T, s *scenario, p page) *httptest.Server {
	t.Helper()

	server := httptest.NewTLSServer(p)
	t.Cleanup(server.Close)
	s.trust(server)

	return server
}

// releaseFiles returns the files of the release of s that the script asks
// for, by path: checksums.txt and the zip of amd64.
func releaseFiles(s *scenario) map[string][]byte {
	return map[string][]byte{
		s.release.ChecksumsPath():  []byte(s.release.Checksums()),
		s.release.ZipPath("amd64"): s.release.Zips["amd64"],
	}
}

// leaveCase is a release page that sends a download from https to http.
type leaveCase struct {
	name string

	// build serves the pages of the case, and returns the one that
	// PHPV_RELEASES_URL names and the addresses the error must hold: the
	// one that redirects and the http one that it must refuse. The http
	// server of s never gets a request.
	build func(t *testing.T, s *scenario) (front *httptest.Server, wants []string)
}

// leaveCases returns the ways a download leaves https for http.
func leaveCases() []leaveCase {
	latest := selfupdatetest.LatestChecksumsPath

	return []leaveCase{
		{
			name: "checksums.txt redirects to http",
			build: func(t *testing.T, s *scenario) (*httptest.Server, []string) {
				t.Helper()

				front := serveSecure(t, s, page{redirects: map[string]string{latest: s.server.URL + latest}})

				return front, []string{front.URL + latest, s.server.URL + latest}
			},
		},
		{
			name: "checksums.txt redirects to https, which redirects to http",
			build: func(t *testing.T, s *scenario) (*httptest.Server, []string) {
				t.Helper()

				second := serveSecure(t, s, page{redirects: map[string]string{latest: s.server.URL + latest}})
				front := serveSecure(t, s, page{redirects: map[string]string{latest: second.URL + latest}})

				return front, []string{second.URL + latest, s.server.URL + latest}
			},
		},
		{
			name: "the zip redirects to http",
			build: func(t *testing.T, s *scenario) (*httptest.Server, []string) {
				t.Helper()

				zip := s.release.ZipPath("amd64")
				front := serveSecure(t, s, page{
					files:     releaseFiles(s),
					redirects: map[string]string{latest: s.release.ChecksumsPath(), zip: s.server.URL + zip},
				})

				return front, []string{front.URL + zip, s.server.URL + zip}
			},
		},
	}
}

func TestInstall_ADownloadThatStartsOnHTTPSNeverAsksAnAddressThatIsNotHTTPS(t *testing.T) {
	t.Parallel()

	for _, tc := range leaveCases() {
		t.Run(tc.name, func(t *testing.T) {
			eachShell(t, func(t *testing.T, sh shell) {
				t.Helper()

				s := newScenario(t, sh, zipsOf(t, "amd64"))
				s.installPhpv(t, []byte(older))
				before := s.files(t)

				front, wants := tc.build(t, s)
				s.env["PHPV_RELEASES_URL"] = front.URL

				out, _, after := s.runWithProtocols(t, "Tls, Tls11")

				assertFailed(t, out, wants...)
				assertRequests(t, s.server, nil)

				if diff := cmp.Diff(before, s.files(t)); diff != "" {
					t.Errorf("files of the phpv folder (-before +after):\n%s", diff)
				}

				if got := s.standInLog(t); got != nil {
					t.Errorf("phpv ran with %q, want it not to run", got)
				}

				if after != "Tls, Tls11" {
					t.Errorf("protocols of the shell after the script = %q, want the ones it had", after)
				}

				s.assertClean(t)
			})
		})
	}
}

// stayCase is a release page that redirects its downloads and stays where
// the rule lets it.
type stayCase struct {
	name string

	// build serves the pages of the case and returns the one that
	// PHPV_RELEASES_URL names.
	build func(t *testing.T, s *scenario) *httptest.Server
}

// stayCases returns the releases whose downloads redirect without leaving
// the rule: https to https, with a redirect to a path in the same place,
// and http to anywhere.
func stayCases() []stayCase {
	latest := selfupdatetest.LatestChecksumsPath

	return []stayCase{
		{
			name: "https to another https address",
			build: func(t *testing.T, s *scenario) *httptest.Server {
				t.Helper()

				checksums, zip := s.release.ChecksumsPath(), s.release.ZipPath("amd64")
				files := releaseFiles(s)
				second := serveSecure(t, s, page{
					files: map[string][]byte{"/blob" + checksums: files[checksums], "/blob" + zip: files[zip]},
					redirects: map[string]string{
						checksums: "/blob" + checksums,
						zip:       "/blob" + zip,
					},
				})
				front := serveSecure(t, s, page{redirects: map[string]string{
					latest: second.URL + checksums,
					zip:    second.URL + zip,
				}})

				return front
			},
		},
		{
			name: "http to another http address",
			build: func(t *testing.T, s *scenario) *httptest.Server {
				t.Helper()

				checksums, zip := s.release.ChecksumsPath(), s.release.ZipPath("amd64")
				second := servePlain(t, page{files: releaseFiles(s)})
				front := servePlain(t, page{redirects: map[string]string{
					latest: second.URL + checksums,
					zip:    second.URL + zip,
				}})

				return front
			},
		},
		{
			name: "http to https",
			build: func(t *testing.T, s *scenario) *httptest.Server {
				t.Helper()

				checksums, zip := s.release.ChecksumsPath(), s.release.ZipPath("amd64")
				second := serveSecure(t, s, page{files: releaseFiles(s)})
				front := servePlain(t, page{redirects: map[string]string{
					latest: second.URL + checksums,
					zip:    second.URL + zip,
				}})

				return front
			},
		},
	}
}

func TestInstall_ADownloadThatRedirectsWithoutLeavingTheRuleInstallsPhpv(t *testing.T) {
	t.Parallel()

	for _, tc := range stayCases() {
		t.Run(tc.name, func(t *testing.T) {
			eachShell(t, func(t *testing.T, sh shell) {
				t.Helper()

				s := newScenario(t, sh, zipsOf(t, "amd64"))

				s.env["PHPV_RELEASES_URL"] = tc.build(t, s).URL

				assertInstalled(t, s.run(t))

				want := map[string]string{"bin/phpv.exe": phpvOf(t, "amd64")}
				if diff := cmp.Diff(want, s.files(t)); diff != "" {
					t.Errorf("files of the phpv folder (-want +got):\n%s", diff)
				}

				if diff := cmp.Diff([]string{"setup"}, s.standInLog(t)); diff != "" {
					t.Errorf("what phpv ran with (-want +got):\n%s", diff)
				}
			})
		})
	}
}

// redirectChain returns the redirects of a page whose checksums.txt of the
// latest release is n redirects away, through /hop/<i> paths.
func redirectChain(checksums string, n int) map[string]string {
	hops := make(map[string]string, n)
	from := selfupdatetest.LatestChecksumsPath

	for i := 1; i < n; i++ {
		next := "/hop/" + strconv.Itoa(i)
		hops[from] = next
		from = next
	}

	hops[from] = checksums

	return hops
}

func TestInstall_ADownloadFollowsFiftyRedirectsAndNoMore(t *testing.T) {
	t.Parallel()

	tests := []struct {
		redirects int
		wants     []string
	}{
		{redirects: 50},
		{redirects: 51, wants: []string{"Could not download", "redirects"}},
	}

	for _, tc := range tests {
		t.Run(strconv.Itoa(tc.redirects)+"_redirects", func(t *testing.T) {
			eachShell(t, func(t *testing.T, sh shell) {
				t.Helper()

				s := newScenario(t, sh, zipsOf(t, "amd64"))
				front := servePlain(t, page{
					files:     releaseFiles(s),
					redirects: redirectChain(s.release.ChecksumsPath(), tc.redirects),
				})
				s.env["PHPV_RELEASES_URL"] = front.URL

				out := s.run(t)

				if tc.wants == nil {
					assertInstalled(t, out)

					return
				}

				assertFailed(t, out, tc.wants...)

				if got := s.files(t); len(got) != 0 {
					t.Errorf("files of the phpv folder = %v, want none", got)
				}
			})
		})
	}
}
