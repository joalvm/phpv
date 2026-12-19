# Part 26: What PHP really loads

**Goal:** what phpv says about an extension is what the PHP of each installed version does with it. `phpv ext list [text]` prints one table of every extension with its state in each version, `phpv list` counts the extensions that each PHP loads, and `phpv ext enable` and `disable` with `--php` keep a version layer small, so `phpv ext reset` leaves.

**Architecture:**

- `internal/phpini` reads, for each installed version, what its build holds (`php -n -m`), what it loads with its own `php.ini` (`php -c <php.ini> -m`), the DLLs of its `ext` folder and what the layers turn on, and gives each extension one of six states.
- `phpv ext list` prints that reading, and `internal/versions` counts with it for `phpv list`.
- The matrix of layers (`ExtensionMatrix` in `internal/phpini/matrix.go`) stays for the full screen and `internal/project`, which parts 29 and 30 move off it.

**Technologies:** Go and the modules of `go.mod`, with no new module.

**Specification:**

- [core-and-config.md](../specs/core-and-config.md): [D18](../specs/core-and-config.md#d18-phpv-shows-what-php-loads-not-its-layers), and [Extensions](../specs/core-and-config.md#extensions) under Commands, which holds the six states and the order they are checked in, the rows, the count, the text, the warning, the `--json` document and how a version layer stays small.
- [terminal.md](../specs/terminal.md#every-other-command): the rows of `phpv list`, `phpv ext list [text]` and `phpv ext enable`, `disable`.
- The approved screens `ext-list`, `list` and `ext-enable` in `docs/specs/screens`.
- The skills `go-architecture`, `go-code-style`, `go-testing`, `terminal-design`, `plan-execution` and `git-workflow`.

**Global constraints:**

- The branch is `feat/what-php-loads`, which holds this plan and the screens `ext-list` and `list` as the owner approved them. `TestScreens_ExtList` in `internal/phpini` is red from the first commit, and task 2 makes it green. `TestScreens_List` stays green, because `consoletest.Screen` reads every number as one 0 and the screen `list` changes only its numbers. One commit per task. No push: the orchestrator pushes and opens the pull request.
- Tests on this machine run with `-p 2` and `GOMAXPROCS=6`, one `go test` at a time.
- The full screen, `phpv sync`, `phpv doctor`, `phpv ini *` and `internal/project` keep reading the matrix of layers. This part changes only their texts that name `phpv ext reset`.
- `README.md`, `README.es.md` and the specs belong to the orchestrator, who changes them after the review.

## Libraries

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| Run PHP for its modules | `phpexec.PHP.Modules` in `internal/phpexec/php.go` | Use it | It runs `php -n -m` with an empty `ini` and `php -c <ini> -m` otherwise, without `PHPRC` or `PHP_INI_SCAN_DIR`, and reads the names after `[PHP Modules]` and `[Zend Modules]` once each, so the startup lines of a DLL that does not load do not stop it. |
| Names of modules | `phpexec.ExtensionNames` in `internal/phpexec/extension_name.go` | Use it | It reads `Zend OPcache` as `opcache`, and every name in lowercase, as the DLLs are named. |
| DLLs of a build | `readDLLs` in `internal/phpini/dlls.go` | Use it | It finds the DLLs as `php.ini` loads them, by their exports. |
| The layers | `ReadLayer` and `layerState` in `internal/phpini` | Use them | They read what a layer says of an extension, as the matrix reads it. |
| The table | `console.Table` in `internal/console/block.go` | Use it | Its columns, three spaces apart and as wide as their widest cell, are the ones of the screen `ext-list`. |
| Fake PHP in tests | `phpexectest.BuildIn`, `LeaveOut`, `CannotLoad` and `Refuse` in `internal/phpexec/phpexectest` | Use them | They change what the fake PHP lists for `php -n -m`, make a module fail to load, and make PHP not start. |
| A new dependency | none | None | Nothing here needs code that phpv lacks. |

## Pieces

| Piece | Package | File | Does |
|---|---|---|---|
| `LoadState`, `LoadedExtensions`, `LoadedRow` | `phpini` | `loaded.go` (new) | The states, the reading and its `--json` document. |
| `Service.LoadedExtensions` | `phpini` | `loaded.go` | Reads the state of every extension in each version from its PHP. |
| `phpv ext list [text]` | `phpini` | `commands_ext_list.go` | Prints the reading as the screen `ext-list`. |
| `Service.extensionCounts` | `versions` | `list.go` | Counts what each version's PHP loads, for `phpv list`. |
| A small version layer | `phpini` | `extensions.go` | Writes in a version layer only what differs from the global layer. |

## Facts

- **What a build holds.** On 2026-12-17, `php -n -m` of the official builds for Windows x64, NTS, Visual C++ 2022, listed 27 modules for PHP 8.4.28 and 30 for PHP 8.5.13. PHP 8.5.13 lists `Zend OPcache` under `[PHP Modules]` and again under `[Zend Modules]`, and also `lexbor` and `uri`; PHP 8.4.28 lists none of the three. The `ext` folder of 8.4.28 holds `php_opcache.dll`, and the one of 8.5.13 does not.
- **A DLL that does not load.** PHP prints a startup line for it, keeps starting, exits with 0, and `php -m` does not list it ([Writing safely](../specs/core-and-config.md#writing-safely), and `phpexectest.CannotLoad`).

## Tasks

### [x] Task 1: Read the state of every extension from PHP

- **Goal:** phpv can tell, for each installed version, whether its PHP has an extension built in, loads it, cannot load it, has it off, lacks it while the layers turn it on, or does not have it.
- **Delivery:**
  - `LoadState` in `internal/phpini/loaded.go`, a string with six values, whose text is their `--json` value: `built_in`, `active`, `not_loaded`, `off`, `missing` and `absent`.
  - `LoadedExtensions`, the document: `versions`, the minor versions sorted as numbers; `loaded`, a map from each of them to how many of its extensions are `built_in` or `active`; and `extensions`, a list of `LoadedRow` sorted by name. `LoadedRow` has `name` and `states`, a map from each version to its `LoadState`.
  - `(*Service).LoadedExtensions(ctx context.Context, version string) (LoadedExtensions, error)`: every installed version when `version` is empty, and that version alone otherwise, with the errors of `Service.target`. For each version it runs `Modules(ctx, "")` and, when the version's `php.ini` exists, `Modules(ctx, <its php.ini>)`; it reads the DLLs of its `ext` folder, where a folder that does not exist holds none, and the global layer and its own layer. Each name gets the first state that holds, in the order and with the rules of [Extensions](../specs/core-and-config.md#extensions). A PHP that does not run is a `*PHPError` with its version, and no document.
  - The rows are the names of [Extensions](../specs/core-and-config.md#extensions), each as `phpexec.ExtensionName` reads it. With no version installed, the document has no version and no row, and runs no PHP.
- **Tests:**
  - Two versions with the six states: a module built into one and a DLL that is off in the other, like `opcache`; a DLL a layer turns on (`active`); a DLL a layer turns on that cannot load (`phpexectest.CannotLoad`, `not_loaded`); a DLL that the global layer turns on and the version layer turns off (`off`); a name the global layer turns on whose DLL one build lacks (`missing`); and a name that only the other version has (`absent`).
  - `loaded` of each version is how many rows are `built_in` or `active` in it, and a module that `php -m` lists twice counts once.
  - With a version, the document has that version alone; one that is not installed is the error of `Service.target`.
  - A version without `php.ini` gives its modules as `built_in` and each DLL as `off`, or `not_loaded` when the layers turn it on, and its PHP runs once (`phpexectest.WatchRuns`).
  - A PHP that does not start (`phpexectest.Refuse`) is a `*PHPError` that names its version.
- **Do not:** print anything, or change a consumer of `ExtensionMatrix`.
- **Close:** the touched checks of `./internal/phpini/...`.

```check
file internal/phpini/loaded.go
tested internal/phpini/loaded.go
contains internal/phpini/loaded.go "func (s *Service) LoadedExtensions("
contains internal/phpini/loaded.go "\"not_loaded\""
contains internal/phpini/loaded.go "json:\"loaded\""
```

### [x] Task 2: `phpv ext list [text]` prints what PHP loads

- **Goal:** `phpv ext list` shows every extension with its state in each version, as the screen `ext-list` draws it, and keeps the ones whose name holds a text.
- **Delivery:**
  - `phpv ext list` in `internal/phpini/commands_ext_list.go` takes zero or one argument; more is bad usage, exit code 2, with the error of `console.MostArguments`. It reads `Service.LoadedExtensions` with the version of `--php`.
  - **The report** is the row of [terminal.md](../specs/terminal.md#every-other-command), and the screen `ext-list` is its exact contract with two versions and no text: the topic `EXTENSIONS`, the table, a `WARNING` with its `→` for each extension that does not load, and the faint line of hints.
  - **The topic.** Without a text: how many rows, then how many each version loads, newest first, as the screen says it. With a text: how many rows hold it, of how many, and the text. With no version installed, the topic of `phpini.ext_list_empty` alone, as today.
  - **The table,** with `console.Table`: a header with `extensión` and each version, oldest first, then one row per extension, with its state in each version as [Extensions](../specs/core-and-config.md#extensions) words and tones it. With a text that no name holds, no table prints.
  - **The warning.** One per row of the table that is `not_loaded` in some version, after the table, in the order of the rows: those versions, oldest first, and the name, then a `→` with `phpv ext disable <name>`. Its verb agrees with how many versions it names.
  - **A list of versions** joins its last two with the word of the language, ` y ` in Spanish and ` and ` in English, and the others with `, `. The words are message keys of each language. That holds for the topic and the warning.
  - **`--json`** prints `LoadedExtensions`: with a text, only the rows of the table, and `loaded` whole.
  - A PHP that does not run stops the command with the error `phpini.php_failed`, exit code 1, before any line.
  - **Message keys** of `internal/i18n/locales/<language>/phpini.toml`: `ext_list_title` (how many rows, and the counts of the versions), `ext_list_loaded` (the first count of the topic: how many the newest version loads, with the word for active, and the version), `ext_list_loaded_more` (each other count: how many, and the version), `ext_list_matching` (how many rows hold the text, of how many, and the text), `load_built_in`, `load_active`, `load_not_loaded`, `load_off`, `load_missing` and `load_absent` (a state in a cell), `ext_list_not_loaded` (the versions and the name, singular and plural), `ext_list_not_loaded_next` (the command that turns it off) and `ext_list_change` (the faint line, with `phpv ext list pdo` and `phpv ext enable soap`). `ext_long` and `ext_list_long` say what the commands show now, with no word about layers. A key that no code reads any more leaves every language.
- **Tests:**
  - The screen `ext-list` with `consoletest.Screen`, with the data of the drawing, in Spanish and with color.
  - Golden files in English without color: two versions; a text that some names hold; a text that no name holds; no version installed; and `--json` with a text.
  - A text in other case finds the same rows. `--php 8.5` gives one column, and its topic one count.
  - Two arguments are exit code 2. A PHP that does not start is `php_failed`, exit code 1, with nothing on stdout.
  - Three versions join as `8.3, 8.4 y 8.5` in Spanish and `8.3, 8.4 and 8.5` in English.
- **Do not:** change `phpv list`, `phpv ext enable` or `disable`, the matrix, or a key that another package reads.
- **Close:** the touched checks of `./internal/phpini/...`.

```check
contains internal/phpini/commands_ext_list.go "LoadedExtensions"
absent internal/phpini/commands_ext_list.go "ExtensionMatrix"
contains internal/i18n/locales/en/phpini.toml "load_not_loaded"
contains internal/i18n/locales/es/phpini.toml "ext_list_matching"
absent internal/i18n/locales/en/phpini.toml "ext_list_inherit"
absent internal/i18n/locales/es/phpini.toml "ext_list_marks"
```

### [ ] Task 3: `phpv list` counts what PHP loads

- **Goal:** the count beside each installed version is how many extensions its PHP has built in or loads.
- **Delivery:** `Service.extensionCounts` in `internal/versions/list.go` takes the context and returns `loaded` of `phpini.Service.LoadedExtensions` for every installed version. When the reading fails, `phpv list` prints every version without its count, and `--verbose` traces the error, as it does today with a layer that cannot be read. The screen `list` is the exact contract.
- **Tests:**
  - The screen `list` with `consoletest.Screen`, with the data of the drawing from the fake PHP.
  - A golden file in English without color proves the counts, which the screen test does not compare: two versions, each with the built-in modules of the fake PHP and the DLLs that its layers turn on.
  - A version whose PHP does not start leaves every count out, and the list is whole.
- **Do not:** change `phpv list --remote`, or the `--json` of `phpv list`.
- **Close:** the touched checks of `./internal/versions/...`.

```check
contains internal/versions/list.go "LoadedExtensions"
absent internal/versions/list.go "ExtensionMatrix"
```

### [ ] Task 4: A version layer stays small, and `phpv ext reset` leaves

- **Goal:** `phpv ext enable` and `disable` with `--php` write in a version layer only what differs from the global layer, so no command is needed to give an extension back to the global layer.
- **Delivery:**
  - In `internal/phpini/extensions.go`, with `--php <version>`, a name is already as asked when the version layer says the asked state, or says nothing and the global layer gives it: on when the global layer says `true`, off otherwise. A name already as asked is written nowhere, even if the version layer repeats the global layer. Any other name loses its key in the version layer when the global layer gives the asked state, and gets the key otherwise. Without `--php` nothing changes. The checks that run today before a write, like a DLL that the version lacks, run as they do.
  - **The report keeps its shape:** a name that changes is `TURNED ON` or `TURNED OFF`, whether its key was written or removed, and one already as asked is `ALREADY ACTIVE` or `ALREADY SO`. In the `--json` of the writing, the `value` of a changed name is the asked state, `on` or `off`, in both cases.
  - **`phpv ext reset` leaves:** `phpv ext reset gd` is an unknown command, exit code 2, as any other. `ExtensionInherit` stays: the full screen still writes it until part 29.
  - **The texts that named `phpv ext reset`** name the command that does it now, with the same arguments: `phpv ext enable <name> --php <version>` in `doctor.project_extensions_off_hint`, `project.off_in_version_next` and `project.detail_off`, and `phpv ext disable <name> --php <version>` in `phpini.missing_dll_hint`. The keys `ext_reset_short` and `ext_reset_long` leave every language.
- **Tests:**
  - With the global layer turning `gd` on and the 8.4 layer turning it off, `phpv ext enable gd --php 8.4` leaves the 8.4 layer without `gd` and reports `TURNED ON`, with `value` `on` in `--json`.
  - With the global layer silent on `soap`, `phpv ext enable soap --php 8.4` writes `soap = true` in the 8.4 layer; then `phpv ext disable soap --php 8.4` removes it and reports `TURNED OFF`.
  - With the global layer turning `gd` on, `phpv ext disable gd --php 8.4` writes `gd = false`; running it again reports `ALREADY SO` and writes nothing.
  - With the global layer and the 8.4 layer both turning `gd` on, `phpv ext enable gd --php 8.4` reports `ALREADY ACTIVE` and writes nothing.
  - `phpv ext reset gd` exits with 2.
- **Do not:** change what the commands write without `--php`, or the full screen, whose Extensions tab keeps its third state until part 29.
- **Close:** the touched checks of `./internal/phpini/...`, `./internal/doctor/...`, `./internal/project/...` and `./internal/app/...`.

```check
absent internal/phpini/commands_ext.go "\"reset\""
absent internal/i18n/locales/en/phpini.toml "ext_reset_short"
no-match internal/i18n/locales /ext reset/
```

## Debts
