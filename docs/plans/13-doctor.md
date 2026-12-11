# 13. Doctor

**Goal.** `phpv doctor` explains in one report why PHP or Composer misbehaves. It names what wins over phpv in the `PATH`, a missing or stale launcher, a missing or old VC++ runtime, a `php.ini` that PHP does not read or that was edited by hand, and the extensions that the current project needs and the active PHP does not load. For each problem, it says how to fix it.

**Pain today.** When `php -v` shows the wrong version, `composer` runs another PHP, or a project fails on a missing extension, the user has to know where Windows looks for programs and how PHP finds its `php.ini`. phpv has nothing that checks it for them.

**Limit.** `phpv doctor` only reads, and fixes nothing. A fix is one of the commands that it names. Installing PECL extensions is sub-project 2.

## Architecture

- `doctor`, a new feature package. It holds `phpv doctor`, every check, the report and its texts. It imports `composer` and `phpini` (go-architecture), and base packages.
- `phpexec`: what PHP reads and loads when a shell runs it.
- `composer`: the state of the launcher.
- `phpini`: two debts of earlier parts. The text of `php_failed`, and `Service.Apply`, which goes.
- `app`: the `doctor` command and its dependencies.

## Technologies

Go 1.27.5, from `go.mod`. No module enters.

## Specification

Read before the first task:

- `AGENTS.md`, and the skills `go-architecture`, `go-code-style`, `go-testing`, `plan-execution` and `git-workflow`.
- `docs/specs/core-and-config.md`, these sections:
  - Commands: `phpv doctor`;
  - The user PATH;
  - The VC++ runtime;
  - The launcher;
  - Distribution, Install;
  - Messages and languages;
  - Errors;
  - Testing.
- The code that the part builds on:
  - `internal/platform`: `programs.go` (`FindPrograms`), `user_env_windows.go` (`UserEnv.PathEntries`), `vcruntime.go`;
  - `internal/home`: `installed.go` and `paths.go`;
  - `internal/phpexec`: `attach.go` and `parse.go`;
  - `internal/phpini/hash.go` (`Edited`);
  - `internal/composer`: `project.go` (`ProjectExtensions`, `ExtensionName`), `launcher_copy.go`;
  - `internal/app`: `app.go`, `root.go` (`version`), and `e2e_real_test.go`.

## Global constraints

- **Branch.**
  - Work in the worktree and on the branch that the orchestrator names.
  - Make one commit per task (`git-workflow` skill), and push the branch after each one.
  - Open no pull request.
- **Docs.** Change no skill, spec, `AGENTS.md`, README or index: they belong to the orchestrator.
- **Read only.** `phpv doctor` writes nothing, takes no lock, and runs no download. A test proves it: every file under `PHPV_HOME` and every registry value it reads stays byte for byte.
- **The registry.** No test reads or writes the real `HKCU\Environment`. The user `PATH` comes from the key in `app.Deps`, and a test uses a throwaway key below `HKCU\Software` and deletes it.
- **Real end-to-end tests.** Every one of this part sits in `internal/app/e2e_real_doctor_test.go`, with the build constraint of `e2e_real_test.go`, and is named `TestRealPHP_<...>`.
- **Names.** Some names are yours, under the skills: unexported helpers, how a check splits into functions, test helpers and golden file names. The names, files, ids, keys and behaviors below are fixed.

## Libraries

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| Finding programs in the `PATH` | `platform.FindPrograms` | In, existing | It tries the folders and the extensions in a shell's order, and compares folders as the user `PATH` does. |
| What PHP reads | the output of `php --ini` | In | PHP itself says which `php.ini` it loaded and which extra files it parsed, whatever made it choose them: `PHPRC`, `PHP_INI_SCAN_DIR`, or the registry. |
| Same file | `os.SameFile` | In, standard library | `current` is a junction, so two paths of one `php.ini` differ as text. |

## Pieces

| File | Responsibility |
|---|---|
| `internal/doctor/doctor.go` | `doctor.New`, the `Service`, and `Service.Run`, which runs every check in order and returns the report. |
| `internal/doctor/path.go` | The checks `php_in_path` and `composer_in_path`. |
| `internal/doctor/launcher.go` | The check `launcher`. |
| `internal/doctor/runtime.go` | The check `vc_runtime`. |
| `internal/doctor/php_ini.go` | The checks `php_ini_read` and `php_ini_edited`. |
| `internal/doctor/project.go` | The check `project_extensions`. |
| `internal/doctor/commands.go` | `doctor.Commands`: the command, its text and its document. |
| `internal/phpexec/shell.go` | `PHP.LoadedIni` and `PHP.LoadedModules`: what PHP reads and loads when a shell runs it. |
| `internal/composer/launcher_state.go` | `Service.LauncherState`: whether `bin\composer.exe` exists and matches phpv's version. |
| `internal/i18n/locales/en/doctor.toml`, `internal/i18n/locales/es/doctor.toml` | The texts of `doctor`. |

