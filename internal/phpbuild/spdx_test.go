package phpbuild

import (
	"errors"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// archivedBuild serves one archived build whose SPDX document is doc, and
// returns the server and the build as the index finds it.
func archivedBuild(t *testing.T, doc func(file string) []byte) (*phpbuildtest.Server, phpbuildtest.Build, Build) {
	t.Helper()

	fake := phpbuildtest.Build{Version: "8.4.27", Compiler: "vs17", Archived: true, Files: map[string][]byte{"php.exe": []byte("8.4")}}
	if doc != nil {
		fake.SPDX = doc(fake.File())
	}

	server := phpbuildtest.NewServer(t, fake)

	index, err := Fetch(t.Context(), fastClient(), Sources{Downloads: server.URL})
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}

	build, err := index.Find("8.4")
	if err != nil {
		t.Fatalf("Find(8.4) error = %v", err)
	}

	return server, fake, build
}

func TestChecksum_ReadsTheSumOfThePackageNamedLikeTheZip(t *testing.T) {
	t.Parallel()

	server, fake, build := archivedBuild(t, func(file string) []byte {
		return phpbuildtest.SPDX(file, strings.Repeat("A", 64))
	})
	want := strings.Repeat("a", 64)

	got, err := Checksum(t.Context(), fastClient(), build)
	if err != nil {
		t.Fatalf("Checksum() error = %v", err)
	}

	if got.SHA256 != want {
		t.Errorf("Checksum().SHA256 = %q, want %q, the sum of %s and not of a dependency", got.SHA256, want, fake.File())
	}

	if got.URL != server.URL+fake.Path() {
		t.Errorf("Checksum().URL = %q, want it unchanged", got.URL)
	}
}

func TestChecksum_AMissingDocumentLeavesTheBuildWithoutASum(t *testing.T) {
	t.Parallel()

	_, _, build := archivedBuild(t, nil)

	got, err := Checksum(t.Context(), fastClient(), build)
	if err != nil || got != build {
		t.Errorf("Checksum() = %+v, %v; want the build unchanged and no error", got, err)
	}
}

func TestChecksum_ADocumentItCannotTrustIsAChecksumSourceError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		doc  func(file string) []byte
		fail phpbuildtest.Failure
	}{
		{name: "no package of that name", doc: func(string) []byte {
			return phpbuildtest.SPDX("php-8.4.26-nts-Win32-vs17-x64.zip", strings.Repeat("a", 64))
		}},
		{name: "a SHA-512 only", doc: func(file string) []byte {
			return []byte(`{"packages":[{"packageFileName":"` + file + `","checksums":[{"algorithm":"SHA512","checksumValue":"` + strings.Repeat("a", 128) + `"}]}]}`)
		}},
		{name: "not JSON", doc: func(string) []byte { return []byte("<html>") }},
		{name: "a server error", doc: func(file string) []byte { return phpbuildtest.SPDX(file, strings.Repeat("a", 64)) }, fail: phpbuildtest.ServerError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server, fake, build := archivedBuild(t, tc.doc)
			if tc.fail != 0 {
				server.Fail(fake.Path()+".spdx.json", tc.fail)
			}

			_, err := Checksum(t.Context(), fastClient(), build)

			sourceErr, ok := errors.AsType[*ChecksumSourceError](err)
			if want := server.URL + fake.Path() + ".spdx.json"; !ok || sourceErr.URL != want {
				t.Errorf("Checksum() error = %v, want a *ChecksumSourceError of %s", err, want)
			}
		})
	}
}

func TestChecksum_ReadsNothingForABuildThatNeedsNoDocument(t *testing.T) {
	t.Parallel()

	current := build(t, "releases/", "8.5.13", "vs17", sum8513)
	summed := build(t, "releases/archives/", "8.4.27", "vs17", sum8513)

	for _, b := range []Build{current, summed} {
		client := &fixtureClient{}

		got, err := Checksum(t.Context(), client, b)
		if err != nil || got != b || len(client.asked) != 0 {
			t.Errorf("Checksum(%s) = %+v, %v, asked for %q; want it unchanged and nothing asked", b.File, got, err, client.asked)
		}
	}
}

func TestChecksum_RefusesAReleaseWithoutALineInTheSums(t *testing.T) {
	t.Parallel()

	client := &fixtureClient{}

	got, err := Checksum(t.Context(), client, build(t, "releases/", "8.5.13", "vs17", ""))

	sourceErr, ok := errors.AsType[*ChecksumSourceError](err)
	if want := testBase + "releases/sha256sum.txt"; !ok || sourceErr.URL != want {
		t.Errorf("Checksum() = %+v, %v; want a *ChecksumSourceError of %s", got, err, want)
	}

	if len(client.asked) != 0 {
		t.Errorf("Checksum() asked for %q, want nothing: a release has no SPDX document to fall back to", client.asked)
	}
}

func FuzzSPDXSum(f *testing.F) {
	const file = "php-8.4.27-nts-Win32-vs17-x64.zip"

	f.Add(string(phpbuildtest.SPDX(file, strings.Repeat("a", 64))), file)
	f.Add(string(phpbuildtest.SPDX(file, strings.Repeat("A", 64))), file)
	f.Add(string(phpbuildtest.SPDX(file, strings.Repeat("a", 63))), file)
	f.Add(string(phpbuildtest.SPDX("php-8.4.26-nts-Win32-vs17-x64.zip", strings.Repeat("a", 64))), file)
	f.Add(`{"packages":[{"packageFileName":"`+file+`","checksums":[{"algorithm":"SHA512","checksumValue":"`+strings.Repeat("a", 128)+`"}]}]}`, file)
	f.Add(`{"packages":[{"packageFileName":"`+file+`"}]}`, file)
	f.Add(`{"packages":null}`, file)
	f.Add("<html>", file)

	f.Fuzz(func(t *testing.T, text, file string) {
		sum, err := spdxSum(text, file)
		if err != nil {
			return
		}

		if len(sum) != 64 || !sha256Pattern.MatchString(sum) || sum != strings.ToLower(sum) {
			t.Errorf("spdxSum() = %q, want 64 hexadecimal characters in lowercase", sum)
		}
	})
}
