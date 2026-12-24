---
name: go-testing
description: How phpv tests its Go code as attacks, with where each test lives, table-driven tests and subtests, golden files, the fake php.exe and fake downloads, fuzz tests, Windows-only tests, and the coverage gate. Use when writing, changing or reviewing a Go test, when fixing a bug, when adding a file or a package, and before calling a code change done.
---

# Go testing

A test is an **attack**: it tries to break the code with the input, the state or the timing a real Windows machine produces. A test that only walks the happy path proves the code runs, not that it holds.

## Where a test lives

- `x.go` has its test in `x_test.go`, beside it. A file of plain types or constants is tested through the code that uses it.
- Unit tests use the same package (`package phpini`), so they reach unexported helpers. A test that checks a feature through its exported API only, the way `app` uses it, goes in the external package (`package phpini_test`).
- Fixtures go in `testdata/` next to the test. The go tool ignores that folder.
- Test doubles for a base package live in its `<package>test` subpackage (`go-architecture` skill), so every feature uses the same fakes.

## Writing a test

- Name tests after the behavior: `TestInstall_KeepsLayersWhenPatchChanges`.
- Use a table when many cases share the same steps. Each row is a complete case with a name, its input and its expected result, run with `t.Run(tc.name, ...)`. Name subtests like identifiers: words joined by underscores, no slashes. Cases with different steps get separate tests.
- Fail with the input, what came out and what was expected, in that order: `t.Errorf("Render(%q) = %q, want %q", in, got, want)`.
- Compare structs and slices with `cmp.Diff` from `github.com/google/go-cmp`, and print the diff as `(-want +got)`. No assertion libraries.
- A helper calls `t.Helper()` first, so failures point at the caller.
- Use `t.TempDir()` for every file the test writes, `t.Context()` for contexts, and `t.Setenv` for environment variables. `t.Setenv` and `t.Chdir` change the whole process, so those tests never call `t.Parallel()`. Every other test does.
- `thelper` and `usetesting` in `.golangci.yml` check the last two rules.
- A bug fix starts with the test that reproduces the bug, seen red.

## Golden files

Output that is long or shaped, like a rendered `php.ini`, a `--json` result or a screen frame, is compared against `testdata/<TestName>.golden`. The test takes an `-update` flag that rewrites the golden files. Run it on purpose, then read the golden diff before committing it: a golden file approved without reading proves nothing.

- **One for each look.** A case has its own golden file when its output looks different: another block, another state, another layout. Cases that differ only in their data, or in who answered, are rows of one table test, which checks the files on disk, the document and the line that changes.
- **Another language and color, once.** Each command has one scene in every other language and one with color, its fullest one. `console` proves the tones and the columns of each kind of block.

## Fakes instead of the real world

- **PHP.** `phpexec/phpexectest` builds a fake `php.exe` from Go once, and every test binary reuses it (see Fast tests). It answers `-m`, `-r` and `-c` from fixtures, and can fail at startup the way a broken `php.ini` does.
- **A file that is not a program.** A test writes a text file named `php.exe` or `composer.exe` when only its path matters, like a `PATH` check. Such a test runs only the code that reads the path, never a step that starts the file: on Windows Server 2025, three or more text files started as programs at once make `kernel32` fail fast, and the whole test binary dies with `0xc0000409` and no output. Only a test of what phpv does with a file that Windows cannot start starts one: one such test in a package, which does not call `t.Parallel()`, so no two of these starts overlap in a test binary. A test of a PHP that starts and fails uses `phpexectest.Refuse` instead.
- **Downloads.** `phpbuild/phpbuildtest` serves a fake downloads.php.net index, zips and `sha256sum.txt` through `httptest`. It can return a wrong checksum, a cut download or a 500.
- **The test binary as a program.** A test may run its own binary as a program that a fake cannot be, chosen in `TestMain` by an environment variable, like the PHP that hangs in `phpexec`. Each run gets its own `GOCOVERDIR`, a `t.TempDir()`: under `-cover`, the binary writes its coverage there when it exits, and on Windows two copies that share the folder collide and print the error into the output the test reads.
- **Registry.** `platform` takes the registry key as a parameter. Tests write under a throwaway test key and never touch the real `HKCU\Environment`.
- **Fast end-to-end tests** live in `internal/app`, in the external package `app_test`, with no build tag. They run the root command in-process against a temporary `PHPV_HOME`, the fake `php.exe` and the fake downloads, and check output, files and exit codes.
- **Real PHP** runs only in the real end-to-end tests, under the build tag `e2e`.

## Attacks by piece

