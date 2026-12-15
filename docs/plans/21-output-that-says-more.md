# 21. Output that says more

**Goal:** three outputs of phpv answer the question a user has when reading them. Today a download prints its address and then nothing until it ends, so a 35 MB build over a slow line looks like a hang; `phpv list --remote` prints bare columns and says nothing about which versions PHP still supports; and `phpv install 9.9` answers only that the version was never published. When this part is done, a download shows how far it is, the remote list has a header and a support state per version, and an unpublished version gets a hint with the versions that exist.

**What stays out:** a progress bar, colors or a speed and time estimate: one rewritten line of numbers is the whole contract. The size of a download before it starts. A support state in `phpv list` without `--remote`, or in `phpv doctor`. A cache of the support document. A fuzz test of the new parser (part 22 owns the fuzz tests).

## Architecture

- **The client counts, the console draws, the app joins them.** `internal/download` reports the bytes of a file download through a function of its `Options`, and knows nothing of terminals. `internal/console` owns one progress line on stderr and erases it before any other line. `internal/app`, which already builds both, turns a count into a text and hands it to the console. No feature package changes for the progress: `versions`, `composer` and `selfupdate` download through the client that the app builds.
- **The support state is a fact of `phpbuild`.** It reads `https://www.php.net/releases/branches.php` through the `texter` that reads the release index, with an address in `phpbuild.Sources`, so tests serve it from `phpbuildtest`. `internal/versions` asks for it only in `phpv list --remote`.
- **The versions that exist travel in the error.** `phpbuild.NoBuildError` carries the published minors, and `internal/versions` words the hint. No command reads the index twice.

## Technologies

- Go 1.27.5 and its standard library: `net/http`, `encoding/json`, `time`.
- No new module.

## Specification

The executor reads these before the first task:

