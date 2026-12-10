# Plan 06: PHP builds and running PHP

## Goal

phpv can list the PHP builds published on downloads.php.net, download one with its checksum, retries and proxy, and run a version's `php.exe` to read its extensions and settings and to check that it starts. The fakes every later test uses arrive with it: a fake downloads.php.net and a fake `php.exe`, both built for speed. CI gates the coverage of `phpbuild`, and later of every feature package, from the one `go test -race` run.

Today nothing in phpv touches the network or runs PHP. Install and update (part 08) need the index and the download, and php.ini rendering (part 07) needs the startup check and the list of modules.

Out of scope: where a download lands in `PHPV_HOME`, staging and set-aside folders (parts 05 and 08); rendering `php.ini` (part 07); running Composer with the console passed through (part 10); the VC++ installer (part 08); any command or user-facing text.

## Architecture

- `internal/download` is the only package that imports `net/http` (`go-architecture`, Capabilities with one home): one client for every download, with its timeouts, retries, proxy and checksum.
- `internal/phpbuild` reads the release index through a small interface it declares for the client, so its tests can run on fixtures; `phpbuild.Fetch` with a `*download.Client` is the production path.
- `internal/phpexec` is the only package that runs PHP with `os/exec`. It removes `PHPRC` and `PHP_INI_SCAN_DIR` from the environment of every PHP it runs, so a user's setting never changes what phpv reads or checks.
- `internal/phpbuild/phpbuildtest` serves a fake downloads.php.net through `httptest`, and `internal/phpexec/phpexectest` builds a fake `php.exe` from Go, once, reused by every test binary (`go-testing`, Fast tests).
- The coverage gate is a step of the Windows test job in `ci.yml`, over the output of its one `go test -race` run.

## Technologies

- Go go1.27.5, from `go.mod`.
- Standard library: `net/http`, `net/http/httptest`, `crypto/sha256`, `os/exec`, `archive/zip` (fake builds), `encoding/json`, `regexp`.
- No new module.

## Specification

- Spec `docs/specs/core-and-config.md`: PHP builds (The release index, Checksums), Errors (Network, Checksums, No partial state), Writing safely (step 4 is the startup check), Testing.
- Skills: `go-architecture`, `go-code-style`, `go-testing` (Fakes instead of the real world, Fast tests, Coverage), `plan-execution`, `git-workflow`.

## Global constraints

- Work in the folder and on the branch the orchestrator gives you, `feat/php-builds`. A draft pull request is open on it.
- One commit per task, as `git-workflow` says, with the scope of the package it adds, then `git push`. CI runs on every push: before reporting, read `gh pr checks` of the pull request, and fix any red job, the Linux lint and the macOS tests included.
- No test reaches the real downloads.php.net, and no test waits in real seconds: every timeout and backoff is a parameter that tests set in milliseconds.
- No skill, spec, `AGENTS.md` or README change.

## Libraries before code

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| HTTP with retries | `net/http` with own retry loop | Take | Three retries with doubling backoff fit in one function; the proxy comes from `http.ProxyFromEnvironment`. |
| HTTP with retries | `github.com/hashicorp/go-retryablehttp` | Discard | A dependency, with its own logger and policies, for one loop. |
| Release index | `regexp` over the HTML listing | Take | The spec matches file names, as the PowerShell phpv does; the listing's structure does not matter. |
| Release index | `golang.org/x/net/html` | Discard | A parser for markup phpv never reads. |
| Fake `php.exe` | A Go program built by `phpexectest` with `go build` | Take | The spec's Testing table and `go-testing`: real processes, exit codes and output, on every system. |
| Coverage gate | A shell step over the `go test -cover` output | Take | `go test` already prints each package's coverage; no tool is needed to read it. |

## Pieces

