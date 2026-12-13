# Plan 15: Download fallbacks

## Header

**Goal.** Today `phpv install` and `phpv update` read the release index, and every build, from `downloads.php.net` only, and the VC++ installer from `aka.ms/vc14` only. One outage of either stops them. When this part is done, the index falls back to `www.php.net/backend/win-releases.json`, a build downloads from the next source of a fixed list, and the VC++ installer from the next of Microsoft's links. A build from the third-party mirror is accepted only with an official SHA-256. A build of `archives/` gets the SHA-256 of its SPDX document, so it is checked like a current one.

**Architecture.**

- `internal/download` tries a list of URLs for one file, in order, and says which URL served it. It refuses a redirect from `https` to `http` on every request.
- `internal/phpbuild` owns the sources of the builds: the official base, `win-releases.json`, and the mirrors. It reads the index from `win-releases.json` when the listings fail. It gives each build its ordered list of URLs, and fills the SHA-256 of an archived build from its SPDX document.
- `internal/versions` downloads a build through that list, announces each source, and reports the one that served it. It downloads the VC++ installer through its list of links.
- `internal/app` hands the sources to `versions`, so tests point every one of them at a fake server.

**Technologies.** Go 1.27.5 · the standard `net/http`, `encoding/json` and `errors` · `net/http/httptest` in tests.

**Specification.** Read before the first task:

- `AGENTS.md`, and the skills `go-architecture`, `go-code-style`, `go-testing`, `git-workflow` and `plan-execution`.
- `docs/specs/core-and-config.md`: [D15](../specs/core-and-config.md#d15-fallback-sources-for-downloads-with-official-checksums), [The release index](../specs/core-and-config.md#the-release-index) step 7, [Checksums](../specs/core-and-config.md#checksums), [Download sources](../specs/core-and-config.md#download-sources), and [The VC++ runtime](../specs/core-and-config.md#the-vc-runtime) step 6.
- `docs/research/download-sources.md`, sections 1, 3 and 4: the formats of `win-releases.json` and of the SPDX documents, and what each link serves.

**Global constraints.**

- Prerequisite: part 14 is `done`.
- One branch for the whole plan, `feat/download-fallbacks`, from a fresh `origin/main`; one commit per task; push and open the pull request after the last task (`git-workflow`).
- No test reaches the network: every source, the mirrors and Microsoft's links included, is a fake server of `phpbuildtest` or `httptest`. The real end-to-end test of `e2e-real.yml` stays as it is.
- No new package, no new dependency and no new import edge: `phpbuild` imports no package of phpv, as today.
- Every text a user reads has its key in `internal/i18n/locales/en` and `es`.

## Libraries before code

| Piece | Candidate | Version · license | Decision | Reason |
|---|---|---|---|---|
| HTTP, redirects | `net/http`, `http.Client.CheckRedirect` | standard library | In | Already the only HTTP client of phpv, in `download`. |
| `win-releases.json` and SPDX | `encoding/json` | standard library | In | Two small documents; only the fields this plan names are read. |
| An SPDX library | `github.com/spdx/tools-golang` | — | Out | phpv reads one package and one checksum of a document; a library for the whole SPDX model is far larger than the need. |
| Many errors in one | `errors.Join`, `Unwrap() []error` | standard library | In | `SourcesError` lets `errors.As` find a `ChecksumError` of any source. |

## Pieces

| Piece | Package · file | Responsibility |
|---|---|---|
| Sources of one file | `internal/download/sources.go` | `(*Client).FileFrom`: tries each URL in order and returns the one that served the file. |
| Download errors | `internal/download/errors.go` | `SourcesError` and `SourceFailure`; `StatusError.NotFound`; `ErrInsecureRedirect`. |
| Redirect rule | `internal/download/client.go` | `New` sets a `CheckRedirect` that refuses `https` to `http`. |
| Sources of the builds | `internal/phpbuild/sources.go` | `Sources`, `Mirror`, `DefaultSources`, `ReleasesJSONURL`, and `Build.SourceURLs`. |
| Fallback index | `internal/phpbuild/releases_json.go` | Reads `win-releases.json` into an `Index`. |
| Archived checksum | `internal/phpbuild/spdx.go` | `ArchivedChecksum`: the SHA-256 of an archived build from its SPDX document. |
| Test doubles | `internal/phpbuild/phpbuildtest/server.go` | Serves `win-releases.json`, SPDX documents and a mirror, and makes a path fail. |
| Build download | `internal/versions/install.go` | Downloads through `SourceURLs`, after `ArchivedChecksum`. |
| VC++ links | `internal/versions/vc_runtime.go` | The ordered links for the runtime a build needs. |
| Wiring | `internal/app/app.go` | `Deps` carries the sources; `cmd/phpv` leaves them empty for production. |

### [x] Task 1: One file from many sources

- **Goal:** a caller downloads one file from the first URL of a list that serves it whole and with its SHA-256, and learns which URL that was.
- **Delivery:**
  - `internal/download/sources.go`: `func (c *Client) FileFrom(ctx context.Context, urls []string, dest, sha256 string, trying func(url string, failed error) error) (string, error)`.
    - For each URL in order, it calls `trying` with that URL and the error of the URL before it (`nil` for the first), and stops with the error `trying` returns. Then it downloads as `File` does, with that URL's own retries.
    - It returns the URL that served the file. `dest` changes only on success, as with `File`.
    - It moves to the next URL after any error of that URL: a network error, a timeout, a `StatusError` of any code, a `ChecksumError`, or `ErrInsecureRedirect`. The temporary file of a failed URL is removed, as `File` removes it.
    - It stops at once, without the next URL, on a canceled or expired `ctx` (it returns the error of the context) and on a `*ReplaceError` (the file is whole; `dest` is the problem, not the source).
    - With every URL failed, it returns a `*SourcesError` with one `SourceFailure{URL, Err}` per URL, in order. An empty `urls` is an error that names the empty list.
  - `internal/download/errors.go`:
    - `type SourceFailure struct { URL string; Err error }` and `type SourcesError struct { Failures []SourceFailure }`. `Error()` names the last URL and its error. `Unwrap() []error` returns the error of every failure, so `errors.As` finds a `*ChecksumError` or a `*StatusError` of any of them.
    - `func (e *StatusError) NotFound() bool`: true for 404 only.
    - `var ErrInsecureRedirect`: a redirect from an `https` URL to an `http` one.
  - `internal/download/client.go`: `New` sets `CheckRedirect` on its `http.Client`. A redirect whose request is `http` while the first request of the chain was `https` returns `ErrInsecureRedirect`; it is not retried. Go's own limit of ten redirects stays.
- **Tests:**
  - The first URL answers 503 for every retry and the second serves the file: `FileFrom` returns the second URL, `dest` holds the file, and `trying` was called twice, the second time with a `*StatusError` of 503.
  - The first URL serves other bytes: the second serves the file, and the bad bytes never reach `dest`.
  - Every URL fails: `*SourcesError` with each URL and its error in order; `errors.As` finds the `*ChecksumError` of the second of three; `dest` is as it was.
  - `trying` returns an error at the second URL: `FileFrom` returns it and never requests the second URL.
  - A context canceled during the first URL: no request reaches the second.
  - A `ReplaceError` at the first URL: the second is never requested.
  - An `https` server that redirects to an `http` one: `ErrInsecureRedirect`, with no request reaching the `http` server; an `https` to `https` redirect still serves.
  - `NotFound` is true for 404 and false for 403, 410 and 500.
- **Do not:** which URLs a build has (Task 2); the texts that announce a source (Task 4).
- **Close:** the touched checks of `./internal/download/...`.
- **Check:**

```check
file internal/download/sources.go
tested internal/download/sources.go
contains internal/download/sources.go "func (c *Client) FileFrom("
contains internal/download/errors.go "type SourcesError struct"
contains internal/download/errors.go "func (e *StatusError) NotFound() bool"
contains internal/download/errors.go "ErrInsecureRedirect"
contains internal/download/client.go "CheckRedirect"
```

### [ ] Task 2: The sources of a build, and the index from www.php.net

- **Goal:** every build knows its ordered list of URLs, with the mirrors only when its SHA-256 is known, and the index still reads when the listings of `downloads.php.net` do not.
- **Delivery:**
  - `internal/phpbuild/sources.go`:
    - `const ReleasesJSONURL = "https://www.php.net/backend/win-releases.json"`.
    - `type Mirror struct { BaseURL string; PerMinor bool }`. A mirror's URL for a build is `BaseURL` joined with `php<major>.<minor>/<zip>` when `PerMinor`, and with `<zip>` otherwise.
    - `type Sources struct { Downloads string; ReleasesJSON string; Mirrors []Mirror }`, and `func DefaultSources() Sources`, which returns `DownloadsURL`, `ReleasesJSONURL`, and two mirrors in this order: `https://github.com/shivammathur/php-builder-windows/releases/download/` with `PerMinor`, and `https://dl.cloudsmith.io/public/shivammathur/php-builder-windows/raw/files/` without.
    - `Build` gains `ArchiveURL string`: the URL of the same zip under `releases/archives/`, set by the index for a build it found in `releases/`, and empty for a build found in `archives/`.
    - `func (b Build) SourceURLs(mirrors []Mirror) []string`: `URL`; then `ArchiveURL` when it is not empty; then the URL of each mirror, in order, only when `SHA256` is not empty. These are the steps of [Download sources](../specs/core-and-config.md#download-sources).
  - `internal/phpbuild/fetch.go`: `Fetch(ctx, client, src Sources)` replaces `Fetch(ctx, client, baseURL)`. It reads the listings and `sha256sum.txt` from `src.Downloads` as today. When any of the three cannot be read, it reads `src.ReleasesJSON` instead, as [The release index](../specs/core-and-config.md#the-release-index) step 7 says, and builds each `URL` and `ArchiveURL` from `src.Downloads`, as the listings would. When that read fails too, the error wraps the error of `src.Downloads` and that of `src.ReleasesJSON`. A `sha256sum.txt` that is read but cannot be parsed stops the index and does not fall back: a change of format never turns the check off.
  - `internal/phpbuild/releases_json.go`: reads the document. Each top-level key is a minor version; each of its keys `nts-<compiler>-x64` holds `zip.path` and `zip.sha256`. `zip.path` must match the build pattern of `index.go` and name that minor version, and `zip.sha256` must be 64 hexadecimal digits; any other value of those fields stops the index with an error that names the minor version. Keys of other builds, like `ts-vs17-x64` or `nts-vs17-x86`, are skipped. Of two NTS x64 builds of one minor version, the higher compiler wins, as step 4 says.
  - `internal/phpbuild/phpbuildtest/server.go`: the fake also serves `win-releases.json` for its builds, at a URL it gives, and can make any of its paths answer a status the test chooses. A second fake serves one mirror, in both URL forms. The executor names these helpers.
  - Every caller of `Fetch` and of `Build.URL` moves to the new contract; `versions.Options.DownloadsURL` becomes `versions.Options.Sources`, whose zero value means `phpbuild.DefaultSources()`.
- **Tests:**
  - `SourceURLs`: a `releases/` build with a sum gives four URLs in the spec's order; an `archives/` build without a sum gives one URL; a build with a sum and no mirrors gives its official URLs only.
  - `Fetch` with `releases/` answering 503 reads `win-releases.json`: the index holds each minor version of the document with its sum, `URL` under `releases/` of `src.Downloads`, and the same `Find` results as the listings give for those minor versions.
  - `Fetch` with a `sha256sum.txt` that holds a line it cannot read stops, and never requests `win-releases.json`.
  - `win-releases.json` with a `zip.path` of another minor version, a `sha256` of 63 digits, or no NTS x64 key for a minor version: the first two stop the index naming the minor version; the third leaves that minor version out.
  - Both sources down: the error names both.
- **Do not:** the SPDX document (Task 3); downloading a build (Task 4).
- **Close:** the touched checks of `./internal/phpbuild/...` and `./internal/versions/...`.
- **Check:**

```check
file internal/phpbuild/sources.go
tested internal/phpbuild/sources.go
file internal/phpbuild/releases_json.go
tested internal/phpbuild/releases_json.go
contains internal/phpbuild/sources.go "https://www.php.net/backend/win-releases.json"
contains internal/phpbuild/sources.go "func (b Build) SourceURLs("
contains internal/phpbuild/sources.go "shivammathur/php-builder-windows"
matches internal/phpbuild/fetch.go /func Fetch\(ctx context\.Context, client texter, src Sources\)/
```

### [ ] Task 3: The checksum of an archived build

- **Goal:** a build of `archives/` without a line in `sha256sum.txt` gets the SHA-256 of its SPDX document, when it has one, before its download.
- **Delivery:**
  - `internal/phpbuild/spdx.go`: `func ArchivedChecksum(ctx context.Context, client texter, b Build) (Build, error)`.
    - It returns `b` unchanged, with no request, when `b.SHA256` is not empty or `b.ArchiveURL` is not empty (the build came from `releases/`).
    - Otherwise it reads `b.URL + ".spdx.json"`. It sets `SHA256` from the package whose `packageFileName` equals `b.File`, and its `checksums` entry whose `algorithm` is `SHA256`, lowercased.
    - A 404 returns `b` unchanged: the build has no document. `phpbuild` tells a 404 by an error in the chain whose method `NotFound() bool` returns true, as `download.StatusError` has since Task 1, through an interface of its own, so it imports no package of phpv.
    - Any other read error, a document that is not JSON, no package of that name, or a value that is not 64 hexadecimal digits, is a `*ChecksumSourceError{URL}` that wraps the cause. The download never starts after it.
  - `internal/phpbuild/phpbuildtest/server.go`: the fake serves an SPDX document for an archived build that the test marks, with the package and checksum the test gives.
- **Tests:**
  - An archived build with a document: the sum is the one of the package named like the zip, not of a dependency listed before it.
  - An archived build answering 404: unchanged, no error.
  - A document with no package of that name; one whose checksum is `SHA512` only; one that is not JSON; a 500 after its retries: each a `*ChecksumSourceError` naming the URL.
  - A build from `releases/`, and an archived build that already has a sum: no request reaches the server.
- **Do not:** using the sum in a download (Task 4).
- **Close:** the touched checks of `./internal/phpbuild/...`.
- **Check:**

```check
file internal/phpbuild/spdx.go
tested internal/phpbuild/spdx.go
contains internal/phpbuild/spdx.go "func ArchivedChecksum("
contains internal/phpbuild/spdx.go "ChecksumSourceError"
contains internal/phpbuild/spdx.go "packageFileName"
```

### [ ] Task 4: Install and update through the sources

- **Goal:** `phpv install` and `phpv update` survive the outage of `downloads.php.net`, say which source they use, and report the one that served each build.
- **Delivery:**
  - `internal/versions/install.go`: before staging a build, call `phpbuild.ArchivedChecksum`; then download with `download.FileFrom` over `build.SourceURLs(mirrors)`, where `mirrors` comes from `Options.Sources`.
    - The `trying` callback announces each URL with the existing `versions.install_download` text. Before every URL but the first, it first prints the new text `versions.download_next`, which names the URL that failed and says that phpv tries the next source.
    - In `--json`, the install result and each version of the update result gain `"source"`: the URL that served the build. A version that downloaded nothing, as one that is up to date, has `"source": ""`.
  - `internal/versions/commands.go`: the error table maps `*phpbuild.ChecksumSourceError` to the new code `checksum_source`, exit code 1: the message names the URL of the SPDX document, and the hint says that phpv cannot check that build and to try again later. `*download.SourcesError` maps to the existing `download_failed` code, whose message names the last URL; its hint, new key `download_failed_sources_hint`, lists every URL tried. A `*ChecksumError` found inside a `*SourcesError` still maps to `checksum_mismatch` only when every source gave a mismatch; otherwise to `download_failed`.
  - `internal/i18n/locales/en/versions.toml` and `es/versions.toml`: `download_next`, `checksum_source`, `checksum_source_hint` and `download_failed_sources_hint`.
  - `internal/app/app.go`: `Deps.DownloadsURL` becomes `Deps.Sources phpbuild.Sources`; zero means `phpbuild.DefaultSources()`. `cmd/phpv` sets nothing. The tests of `app` set all three sources to fakes.
- **Tests:**
  - `phpv install 8.5` with `downloads.php.net` answering 503 everywhere: the index comes from the fake `win-releases.json`, the build from the fake mirror, `--json` gives the mirror's URL in `source`, and the text output shows `download_next` before the mirror's URL.
  - The mirror serves other bytes, and every other source fails: exit code 1 with `download_failed`, and the hint lists the four URLs; nothing is left in `versions`.
  - An archived build without a sum and its official URL down: the mirror is never requested, and the error is `download_failed`.
  - An archived build whose SPDX document has no package of its name: `checksum_source`, and no zip is requested.
  - `phpv update` of two versions, the first served by its official URL and the second by the mirror: each version's `source` names its own URL.
- **Do not:** the VC++ installer (Task 5); `phpv doctor`, whose link stays `aka.ms/vc14`.
- **Close:** the full checks of `AGENTS.md`.
- **Check:**

```check
contains internal/versions/install.go "ArchivedChecksum"
contains internal/versions/install.go "FileFrom"
contains internal/i18n/locales/en/versions.toml "download_next"
contains internal/i18n/locales/es/versions.toml "download_next"
contains internal/i18n/locales/en/versions.toml "checksum_source_hint"
contains internal/versions/commands.go "checksum_source"
contains internal/app/app.go "Sources phpbuild.Sources"
absent internal/app/app.go "DownloadsURL string"
```

### [ ] Task 5: The VC++ installer from Microsoft's links

- **Goal:** the offer of the VC++ runtime downloads the installer from the next of Microsoft's links when one fails.
- **Delivery:**
  - `internal/versions/vc_runtime.go`: the constants `VCRedistURL` (stays `aka.ms/vc14`, the link `phpv doctor` gives), `vcRedistVS18URL = "https://aka.ms/vs/18/release/vc_redist.x64.exe"` and `vcRedistVS17URL = "https://aka.ms/vs/17/release/vc_redist.x64.exe"`.
    - `func vcRedistURLs(needed platform.LinkerVersion) []string`: `VCRedistURL`, `vcRedistVS18URL`, and `vcRedistVS17URL` only when `needed` is 14.40 or less, as The VC++ runtime step 6 says.
    - `runVCInstaller` downloads with `FileFrom` over those links, announcing each with the existing download text and `download_next` before the next. The signature check and the run stay as they are; any failure of every link is the outcome `failed`, as today.
  - `versions.Options.VCRuntimeURL` becomes `VCRuntimeURLs []string`, and `Deps.VCRuntimeURL` becomes `Deps.VCRuntimeURLs`: non-empty replaces the list, for tests. `doctor` keeps a single link: `versions.VCRedistURL`.
  - The warning after a refusal still gives `VCRedistURL`.
- **Tests:**
  - A runtime of 14.44 needed and the first link answering 503: the installer comes from the second link, its signature is checked, and the fake elevated run receives it.
  - A runtime of 14.50 needed: the list has two links; 14.40 needed: three, `vs/17` last.
  - The first link serves a file that the fake signature check refuses: the outcome is `bad_signature`, and no other link is tried after a file that downloaded whole and is refused.
  - Every link fails: the outcome is `failed`, and `phpv install` stops with `vc_runtime_missing`, as today.
- **Do not:** a pinned `download.visualstudio.microsoft.com` link (spec D15 discards it); a change to `phpv doctor`.
- **Close:** the full checks of `AGENTS.md`.
- **Check:**

```check
contains internal/versions/vc_runtime.go "https://aka.ms/vs/18/release/vc_redist.x64.exe"
contains internal/versions/vc_runtime.go "https://aka.ms/vs/17/release/vc_redist.x64.exe"
contains internal/versions/vc_runtime.go "func vcRedistURLs("
contains internal/app/app.go "VCRuntimeURLs []string"
absent internal/app/app.go "VCRuntimeURL string"
```

## Debts