## Common contract

**`phpv doctor`** takes no argument, and accepts the global flags. It runs the checks of the spec's table, in that order. Exit codes:

- 0 when no check finds a problem;
- 1 when one does, after the whole report, with no error line;
- 2 for bad usage.

**Text.**

- One line per check: the status word, then the check's message.
  - The status word is `ok`, `problem` or `skipped`, from the translation file. It is padded to the longest of the three in that language.
  - With color on, the word is green, red or dim.
- A problem adds its hint on the next line, under the message.
- A check that cannot run, because a read fails, is a problem. Its message is the error as `phpv` prints it (`Console.Describe`), so one broken check never hides the others.

**Document with `--json`:**

```json
{
  "checks": [
    {"id": "php_in_path", "status": "ok", "message": "...", "hint": "", "items": []},
    {"id": "composer_in_path", "status": "problem", "message": "...", "hint": "...", "items": ["C:\\ProgramData\\ComposerSetup\\bin\\composer.bat"]}
  ],
  "problems": 1
}
```

- **`checks`**
  - Every check, in order, with its `id` from the spec's table.
  - `status` is `ok`, `problem` or `skipped`.
  - `message` and `hint` are in English, as every `--json` output is (spec, Messages and languages). `hint` is empty unless the status is `problem`.
  - `items` lists what a problem is about, in the order the message names them: paths, versions or extension names. It is empty unless the status is `problem`.
- **`problems`** counts the checks whose status is `problem`.

**Texts.**

- The texts live in `doctor.toml`, with keys `doctor.<name>`.
- Each task lists the keys that it adds, and what each one tells the user.
- The help of `phpv doctor` is `doctor.doctor_short` and `doctor.doctor_long`. The help of `phpv` lists `doctor`.

## Tasks

### [x] Task 1: phpv doctor and the PATH

**Goal.** `phpv doctor` prints its report, and names any `php` or `composer` that runs before phpv's in the terminal's `PATH`.

**Delivery.**

- `internal/doctor`: `doctor.go`, `path.go` and `commands.go`, under the Common contract, with the checks `php_in_path` and `composer_in_path` of the spec's table.
  - The programs come from `platform.FindPrograms`, over the environment that `app` hands down.
  - The hint for an empty `PATH` needs the user `PATH`, which comes from `UserEnv.PathEntries` on the key of `app.Deps`. It tells "open a new terminal" apart from "run `phpv setup`".
- `internal/platform`: a `PATH` entry between double quotes, like `"C:\phpv\bin"`, names the same folder as the unquoted one, as Windows reads it. The folder comparison of `UserEnv`, which `phpv setup` and the doctor use, agrees with `FindPrograms` on that, so `phpv setup` adds no duplicate of a quoted entry.
- `internal/app`: the `doctor` command in the root. The help goldens of `phpv` change by that line alone.
- Keys in `doctor.toml`, besides the help:
  - `ok`, `problem` and `skipped`, the status words;
  - `php_in_path_ok`, the PHP that runs;
  - `php_in_path_other`, the programs that run before phpv's PHP, and its hint `php_in_path_other_hint`;
  - `php_in_path_none`, phpv's PHP is not in this terminal's `PATH`, with the hints `php_in_path_none_new_terminal` and `php_in_path_none_setup`;
  - `composer_in_path_ok`, `composer_in_path_other`, `composer_in_path_other_hint`, `composer_in_path_none` and its hints, as for PHP;
  - `no_active_version` and `no_launcher`, the reasons for a skip.

**Tests.**

- **The PATH checks:**
  - phpv's PHP first;
  - another `php.exe` first, then a `php.bat` first;
  - phpv's PHP missing, with `current` in the user `PATH` and without it;
  - `%LOCALAPPDATA%\phpv\current` unexpanded in the `PATH`;
  - no active version;
  - Composer-Setup's `composer.bat` first;
  - no `bin\composer.exe`;
  - `current` quoted in the user `PATH`: the hint knows it is there, and `phpv setup` adds no second `current`.
- **The command**, through `internal/app`, compared with golden files:
  - text and `--json`, in English and Spanish;
  - with color and without;
  - exit codes 0, 1 and 2.
- **Read only:** a run leaves `PHPV_HOME` and the registry key byte for byte.

**Do not.** The other checks (tasks 2 to 4).

**Close.** Touched checks of `doctor` and `app`; the full checks.