| Piece | Package, file | Responsibility |
|---|---|---|
| Download client | `internal/download/client.go` | Gets a text or a file over HTTP, with timeouts, retries with backoff, proxy, and a checksum. |
| Download errors | `internal/download/errors.go` | The status and checksum errors callers test. |
| Versions and builds | `internal/phpbuild/version.go` | A PHP patch, like 8.5.13, parsed and compared as numbers. |
| Release index | `internal/phpbuild/index.go` | Reads the listings and the checksums into the latest build of each minor version. |
| Fetching the index | `internal/phpbuild/fetch.go` | Reads the three files of downloads.php.net through a client. |
| Fake downloads.php.net | `internal/phpbuild/phpbuildtest/server.go` | Serves listings, checksums and zips of fake builds, and their failures. |
| Fake `php.exe` | `internal/phpexec/phpexectest/fakephp/main.go`, `internal/phpexec/phpexectest/build.go` | A program that answers like PHP from the `php.ini` it gets, built once. |
| Running PHP | `internal/phpexec/php.go` | Runs one `php.exe`: its modules, its settings, and the startup check of a `php.ini`. |
| Coverage gate | `.github/workflows/ci.yml` | Fails the Windows test job when a gated package covers less than 85 %. |

## Tasks

### [x] Task 1: the download client

**Goal:** phpv can download a text or a file the way the spec's Network bullet says, and a download that fails leaves nothing behind.

**Delivery:**

- `internal/download`: `New(Options) *Client`. `Options` holds the user agent, the time to wait for response headers, the time a body may stay silent, the number of retries, the first backoff, and the proxy function. Its zero value means the production values: 30 seconds, 30 seconds, 3 retries, 1 second doubling at each retry, and `http.ProxyFromEnvironment`.
- `(*Client) Text(ctx, url string) (string, error)`: the whole body, up to 16 MiB.
- `(*Client) File(ctx, url, dest, sha256 string) error`: streams the body to a temporary file beside `dest`, checks its SHA-256 when `sha256` is not empty, and renames it over `dest` in one step. On any failure it removes the temporary file and leaves `dest` as it was.
- Retries on a network error, a cut body, a silent body, a 5xx or a 429; never on any other 4xx, nor on a checksum mismatch.
- `internal/download/errors.go`: `*StatusError` with the URL and the status code, and `*ChecksumError` with the URL, the expected and the actual sum. Every other error names the URL.

**Tests**, with `httptest` and millisecond timeouts: a 500 then a 200 succeeds; four 500s fail with a `*StatusError` after exactly four requests; a 404 fails after one request; a body cut short by its `Content-Length` is retried; a server that sends its headers and then stays silent hits the silence timeout; a slow body that keeps sending is never cut; a wrong checksum leaves no file and an existing `dest` unchanged; a destination with spaces and non-ASCII letters; the proxy function sends requests through a fake proxy; a canceled context stops between retries.

**Do not:** read `PHPV_HOME`, choose where builds land, or unzip anything (parts 05 and 08).

**Close:** touched checks on `./internal/download/...`, then the full checks of `AGENTS.md` once, with the task marked.

```check
file internal/download/client.go
tested internal/download/client.go
file internal/download/errors.go
matches internal/download/client.go /^func \(\w+ \*Client\) File\(ctx context\.Context, url, dest, sha256 string\) error/
matches internal/download/client.go /^func \(\w+ \*Client\) Text\(ctx context\.Context, url string\) \(string, error\)/
```

### [x] Task 2: the release index

**Goal:** phpv can tell the latest build of each minor version, and its checksum, from the three files downloads.php.net publishes.

**Delivery:**

- `internal/phpbuild/version.go`: `Version` with `Major`, `Minor` and `Patch`, parsed by `ParseVersion` and compared as numbers.
- `internal/phpbuild/index.go`: `Parse(releases, archives, sums, baseURL string) (Index, error)` follows The release index, steps 2 to 5, and Checksums. A `Build` holds its version, compiler, file name, URL and SHA-256, empty for a build of `archives/`. `(Index) Latest() []Build` returns the latest build of each minor version, sorted by version. `(Index) Find(minor string) (Build, error)` returns the latest build of `8.5`, or a `*NoBuildError` with the minor version.
- `internal/phpbuild/testdata`: trimmed copies of the real `releases/` and `archives/` listings and of `sha256sum.txt`, read on 2026-12-09 or later.

