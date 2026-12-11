# 09. Extensions and settings

**Goal.** `phpv ext` and `phpv ini` read, change and list the layers of every installed version, for all of them at once or for one with `--php`. Every change reaches `php.ini` through the existing Writing safely path, and the matrix of layers prints as text, in color on a terminal, and as JSON.

**Pain today.** The layers and `phpini.Service.Apply` exist, but no command reaches them: a user edits `config\*.toml` by hand and has no way to regenerate `php.ini`, see the layers side by side, or recover hand edits of `php.ini`.

**Limit.** `phpv ext sync` waits for part 10, the `phpv config` screen for part 12, the migration from the PowerShell phpv for part 11, and `phpv doctor` for part 13.

## Architecture

- `phpini` gets one file per use case and its commands. Every change of a layer goes through the steps of Writing safely that `Service.Apply` already runs. `ini edit` and `ini import` run those steps under one lock of their own.
- `console` gets the bad usage of a wrong number of arguments, the on/off flag, and the grid that prints a matrix in aligned columns, in color when the run allows it.
- `platform` gets the color of a console and the user's text editor.
- `app` wires the commands and the error table of `phpini`, the global flag `--no-color`, the `NO_COLOR` variable and the color of stdout.

## Technologies

Go 1.27.5, from `go.mod`. Every module this part uses is in `go.mod` already, at the version there: cobra v1.10.2, pflag v1.1.0, go-toml/v2 v2.4.3, golang.org/x/sys v0.51.0, go-cmp v0.7.0. No module enters.

## Specification

Read before the first task:

- `AGENTS.md`, and the skills `go-architecture`, `go-code-style`, `go-testing`, `plan-execution` and `git-workflow`.
- `docs/specs/core-and-config.md`:
  - Commands: Extensions, Settings, the bullets of the matrix and of the other reading commands, and Common rules;
  - Configuration layers, every subsection;
  - Messages and languages, Errors, Testing, and the acceptance tests of `ext` and `ini`.
- The code the part builds on:
  - `internal/phpini`: `apply.go`, `errors.go`, `layer_file.go`, `layer_edit.go`, `merge.go`, `dlls.go`, `render.go`, `global_layer.go`, `hash.go`;
  - `internal/versions/commands.go`, the model of a feature's commands and error table;
  - `internal/app`: `app.go`, `root.go`, `flags.go`, `usage.go`, and the tests `app_test.go` and `e2e_real_test.go`;
  - `internal/console`, `internal/i18n`, and `internal/phpexec/php.go`.

## Global constraints

- Work in the worktree and on the branch that the orchestrator names. One commit per task (`git-workflow` skill). After each task's commit, push the branch; the first push is `git push -u origin feat/ext-and-ini`. Open no pull request.
- No skill, spec, `AGENTS.md` or README changes: they belong to the orchestrator.
- Names you choose, like unexported helpers, the split of a use case into functions, test helpers and golden file names, are yours, under the skills. The names, files, codes, keys and documents below are fixed.

## Libraries

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| Color of the matrix | Lip Gloss v2, `charm.land/lipgloss/v2` v2.1.1, an indirect module today | Out | `go-architecture` and depguard (`charm-only-in-screens`) keep Lip Gloss in screen subpackages. Five painted tones, each one basic SGR code, need no library. |
| Color on a Windows console | `golang.org/x/sys/windows` v0.51.0: `GetConsoleMode`, `SetConsoleMode`, `ENABLE_VIRTUAL_TERMINAL_PROCESSING` (`types_windows.go`, value `0x4`) | In, already required | The classic console of Windows shows SGR sequences only with that mode on: Microsoft, "Console Virtual Terminal Sequences", learn.microsoft.com/windows/console/console-virtual-terminal-sequences. |
| Splitting `EDITOR` on Windows | `windows.DecomposeCommandLine`, x/sys v0.51.0, `exec_windows.go` | In, already required | It splits a command line as Windows does, so a quoted path with spaces and its arguments come out whole. |
| Splitting `EDITOR` elsewhere | Own code: split at spaces | In | Linux and macOS wait for sub-project 4. A path with spaces there is out of scope. |
| Reading a `php.ini` for import | Own code | In | INI libraries, like `gopkg.in/ini.v1`, do not read PHP's grammar: bare expressions, the escapes inside double quotes, `[PATH=]` sections, repeated `extension=` lines, last value wins. |
| Editing layers | The line editor of `phpini` and go-toml v2.4.3 | In, already there | Comments and order survive, as Edits keep comments says. |

## Pieces