```check
file internal/doctor/doctor.go
tested internal/doctor/doctor.go
file internal/doctor/path.go
tested internal/doctor/path.go
file internal/doctor/commands.go
file internal/i18n/locales/en/doctor.toml
file internal/i18n/locales/es/doctor.toml
matches internal/app /doctor\.Commands\(/
```

### [x] Task 2: the launcher and the VC++ runtime

**Goal.** `phpv doctor` names a missing or stale Composer launcher, and the installed versions that cannot start for lack of the VC++ runtime.

**Delivery.**

- `internal/composer/launcher_state.go`: `Service.LauncherState(version string) (LauncherState, error)`.
  - It reports whether `bin\composer.exe` exists, the content of `bin\.launcher-version`, and whether the copy is stale for `version`.
  - It uses the same release rule as `RefreshLauncher`: for a `version` that is not a release, the copy is never stale.
- `internal/doctor/launcher.go`: the check `launcher`, with the version that `phpv --version` prints.
- `internal/doctor/runtime.go`: the check `vc_runtime`.
  - It checks every installed version through `Deps.CheckVCRuntime`.
  - The message names the versions that need a newer runtime, the newest runtime they need, and the installed runtime or none.
  - The hint gives `Deps.VCRuntimeURL`.
- Keys:
  - `launcher_ok`;
  - `launcher_missing` and `launcher_stale`, with the hint `launcher_hint`, which says to run `phpv setup` with Composer closed;
  - `not_a_release`, the reason for a skip;
  - `vc_runtime_ok`, `vc_runtime_old`, `vc_runtime_missing` and `vc_runtime_hint`;
  - `no_versions`, the reason for a skip.

**Tests.**

- **`LauncherState`:**
  - no `composer.exe`;
  - no version file;
  - the same version, then another one;
  - `(devel)`.
- **The `launcher` check:** ok, missing, stale and skipped.
- **The `vc_runtime` check**, through a fake `CheckVCRuntime`:
  - every version is fine;
  - one version needs more than the installed runtime;
  - no runtime at all;
  - no installed version;
  - a check that fails reports a problem, and the checks after it still run.
- **Goldens** of both checks, in English and Spanish.

**Do not.** The `php.ini` checks (task 3).

**Close.** Touched checks of `composer`, `doctor` and `app`; the full checks.

```check
file internal/composer/launcher_state.go
tested internal/composer/launcher_state.go
file internal/doctor/launcher.go
tested internal/doctor/launcher.go
file internal/doctor/runtime.go
tested internal/doctor/runtime.go
matches internal/i18n/locales/en/doctor.toml /^vc_runtime_hint = /
```

### [ ] Task 3: the php.ini that PHP reads

**Goal.** `phpv doctor` names a `php.ini` that PHP reads in place of phpv's, the extra files it parses, and the `php.ini` files edited by hand.

**Delivery.**

- `internal/phpexec/shell.go`: `PHP.LoadedIni(ctx) (LoadedIni, error)`.
  - It runs `php --ini` as `Attach` runs PHP: no `-n` and no `-c`, with phpv's environment unchanged.
  - It returns the loaded file, empty when there is none, and the additional files, in the order PHP lists them.
  - A PHP that does not start is a `StartupError`.
- `internal/doctor/php_ini.go`:
  - The check `php_ini_read` compares the loaded file with the active version's `php.ini`, through `os.SameFile`.
    - When they differ and `PHPRC` is set, it names `PHPRC` and its value. Otherwise it names the registry value `IniFilePath` below `HKEY_LOCAL_MACHINE\SOFTWARE\PHP`.
    - When there are additional files, it names `PHP_INI_SCAN_DIR` and its value.
    - When PHP loads no `php.ini`, the hint is to open `phpv config` and press `ctrl+s`, which writes the missing file.
  - The check `php_ini_edited` covers every installed version whose `php.ini` is edited by hand, as `phpini.Edited` says. A missing `php.ini` is not edited.
- Keys:
  - `php_ini_read_ok`;
  - `php_ini_read_other`, with the hints `php_ini_read_phprc_hint` and `php_ini_read_registry_hint`;
  - `php_ini_read_none`, with the hint `php_ini_read_none_hint`;
  - `php_ini_read_scan`, with the hint `php_ini_read_scan_hint`;
  - `php_not_starting`, the active PHP does not start, with its line;
  - `php_ini_edited_ok`, `php_ini_edited` and `php_ini_edited_hint`, which name `phpv ini import` and `--force`.
- `internal/app/e2e_real_doctor_test.go`: with real PHP 8.5 installed by phpv:
  - `PHPRC` set to a folder that holds another `php.ini` makes `php_ini_read` a problem that names it;
  - without `PHPRC`, the check is ok;
  - a hand edit makes `php_ini_edited` a problem.