**Tests:** the fixtures give 7.4 to 8.6 with the patches the listing shows; a patch in both listings comes from `releases/`, with its checksum; a patch only in `archives/` has no checksum; two compilers for one patch pick the higher one, `vs18` over `vs17`; 8.5.13 beats 8.5.9; debug packs, developer packs, thread-safe and 32-bit builds are ignored; a compiler never seen, like `vs19`, is accepted; `Find("8.9")` is a `*NoBuildError`; `Find("8")` and `Find("8.5.1")` are errors; an empty listing gives an empty index, not an error.

**Do not:** fetch anything over HTTP (task 3).

**Close:** touched checks on `./internal/phpbuild/...`, then the full checks once, with the task marked.

```check
file internal/phpbuild/version.go
tested internal/phpbuild/version.go
file internal/phpbuild/index.go
tested internal/phpbuild/index.go
matches internal/phpbuild/index.go /^func \(\w+ Index\) Find\(minor string\) \(Build, error\)/
file internal/phpbuild/testdata/sha256sum.txt
```

### [x] Task 3: the fake downloads.php.net and fetching the index

**Goal:** phpv reads the real index through the download client, and every later test can install from a fake downloads.php.net instead of the real one.

**Delivery:**

- `internal/phpbuild/fetch.go`: `Fetch(ctx, client, baseURL string) (Index, error)` reads `releases/`, `releases/archives/` and `releases/sha256sum.txt` under `baseURL` and parses them. `client` is a small interface declared in this file, with the `Text` method of `*download.Client`. The constant `DownloadsURL` is the production base URL.
- `internal/phpbuild/phpbuildtest/server.go`: a `httptest` server that serves the two listings, `sha256sum.txt` and one zip per fake build. A fake build names its version, its compiler, whether it sits in `archives/`, and its files, so a later part can put a fake `php.exe` and DLLs in it. Each path can be made to fail: a wrong checksum, a body cut short, or a 500.

**Tests:** `Fetch` against the fake server returns the builds it serves, with their checksums and URLs; a 500 on `archives/` fails `Fetch` with the URL of that listing; a downloaded zip from the fake server passes its checksum with `download.Client.File`, and a wrong checksum fails it; the server's own tests open each zip and find the files of its build.

**Do not:** unzip into `PHPV_HOME` or stage a version (part 08); add a fake `php.exe` to the builds (part 08 does, with task 4's fake).

**Close:** touched checks on `./internal/phpbuild/...`, then the full checks once, with the task marked.

```check
file internal/phpbuild/fetch.go
tested internal/phpbuild/fetch.go
file internal/phpbuild/phpbuildtest/server.go
tested internal/phpbuild/phpbuildtest/server.go
matches internal/phpbuild/fetch.go /^func Fetch\(/
```

### [x] Task 4: the fake php.exe

**Goal:** every test that runs PHP gets a fake `php.exe` that answers like PHP from the `php.ini` it is given, built once for the whole suite.

**Delivery:**

- `internal/phpexec/phpexectest/fakephp/main.go`: a program that reads the `php.ini` of `-c <file>`, or none with `-n`, and the `-d` overrides, and answers as PHP 8.5.13 NTS x64 does, as run on 2026-12-10. Its comments say which behavior of PHP each branch follows.
  - `-m` prints `[PHP Modules]` and `[Zend Modules]`: a fixed set of built-in modules, plus each `extension=` whose DLL, `php_<name>.dll`, exists in `extension_dir`, and each such `zend_extension=` under both sections, sorted without case.
  - `-r` with `ini_get_all(null, false)` prints the JSON of the settings: PHP's defaults under `-n`, like `extension_dir` `C:\php\ext`, `display_errors` `1`, `log_errors` `0`, `memory_limit` `128M`, and `error_reporting` and `error_log` null, overridden by the ini and by `-d`. `-r "echo 1;"` prints `1`.
  - An `extension=` whose DLL is missing gives PHP's startup warning, `Warning: PHP Startup: Unable to load dynamic library '<name>' (tried: <extension_dir>\<name> (<message>), <extension_dir>\php_<name>.dll (<message>)) in Unknown on line 0`, where PHP's display and log rules send it: to stderr with `display_errors=stderr`, as under the check of Writing safely, step 4; to stdout, after a blank line and before any other output, with `display_errors` on, PHP's default; nowhere with `display_errors` off. With `log_errors=1`, stderr also gets `PHP Warning:  PHP Startup: ...`; with `display_startup_errors=0`, only that line. PHP still runs the script and exits with 0.
  - A line that PHP's ini parser rejects, like an unbalanced `)`, prints `PHP:  syntax error, unexpected ')' in <file> on line <n>` to stderr: the directives above it apply, the rest of the file is dropped, and the script still runs. A bare word on a line passes in silence, as in PHP.
  - `phpv_test.startup_error = "<text>"` gives a startup warning with that text, and `phpv_test.deprecated = "<text>"` a `Deprecated: <text> in Unknown on line 0` line, both under the same display and log rules, so a test can break startup, or only warn, on purpose.
  - `PHP_INI_SCAN_DIR` is read with `-c` and ignored with `-n`, as in PHP.