| File | Responsibility |
|---|---|
| `internal/console/usage.go` | The bad usage of a command given a wrong number of arguments, exactly n or at least n, with the hint to run its `--help`. |
| `internal/console/switch.go` | The on/off flag: `--name` turns it on, `--name=false` off, and the help shows `--name` alone. |
| `internal/console/grid.go` | Prints rows of cells in aligned columns, each cell with a tone, painted when the console's color is on. |
| `internal/platform/color_windows.go`, `internal/platform/color_other.go` | `platform.EnableColor(file *os.File) bool`: whether a file shows color. On Windows, a console handle whose mode takes virtual terminal sequences, turned on when it is off; elsewhere, a terminal. |
| `internal/platform/editor.go`, `internal/platform/editor_windows.go`, `internal/platform/editor_other.go` | Starts the user's text editor on a file: the `EDITOR` program, waited for, or Notepad, not waited for. The split of `EDITOR` and the default editor depend on the system. |
| `internal/phpini/extensions.go` | Turns extensions on, off or back to inherit in one layer. |
| `internal/phpini/settings.go` | Sets and unsets a directive in one layer, and reads the value PHP uses with the layer that sets it. |
| `internal/phpini/paths.go` | The paths of the global layer, and of a version's layer and `php.ini`. |
| `internal/phpini/matrix.go` | The matrix of extensions and the matrix of settings against the layers. |
| `internal/phpini/edit.go` | Edits a layer through a copy in a text editor, checked and applied under one lock. |
| `internal/phpini/ini_file.go` | Reads the effective directives and extensions of a `php.ini` text. |
| `internal/phpini/import.go` | Moves the hand edits of `php.ini` into the version layer. |
| `internal/phpini/commands.go` | `phpini.Commands`, which returns the `ext` and `ini` groups with their shared flags `--php` and `--force`, and `phpini.ErrorTable`. |
| `internal/phpini/commands_ext.go` | `phpv ext list`, `enable`, `disable` and `reset`. |
| `internal/phpini/commands_ini.go` | `phpv ini get`, `set`, `unset`, `path`, `list`, `edit` and `import`. |
| `internal/i18n/locales/en/phpini.toml`, `internal/i18n/locales/es/phpini.toml` | The texts of `phpini`. |

## Common contract

Every `ext` and `ini` command follows these rules. A task names a rule here instead of repeating it.

**Target.** `--php <minor>` is a flag of the `ext` and `ini` groups and of every command in them. Without it, a writing command changes the global layer; with it, the layer of that version. A value that is not a minor version is bad usage: exit 2, code `version_invalid`, the row `versions` maps today. A version that is not installed stops with exit 1, code `version_not_installed`, before any write.

**Names.** An extension or directive name is made of ASCII letters, digits, `_`, `.` and `-`, the rule of the layer format. Any other name is bad usage: exit 2, code `name_invalid`, before any write. Extension names are read in lowercase: `GD` is `gd`. Directive names stay as typed.

**Writing.** A writing command (`ext enable`, `disable`, `reset`, `ini set`, `unset`, `edit`, `import`) changes its layer and regenerates the `php.ini` of every version the layer reaches, with every step of Writing safely: the lock, the hand-edit check, the startup check, then the layer and each `php.ini` written in one step each.

- `--force` is a flag of every writing command except `ini import`: it overwrites a `php.ini` edited by hand. Without it, such a `php.ini` stops the command with exit 1, code `php_ini_edited`, and nothing is written; the hint names `phpv ini import` and `--force`.
- A name whose layer already says what the command asks is unchanged. When every name is unchanged, nothing is written and no `php.ini` is regenerated. Task 7 says when `ini import` regenerates anyway.
- A change to the global layer while `config\global.toml` is missing starts from the first global layer (`Service.EnsureGlobalLayer`) when no version is installed, and from the empty layer when one is, as install does today.

**Writing document.** The `--json` result of every writing command except `ini import` is exactly this shape:

```json
{
  "layer": "global",
  "changed": [
    {"kind": "extension", "name": "gd", "value": "on"},
    {"kind": "setting", "name": "memory_limit", "value": "512M"}
  ],
  "unchanged": ["zip"],
  "versions": [
    {"version": "8.4", "written": true, "skipped": []},
    {"version": "8.5", "written": true, "skipped": ["opcache"]}
  ],
  "notices": [
    {"code": "dll_missing", "name": "xdebug", "version": "8.4"}
  ]
}
```

- `layer` is `"global"` or the minor version, like `"8.4"`.
- `changed[].kind` is `extension` or `setting`. The `value` of an extension is `on`, `off` or `inherit`; of a setting, the value, or `null` when it was unset.
- `unchanged` lists the names whose layer already said that.
- `versions` has one entry per regenerated version, sorted as numbers, and is empty when nothing was written. `written` is false for a version that kept its old `php.ini` after a failed rename. `skipped` lists the extensions the global layer turns on that the version lacks.
- `notices[].code` is `dll_missing` or `directive_unknown`. Every array prints, empty as `[]`.

In text, each change, each regenerated version, each skipped extension and each notice reads as one line in the user's language: results on stdout, notices on stderr. With `--json`, notices go only in the document. An illustration, not the exact text:

```text
gd: on in the global layer
php.ini regenerated: 8.4, 8.5
PHP 8.5 skips opcache, which the global layer turns on: its build has no php_opcache.dll.
```

**Errors.** `phpini.ErrorTable` maps every error type of `phpini`, the ones `versions.ErrorTable` maps today included: their rows move to `phpini` with their codes, and their texts move to `phpini.toml`, worded to read right for every command that meets them, install and update included. `app` appends `phpini.ErrorTable` after `versions.ErrorTable`. Each task adds the rows and texts of the codes its commands meet first: task 2 the moved rows, `version_not_installed`, `name_invalid`, `extension_unknown`, `layer_invalid` and `php_ini_not_renamed`; task 4 `value_invalid`, `no_active_version`, `directive_unknown`, `extension_dir_reserved` and `php_failed`; task 6 `no_editor` and `editor_failed`. Each code below is stable; its message and hint come from `phpini.toml` unless the row says otherwise.

