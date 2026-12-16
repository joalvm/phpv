# 22. Steady tests and fuzzing

**Goal:** a red CI run means a real bug, and the parsers of outside text are proved against inputs nobody wrote. Today several tests of a held file wait the 2 seconds of production; the Service of the version commands waits for the lock the default 10 seconds whatever the test sets, and `TestInstall_TwoAtOnceInstallTheVersionOnce` failed once in 18 runs of the suite under stress; tests of five packages start a text file as `php.exe`, some in parallel, which fails fast on Windows Server 2025 when three overlap; the fake PHP looks for an extension's DLL where the real one does not; the real end-to-end test of `phpv setup` never reads `old_files`; no parser has a fuzz test; and `internal/platform` is outside the coverage gate.

**What stays out:** new behavior of phpv: nothing changes on screen. A fuzz test of the parser that part 21 adds for the support document, which part 21's own table test covers until a later part. Fuzzing on Windows, and fuzzing for longer than the `go-testing` skill says. Coverage gates for `home`, `phpexec`, `download`, `console`, `i18n` or `app`.

## Architecture

- **The busy wait belongs to the `Home`.** Every rename inside `PHPV_HOME` goes through the `Home`, which waits `home.Options.BusyWait`. `internal/home` and `internal/versions` call no rename with the fixed wait of `internal/platform`.
- **The app hands every wait over.** Each Service that `internal/app/app.go` builds gets the lock wait and the busy wait of `Deps`.
- **A fuzz test sits beside its parser,** in the `_test.go` of the parser's file, as the `go-testing` skill says, and CI runs them in a job of `.github/workflows/ci.yml`.
- **No production code changes** outside tasks 1 and 6, and task 6 only where a line of `internal/platform` cannot be tested as it is written.

## Technologies

- Go 1.27.5: its `testing` package, with `testing.F`, and `go test -fuzz`.
- No new module.

## Specification

The executor reads these before the first task:

- The skill `go-testing`: "Fakes instead of the real world", "Fuzz tests", "Fast tests" and "Coverage". It holds the rules of this plan.
- `docs/specs/core-and-config.md`: [Testing](../specs/core-and-config.md#testing) and [Workflows](../specs/core-and-config.md#workflows).
- The skills `plan-execution`, `go-architecture`, `go-code-style` and `git-workflow`.

## Global constraints

- One commit per task, on one branch, in the order of the tasks.
- Tests run with `GOMAXPROCS=6 go test -p 2`, never two suites at once.
- Parts 16, 17 and 20 are built first: their tests land before this part reads them. The lists of tests below were read on 2026-12-14; the executor searches again and treats every test of the same kind that those parts added.
- A task that changes a file of `.github/workflows` runs `go tool actionlint`.
- No task lowers a check: no `t.Skip` added to pass, no coverage threshold changed, no test deleted without one that proves the same.

## Sourced facts

- **`-fuzz` takes one target.** `go help testflag` of Go 1.27.5: `-fuzz regexp` must match exactly one fuzz test of exactly one package, and `-fuzztime` takes a duration or a count like `100x`.
- **The fixed wait.** `platform.BusyWait` is 2 seconds (`internal/platform/rename.go`, line 8), and `platform.Rename` waits it. `platform.RenameWithin` takes the wait.
- **The default lock wait** is 10 seconds (`internal/home/home.go`, line 20). `versionsService` and `composerService` of `internal/app/app.go` build their `Home` with `BusyWait` and no `LockWait`; `phpiniService` passes both.
- **Where the real PHP finds a DLL.** `internal/app/e2e_real_dll_search_test.go` shows, with PHP 8.5: with `extension_dir = "ext"` and `extension=curl`, PHP asks Windows for `ext\curl`, which Windows finds in the current folder when a file `ext\curl.dll` is there.
- **The coverage gate** is the `awk` program of the job `test-windows` of `.github/workflows/ci.yml`, whose `gated` list holds `phpbuild versions phpini composer setup doctor selfupdate`, with the threshold 85.

## Questions the executor answers first

1. **Task 3: in which order does the real PHP try the names of a DLL?** The fact above shows one case. Before task 3, the executor reads, with the real PHP 8.5 and a relative `extension_dir`, which file loads when both `<dir>\<name>.dll` and `<dir>\php_<name>.dll` exist in the folder of `php.exe` and in the current folder, and writes the order in the comment of the fake's search. The fake follows what the real PHP did.

## Libraries before code

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| Fuzzing | `testing.F` of the standard library, with `go test -fuzz` | Standard library | Native fuzzing covers a parser of text, saves its failing inputs as files of `testdata`, and adds no tool to pin. |
| The same | `github.com/dvyukov/go-fuzz` | Not added | Its own README sends new users to native fuzzing. |

No task adds a Go module.

## Pieces

| Piece | Package and file | What it does |
|---|---|---|
| Renames that wait the `Home`'s busy wait | `internal/home/aside.go`, `internal/home/atomic.go`, `internal/home/staging.go`, `internal/versions/update.go` | A test of a held file sets the wait. |
| The waits of each Service | `internal/app/app.go` | `versionsService` and `composerService` pass `Deps.LockWait`. |
| The fake's search of a DLL | `internal/phpexec/phpexectest/fakephp/startup.go` | Finds a DLL where the real PHP finds it. |
| Eight fuzz tests | `internal/phpbuild`, `internal/phpini`, `internal/composer`, `internal/selfupdate` | Prove that each parser ends for any input. |
| The job `fuzz` | `.github/workflows/ci.yml` | Fuzzes each target for the time the skill says. |
| The gate of `platform` | `.github/workflows/ci.yml` | Holds `internal/platform` at 85 %. |

## Tasks

### [x] Task 1: every wait of a test is the one the test sets

**Goal:** no test waits the 2 seconds of a busy rename or the 10 seconds of the lock, and two installs at once pass under load.

**Delivery:**

- Every rename that `internal/home` and `internal/versions` make inside `PHPV_HOME` waits the busy wait of its `Home`: the ones of `setAside`, `RetirePrevious`, `WriteFile`, `Staging.Commit` and the restore of `internal/versions/update.go`. With `home.Options.BusyWait` zero, each waits the 2 seconds of today.
- `versionsService` and `composerService` of `internal/app/app.go` build their `Home` with `LockWait: deps.LockWait`, as `phpiniService` does. The comment of `Deps.LockWait` names every command that waits it.
- **The tests that wait today** set a short busy wait and no longer take 2 seconds: `internal/phpini/apply_windows_test.go`, `internal/phpini/import_windows_test.go`, `internal/home/atomic_windows_test.go`, `internal/home/aside_windows_test.go`, `internal/versions/update_windows_test.go`, `internal/versions/remove_windows_test.go`, `internal/versions/commands_composer_windows_test.go` and `internal/app/update_windows_test.go`.
- `TestInstall_TwoAtOnceInstallTheVersionOnce` of `internal/app/install_test.go` gives its two runs a lock wait that outlasts an install on a loaded machine: 2 minutes, which a run that works never spends.
- `internal/selfupdate/replace.go` keeps `platform.Rename`: it renames outside `PHPV_HOME` and has no `Home`.

**Tests:**

- in `internal/home`: a held target with a `BusyWait` of 50 milliseconds makes `WriteFile`, `setAside`, `RetirePrevious` and `Staging.Commit` each fail in under 1 second, through `platformtest.TrapLongWait`, with the error of today;
- in `internal/app`: a second command of `phpv install`, and one of `phpv composer install`, that finds the lock held with `Deps.LockWait` of 50 milliseconds fails with the lock's error in under 1 second;
- `TestInstall_TwoAtOnceInstallTheVersionOnce` passes 20 times in a row with `go test -count=20 -run '^TestInstall_TwoAtOnceInstallTheVersionOnce$' ./internal/app`.

**Do not:** change `platform.BusyWait`, the default lock wait, or what a command prints when a wait runs out.

**Close:** the touched checks of `./internal/home/...`, `./internal/versions/...`, `./internal/phpini/...` and `./internal/app/...`, and the full checks.

**Check:**

```check
no-match internal/home /platform\.Rename\(/
no-match internal/versions/update.go /platform\.Rename\(/
no-match internal/app/app.go /home\.Options\{BusyWait/
```

### [x] Task 2: no test starts a text file as PHP, but one per package

**Goal:** the fast failure of Windows Server 2025, when several files that are not programs start at once, cannot happen in the suite.

**Delivery:**

- A test of a PHP that starts and fails uses `phpexectest.Refuse`. A test that needs only the path of a `php.exe` runs no step that starts it.
- Each of `internal/phpexec`, `internal/phpini`, `internal/composer`, `internal/versions` and `internal/app` keeps at most one test that starts a file that Windows cannot start, to prove what phpv says then. That test does not call `t.Parallel()`, and its comment says why.
- **The tests to change,** as read on 2026-12-14:
  - `internal/phpexec`: `TestPHP_AttachFailsWhenPHPCannotStart`, subtest `not_a_program`;
  - `internal/phpini`: the helper `breakPHP` of `matrix_settings_test.go` and the tests of a PHP that cannot start in `commands_ini_list_test.go`, `import_unedited_test.go`, `settings_get_test.go`, `settings_test.go` and `commands_ini_test.go`;
  - `internal/composer`: `TestLaunch_NamesAPHPThatCannotStart`, and the subtest `a_php_that_cannot_start` of `update_test.go`;
  - `internal/versions`: the helper `newFolder` of `list_test.go`, whose text `php.exe` the tests of `commands_composer_update_test.go` and `commands_composer_windows_test.go` start through `phpv update`;
  - `internal/app`: the helper `brokenPHP` of `composer_launcher_test.go`, and `TestIni_APHPThatDoesNotRunStopsTheCommandBeforeItWrites`.
- Each changed test proves what it proved: the same error code, the same text, the same files left alone.

**Tests:** the suite itself. Besides it, the executor runs `go test -count=5 ./internal/phpexec/... ./internal/phpini/... ./internal/composer/... ./internal/versions/... ./internal/app/...` once, and it passes.

**Do not:** delete an attack. Do not make a package's tests serial: only the one test that starts such a file leaves `t.Parallel()`.

**Close:** the touched checks of the five packages, and the full checks.

**Check:**

```check
matches internal/phpini/matrix_settings_test.go /phpexectest\.Refuse/
matches internal/versions/list_test.go /phpexectest\./
matches internal/app/composer_launcher_test.go /phpexectest\.Refuse/
```

### [x] Task 3: the fake PHP finds a DLL where the real one does

**Goal:** a fast test can plant a DLL in the current folder and see what the real PHP would load.

**Delivery:**

- `find` of `internal/phpexec/phpexectest/fakephp/startup.go` searches as question 1 found: the names in the order of the real PHP, with `.dll` added where Windows adds it, and a relative `extension_dir` looked up in the folders, and in the order, that the real PHP uses, the current folder included.
- With an absolute `extension_dir` the fake looks in that folder alone, as the real PHP does. phpv writes the relative `ext` and the full names of the DLLs, like `php_curl.dll`.
- A fast test in `internal/app` mirrors `TestRealPHP_ADLLPlantedAsExtCurlInTheCurrentFolderIsNeverLoaded`: with a `php.ini` of phpv (`extension_dir = "ext"`, `extension=php_curl.dll`), a DLL planted as `ext\curl.dll` in the working folder is not loaded; with a hand-written `php.ini` whose `extension_dir` is relative and that names `curl`, the fake loads it, as the real PHP does.

**Tests:** in `internal/phpexec/phpexectest/fakephp/startup_test.go`: one case per step of the order; a name with and without `.dll`; an absolute folder; a missing DLL gives the startup line of today. And the fast test above.

**Do not:** change what the fake prints for a DLL it cannot load. Do not change `internal/phpini`.

**Close:** the touched checks of `./internal/phpexec/...` and `./internal/app/...`, the real end-to-end tests, and the full checks.

**Check:**

```check
matches internal/phpexec/phpexectest/fakephp/startup.go /Getwd|current folder/
matches internal/app /func TestExt.*PlantedIn.*CurrentFolder|func Test.*PlantedAsExtCurl.*Fake/
```

### [x] Task 4: the real end-to-end test of `phpv setup` reads `old_files`

**Goal:** the migration's list of old files is checked against a real installation.

**Delivery:**

- `assertRealMigration` of `internal/app/e2e_real_setup_test.go` checks `old_files` of the `--json` document: the paths of `phpv.ps1` and `phpv.cmd` of the PowerShell installation that the test builds, in the order of the spec; and an empty list for a layout that has neither.
- The test still passes with `go test -tags e2e -count=1 -run '^TestRealPHP_SetupMigrates' ./internal/app`.

**Tests:** the one above.

**Do not:** change `internal/setup`. A difference between the document and the spec is a debt of this plan, not a fix of this task.

**Close:** the real end-to-end tests of `phpv setup`, and the full checks.

**Check:**

```check
contains internal/app/e2e_real_setup_test.go "old_files"
```

### [x] Task 5: the parsers of outside text have fuzz tests, and CI runs them

**Goal:** each parser of text that phpv did not write ends, with a result or an error, for any input.

**Delivery:** eight fuzz tests, each in the `_test.go` of its parser's file, with the seeds the skill asks for:

| Fuzz test | Package and file | Parser | Property, besides ending without a panic |
|---|---|---|---|
| `FuzzParse` | `internal/phpbuild/index_test.go` | `Parse` | Every build of the index has a version that `ParseVersion` accepts and a checksum of 64 hexadecimal characters. |
| `FuzzParseReleasesJSON` | `internal/phpbuild/releases_json_test.go` | `parseReleasesJSON` | The same. |
| `FuzzSPDXSum` | `internal/phpbuild/spdx_test.go` | `spdxSum` | A checksum it returns is 64 hexadecimal characters. |
| `FuzzParseLayer` | `internal/phpini/layer_file_test.go` | `parseLayer` | A layer it accepts parses again, to the same layer, after phpv writes it. |
| `FuzzSetSetting` | `internal/phpini/layer_edit_test.go` | `setSetting` | A text it returns parses with `parseLayer`, and holds the value it set. |
| `FuzzReadIni` | `internal/phpini/ini_file_test.go` | `readIni` | None. |
| `FuzzProjectExtensions` | `internal/composer/project_test.go` | `ProjectExtensions`, over a `composer.json` and a `composer.lock` | Every name it returns is lowercase and has no `ext-` at its start. |
| `FuzzFindZip` | `internal/selfupdate/release_test.go` | `findZip` | A release it returns has a checksum of 64 hexadecimal characters and a file name that the pattern of a release zip accepts. |

- A property that the parser does not hold today is a bug: the executor fixes the parser in this task, with the failing input saved under `testdata/fuzz/<FuzzX>/`, and names the fix in its report.
- `.github/workflows/ci.yml` gains the job `fuzz`, on `ubuntu-latest`, with the permissions and the pinned actions of the other jobs: it runs each of the eight targets with the command of the `go-testing` skill, for 20 seconds each. The job `ci` requires it.
- When a target fails in CI, the job's log holds the failing input, as `go test` prints it.

**Tests:** the eight fuzz tests. Each passes `go test -run '^FuzzX$'` over its seeds, and each ran on purpose for 2 minutes before the commit, with no failure left.

**Do not:** fuzz the network, the registry or a file of the machine: `FuzzProjectExtensions` writes its two files in `t.TempDir()`. Do not add a fuzz test of a parser this table does not name.

**Close:** the touched checks of the four packages, `go tool actionlint`, and the full checks.

**Check:**

```check
matches internal/phpbuild/index_test.go /^func FuzzParse\(/
matches internal/phpbuild/releases_json_test.go /^func FuzzParseReleasesJSON\(/
matches internal/phpbuild/spdx_test.go /^func FuzzSPDXSum\(/
matches internal/phpini/layer_file_test.go /^func FuzzParseLayer\(/
matches internal/phpini/layer_edit_test.go /^func FuzzSetSetting\(/
matches internal/phpini/ini_file_test.go /^func FuzzReadIni\(/
matches internal/composer/project_test.go /^func FuzzProjectExtensions\(/
matches internal/selfupdate/release_test.go /^func FuzzFindZip\(/
matches .github/workflows/ci.yml /-fuzztime/
```

### [x] Task 6: `internal/platform` holds 85 % coverage, and the gate says so

**Goal:** the package that talks to Windows is held to the coverage of the feature packages.

**Delivery:**

- The executor reads the coverage of `internal/platform` from a run of `go test -cover ./internal/platform/...` on Windows, and writes tests for what no test runs, as attacks: the error paths of the registry, the junction, the lock, the signature and the version resource, each reached with a real input that Windows refuses.
- A line that no input reaches, like the failure of a call that Windows never fails, is not chased: the executor lists each in its report, and the package still reaches 85 %.
- The `gated` list of the coverage gate of `.github/workflows/ci.yml` gains `platform`.
- The gate reads the run of the job `test-windows`, so the 85 % counts the Windows files of the package.

**Tests:** the new ones of `internal/platform`. An elevated one calls `skipUnlessElevated`.

**Do not:** lower the threshold, or exclude a file from the profile. Do not add a seam to production code only to reach a line: a test double for a Windows call is a debt to report, not a change of this task.

**Close:** the touched checks of `./internal/platform/...`, `go tool actionlint`, the coverage run, and the full checks.

**Check:**

```check
matches .github/workflows/ci.yml /gated="phpbuild versions phpini composer setup doctor selfupdate platform"/
```

## Debts

- Task 5: the table says every build of `Parse` has a checksum of 64 hexadecimal characters, but the builds that only the archives list give have none by design, so `FuzzParse` accepts an empty checksum or 64 hexadecimal characters, and `FuzzParseReleasesJSON`, whose feed always has one, requires it.
- Task 6: no test double exists for the Windows calls of `internal/platform`, so the failure of `RunElevated`'s UAC prompt, of `Editor.Open`'s default editor, of the `Close*` calls of the signature check, of `GetFileVersionInfo`, of the token and DACL calls of the private folder and of the broadcast stays unreached; each line is listed in the report of the task.
- Task 6: `throwawayUserEnv` of `internal/platform/user_env_windows_test.go` and `platformtest.NewUserEnvKey` create the same throwaway registry key twice over.
- Task 6: the elevated-only tests of `internal/platform` (`RunElevated`, the symlink ones) count only in the coverage of the CI job `test-windows`, so a run on a machine without administrator rights reads a lower number.
- Task 3: the fake reads the folder of `php.exe` and the current folder, but not the system folders or the folders of `PATH` that the real PHP reads after them, so that what a test sees never depends on the `PATH` of the machine that runs it, where a PHP of the user would load the DLLs that a test leaves out.
- Task 1: the restore in `internal/versions/update.go` renames through the wait the run sets, but no test fails when it uses another one: the held-file case it would need runs against the real rename wait only.