- `internal/phpexec/phpexectest/build.go`: `Build(t) string` returns the path of the fake, named `php.exe` on Windows and `php` elsewhere. It builds the program into a folder under the system's temporary folder named after the SHA-256 of the fake's source, which the package embeds, and reuses that build when it exists. Two test binaries building at once never see half a file: each builds into its own temporary name and renames it into place.

**Tests:** run the fake with each flag above against `php.ini` files written by the test: modules with and without their DLLs, a Zend extension, settings with `-d` overrides, a missing DLL under each display and log rule, a syntax error that drops the rest of the file, a bare word, the forced startup error and deprecation. Two parallel calls to `Build` return the same path, and a second call does not build again.

**Do not:** write the `phpexec` API (task 5); emulate PHP beyond these flags and cases, like a repeated `extension=`.

**Close:** touched checks on `./internal/phpexec/...`, then the full checks once, with the task marked.

```check
file internal/phpexec/phpexectest/fakephp/main.go
file internal/phpexec/phpexectest/build.go
tested internal/phpexec/phpexectest/build.go
matches internal/phpexec/phpexectest/build.go /^func Build\(tb testing\.TB\) string/
```

### [ ] Task 5: running PHP

**Goal:** phpv can read the modules and settings of a version, and check a `php.ini` by starting PHP with it, before anything is written.

**Delivery:**

- `internal/phpexec/php.go`: `New(exe string) PHP`, and three methods that take the `php.ini` to run with, or `""` for none (`-n`):
  - `Modules(ctx, ini string) ([]string, error)`: the names under both sections of `-m`, as PHP prints them, sorted, without repeats. Lines that PHP prints before `[PHP Modules]`, like a startup warning with `display_errors` on, are not modules.
  - `Settings(ctx, ini string) (map[string]string, error)`: every directive of `ini_get_all(null, false)`, with `null` as an empty string, also when PHP prints startup lines on stdout before the JSON. Neither method passes display flags with `-d`: they would change what `ini_get_all` reports.
  - `CheckStartup(ctx, ini string) error`: runs the command of Writing safely, step 4. It fails when a line of PHP's output, on stdout or stderr, names a startup problem (`PHP Startup`), a warning (`Warning:`) or a syntax error (`syntax error`), or when PHP does not print `1` or does not exit with 0. The `*StartupError` holds those lines, or every line of the output when PHP did not run. A deprecation alone passes.
- Every run removes `PHPRC` and `PHP_INI_SCAN_DIR` from the environment of PHP, and keeps the rest.
- Errors name the executable; a PHP that cannot start, like a missing `php.exe`, is an error that matches `fs.ErrNotExist`.