| Code | Exit | When |
|---|---|---|
| `usage` | 2 | A wrong number of arguments, an unknown flag (`console`, task 1). |
| `version_invalid` | 2 | `--php` is not a minor version (the existing row of `versions`). |
| `name_invalid` | 2 | An extension or directive name breaks the name rule. |
| `value_invalid` | 2 | A setting value with a line break or a double quote. |
| `version_not_installed` | 1 | `--php` names a version that is not installed. |
| `no_active_version` | 1 | `ini get` without `--php` and with no active version. |
| `extension_unknown` | 1 | `ext enable`: no installed version has the DLL. |
| `missing_dll` | 1 | A version layer turns on a DLL that its version lacks. |
| `directive_unknown` | 1 | `ini get`: no layer sets the directive and PHP does not know it. |
| `extension_dir_reserved` | 1 | `ini set extension_dir`. |
| `layer_invalid` | 1 | A layer file breaks a rule of the layer format: the message names the file, the key and the rule, in the user's language. |
| `php_ini_edited` | 1 | A `php.ini` edited by hand, without `--force`. |
| `php_startup_failed` | 1 | PHP does not start with a new `php.ini`: the message has the version and PHP's exact line. |
| `php_ini_not_renamed` | 1 | A rename failed: the message names the versions that kept their old `php.ini`; the others have the new one. |
| `php_failed` | 1 | PHP did not run to read its settings: the message names the version. |
| `locked` | 1 | Another phpv holds the lock (the existing row of `versions`). |
| `no_editor` | 1 | `ini edit`: no `EDITOR`, and no Notepad or no terminal to wait in. |
| `editor_failed` | 1 | The text editor did not start, or exited with an error. |

**Texts.** Every text lives in `internal/i18n/locales/<language>/phpini.toml`, in English and Spanish. Each code above has its message key, `phpini.<code>`, and its hint key, `phpini.<code>_hint`, except `usage`, `version_invalid` and `locked`, whose rows and texts stay in `console` and `versions`. Each command has the keys `<command>_short` and `<command>_long`, and each flag `flag_<name>`, as in `versions.toml`, where `<command>` joins the group and the command with `_`, like `ext_enable_short`. A task lists the other keys it adds, with what each tells the user.

## Tasks

### [x] Task 1: one usage error and one on/off flag for every command

**Goal.** A wrong number of arguments reads the same in every command, and an on/off flag is declared one way, so `ext` and `ini` need nothing new for either.

**Delivery.**

- `internal/console/usage.go`: the bad usage of a command given another number of arguments than exactly n, or fewer than n. Code `usage`, exit 2. The message names the command path, like `phpv ext enable`, and n; the hint is `Run <command path> --help`.
  - Keys in `console.toml`: `wrong_arguments`, the command and the number of arguments it takes; `few_arguments`, the command and the least number of arguments it takes; `usage_hint`, the command that prints the help, `<command path> --help`.
- `internal/console/switch.go`: the on/off flag. `--name` turns it on; `--name=true`, `--name=1`, `--name=false` and `--name=0` set it; any other value is the usage error that `app` gives today for an invalid flag value. The help shows `--name` without `[=true|false]`.
- `internal/app`: `--json`, `--verbose` and `--yes` are on/off flags of `console`. Every bad usage of `app` takes the hint `console.usage_hint`, and the argument count of `phpv completion` the error of `console/usage.go`.
- `internal/versions`: every on/off flag is one of `console`, and every argument count goes through `console/usage.go`.
- What leaves: `switchValue` and `addSwitch` of `app`, `onOffFlag` and `argumentsError` of `versions`, and the keys `wrong_arguments` and `usage_hint` of `app.toml` and `versions.toml`, in both languages.
- What stays: every exit code, every `--json` code, and the help of every command. The help goldens in `internal/app/testdata` stay byte for byte.

**Tests.**

- Each count, exact and at least, with fewer and more arguments: exit 2, code `usage`, the command path in the message, in English and Spanish, as text and with `--json`.
- The flag: `--name`, `--name=true`, `--name=1`, `--name=false`, `--name=0`, and `--name=yes`, which is the usage error naming `--name`. Its help line has no `[=true|false]`.
- The tests of `app` and `versions` pass unchanged, help goldens included.

**Do not.** Add `--no-color` (task 3). Touch `phpini`.

**Close.** Touched checks of `console`, `app`, `versions` and `i18n`; the full checks.

```check
file internal/console/usage.go
tested internal/console/usage.go
file internal/console/switch.go
tested internal/console/switch.go
matches internal/i18n/locales/en/console.toml /^wrong_arguments = /
matches internal/i18n/locales/es/console.toml /^few_arguments = /
absent internal/i18n/locales/en/app.toml "usage_hint"
absent internal/i18n/locales/en/versions.toml "wrong_arguments"
absent internal/versions/errors.go "argumentsError"
no-match internal/versions /BoolFunc\(/
no-match internal/app /switchValue/
```

### [x] Task 2: phpv ext enable, disable and reset

