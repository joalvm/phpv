# 20. A sharper doctor and `ext sync`

**Goal:** `phpv doctor` names the real cause in the cases where it now points at the wrong file or says `ok`, and `phpv ext sync` gets a project as far as it can. Today the doctor starts PHP twice; it blames the registry for a `php-cli.ini` beside `php.exe`; it says "run `phpv ext sync`" for an extension that is on and whose DLL fails to load; it says `ok` for a `PATH` entry that pins one version past `phpv use`; `phpv setup` calls phpv's own PHP "another PHP" when the `PATH` spells it with an 8.3 short name; and `phpv ext sync` writes nothing when one of ten extensions does not load.

**What stays out:** installing an extension from PECL (sub-project 2). Finding which library a DLL lacks: PHP's own line is the reason phpv shows. Removing a `php-cli.ini`, a `PATH` entry or a registry value: the doctor reports and never changes. A new doctor check: part 19 adds `home_access`.

## Architecture

- **One start, one piece.** `internal/phpexec` gains the start that reports what the doctor needs, and `internal/doctor` runs it once for `php_ini_read` and `project_extensions`. Both checks keep their own file and their own verdict.
- **One rule for a DLL.** `internal/phpini` owns what a build's extension DLL is; `internal/doctor`, which already imports `internal/phpini`, asks it. The doctor keeps no copy of the file name `php_<name>.dll`.
- **The startup line is read in one place.** `internal/phpexec` turns a startup line into the extension it names; the doctor and `phpv ext sync` both ask it.
- **The partial sync stays inside the lock** of `Service.SyncExtensions`, and writes through `setExtensions`, as today.

## Technologies

- Go 1.27.5 and its standard library. No new module.
- PHP 8.5 for the real end-to-end tests, as `.github/workflows/e2e-real.yml` runs them.

## Specification

The executor reads these before the first task:

- `docs/specs/core-and-config.md`: in [Versions](../specs/core-and-config.md#versions), the rows `php_in_path`, `php_ini_read` and `project_extensions` and the paragraphs "One start of PHP" and "An extension that does not load"; [The user PATH](../specs/core-and-config.md#the-user-path), step 2; [`phpv ext sync`](../specs/core-and-config.md#phpv-ext-sync), step 5; [Writing safely](../specs/core-and-config.md#writing-safely), steps 4 and 5; and step 4 of `phpv setup`. They hold every contract of this plan.
- The skills `plan-execution`, `go-architecture`, `go-code-style`, `go-testing` and `git-workflow`.

## Global constraints

- One commit per task, on one branch, in the order of the tasks.
- Tests run with `GOMAXPROCS=6 go test -p 2`, never two suites at once.
- Part 16 is built first: it bounds the time of the PHP that the doctor starts. The executor reads `internal/phpexec` and `internal/doctor` as part 16 left them, and the one start of task 1 keeps that bound.
- No test starts a text file as `php.exe`: a PHP that fails is `phpexectest.Refuse`, and a PHP that prints startup lines is the fake PHP with its fixtures.
- Every new text has its key in `internal/i18n/locales/en` and `internal/i18n/locales/es`, in the same commit.
- The real end-to-end tests of a task run with `go test -tags e2e -count=1 -run '^TestRealPHP_' ./internal/app`, on purpose, when the task says so.

## Sourced facts

- **`php-cli.ini` wins.** `main/php_ini.c` of PHP 8.5 (branch `PHP-8.5` of `php/php-src`, read on 2026-12-14) builds its search path in this order: `PHPRC`, the registry, the current folder unless the program asks to skip it, the folder of the program, the default folder (lines 487 to 537). It opens `php-%s.ini`, with the name of the program type, in that path first (lines 579 to 582), and `php.ini` after (line 591). `sapi/cli/php_cli.c`, line 1337, skips the current folder for `php.exe`. So a `php-cli.ini` beside `php.exe` is read in place of the `php.ini` beside it.
- **PHP's lines for a library it cannot load.** `ext/standard/dl.c` of the same branch, line 165: `Unable to load dynamic library '%s' (tried: %s (%s), %s (%s))`. `main/php_ini.c`, line 365: `Failed loading Zend extension '%s' (tried: %s (%s), %s (%s))`. The first `%s` is the value as the `php.ini` writes it, which phpv writes as `php_<name>.dll` ([Rendering php.ini](../specs/core-and-config.md#rendering-phpini)).
- **One start gives the same data.** On 2026-12-14, with PHP 8.5.13 on Windows 11, one `php -r` run that printed `php_ini_loaded_file()`, `php_ini_scanned_files()` and `get_loaded_extensions()` gave the same `php.ini` as `php --ini` and the same module names as `php -m`, `Zend OPcache` included.
- **`filepath.SplitList` of Go 1.27.5 on Windows** keeps a `;` between double quotes inside its entry, and returns each entry without its quotes (`src/path/filepath/path_windows.go`, `splitList`).

## Questions the executor answers first

Nobody checked these two. Each is answered before the first line of its task, with the real PHP 8.5 that the real end-to-end tests install:

1. **Task 1: how does the one start print a path with a letter beyond ASCII?** `php --ini` prints it in the ANSI code page, which `platform.FromANSI` reads today. The executor reads what its one start prints for a `PHPV_HOME` with `ñ` in its path, and decodes that. The real end-to-end test of task 1 proves the answer.
2. **Task 2: does `get_loaded_extensions()` leave out an extension whose DLL failed to load?** The executor turns on an extension whose DLL is a text file in the `ext` folder of a real PHP, and reads the startup line and the modules of that one start. If the extension is listed as loaded, the executor stops and reports to the orchestrator.

## Libraries before code

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| Splitting the user `PATH` | `filepath.SplitList` of the standard library | Not used | It strips the quotes, and phpv writes each entry back as it read it. The split is own code of a few lines that keeps them. |
| Everything else | The standard library and the packages of phpv | Standard library | No piece of this plan needs more. |

No task adds a Go module.

## Pieces

| Piece | Package and file | What it does |
|---|---|---|
| `Report`, `PHP.Report` | `internal/phpexec/report.go` | One start of PHP as a shell starts it: its loaded `php.ini`, its other `.ini` files, its modules and its startup lines. |
| `NotLoaded` | `internal/phpexec/not_loaded.go` | Reads, from a startup line, the library that PHP could not load. |
| `HasExtensionDLL` | `internal/phpini/dlls.go` | Says whether a build has the DLL of an extension, by the rule of `phpv ext sync`. |
| The pinned version | `internal/doctor/path.go` | Tells the `php.exe` of a version folder from the one of `current`. |
| The split of the user `PATH` | `internal/platform/user_env_windows.go` | Keeps a quoted `;` inside its entry. |
| phpv's own PHP | `internal/setup/other_php.go` | Tells a program inside `PHPV_HOME` by its file. |
| `NotLoadedExtension`, `SyncResult.NotLoaded` | `internal/phpini/sync.go` | The extensions that a sync left out, with PHP's line. |

## Tasks

### [x] Task 1: the doctor starts PHP once, and names a `php-cli.ini`

**Goal:** `phpv doctor` starts the active PHP one time, and a `php-cli.ini` that PHP reads in place of the `php.ini` of phpv gets the hint that fixes it.

**Delivery:**

- `internal/phpexec/report.go` holds the type `Report`, with `Ini LoadedIni`, `Modules []string` and `Problems []string`, and the method `(PHP) Report(ctx context.Context) (Report, error)`.
  - It starts PHP once, with no `-n` and no `-c`, in the environment of the `PHP`, with the four `-d` flags of step 4 of "Writing safely" and nothing else that changes what PHP reads or loads. How it asks PHP for the data is the executor's choice.
  - `Ini` and `Modules` hold what `php --ini` and `php -m` of the same PHP report: the same file, the same additional files in the same order, the same scan folders, the same module names.
  - `Problems` holds the startup lines, by the rule that `CheckStartup` uses to tell one. A PHP that starts and prints such lines is a `Report`, not an error.
  - A PHP that does not start, or that exits with another code than 0, is a `*StartupError` with `Shell` true, as `LoadedIni` returns today.
- `LoadedIni` and `LoadedModules` of `internal/phpexec/shell.go` are deleted, with what only they use, when no caller is left: `go tool deadcode -test ./...` decides.
- The fake PHP of `internal/phpexec/phpexectest` answers the one start from the fixtures that answer `--ini` and `-m` today.
- `internal/doctor`: `php_ini_read` and `project_extensions` share one `Report` of one `Service.Run`. A PHP that does not start gives both checks the result of today, `php_not_starting`.
- **The hint of "another file"** of `php_ini_read`, in this order:
  1. the loaded file is named `php-cli.ini`, whatever the case: the new key `doctor.php_ini_read_cli_hint`, which says that PHP reads a `php-cli.ini` in place of any `php.ini`, and to delete or rename that file;
  2. otherwise, `PHPRC` is set: the hint of today;
  3. otherwise: the registry hint of today.

**Tests:**

- in `internal/phpexec/report_test.go`, with the fake PHP: the file, the additional files and the modules of a plain start; a start with startup lines gives them in `Problems` and still its data; `Refuse` gives a `*StartupError`; a cancelled context stops it; the run log of `phpexectest.WatchRuns` shows one start;
- in `internal/doctor`: one `Service.Run` starts PHP once; a loaded `php-cli.ini` and a loaded `PHP-CLI.INI` get the new hint, with `PHPRC` set and unset; another file with `PHPRC` set gets the `PHPRC` hint; a `PHP_INI_SCAN_DIR` that names a folder with no `.ini` file is `ok`;
- a real end-to-end test, in `internal/app` under the tag `e2e`: with a `PHPV_HOME` whose path has a space and `ñ`, `php_ini_read` is `ok`; with a `php-cli.ini` beside the real `php.exe`, it is a problem with the new hint.

**Do not:** change `CheckStartup`, `Modules`, `Settings` or `Script`. Do not change the verdict of `project_extensions`: task 2 does.

**Close:** the touched checks of `./internal/phpexec/...`, `./internal/doctor/...` and `./internal/app/...`, the real end-to-end tests, and the full checks.

**Check:**

```check
tested internal/phpexec/report.go
no-match internal/doctor /\.LoadedIni\(/
no-match internal/doctor /\.LoadedModules\(/
matches internal/i18n/locales/en/doctor.toml /^php_ini_read_cli_hint = /
matches internal/i18n/locales/es/doctor.toml /^php_ini_read_cli_hint = /
```

### [x] Task 2: `project_extensions` gives PHP's reason for an extension that does not load

**Goal:** for an extension that is on and whose DLL fails to load, the doctor shows PHP's own line, and no longer says to run `phpv ext sync`.

**Delivery:**

- `internal/phpexec/not_loaded.go` holds `NotLoaded(line string) (library string, ok bool)`: for a startup line that holds `Unable to load dynamic library '<library>'` or `Failed loading Zend extension '<library>'`, the text between the first pair of single quotes after those words; `ok` is false for any other line.
- `internal/phpini/dlls.go` gains `HasExtensionDLL(extDir, name string) (bool, error)`: true when `phpv ext sync` would find the DLL of `name` in that folder, a `php_<name>.dll` that exports what PHP looks for. A folder that does not exist has none, with no error. A DLL that cannot be read is an error.
- `internal/doctor/project.go` asks `HasExtensionDLL`, and holds no file name of its own: its `hasDLL` goes.
- **A library names an extension** when it is the extension's name or `php_<name>.dll`, whatever the case.
- **The new result** of `project_extensions`: while the project asks for an extension that a line of `Report.Problems` names so, the check is a problem with the new key `doctor.project_extensions_not_loading`, whose message names the version and those extensions, sorted and joined with a comma and a space. Its items are PHP's lines, in the order PHP printed them. Its hint is the new key `doctor.project_extensions_not_loading_hint`: the line of PHP says why, and the user puts that right or turns the extension off with `phpv ext disable`. The extensions that are off, and the ones with no DLL, are not reported in that run.
- With no such extension, the four results of today stay.

**Tests:**

- in `internal/phpexec/not_loaded_test.go`: both texts of the sourced facts, with a name, with `php_<name>.dll` and with a full path; a warning that names no library; a line with one single quote; an empty line;
- in `internal/phpini`: `HasExtensionDLL` for a DLL with the exports, a text file named `php_<name>.dll`, a missing DLL and a missing folder;
- in `internal/doctor`: a project that asks for `pdo_firebird`, which is on and does not load, and for `redis`, which has no DLL: only `pdo_firebird` is reported, with PHP's line; a line that names an extension the project does not ask for changes nothing; a text file named `php_<name>.dll` counts as no DLL; `PHP_REDIS.DLL` in a line names `redis`;
- in `internal/app`: the report and the `--json` document of that problem, in English and in Spanish.

**Do not:** read which library the DLL lacks. Do not change what `phpv ext sync` does: task 5 does.

**Close:** the touched checks of `./internal/phpexec/...`, `./internal/phpini/...`, `./internal/doctor/...` and `./internal/app/...`, and the full checks.

**Check:**

```check
tested internal/phpexec/not_loaded.go
matches internal/phpini/dlls.go /^func HasExtensionDLL\(/
no-match internal/doctor/project.go /"php_"/
matches internal/i18n/locales/en/doctor.toml /^project_extensions_not_loading = /
matches internal/i18n/locales/es/doctor.toml /^project_extensions_not_loading = /
matches internal/i18n/locales/en/doctor.toml /^project_extensions_not_loading_hint = /
matches internal/i18n/locales/es/doctor.toml /^project_extensions_not_loading_hint = /
```

### [x] Task 3: `php_in_path` reports a pinned version, and a quoted `;` stays in its entry

**Goal:** a `PATH` entry for the folder of one version is a problem, an `ok` shows the path that the terminal runs, and a folder with a `;` in its name is one entry of the user `PATH`.

**Delivery:**

- **The pinned version,** in `internal/doctor/path.go`, judged before every other result of `php_in_path`: when the first `php` that the `PATH` finds is the `php.exe` of an installed version, and the folder that holds it is that version's folder below `versions` and not the `current` link, the check is a problem. Its message is the new key `doctor.php_in_path_pinned`, which names that path; its item is that path; its hint is the new key `doctor.php_in_path_pinned_hint`: remove that folder from the `PATH`, run `phpv setup`, then open a new terminal.
  - It holds for the active version and for any other installed one.
  - The two folders are told apart by their file, not by their text: `current` under another spelling, like an 8.3 short name of a folder above it, is still `current`, and a version folder under another spelling is still pinned.
- **An `ok`** of `php_in_path` and of `composer_in_path` names the program by the path that the `PATH` found it at, not by the path that phpv would write.
- **The split of the user `PATH`,** in `internal/platform/user_env_windows.go`: a `;` between double quotes belongs to its entry. Each entry is written back as it was read, with its quotes. The folder that an entry names is still compared without them. An odd double quote opens a quoted run that ends with the value.

**Tests:**

- in `internal/doctor`, on Windows: the active version's folder first in the `PATH` is pinned; another installed version's folder first is pinned; `current` first is `ok`; `current` spelled through the 8.3 short name of a parent folder is `ok`, and the message holds that spelling; a version folder spelled that way is pinned; a foreign PHP first keeps the result of today;
- in `internal/platform/user_env_windows_test.go`: a `PATH` with `"C:\a;b";C:\c` has two entries; `PrependPath` writes them back unchanged after the new folder; `RemoveFromPath` and `HasPathFolder` find `C:\a;b` with and without quotes; an odd quote loses no character;
- in `internal/app`: the report of a pinned version, in English and in Spanish.

**Do not:** change `composer_in_path` beyond its `ok` path. Do not change `platform.FindPrograms`.

**Close:** the touched checks of `./internal/doctor/...`, `./internal/platform/...` and `./internal/app/...`, and the full checks.

**Check:**

```check
matches internal/i18n/locales/en/doctor.toml /^php_in_path_pinned = /
matches internal/i18n/locales/es/doctor.toml /^php_in_path_pinned = /
matches internal/i18n/locales/en/doctor.toml /^php_in_path_pinned_hint = /
matches internal/i18n/locales/es/doctor.toml /^php_in_path_pinned_hint = /
no-match internal/platform/user_env_windows.go /strings\.Split\(raw, ";"\)/
```

### [x] Task 4: `phpv setup` tells phpv's own PHP by its file

**Goal:** `phpv setup` no longer warns about phpv's own PHP when the `PATH` spells its folder another way.

**Delivery:**

- `otherPHP` of `internal/setup/other_php.go`: a program is inside `PHPV_HOME`, and is not another PHP, when a folder above it is the `PHPV_HOME` folder itself by its file, whatever its spelling.
- A program whose path Windows cannot read is outside: it is listed, as today.
- The order of the list, and its `--json` field `other_php`, do not change.

**Tests:** in `internal/setup/other_php_windows_test.go`:

- a `PATH` entry that spells `current` through the 8.3 short name of a parent folder: no warning. The test skips when the volume of `t.TempDir()` gives no short name;
- the same folder in another case, and with a trailing `\`: no warning;
- a PHP in a folder beside `PHPV_HOME` whose name starts with the name of `PHPV_HOME`: a warning;
- a `PATH` entry whose folder does not exist: nothing listed and no error.

**Do not:** change the text of the warning, or what `phpv doctor` reports.

**Close:** the touched checks of `./internal/setup/...`, and the full checks.

**Check:**

```check
matches internal/setup/other_php_windows_test.go /[Ss]hortName|ShortPath|8\.3/
```

### [x] Task 5: `phpv ext sync` turns on what loads and reports what does not

**Goal:** an extension that PHP cannot load no longer keeps the rest of a project's extensions off.

**Delivery:**

- `internal/phpini/sync.go` gains the type `NotLoadedExtension`, with `Name string` as `"name"`, `Version string` as `"version"` and `Reason string` as `"reason"`, PHP's line; and `SyncResult` gains `NotLoaded []NotLoadedExtension` as `"not_loaded"`, never nil, sorted by name and then by version as numbers.
- **The rule,** which is step 5 of [`phpv ext sync`](../specs/core-and-config.md#phpv-ext-sync): the check of the new `php.ini` of each target version runs before any write, as today. When it fails, phpv reads its startup lines with `phpexec.NotLoaded`. A name that this run turns on, and that a line names, is left out for every target version, and phpv checks again without it. It repeats until PHP starts clean, or until a failed check names no name of this run.
  - **Clean:** phpv writes the rest, as `setExtensions` writes today. `NotLoaded` holds one entry for each name left out and each version whose line named it.
  - **A failed check that names no name of this run** stops the command as today, with `php_startup_failed` and nothing written.
  - **Every name left out:** nothing is written, and the result holds them.
- **Output.** For each entry, one line on stderr with the new key `phpini.notice_not_loaded`, which names the extension, the version and PHP's line, after the lines of today. With `--json`, the document holds `not_loaded`, and stderr is empty.
- **Exit code.** 1 when `NotLoaded` holds an entry, with no error line and no error document; the result is printed first. 0 otherwise.
- **`--dry-run`** starts no PHP: its `not_loaded` is an empty list.
- `phpv ext enable` does not change: one extension that does not load still stops it.

**Tests:** with the fake PHP, whose fixtures make an extension fail to load in one version:

- in `internal/phpini`: three names, one that fails in 8.4 only: the other two are on in every target version, the failed one is on in none, and `NotLoaded` has one entry, for 8.4, with PHP's line; two names that fail: both left out, after no more than three checks of a version; a name that was on before the run and fails: `php_startup_failed`, and no file changes; a warning that names no library: the same; every name fails: no write, no backup, and every name in `NotLoaded`; no layer, `php.ini` or backup changes when the command stops;
- in `internal/phpini` and `internal/app`: the text in English and in Spanish, the `--json` document, and exit code 1; a sync where everything loads prints `"not_loaded": []` and exits 0; `--dry-run` prints `"not_loaded": []`;
- a real end-to-end test, in `internal/app` under the tag `e2e`: a project asks for `curl` and for a second extension, whose DLL the test replaces with a text file. `curl` is on afterwards, and the second extension is reported as needing PECL, because a text file exports nothing: it is not in `not_loaded`.

**Do not:** change `needs_pecl` or `built_in`. Do not retry a rename that fails. Do not turn off an extension that was on before the run.

**Close:** the touched checks of `./internal/phpini/...` and `./internal/app/...`, the real end-to-end tests, and the full checks.

**Check:**

```check
matches internal/phpini/sync.go /json:"not_loaded"/
contains internal/app/testdata/TestExtSync_PrintsTheResultAsADocument.golden "not_loaded"
matches internal/i18n/locales/en/phpini.toml /^notice_not_loaded = /
matches internal/i18n/locales/es/phpini.toml /^notice_not_loaded = /
```

### [x] Task 6: `PHPError` says what PHP was read for, and the doctor reads PHP's paths right

**Goal:** the Go error of a PHP that did not run says what its user text says, and a fast test holds the encoding of the paths PHP prints.

**Delivery:**

- `PHPError.Error()` of `internal/phpini/errors.go` names the modules and the settings, as the text of `php_failed` does.
- A fast test, in `internal/doctor`, of a PHP that prints the path of its `php.ini` with a letter beyond ASCII, in the encoding that question 1 found: `php_ini_read` is `ok` and its message shows the letter. The fake PHP gains the fixture that makes it print so.

**Tests:** the two above, and in `internal/phpini`: the text of `PHPError.Error()` for a version and a cause.

**Do not:** change the code `php_failed`, its message key or its hint.

**Close:** the touched checks of `./internal/phpini/...`, `./internal/doctor/...` and `./internal/phpexec/...`, and the full checks.

**Check:**

```check
no-match internal/phpini/errors.go /did not run to read its settings/
matches internal/phpini/errors_test.go /modules and settings/
```

## Debts

- `CheckStartup` in `internal/phpexec/php.go` repeats the four `-d` flags that `internal/phpexec/report.go` holds; the plan forbids touching `CheckStartup`, so one owner for the flags waits for a later part.
- A user `php.ini` that lists `php_ini_loaded_file`, `php_ini_scanned_files` or `getenv` in `disable_functions` makes the one start report no `php.ini` and no scan folder, where `php --ini` was unaffected; `-d disable_functions=` would fix it but departs from the four flags of the spec.
- PHP prints a third line for a library it will not load, `Can't load module '<path>' as it's linked with 0.0, but the core is linked with 14.44`, which `phpexec.NotLoaded` does not read, so `phpv ext sync` stops with `php_startup_failed` for such a DLL, as it does for any warning that names no library; seen with a synthetic PE that exports `get_module`.
- A startup line that holds a path beyond ASCII reaches `php_startup_failed` as PHP printed it, in the ANSI code page, so the message of the error shows an invalid byte where `ñ` was; only the lines of the doctor's one start are decoded per line.
- The text report of `phpv doctor` prints each check's message and hint only, so PHP's own line for an extension that does not load shows with `--json` (`items`) or with `php --version`, which the hint names.
- The two doctor tests of a path with an `ñ` in the ANSI code page skip on a machine whose code page reads the byte `0xF1` as another letter, since the fake PHP prints Windows-1252 and `platform.FromANSI` reads the code page of the machine; the decode itself runs on every machine.