- `docs/specs/core-and-config.md`: the "Progress" paragraph of [Download sources](../specs/core-and-config.md#download-sources); the `phpv list --remote` bullet of [phpv list and phpv current](../specs/core-and-config.md#phpv-list-and-phpv-current); step 6 of [The release index](../specs/core-and-config.md#the-release-index); "Streams" in [Common rules](../specs/core-and-config.md#common-rules). They hold every contract of this plan.
- The skills `plan-execution`, `go-architecture`, `go-code-style`, `go-testing` and `git-workflow`.

## Global constraints

- One commit per task, on one branch, in the order of the tasks.
- Tests run with `GOMAXPROCS=6 go test -p 2`, never two suites at once.
- Part 16 is built first: it bounds the size of a file download in the copy of `internal/download/save.go`. The executor reads that file as part 16 left it, and counts the bytes in that same copy.
- Every new text has its key in `internal/i18n/locales/en` and `internal/i18n/locales/es`, in the same commit.
- `net/http` stays in `internal/download` (the depguard rule `http-only-in-download`), and nothing outside `internal/console` and `cmd/phpv` writes to `os.Stderr`.

## Sourced facts

- **`Response.ContentLength`** of `net/http` is `-1` when the length is unknown (`https://pkg.go.dev/net/http#Response`, Go 1.27.5, read on 2026-12-14).
- **The support document.** On 2026-12-14, `https://www.php.net/releases/branches.php` answered 200 with `application/json`: a JSON array of 25 objects, each with the strings `branch`, like `8.5`, and `state`, one of `stable`, `security` and `eol`. 8.6, 8.5 and 8.4 were `stable`, 8.3 and 8.2 `security`, 8.1 and older `eol`.
- **A download starts over.** No code of `internal/download` sends a `Range` header (a search on 2026-12-14), so each attempt of a download receives the file from its first byte.

## Libraries before code

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| The progress line | The `progress` component of `charm.land/bubbles/v2`, already a module of phpv | Not used | It draws inside a Bubble Tea program, and the lint rule `charm-only-in-screens` keeps Charm in the screens. One line needs a carriage return and a count. |
| The same | A progress bar module | Not added | The contract is one line of numbers with no escape sequence: own code of a few lines, against a dependency to keep current. |
| The support document | `encoding/json` of the standard library | Standard library | An array of flat objects. |

No task adds a Go module.

## Pieces

| Piece | Package and file | What it does |
|---|---|---|
| `Progress`, `Options.Progress`, `Options.ProgressEvery` | `internal/download/progress.go`, with the two fields in `Options` of `internal/download/client.go` | Reports the bytes of each attempt of a file download. |
| `Console.Progress`, `Console.ClearProgress`, `Options.StderrIsTerminal` | `internal/console/progress.go`, with the field in `Options` of `internal/console/console.go` | Shows one rewritten line on stderr, and erases it. |
| The text of a count | `internal/app/progress.go` | Turns a `download.Progress` into the line the console shows. |
| `Deps.StderrIsTerminal` | `internal/app/app.go`, filled in `cmd/phpv/main.go` | Tells the app that stderr is a terminal. |
| `Support`, `FetchSupport`, `Sources.Branches`, `BranchesURL` | `internal/phpbuild/support.go`, with the field and the constant in `internal/phpbuild/sources.go` | Reads the support state of each minor version. |
| The header and the support column | `internal/versions/list.go` and `internal/versions/commands.go` | Print the remote list with its header and states. |
| `NoBuildError.Published` | `internal/phpbuild/index.go` | Carries the minor versions that exist. |

## Tasks

### [x] Task 1: the download client reports how far a file is

**Goal:** a caller of the client learns, while a file downloads, how many bytes arrived and how many the server announced.

**Delivery:**

- `internal/download/progress.go` holds the type `Progress`, with four fields: `URL string`, the address of the attempt; `Received int64`, the bytes of the body written so far in this attempt; `Total int64`, the `ContentLength` of the response of this attempt, `-1` when the server gives none; `Done bool`.
- `Options` of `internal/download/client.go` gains `Progress func(Progress)` and `ProgressEvery time.Duration`. A zero `ProgressEvery` is 100 milliseconds. A nil `Progress` costs nothing and changes nothing.
- **Which downloads.** `Client.File` and `Client.FileFrom` report. `Client.Text` never does.
- **When.** While the body of an attempt arrives, the client calls `Progress` with `Done` false no more often than once every `ProgressEvery`, and not before `ProgressEvery` has passed since the attempt started. When the attempt ends, with the whole file or with an error, the client calls it once with `Done` true, before it waits for a retry, asks the next address of `FileFrom`, or returns. An attempt that gets no response body, like a refused connection or a status other than 200, makes no call.
- **Counts.** `Received` never goes down inside an attempt, and each attempt starts from zero. On the `Done` call of an attempt that received the whole file, `Received` is the size of the file.
- **One goroutine.** The calls of one download come one after the other, from the goroutine that copies the body.

**Tests:** in `internal/download/progress_test.go`, against an `httptest` server:

- a file with a `Content-Length`: with a `ProgressEvery` of one nanosecond, the calls rise to the size, each `Total` is the size, and the last call alone has `Done`;
- the same file with a `ProgressEvery` of one hour: exactly one call, with `Done` and the size;
- a body sent without a length: every `Total` is `-1`;
- a body cut on the first attempt and whole on the second: two `Done` calls, and the first call of the second attempt counts from zero;
- `FileFrom` with a first address that answers 500 and a second that serves the file: every call names the second address;
- `Text`: no call;
- a nil `Progress`: the file arrives as before.

**Do not:** print anything, format a number, or read a terminal. Do not change the retries, the timeouts or the size bound of part 16.

**Close:** the touched checks of `./internal/download/...`, and the full checks.

**Check:**

```check
tested internal/download/progress.go
matches internal/download/client.go /Progress +func\(Progress\)/
matches internal/download/client.go /ProgressEvery +time\.Duration/
```

### [x] Task 2: the console shows one progress line, and erases it

**Goal:** a command can show a line that it rewrites in place on stderr, and no other line of phpv ever ends glued to it.

**Delivery:**

- `Options` of `internal/console/console.go` gains `StderrIsTerminal bool`.
- `internal/console/progress.go` holds two methods of `Console`:
  - `Progress(text string)` writes to stderr a carriage return, `text`, and one space for each character by which the line it replaces was longer. It writes no line break and no escape sequence. It does nothing when `Options.StderrIsTerminal` is false or `Options.JSON` is true.
  - `ClearProgress()` erases a showing line: a carriage return, one space per character of the line, and a carriage return. With no line showing, it writes nothing.
- **Every other output erases it first.** Each method of `Console` that writes to stdout or to stderr, the question of `Ask` included, erases a showing progress line before its first byte.
- A character is a rune: the texts of phpv hold no wide character.

**Tests:** in `internal/console/progress_test.go`, with buffers as the two streams:

- two calls of `Progress`, the second shorter: stderr holds the exact bytes, with the spaces that cover the first;
- `ClearProgress` after a line, then again: the erase bytes once, then nothing;
- `Warn` after a line, and `Print` after a line: the erase bytes come before the warning on stderr, and stdout holds only the printed text;
- `StderrIsTerminal` false, and `JSON` true with a terminal: `Progress` and `ClearProgress` write nothing;
- a text with letters beyond ASCII: the erase covers its characters, not its bytes.

**Do not:** color the line, truncate it to a width, or start a goroutine or a timer. Do not change what any existing method prints when no progress line is showing.

**Close:** the touched checks of `./internal/console/...`, and the full checks.

**Check:**

```check
tested internal/console/progress.go
matches internal/console/console.go /StderrIsTerminal +bool/
```

### [x] Task 3: `phpv install` and `phpv update` show the progress of a download

**Goal:** in a terminal, every file that phpv downloads shows one line with the megabytes received, and with the size and the percentage when the server gives the size.

**Delivery:**

- `Deps` of `internal/app/app.go` gains `StderrIsTerminal bool`, which `cmd/phpv/main.go` fills with `platform.IsTerminal(os.Stderr)`, and which the console of the run receives as `Options.StderrIsTerminal`.
- The client that the version commands, the Composer commands and `phpv self-update` use reports to the console of the run: each call with `Done` false shows the line, and each call with `Done` true erases it. The client that `internal/app/doctor.go` builds reports nothing: the doctor downloads nothing.
- `internal/app/progress.go` turns a `download.Progress` into the text, with two new keys of `app.toml`:
  - `app.download_progress`, when `Total` is above zero: the megabytes received, the megabytes of the file and the percentage;
  - `app.download_progress_unsized`, otherwise: the megabytes received.
- **Numbers.** A megabyte is 1,048,576 bytes, written with one decimal and a `.` in every language, like `12.4`. The percentage is a whole number, rounded down, so `100` shows only when every byte arrived.
- **The line carries no address:** the line "Downloading" that `internal/versions` already prints names it.
- **Silence.** With `--json`, or when stderr is no terminal, stderr holds no progress and no carriage return: the console already stays silent then, and a test of the app proves it end to end.

**Tests:** in `internal/app`, against the fake downloads, with `Deps.Download.ProgressEvery` of one nanosecond:

- `phpv install 8.5` with `StderrIsTerminal` true: stderr holds a progress text with a carriage return, and the erase bytes come before the line that says the version is installed;
- the same with `--json`, and the same with `StderrIsTerminal` false: stderr holds no carriage return, and stdout is the document or the text of today;
- `phpv update` of two versions: each download shows and erases its own line;
- a download that fails from its first address and succeeds from the second: the warning that names the next address starts on a clean line;
- in `internal/app/progress_test.go`, the text of a count in English and in Spanish: 0 bytes of a known size, a part of it, the whole of it, and an unknown size.

**Do not:** show the progress on stdout, add a flag that turns it on or off, or change the lines that `internal/versions`, `internal/composer` and `internal/selfupdate` print today.

**Close:** the touched checks of `./internal/app/...` and `./cmd/...`, and the full checks.

**Check:**

```check
tested internal/app/progress.go
contains internal/app/app.go "StderrIsTerminal"
contains cmd/phpv/main.go "StderrIsTerminal"
matches internal/i18n/locales/en/app.toml /^download_progress = /
matches internal/i18n/locales/es/app.toml /^download_progress = /
matches internal/i18n/locales/en/app.toml /^download_progress_unsized = /
matches internal/i18n/locales/es/app.toml /^download_progress_unsized = /
```

### [x] Task 4: `phpbuild` reads which versions PHP still supports

**Goal:** a caller gets, for each minor version, whether PHP supports it, gives it only security fixes, or ended it.

**Delivery:**

- `internal/phpbuild/sources.go` gains the constant `BranchesURL`, `https://www.php.net/releases/branches.php`, and the field `Sources.Branches`, which `DefaultSources` sets to it.
- `internal/phpbuild/support.go` holds:
  - the type `Support`, a string, with four values: `SupportSupported` is `supported`, `SupportSecurity` is `security`, `SupportEOL` is `eol`, and `SupportUnknown` is `unknown`;
  - `FetchSupport(ctx context.Context, client texter, src Sources) (map[string]Support, error)`, which reads `src.Branches` and returns the state of each minor version, by its name, like `8.5`.
- **Reading the document.** It is a JSON array of objects. `stable` is `SupportSupported`, `security` is `SupportSecurity`, and `eol` is `SupportEOL`. An object with another `state`, with none, or with a `state` that is no string gives `SupportUnknown` for its `branch`. An object whose `branch` is missing, is no string, or is not two whole numbers joined by a dot, like `8.5`, is left out. A minor version that the document does not name is absent from the map: its caller reads that as unknown.
- **Errors.** A document that is not a JSON array, a download that fails, and an empty `Sources.Branches` each return an error that names the address, and no map.
- **One source.** `FetchSupport` asks `src.Branches` only: no mirror and no second address.
- `internal/phpbuild/phpbuildtest/server.go` serves a support document from the fake server, with the states a test gives it, and can fail it; its address is one more method of the server, beside `ReleasesJSONURL`.

**Tests:** in `internal/phpbuild/support_test.go`:

- the document of the sourced facts, cut to five branches: each state as the table above says;
- a branch with a state that PHP adds one day, like `future`: `SupportUnknown`;
- an object without `branch`, and one whose `branch` is `banana`: left out, and the others stay;
- a `null` as the `state` of one object and as the `branch` of another: the first is `SupportUnknown`, and the second is left out;
- an HTML page, an empty body, a JSON object in place of the array, a 500, and an empty address: an error that names the address;
- the fake server of `phpbuildtest`: `FetchSupport` reads what a test set, and fails when the test fails it.

**Do not:** call `FetchSupport` from `Fetch`, or from any command: task 5 does. Do not add the support state to `Index` or to `Build`.

**Close:** the touched checks of `./internal/phpbuild/...`, and the full checks.

**Check:**

```check
tested internal/phpbuild/support.go
contains internal/phpbuild/sources.go "BranchesURL"
matches internal/phpbuild/sources.go /Branches +string/
matches internal/phpbuild/phpbuildtest/server.go /[Bb]ranches/
```

### [x] Task 5: `phpv list --remote` has a header and a support state

**Goal:** the remote list says what each column is and which versions PHP still supports.

**Delivery:**

- `phpv list --remote` prints a header line, then one line per published minor version, in the order of today, with four columns: the version, its latest patch, its support state, and the note of today. The header names the first three columns; the note has no header. With no published version, it prints what it prints today, and no header.
- **The state** comes from `phpbuild.FetchSupport`, asked once per command, after the release index. Its text has three new keys: `versions.support_supported`, `versions.support_security` and `versions.support_eol`. A version whose state is unknown has an empty cell.
- **The header** has three new keys: `versions.remote_header_version`, `versions.remote_header_patch` and `versions.remote_header_support`.
- **A support document that cannot be read** never fails the command. phpv warns once on stderr, with the new key `versions.remote_support_unread`, which says that the support states could not be read from php.net; then it prints the list with every state unknown, and exits 0.
- **`--json`.** Each object of `versions` gains `support`, one of `supported`, `security`, `eol` and `unknown`, after `installed_patch`. The document has no header and no warning.
- This sample is an illustration of the shape; the executor writes the texts:

```text
VERSION  LATEST  SUPPORT
7.4      7.4.33  end of life
8.4      8.4.16  security fixes only  installed
8.5      8.5.13  supported            8.5.1 installed: run phpv update 8.5
```

**Tests:** in `internal/versions`, against the fake server:

- three published versions, one per state, one installed and one outdated: the text in English and in Spanish, and the `--json` document;
- a version that the support document does not name: an empty cell, and `unknown` in the document;
- a support document that fails: the warning on stderr, the list with empty cells, exit code 0; with `--json`, every `support` is `unknown` and stderr is empty;
- no published version: the output of today;
- `phpv list` without `--remote`: no request for the support document, and the output of today.

**Do not:** color a state, sort or filter by it, or hide the versions that ended. Do not ask the support document in any other command.

**Close:** the touched checks of `./internal/versions/...` and `./internal/app/...`, and the full checks.

**Check:**

```check
matches internal/versions/list.go /json:"support"/
matches internal/versions/list_test.go /Support/
matches internal/i18n/locales/en/versions.toml /^remote_header_version = /
matches internal/i18n/locales/es/versions.toml /^remote_header_version = /
matches internal/i18n/locales/en/versions.toml /^remote_header_patch = /
matches internal/i18n/locales/es/versions.toml /^remote_header_patch = /
matches internal/i18n/locales/en/versions.toml /^remote_header_support = /
matches internal/i18n/locales/es/versions.toml /^remote_header_support = /
matches internal/i18n/locales/en/versions.toml /^support_supported = /
matches internal/i18n/locales/es/versions.toml /^support_supported = /
matches internal/i18n/locales/en/versions.toml /^support_security = /
matches internal/i18n/locales/es/versions.toml /^support_security = /
matches internal/i18n/locales/en/versions.toml /^support_eol = /
matches internal/i18n/locales/es/versions.toml /^support_eol = /
matches internal/i18n/locales/en/versions.toml /^remote_support_unread = /
matches internal/i18n/locales/es/versions.toml /^remote_support_unread = /
```

### [x] Task 6: a version that PHP never published names the ones that exist

**Goal:** `phpv install 9.9` ends with the versions the user can ask for.

**Delivery:**

- `NoBuildError` of `internal/phpbuild/index.go` gains `Published []string`: the minor versions of the index, each once, sorted as numbers, so `8.10` comes after `8.9`. `Index.Find` fills it. An index with no build gives an empty list.
- Every command that reports `build_not_found` keeps its code, its message and its exit code 1. Its hint changes:
  - with a published version, the new key `versions.build_not_found_published_hint`, which names the versions, joined with a comma and a space, like `7.4, 8.0, 8.1`;
  - with none, the hint of today, `versions.build_not_found_hint`.
- With `--json`, the `hint` of the error document holds the same text.

**Tests:**

- in `internal/phpbuild/index_test.go`: `Find` of a minor that the index lacks gives the minors it has, sorted as numbers and without repeats; an empty index gives none; `Find` of a minor it has returns no error;
- in `internal/versions`: `phpv install 9.9` against a server with three versions: the hint names the three, in English and in Spanish, and in the `--json` error document; against a server with no version: the hint of today.

**Do not:** suggest the nearest version, or change the `version_invalid` error of a value that is no minor version.

**Close:** the touched checks of `./internal/phpbuild/...` and `./internal/versions/...`, and the full checks.

**Check:**

```check
matches internal/phpbuild/index.go /Published +\[\]string/
matches internal/phpbuild/index_test.go /Published/
matches internal/i18n/locales/en/versions.toml /^build_not_found_published_hint = /
matches internal/i18n/locales/es/versions.toml /^build_not_found_published_hint = /
```

## Debts

- The spec says each number of the progress line has one decimal, and this plan makes the percentage a whole number, rounded down: the code follows the plan, so the spec sentence should say that only the megabytes have a decimal.
- `Options.ProgressEvery` below zero reports every read that brings bytes, because the Windows clock steps in about half a millisecond and the plan's "one nanosecond" does not report each read; the tests use it, and the plan should name it.
- phpv has no signal handling, so a run cut by Ctrl-C is not covered by a test that ends in the middle of a download: only `Console.Report` is proven to erase the line.
- The real end-to-end tests are changed but not run here (they need the network): `assertRemote` expects `support` to be `unknown`, since the zip cache serves no support document.