**Goal.** `phpv ext enable|disable|reset <ext...> [--php <minor>] [--force]` turns extensions on, off, or back to inherit, in the global layer or in one version's, and regenerates every `php.ini` it reaches.

**Delivery.**

- `internal/phpini/extensions.go`: the use case, under the Common contract.
  - `enable` sets each name to `true`. While at least one version is installed, a name that no installed version has as a DLL stops the command before any write: exit 1, code `extension_unknown`, naming it; the hint names `phpv ext list`. With no version installed, any name is written. With `--php`, a version without the DLL stops with `missing_dll`, which `Service.Apply` returns before it writes anything.
  - `disable` sets each name to `false`. With `--php`, a version without the DLL still gets `false`, with the notice `dll_missing`.
  - `reset` removes each name from the layer, so it inherits.
  - All the names of one command are one change, applied once.
- `internal/phpini/commands.go`: `phpini.Commands`, built like `versions.Commands`: the translator, the console, and a function that builds the `Service` when a command runs, so the help needs no phpv folder. It returns the `ext` group in this task, and the `ini` group from task 4. `phpini.ErrorTable`, as the Common contract says.
- `internal/phpini/commands_ext.go`: `enable`, `disable` and `reset`, each with one or more names: no name is the usage error of task 1.
- `internal/app`: the root command adds the groups of `phpini.Commands`, and the error table appends `phpini.ErrorTable` after `versions.ErrorTable`.
- `internal/app/e2e_real_test.go`: the acceptance tests "`phpv ext enable gd` turns gd on in every installed version that has `php_gd.dll`, and `php -m` lists gd in each" and "`phpv ext disable gd --php 8.4` turns it off only in 8.4".
- Keys in `phpini.toml`, besides the codes and the help:
  - `layer_global`, the global layer as a sentence names it; `layer_version`, the layer of one version;
  - `changed_on`, `changed_off`, `changed_inherit`: a name and the layer where it changed;
  - `unchanged`: a name whose layer already said that;
  - `regenerated`: the versions whose `php.ini` was written;
  - `notice_skipped`: a version skips an extension that the global layer turns on, because its build lacks the DLL;
  - `notice_dll_missing`: a version lacks the DLL of an extension turned off in its layer.
  - One key per sentinel of `internal/phpini/errors.go`, for the rule that `layer_invalid` names: `rule_syntax`, `rule_table`, `rule_nested_table`, `rule_array`, `rule_name`, `rule_extension_value`, `rule_setting_value`, `rule_extension_dir`, `rule_line_break`, `rule_double_quote` and `rule_unsafe_edit`.
- The help of `phpv` lists `ext`: its goldens in `internal/app/testdata` change by that line alone.

**Tests.**

- Use case: each rule above. A name with a space or `=`. `GD` read as `gd`. `--php` with a version that is not installed. `enable` of an unknown name with a version installed, and with none. `disable` with `--php` of a DLL that version lacks. `reset` of a name the layer lacks, which leaves every `php.ini` byte for byte. A Zend extension, which `php.ini` loads with `zend_extension=`. A hand-edited `php.ini` without and with `--force`. A startup failure, which leaves the layer and every `php.ini` as they were. The first global layer, with no version installed; the empty layer, with one installed.
- Commands, through `internal/app` in `ext_test.go`: exit codes 0, 1 and 2; the writing document with `--json`, compared with golden files; English and Spanish; a phpv folder with spaces and letters beyond ASCII in its path.
- Real end-to-end: the two acceptance tests above.

**Do not.** `ext list` (task 3). Any `ini` command (tasks 4 to 7). `ext sync` (part 10).

**Close.** Touched checks of `phpini`, `app`, `versions` and `i18n`; the new real end-to-end test, alone, with `go test -tags e2e ./internal/app -run <its name>`; the full checks.

```check
file internal/phpini/extensions.go
tested internal/phpini/extensions.go
file internal/phpini/commands.go
tested internal/phpini/commands.go
file internal/phpini/commands_ext.go
tested internal/phpini/commands_ext.go
file internal/i18n/locales/en/phpini.toml
file internal/i18n/locales/es/phpini.toml
file internal/app/ext_test.go
matches internal/app /phpini\.ErrorTable\(\)/
matches internal/i18n/locales/en/phpini.toml /^extension_unknown = /
no-match internal/versions/commands.go /phpini\.(CheckError|MissingDLLError|EditedError)/
matches internal/app/e2e_real_test.go /"enable"/
```

### [x] Task 3: phpv ext list, the grid and color

**Goal.** `phpv ext list [--php <minor>]` prints the matrix of extensions as the spec's bullets of the matrix say, in color on a terminal, and as a JSON document.

**Delivery.**

- `internal/phpini/matrix.go`: the matrix of extensions. It runs no PHP.
  - Columns: the global layer, then the installed versions sorted as numbers, or the `--php` version alone.
  - Rows, sorted by name: every extension that a DLL of a column version holds, and every name in the global layer or in a column version's layer. A version folder without an `ext` folder has no DLL.
  - A cell holds its layer's state, `on`, `off` or `inherit`. A version cell also holds whether that version has the DLL.
  - The effective state of a version is `missing` when it has no DLL; else `on` when its layer says on, or inherits and the global layer says on; else `off`.