**Tests**, against `phpexectest.Build`: modules with an extension on and its DLL present; a Zend extension under its section; settings with an override; a passing check; a missing DLL, a syntax error and a forced startup error, each a `*StartupError` with PHP's exact line; a forced deprecation, which passes; modules and settings read while a missing DLL prints its warning on stdout; `PHP_INI_SCAN_DIR` pointing at a folder with a broken ini does not reach PHP, set through the command's environment, never `t.Setenv`; a canceled context stops PHP; a missing `php.exe`.

**Do not:** render or write any `php.ini` (part 07); run Composer (part 10).

**Close:** touched checks on `./internal/phpexec/...`, then the full checks once, with the task marked.

```check
file internal/phpexec/php.go
tested internal/phpexec/php.go
matches internal/phpexec/php.go /^func \(\w+ PHP\) CheckStartup\(ctx context\.Context, ini string\) error/
```

### [ ] Task 6: the coverage gate

**Goal:** CI fails when `phpbuild`, or any feature package once it exists, covers less than 85 % of its statements, from the same run that tests with the race detector.

**Delivery:** in `.github/workflows/ci.yml`, the Windows test job runs `go test -race -cover ./...` once, keeps its output, and a step after it fails when a gated package prints a coverage under 85 %, naming the package and its coverage. The gated packages are `phpbuild` and the feature packages of the spec's Architecture: `versions`, `phpini`, `composer`, `setup`, `doctor` and `selfupdate`. A package that does not exist yet is skipped. The step prints the coverage of every package, gated or not.

**Tests:** run the step's script locally against a saved output with a package at 84.9 %, one at 85.0 % and a missing one, and see it fail and pass as it should; write both runs in the report. CI on the pull request shows the coverage of every package.

**Do not:** run the suite a second time; gate base packages other than `phpbuild`.

**Close:** `go tool actionlint`, then the full checks once, with the task marked.

```check
matches .github/workflows/ci.yml /go test -race -cover/
contains .github/workflows/ci.yml "85"
```

### [ ] Task 7: archived builds of PHP 7.0 to 7.3

**Goal:** the index finds the archived builds of PHP 7.0 to 7.3, whose names write the compiler in uppercase, as the PowerShell phpv did, and still leaves out PHP 5.5 and 5.6.

**Delivery:** the file-name rule of `internal/phpbuild/index.go` follows the spec's release index, step 2: the compiler in any case, kept in lowercase in `Build.Compiler`; no compiler older than `vc14`; republished builds still out. The fixture `archives.html` gains the entry of PHP 7.0.33 built with `VC14`, from the real listing.

**Tests:** `Latest` lists 7.0 and 7.3 and no 5.6; `Find("7.3")` gives `php-7.3.33-nts-Win32-VC15-x64.zip` with the compiler `vc15`; `Find("5.6")` is a `*NoBuildError`; a name with `VS17` is found; a republished build is still left out.

**Do not:** check the VC++ 2012 runtime; change the checksum rules.

**Close:** touched checks on `./internal/phpbuild/...`, then the full checks once, with the task marked.

```check
contains internal/phpbuild/testdata/archives.html "php-7.0.33-nts-Win32-VC14-x64.zip"
```

## Debts

- `archives/` names the builds of 5.5 to 7.3 with an uppercase compiler, like `php-7.3.33-nts-Win32-VC15-x64.zip`. The spec's form takes `vc` or `vs` in lowercase, so the index has no build of those minor versions; the spec decides whether phpv installs them.
- `archives/` also holds republished builds, like `php-8.5.12-1-nts-Win32-vs17-x64.zip` beside `php-8.5.12-nts-Win32-vs17-x64.zip`. The spec's form ignores them: on 2026-12-09 each had its first build beside it and none was a latest patch, but a latest patch published again would install its first build.
- The spec does not say what a build of `releases/` without its line in `sha256sum.txt` gets: `phpbuild.Parse` gives it an empty SHA-256, like a build of `archives/`, so its download depends on HTTPS only. A line of `sha256sum.txt` that is neither blank nor `<sum> *<file>` fails `Parse`, so a change of format stops phpv instead of turning the checks off.