| Piece | Attack it with |
|---|---|
| Layer files | Nested tables, arrays, a value with a line break or a double quote, comments and order that must survive an edit, a missing file. |
| Render and apply | A DLL missing in one version, a Zend extension, a hand-edited `php.ini`, a startup warning from PHP, two writers at once on the lock. |
| Install and update | A wrong checksum, a cut download, a version folder in use, a terminal whose current folder is inside the version. |
| Paths | Spaces and non-ASCII letters in `PHPV_HOME`, a `PATH` with `%USERPROFILE%` that must stay unexpanded, a `PATH` entry repeated. |
| Commands | Each exit code, `--json` output, English and another language, a non-interactive terminal with and without `--yes`. |
| Composer | No `composer.json`, a `composer.lock` without `platform`, built-in extensions, an extension with no DLL. |
| Screen | Key sequences through the model's `Update`, pending changes dropped with `esc`, a failed check that writes nothing. |

## Fuzz tests

A parser of text that phpv did not write, like a download, a file of a project or a file that a user edits, has a fuzz test.

- **Where.** `FuzzX` sits in the `_test.go` of the file that holds the parser, one per parser.
- **What it proves.** For any input the parser returns, with a result or an error: no panic and no hang. Where the parser has a property of its own, the fuzz test checks it too, like a result that holds only what the format allows.
- **Seeds.** `f.Add` gives the inputs of the table test and the files of `testdata`. Go saves an input that fails in `testdata/fuzz/<FuzzX>/`: commit it with the fix, and it runs as a plain test from then on.
- **How long.** `go test ./...` runs the seeds and the saved inputs only. CI finds every target by itself and fuzzes each one for 20 seconds, on Linux, with `go test -run '^$' -fuzz '^FuzzX$' -fuzztime 20s ./internal/<package>`: `-fuzz` takes one target of one package, so each target is one command. A target in a file that Linux does not build never runs there, so `internal/conventions` rejects it. Run the same command on purpose after changing a parser.

## Fast tests

The suite runs on every change, so its time is paid many times a day.

- **Build once.** A Go program that a test runs, like phpv itself, is built once per test function: the test builds it, then runs its cases as parallel subtests. A fake that many packages run, like the fake `php.exe`, is built by its `<package>test` helper into a folder named after the hash of its source, so every test binary and every later run reuse the same build. `gochecknoglobals` holds in tests too, so no package variable carries a build from one test to another.
- **No real waits.** A wait, a timeout or a backoff that production counts in seconds, like the 10-second lock or the download retries, is a parameter that the test sets in milliseconds. A test waits for a condition, never sleeps for a fixed time, and no clock frees what a test holds: a slow machine passes any time that the test guessed.
- **A busy file waits as in production.** An antivirus holds a new file for a moment, so a test that shortens the 2 seconds of a busy rename fails on a slow machine where phpv would not. Only the tests of the wait itself, in `home` and `download`, set it. A test that holds a file or a folder holds it through the whole call, and pays the 2 seconds in parallel with the others.
- **One run in CI.** The race detector, the fast end-to-end tests and the coverage profile come from one `go test -race` run.

## Windows-only tests

A test of Windows behavior, like junctions or the registry, sits in a `_windows_test.go` file. CI runs the whole suite on Windows, and the portable packages on Linux and macOS too.

Most screens are tested over memory, as the skill `terminal-design` says. What only a real console proves, like a box that reads its keys or a window that changes size, runs the phpv binary in `platformtest.StartInConsole`, in `cmd/phpv`: one test for each program that opens there, not one for each case.

## Coverage

CI fails when coverage drops under 85 % in a gated package, or when one shows no coverage: `composer`, `phpbuild`, `platform`, and every package under `internal` from the day it has a `commands*.go` file. `.github/scripts/coverage-gate.sh` finds them. Coverage shows what no test runs; it never proves a test attacks anything. A line covered only by a happy path still needs its attack.

## Running tests

The touched and full test checks are in `AGENTS.md`. Beyond them:

- One test, in the tests-first cycle: `go test ./internal/<package> -run <TestName>`.
- Real end-to-end tests: `go test -tags e2e ./...`. They download PHP, so they run in CI and on purpose, not on every change.
- The race detector, `go test -race ./...`, needs cgo and a C compiler. CI runs it on Windows; run it locally only when `gcc` is installed.

## Done

The tests are done when every new file has its test file, every piece in the table above meets its attacks, every parser of outside text has its fuzz test, each bug fixed has the test that reproduced it, golden diffs were read, and the full suite passes with the coverage gate.