- `internal/console/grid.go`: the grid. The first row is the header. Each column is as wide as its widest cell, counted in Unicode code points, not bytes; columns are separated by two spaces; no line ends in a space. A cell has one of six tones: plain, strong, good, bad, warning or faint. With color off, the output holds no escape byte. With color on, a cell other than plain sits inside the SGR sequence of its tone, then a reset (`ESC[0m`): strong bold (`ESC[1m`), good green (`ESC[32m`), bad red (`ESC[31m`), warning yellow (`ESC[33m`), faint (`ESC[2m`). The padding stays outside the sequence, so the columns still line up.
- Color is on when stdout shows color, the run has no `--json`, no `--no-color`, and no `NO_COLOR` with a value. An empty `NO_COLOR` leaves color on.
- `internal/platform/color_windows.go` and `color_other.go`: `platform.EnableColor(file *os.File) bool`, whether a file shows color. On Windows: a console handle, with `ENABLE_VIRTUAL_TERMINAL_PROCESSING` on, turned on with `SetConsoleMode` when it is off; a file, a pipe and `NUL` show no color, and so does a console that refuses the mode. Elsewhere: a terminal.
- `internal/app`: `--no-color`, a global on/off flag read before cobra parses, like `--json`; `NO_COLOR`, read through `Deps.Getenv`; `Deps.StdoutColor`, whether stdout shows color, which `cmd/phpv/main.go` fills with `platform.EnableColor(os.Stdout)` and a test sets; and `console.Options.Color`, which `app` sets by the rule above. The help of `phpv` lists `--no-color`: its goldens change by that line alone.
- `phpv ext list`, in `commands_ext.go`, takes no argument.
  - Text: the grid. Header: `extension`, `global`, then each version, the header in the strong tone. A global cell reads `on`, `off` or `·`. A version cell reads `missing` when the version has no DLL, else `on`, `off` or `·`. Tones: `on` good, `off` bad, `missing` warning, `·` faint. With no row, the header alone.
  - JSON, exactly:

    ```json
    {
      "versions": ["8.4", "8.5"],
      "extensions": [
        {
          "name": "gd",
          "global": "on",
          "layers": {"8.4": "off", "8.5": "inherit"},
          "effective": {"8.4": "off", "8.5": "on"}
        }
      ]
    }
    ```

    `global` and each value of `layers` are `on`, `off` or `inherit`; each value of `effective` is `on`, `off` or `missing`. `layers` and `effective` have one key per column version.

**Tests.**

- Matrix: a DLL in one version only; a name in a layer that no version has, `missing` in every version; a version layer that turns off what the global layer turns on; a Zend DLL; a DLL that exports neither `get_module` nor `zend_extension_entry`, which is no row; a version without an `ext` folder; `--php`; no version installed.
- Grid: a cell with letters beyond ASCII, like `C:\Users\José`, keeps its column aligned; color off writes no escape byte; color on keeps the columns aligned by what shows; an empty grid; one column.
- Color: on Windows, a regular file, a pipe and `NUL` show no color.
- Command, through `internal/app`: text and JSON compared with golden files; Spanish; color on with the `Deps` field, and off with `--no-color`, with `NO_COLOR=1`, and with `--json`; on with `NO_COLOR` empty.

**Do not.** `ini list` (task 5). The screen (part 12).

**Close.** Touched checks of `phpini`, `console`, `platform`, `app` and `cmd/phpv`; the full checks.

```check
file internal/phpini/matrix.go
tested internal/phpini/matrix.go
file internal/console/grid.go
tested internal/console/grid.go
matches internal/platform/color_windows.go /func EnableColor\(/
tested internal/platform/color_windows.go
file internal/platform/color_other.go
tested internal/platform/color_other.go
matches internal/app/flags.go /"no-color"/
matches internal/app /NO_COLOR/
matches cmd/phpv/main.go /StdoutColor/
matches internal/phpini/commands_ext.go /"list/
```

### [x] Task 4: phpv ini get, set, unset and path

**Goal.** `phpv ini set <directive> <value>` and `phpv ini unset <directive>` change a directive in a layer, `phpv ini get <directive>` prints the value PHP uses and the layer that sets it, and `phpv ini path` prints where the layers and `php.ini` are; each takes `--php <minor>`, and `set` and `unset` take `--force`.

**Delivery.**

- `internal/phpini/settings.go`: the use case, under the Common contract.
  - `set`: a value with a line break or a double quote is bad usage, code `value_invalid`. `extension_dir` stops with exit 1, code `extension_dir_reserved`. The value goes into the layer as the user typed it, the empty value included.
  - Before it writes, `set` asks the PHP of each target version, every installed one for the global layer or the `--php` one, which directives it knows: `phpexec.PHP.Settings` with that version's `php.ini`, or with none when it has none. When at least one target version is installed and none knows the directive, the notice `directive_unknown` goes out and the write goes on. A PHP that does not run stops with exit 1, code `php_failed`, before any write.
  - `unset` removes the directive from the layer.
  - `get` reads the target version: the `--php` one, or the active one; with neither, exit 1, code `no_active_version`. The value is the one `phpexec.PHP.Settings` gives for that version with its `php.ini`, or with none when it has none. The layer is `version` when the version's layer sets the directive, else `global` when the global layer does, else `base`. A directive that no layer sets and PHP does not know stops with exit 1, code `directive_unknown`. A directive that a layer sets and PHP does not know gives the layer's value, `known` false, and a notice.