**Tests.**

- **`LoadedIni`,** against the fake PHP:
  - a loaded file and no extra files;
  - no file;
  - two extra files;
  - a PHP that does not start.
- **The `php_ini_read` check:**
  - phpv's file, reached through the `current` junction;
  - another file, with `PHPRC` set and without it;
  - extra files;
  - no file;
  - a PHP that does not start.
- **The `php_ini_edited` check:**
  - none edited;
  - two edited;
  - a missing `php.ini`;
  - no installed version.

**Do not.** The project's extensions (task 4).

**Close.** Touched checks of `phpexec`, `doctor` and `app`; the real end-to-end test of this task, alone; the full checks.

```check
file internal/phpexec/shell.go
tested internal/phpexec/shell.go
matches internal/phpexec/shell.go /func \(p PHP\) LoadedIni\(/
file internal/doctor/php_ini.go
tested internal/doctor/php_ini.go
file internal/app/e2e_real_doctor_test.go
```

### [ ] Task 4: the project's extensions

**Goal.** `phpv doctor`, run in a project's folder, names the `ext-*` that the project asks for and the active PHP does not load. It says which ones `phpv ext sync` turns on, and which ones need PECL.

**Delivery.**

- `internal/phpexec/shell.go`: `PHP.LoadedModules(ctx) ([]string, error)`, the modules of `php -m`, as `LoadedIni` runs PHP.
- `internal/doctor/project.go`: the check `project_extensions`.
  - The names come from `composer.ProjectExtensions` of the working folder, which comes from `Deps.Getwd`.
  - The loaded modules are read as Composer names, through `composer.ExtensionName`.
  - A missing name whose `php_<name>.dll` exists in the active version's `ext` folder is one that `phpv ext sync` turns on. Every other missing name needs PECL.
  - The message names both groups.
  - A project file that cannot be read is a problem, with that error's message.
  - The check is skipped when the folder has neither `composer.json` nor `composer.lock`, and when no version is active.
- `phpini`: the text of `php_failed`, in both languages, names the modules and the settings of PHP, since `phpv ext sync` reads its modules.
- The fake PHP of `phpexectest` can leave a module of its fixed list out of one build, so a build where opcache is a DLL can be tested.
- Keys:
  - `project_extensions_ok`;
  - `project_extensions_missing`, with the hint `project_extensions_sync_hint`;
  - `project_extensions_pecl`, with the hint `project_extensions_pecl_hint`;
  - `no_project`, the reason for a skip.
- `internal/app/e2e_real_doctor_test.go`: a project that requires `ext-mbstring` and `ext-redis`, with mbstring off in PHP 8.5.
  - The check names mbstring for `phpv ext sync`, and redis for PECL.
  - After `phpv ext sync`, only redis is left.

**Tests.**

- **`LoadedModules`,** against the fake PHP.
- **The check:**
  - every name loaded;
  - one missing with its DLL;
  - one missing without it;
  - `ext-zend-opcache` loaded as `Zend OPcache`;
  - opcache missing on a build where it is a DLL, and `phpv ext sync` named for it;
  - no project;
  - an invalid `composer.json`;
  - no active version.
- **Goldens** of the full report of a project, in English and Spanish.

**Do not.** Turn anything on: the hint names `phpv ext sync`.

**Close.** Touched checks of `phpexec`, `doctor` and `app`; the real end-to-end test of this task, alone; the full checks.

```check
matches internal/phpexec/shell.go /func \(p PHP\) LoadedModules\(/
file internal/doctor/project.go
tested internal/doctor/project.go
matches internal/i18n/locales/en/doctor.toml /^project_extensions_pecl_hint = /
matches internal/app/e2e_real_doctor_test.go /redis/
```

### [ ] Task 5: one way to apply a change in phpini

**Goal.** `phpini` applies every change through `ApplyChanges`, so no exported method lives only for tests.

**Delivery.**

- `internal/phpini`: `Service.Apply` goes. Since `ApplyChanges`, only tests call it.
- Its tests move to `ApplyChanges` when they attack something that the tests of `ApplyChanges` do not attack yet: one layer, the hand-edit check, the startup check, a failed rename, the lock. The others go.

**Tests.** The attacks of the old tests, kept on `ApplyChanges`. Coverage of `phpini` stays at least where it was.

**Do not.** Change the behavior of `ApplyChanges` or of any command.

**Close.** Touched checks of `phpini`; the full checks.

```check
no-match internal/phpini /func \(s \*Service\) Apply\(/
```

## Debts