- `internal/phpini/paths.go`: the path of the global layer and, for the `--php` version or else the active one, the paths of its layer and its `php.ini`. With neither, the global layer alone.
- `internal/phpini/commands_ini.go`: the `ini` group with `get` and `unset` (one argument each), `set` (two) and `path` (none), and the group added to `phpini.Commands`. The help of `phpv` lists `ini`: its goldens change by that line alone.
- JSON of `get`, exactly: `{"directive": "memory_limit", "version": "8.5", "value": "-1", "layer": "global", "known": true}`, where `layer` is `version`, `global` or `base`.
- JSON of `path`, exactly: `{"global_layer": "...", "version": "8.5", "version_layer": "...", "php_ini": "..."}`, with `version`, `version_layer` and `php_ini` `null` when there is no version. Text: one line per path, each named.
- `set` and `unset` print the writing document of the Common contract.
- `internal/app/e2e_real_test.go`: the acceptance tests "`phpv ini set` keeps the comments and order of the layer file" and "A setting that breaks PHP's startup shows the `PHP Startup` line and leaves `php.ini` unchanged". Question to answer first, with the real PHP 8.5 of the test: which setting makes PHP print a `PHP Startup` warning; `date.timezone` with an unknown zone is the candidate to check.
- Keys in `phpini.toml`, besides the codes and the help: `get_value`, a directive, its value and the layer that sets it; `layer_base`, the base as a sentence names it; `notice_directive_unknown`, no installed version knows the directive, and it is written anyway; `notice_unknown_to_php`, PHP does not know the directive that a layer sets; `path_global_layer`, `path_version_layer`, `path_php_ini`, each path with its name.

**Tests.**

- Use case: a value with spaces, `$`, a `\` before a quote, a UNC path and letters beyond ASCII, each read back from the layer as typed; the empty value; `extension_dir`; a double quote; a line break; a directive that one version knows and another does not; one that no version knows, with versions installed and with none; a PHP that does not run; `get` from each of the three layers; `get` with no active version, and with `--php`; `get` of a directive a layer sets and PHP does not know; `unset` of a directive the layer lacks, which leaves every `php.ini` byte for byte; a version without a `php.ini`.
- Commands, through `internal/app` in `ini_test.go`: every exit code, the JSON of each command compared with golden files, English and Spanish.
- Real end-to-end: the two acceptance tests above.

**Do not.** `ini list` (task 5), `ini edit` (task 6), `ini import` (task 7).

**Close.** Touched checks of `phpini`, `app` and `i18n`; the new real end-to-end tests, alone; the full checks.

```check
file internal/phpini/settings.go
tested internal/phpini/settings.go
file internal/phpini/paths.go
tested internal/phpini/paths.go
file internal/phpini/commands_ini.go
tested internal/phpini/commands_ini.go
file internal/app/ini_test.go
matches internal/i18n/locales/en/phpini.toml /^extension_dir_reserved = /
matches internal/app/e2e_real_test.go /"set"/
```

### [x] Task 5: phpv ini list

**Goal.** `phpv ini list [--changed] [text] [--php <minor>]` prints the matrix of settings as the spec's bullets of the matrix say, in color on a terminal, and as a JSON document.

**Delivery.**

- `internal/phpini/matrix.go`: the matrix of settings.
  - Columns: as in the matrix of extensions.
  - Rows, sorted by name: every directive that the global layer or a column version's layer sets and, without `--changed`, every directive that the PHP of a column version knows. `[text]` keeps the rows whose name contains it, in any case.
  - PHP runs once per column version, with `phpexec.PHP.Settings` and that version's `php.ini`. A PHP that does not run stops with exit 1, code `php_failed`.
  - A cell holds the value its layer gives, or inherits.
  - The effective version is the `--php` one, or else the active one, or none. The effective value of a row is what that version's PHP gives, or none when it does not know the directive.
- `phpv ini list`, in `commands_ini.go`, takes zero or one argument and the on/off flag `--changed`.
  - Text: the grid of task 3. Header: `directive`, `global`, each version, then `effective <version>` when there is an effective version. A cell reads its value, or `·` in the faint tone; the effective cell reads its value, or `·` when PHP does not know it. The empty value reads `""`. Header in the strong tone. With no row, the header alone.
  - JSON, exactly:

    ```json
    {
      "versions": ["8.4", "8.5"],
      "effective_version": "8.5",
      "settings": [
        {
          "directive": "memory_limit",
          "global": "-1",
          "layers": {"8.4": null, "8.5": null},
          "effective": "-1"
        }
      ]
    }
    ```

    `global` and each value of `layers` are a string, or `null` when the layer inherits. `effective_version` is `null` when there is none, and then every `effective` is `null`.

**Tests.** `--changed` and without it; a text in another case, like `MEMORY`, that finds `memory_limit`; a directive that one version knows; a directive a layer sets and no PHP knows; `--php`; no version installed; no active version; a value with letters beyond ASCII, aligned; a PHP that does not run. Through `internal/app`: text and JSON golden files, Spanish, and `--no-color`.

**Do not.** The search of the screen (part 12).

**Close.** Touched checks of `phpini` and `app`; the full checks.

```check
matches internal/phpini /effective_version/
matches internal/phpini/commands_ini.go /"changed"/
matches internal/app/ini_test.go /effective_version/
```

### [x] Task 6: phpv ini edit

**Goal.** `phpv ini edit [--php <minor>] [--force]` opens a copy of a layer in a text editor and applies it with every step of Writing safely, as the spec's Edits keep comments says, so a broken edit never reaches the layer.

**Delivery.**

- `internal/platform/editor.go`: starts the user's text editor on a file.
  - `EDITOR` comes from `app` through `Deps.Getenv`, so a test sets it. How it reaches `phpini` is your choice.
  - With `EDITOR` set: its program and arguments, split on Windows with `windows.DecomposeCommandLine` and elsewhere at spaces, with the file as the last argument. It waits until the program exits. A program that does not start, or exits with a code other than 0, is an error of `platform` that `phpini.ErrorTable` maps to `editor_failed`, naming the program.
  - Without `EDITOR`, on Windows: `notepad.exe` from the system folder, started without waiting. Elsewhere: an error of `platform` that `phpini.ErrorTable` maps to `no_editor`.
- `internal/phpini/edit.go`: the use case. It holds the lock from before the editor opens until the end, through every round. The checks that need no copy run before the editor opens, so the user never edits in vain: the target version, the lock, and the hand-edit check without `--force`.
  1. The copy: the text of the layer file, byte for byte, in a new folder of the system's temporary folder, named like the layer file, as `global.toml` or `8.4.toml`, and removed with its folder when the command ends. It stays outside the phpv folder, whose cleanup at each write removes `.tmp-` entries. A layer file that does not exist gives a copy with the tables `[extensions]` and `[settings]` and nothing else, or, for the global layer with no version installed, the first global layer.
  2. The editor runs. With Notepad, the command then asks through `console.Ask` whether to apply the saved copy: Enter or yes goes on; no stops with exit 0 and nothing written. Without `EDITOR`, a run with `--json`, with `--yes`, or without a terminal on stdin stops with `no_editor` before it opens anything: only the user can say when Notepad saved the copy.
  3. A copy equal, byte for byte, to the text it started from writes nothing: exit 0, with a notice.
  4. A copy that breaks a rule of the layer format: the command shows the rule, the key and the file, then asks whether to open it again, through `console.Ask`. Yes opens the same copy again. No, `--json`, no terminal, and `--yes` too, stop with exit 1, code `layer_invalid`, and nothing written: `--yes` never opens the copy again, so a text editor that changes nothing cannot loop.
  5. Otherwise the copy becomes the layer text, with every step of Writing safely. A startup failure shows the version and PHP's line, then asks to open it again, as in step 4; no stops with exit 1, code `php_startup_failed`, and nothing written.
  6. The result is the writing document of the Common contract: `changed` lists every key added, changed or removed, `null` for a removed setting and `inherit` for a removed extension.
- `phpv ini edit`, in `commands_ini.go`, takes no argument. Use cases never print or ask: how `edit.go` gets the answer of the console from the command is your choice.
- Keys in `phpini.toml`, besides the codes and the help: `edit_apply`, the question asked after Notepad opens: save the copy, then apply it; `edit_again`, the question to open the copy again; `edit_unchanged`, the copy did not change, so nothing was written.

**Tests.**

- Editor: on Windows, an `EDITOR` with a quoted path with spaces and two arguments; elsewhere, an empty `EDITOR`, which is `no_editor`; an empty `EDITOR`, which gives Notepad from the system folder, checked without starting it; a program that exits with 1; a program that does not exist.
- Use case, with a fake editor, the test binary run as a program (`go-testing` skill), that writes a content it is given: a valid change, applied; an unchanged copy; a broken copy answered yes, then fixed and applied; a broken copy answered no, with no terminal, and with `--yes`; a startup failure; a hand-edited `php.ini` without and with `--force`; a second writer while the editor runs, which waits and fails with `locked`; Notepad, with the answer yes and the answer no given on stdin by the test, and with `--json`; a layer with a byte order mark, kept.
- Command, through `internal/app` with `EDITOR` set to the fake editor: the writing document with `--json`, Spanish, and each exit code.

**Do not.** `ini import` (task 7).

**Close.** Touched checks of `phpini`, `platform` and `app`; the full checks.

```check
file internal/platform/editor.go
tested internal/platform/editor.go
matches internal/platform/editor_windows.go /DecomposeCommandLine/
file internal/phpini/edit.go
tested internal/phpini/edit.go
matches internal/phpini/commands_ini.go /"edit/
matches internal/app/ini_test.go /EDITOR/
matches internal/i18n/locales/en/phpini.toml /^no_editor = /
```

### [ ] Task 7: phpv ini import

**Goal.** `phpv ini import [--php <minor>]` moves the hand edits of `php.ini` into the version layer, as the spec's Import says, so the next command regenerates without losing them.

**Delivery.**

- `internal/phpini/ini_file.go`: reads a `php.ini` text into its effective directives and extensions.
  - A byte order mark at the start is skipped. Lines end in LF or CRLF. Blank lines are skipped. `;` starts a comment, at the start of a line or after a value outside quotes.
  - `name = value`, spaces around both trimmed. A bare value stays as written, like `128M`, `On` or `E_ALL & ~E_NOTICE`. A value in double quotes loses its quotes, and `\"`, `\\` and `\$` become `"`, `\` and `$`: the reverse of `iniString` in `render.go`, which the spec checked with PHP 8.5.13 on 2026-12-10. A value in single quotes loses its quotes and keeps everything else. The last value of a name wins.
  - `extension=` and `zend_extension=` add one extension per line. `gd`, `php_gd.dll` and `gd.dll` all name `gd`. A value with `\`, `/` or `:` is a path.
  - A `[PATH=...]` or `[HOST=...]` section holds entries that PHP applies only there: they are read apart, as conditional. Any other section header is skipped, as PHP's CLI skips it.
- `internal/phpini/import.go`: the use case.
  - Targets: the `--php` version, or else every installed version whose `php.ini` `phpini.Edited` reports as edited. With no target, exit 0 and a notice.
  - For each target: the differences between its `php.ini` and the `php.ini` that phpv renders now from the layers, both read with `ini_file.go`. A new or changed directive goes to the version layer with its value; an extension that appears, as `true`; one that disappears, as `false`. What stays out with its reason: `extension_dir`, which phpv sets (`reserved`); a directive that disappears (`removed`); an extension given by a path (`path`); a conditional entry (`section`); a value with a double quote, a line break or `${`, which phpv never expands (`value`); and a name the layer format refuses (`name`).
  - The hand-edit check of Writing safely does not stop a target: its `php.ini` is backed up instead.
  - A target whose `php.ini` was edited is backed up and regenerated even with no difference, so its hash is right again. A `--php` target whose `php.ini` was not edited and has no difference writes nothing.
  - Every target is one change: under one lock, phpv checks that PHP starts with each new `php.ini` before it writes anything. One failure writes nothing in any version, no backup included, and stops with exit 1, code `php_startup_failed`.
  - The backup is `php.ini.phpv-bak` beside the `php.ini`, replacing an older one. It is written after every check passes, before the layers and the new `php.ini` files.
- `phpv ini import`, in `commands_ini.go`, takes no argument and no `--force`.
  - JSON, exactly:

    ```json
    {
      "versions": [
        {
          "version": "8.4",
          "imported": [
            {"kind": "setting", "name": "memory_limit", "value": "512M"},
            {"kind": "extension", "name": "gd", "value": "on"}
          ],
          "left_out": [{"name": "C:\\php\\ext\\php_x.dll", "reason": "path"}],
          "backup": "C:\\Users\\me\\AppData\\Local\\phpv\\versions\\8.4\\php.ini.phpv-bak",
          "written": true
        }
      ]
    }
    ```

    `value` of an extension is `on` or `off`. `reason` is `reserved`, `removed`, `path`, `section`, `value` or `name`. A target that wrote nothing has `backup` `null` and `written` false. With no target, the document is `{"versions": []}`. The paths in the illustration are an example, not the contract.
  - Text: per version, each imported entry, each entry left out with its reason, and the backup path.
- `internal/app/e2e_real_test.go`: the acceptance test "A hand edit to `php.ini` blocks regeneration until `phpv ini import` or `--force`", extended: after the import, `php -m` and the settings of that version show the hand-edited values, and `php.ini.phpv-bak` holds the edited file.
- Keys in `phpini.toml`, besides the help: `import_none`, no `php.ini` has hand edits; `imported`, one entry moved into the layer of a version; `left_out_reserved`, `left_out_removed`, `left_out_path`, `left_out_section`, `left_out_value`, `left_out_name`, one entry left out, each with its reason; `import_backup`, the backup path.

**Tests.**

- `ini_file.go`, as a table: each syntax rule above, a repeated directive, `extension=` in its three forms and as a path, a commented `;extension=gd`, a comment after a quoted value that holds `;`, a `[PATH=C:\www]` section, CRLF, and a byte order mark.
- Use case: a generated `php.ini` edited in its base part, an uncommented extension and a changed directive, and in its block, a removed `extension=` line and a changed value; a `php.ini` with no phpv-hash line and no layers, compared with the base; each reason of `left_out`; `extension_dir` edited by hand; `--php` on a `php.ini` with no hand edit; no edited version; two targets where PHP fails with one, which writes nothing in either; an older backup, replaced; a version layer whose comments and order survive.
- Command, through `internal/app`: the JSON compared with a golden file, Spanish, each exit code.
- Real end-to-end: the acceptance test above.

**Do not.** The migration from the PowerShell phpv (part 11), which reuses `ini_file.go` and the import without writing.

**Close.** Touched checks of `phpini` and `app`; the new real end-to-end test, alone; the full checks.

```check
file internal/phpini/ini_file.go
tested internal/phpini/ini_file.go
file internal/phpini/import.go
tested internal/phpini/import.go
matches internal/phpini/commands_ini.go /"import/
matches internal/app/ini_test.go /phpv-bak/
matches internal/app/e2e_real_test.go /"import"/
```

## Debts
