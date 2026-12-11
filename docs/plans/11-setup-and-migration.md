# 11. Setup and migration

**Goal.** `phpv setup` makes a machine ready with one command: phpv and the active PHP in the user `PATH`, `PHPV_HOME` saved, the Composer launcher copied, and a PowerShell phpv installation migrated into layers. Every command refreshes a stale launcher, and a double click on `phpv.exe` explains itself in the user's language.

**Pain today.** After installing phpv, nothing puts `current` or `bin` in the `PATH`, the `composer.exe` launcher of part 10 is never copied, and a PowerShell phpv installation keeps its old command, its old launchers and `php.ini` files that phpv treats as edited by hand.

**Limit.** The deep checks of the `PATH`, the VC++ runtime and the project's extensions are `phpv doctor` (part 13). The install script and the Scoop manifest that run `phpv setup` are part 14.

## Architecture

- `setup`, a new feature package: `phpv setup`, the recognition of a PowerShell phpv installation, and the steps of the migration outside the layers. It imports `composer` and `phpini` (go-architecture), and base packages.
- `phpini`: the steps of the migration inside the layers, one use case, built on the import of part 09 and on `ApplyChanges` of part 12.
- `composer`: copying the launcher, and refreshing a stale copy.
- `platform`: the raw entries of the user `PATH`, beside `UserEnv`'s existing `PrependPath`, `RemoveFromPath` and `SetVariable`; and every program of one name that a `PATH` finds.
- `app`: the `setup` command, the refresh before every command, the text of a double click, and the dependencies tests replace: the registry key, the broadcast.

## Technologies

Go 1.27.5, from `go.mod`. No module enters.

## Specification

Read before the first task:

- `AGENTS.md`, and the skills `go-architecture`, `go-code-style`, `go-testing`, `plan-execution` and `git-workflow`.
- `docs/specs/core-and-config.md`: D6, D9, D10; Commands, `phpv setup`; The user PATH; Import; Migration from the PowerShell phpv; Writing safely; The launcher; Distribution, Install; Messages and languages; Errors; Testing; the acceptance tests of setup and migration.
- The code the part builds on:
  - `internal/platform/user_env_windows.go`, `user_env_other.go` and their tests;
  - `internal/phpini`: `import.go`, `import_diff.go`, `ini_file.go`, `hash.go`, `apply.go` (`ApplyChanges`);
  - `internal/composer`: `composer.go`, `launcher.go`;
  - `internal/app`: `app.go`, `launcher.go`, `root.go` (`version`), and the tests `e2e_real_test.go` and `e2e_real_composer_test.go`;
  - `cmd/phpv/main.go`.

## Global constraints

- Work in the worktree and on the branch that the orchestrator names. One commit per task (`git-workflow` skill). After each task's commit, push the branch; the first push is `git push -u origin feat/setup`. Open no pull request.
- No skill, spec, `AGENTS.md`, README or index changes: they belong to the orchestrator.
- No test writes under the real `HKCU\Environment`, and no test broadcasts `WM_SETTINGCHANGE`: the key and the broadcast come from `app.Deps`. A test key lives below `HKCU\Software`, with a unique name, and the test deletes it.
- Every real end-to-end test of this part sits in `internal/app/e2e_real_setup_test.go`, with the build constraint of `e2e_real_test.go`, and is named `TestRealPHP_<...>`.
- Names you choose, like unexported helpers, the split of a use case into functions, test helpers and golden file names, are yours, under the skills. The names, files, codes, keys and behaviors below are fixed.

## Libraries

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| Registry and broadcast | `UserEnv` and `BroadcastEnvironmentChange` in `platform` | In, existing | Built and tested; this part is their first consumer. |
| Finding `php` in the `PATH` | `exec.LookPath` | Out | It returns the first match only, and `os/exec` lives in `phpexec` and `platform`. `platform.FindPrograms` walks every entry, and compares folders as the user `PATH` does. |
| Double-click text | cobra's `MousetrapHelpText` and `MousetrapDisplayDuration` | In, existing | cobra already detects Explorer; phpv gives it the translated text. |

## Pieces

| File | Responsibility |
|---|---|
| `internal/platform/user_env_windows.go`, `user_env_other.go` | `UserEnv.PathEntries`: the raw entries of the user `PATH`. |
| `internal/composer/launcher_copy.go` | `Service.CopyLauncher` and `Service.RefreshLauncher`: the copy of phpv as `bin\composer.exe`, and its version file. |
| `internal/phpini/migrate.go` | `Service.Migrate`: steps 1 to 3 of the migration. |
| `internal/setup/setup.go` | `setup.New`, the `Service`, and `Service.Run`: the steps of `phpv setup`. |
| `internal/setup/recognize.go` | The artifacts of a PowerShell phpv installation. |
| `internal/setup/migrate.go` | Steps 4 and 5 of the migration, and the folder of the old script. |
| `internal/platform/programs.go` | `FindPrograms`: every file that a `PATH` finds for one program name, in order. |
| `internal/setup/other_php.go` | The other PHPs that `phpv setup` warns about. |
| `internal/setup/commands.go` | `setup.Commands` and `setup.ErrorTable`. |
| `internal/setup/errors.go` | The errors of `setup`. |
| `internal/i18n/locales/en/setup.toml`, `internal/i18n/locales/es/setup.toml` | The texts of `setup`. |

## Common contract

**`phpv setup`.** No argument; the global flags. Its steps, their order and what each changes are the spec's Distribution, Install. Exit codes: 0 when every step is done, also when nothing changed; 1 for an error; 2 for bad usage.

**Its document with `--json`:**

```json
{
  "path": {"added": ["C:\\Users\\you\\AppData\\Local\\phpv\\bin"], "removed": []},
  "phpv_home": {"value": "C:\\Users\\you\\AppData\\Local\\phpv", "saved": true},
  "launcher": {"path": "C:\\Users\\you\\AppData\\Local\\phpv\\bin\\composer.exe", "copied": true},
  "migration": null,
  "other_php": ["C:\\xampp\\php\\php.exe"]
}
```

- `path.added` and `path.removed` list the entries that changed, in order. `phpv_home.saved` and `launcher.copied` are false when nothing had to change.
- `migration` is `null` when no PowerShell phpv installation was recognized. Otherwise: `{"versions": [...], "global": [...], "deleted": [...], "old_script": "C:\\tools\\phpv"}`. `versions` holds one item of the `ini import` document per imported version. `global` lists the names that went to the global layer, as `changed` does in the writing document. `deleted` lists the old launchers deleted. `old_script` is the folder of the old script, or `null` when no `PATH` entry named it.
- `other_php` lists full paths, in the order of the `PATH`, without repeats.

**Errors.** Every code has its message and hint keys in the translation file of the package whose table maps it:

| Code | Exit | When |
|---|---|---|
| `user_env_failed` | 1 | The user `PATH` or `PHPV_HOME` cannot be read or written; names the value. |
| `launcher_in_use` | 1 | `bin\composer.exe` cannot be replaced, because Windows keeps it in use; the hint says to close Composer and run `phpv setup` again. |
| the codes of `phpini` | 1 | A migration whose check fails, or that a lock stops, as `phpv ini import` reports it. |

**Texts.** The texts of `setup` live in `setup.toml`, with keys `setup.<name>`; a task lists the keys it adds, with what each tells the user. The help of `phpv setup` is `setup.setup_short` and `setup.setup_long`.

## Tasks

### [x] Task 1: the launcher copy and its refresh

**Goal.** phpv can copy itself as the Composer launcher with its version, and every command refreshes a stale copy.

**Delivery.**

- `internal/composer/launcher_copy.go`:
  - `Service.CopyLauncher(exe, version string) (bool, error)`: copies the file at `exe` to `bin\composer.exe`, beside it and renamed in one step, then writes `version` to `bin\.launcher-version`; false when both already match, compared by the version file and the size of the copy. A rename that Windows refuses because the file is in use is `launcher_in_use`.
  - `Service.RefreshLauncher(exe, version string) (bool, error)`: the spec's Stale copy, without the lock of `PHPV_HOME`. Nothing when `bin\composer.exe` does not exist, or when `version` is not a release: exactly `vMAJOR.MINOR.PATCH`, like `v0.1.0`, so a pseudo-version and `(devel)` are not. Otherwise `CopyLauncher` when the version file differs.
- `internal/app`: before every command, except when the binary runs as the launcher, `RefreshLauncher` with `Deps.Executable` and the version that `phpv --version` prints. An error never changes the command's result; `--verbose` shows it on stderr.

**Tests.**

- Copy into an empty `bin`; again with the same version, no copy; a new version, copied; a `composer.exe` held open on Windows, `launcher_in_use`, and the old copy and version file kept.
- Refresh: no `composer.exe`; `(devel)` and a pseudo-version; the same version; another version; a copy that fails, which the command beside it ignores.
- `internal/app`: a command refreshes a stale copy; the launcher never refreshes itself; a failed refresh leaves the exit code of the command.

**Do not.** `phpv setup` (task 2).

**Close.** Touched checks of `composer` and `app`; the full checks.

```check
file internal/composer/launcher_copy.go
tested internal/composer/launcher_copy.go
matches internal/composer/launcher_copy.go /func \(s \*Service\) RefreshLauncher\(/
matches internal/app /RefreshLauncher/
```

### [x] Task 2: phpv setup

**Goal.** `phpv setup` puts phpv and the active PHP in the user `PATH`, saves `PHPV_HOME`, copies the launcher and warns about every other PHP, and a second run changes nothing.

**Delivery.**

- `internal/platform`:
  - `UserEnv.PathEntries() ([]string, error)`, the raw entries of the user `PATH`, empty ones dropped, as `PrependPath` reads them.
  - `programs.go`: `FindPrograms(name string, getenv func(string) string) []string`, every file that the `PATH` of `getenv` finds for `name`, in the order a shell tries them: folder by folder and, on Windows, `name` with each extension of `PATHEXT` in its order, `.COM;.EXE;.BAT;.CMD` when it is unset; elsewhere, `name` alone. A folder listed twice, compared as the user `PATH` compares folders, is searched once.
- `internal/setup`: `setup.go`, `other_php.go`, `commands.go` and `errors.go`, under the Common contract, without the migration: steps 1, 2 and 4 of the spec, and the closing line. The other PHPs are what `FindPrograms("php", ...)` finds in the environment that `app` hands down, without those under `PHPV_HOME`.
- `internal/app`: `Deps.UserEnvKey`, the registry subkey below `HKEY_CURRENT_USER` that holds the user environment, and `Deps.Broadcast`, the function that announces a change. `cmd/phpv/main.go` sets them to `platform.UserEnvironmentKey` and `platform.BroadcastEnvironmentChange`. When either is empty, `phpv setup` stops with an internal error before it reads the registry, so a test that sets neither never reaches the real key. The `setup` command in the root, and `setup.ErrorTable` in the error table. The help of `phpv` lists `setup`: its goldens change by that line alone.
- Keys in `setup.toml`, besides the codes and the help:
  - `path_added`, the folders put in the user `PATH`; `path_unchanged`, the `PATH` already had them;
  - `home_saved`, `PHPV_HOME` and its value;
  - `launcher_copied`, the path of the launcher; `launcher_unchanged`, it was current;
  - `other_php`, a `php.exe` that wins over phpv's, and that `phpv doctor` explains how to remove;
  - `new_terminal`, terminals opened before keep the old `PATH`.

**Tests.**

- `FindPrograms`: two folders that hold `php.exe`, in their order; `php.bat` and `php.exe` in one folder, in the order of `PATHEXT`; one folder listed raw with a variable and again expanded, searched once; `PATHEXT` unset; a folder that does not exist.
- Use case, against a throwaway registry key and a counted broadcast: a first run; a second run, which writes nothing and broadcasts nothing; a `PATH` with `%LOCALAPPDATA%\phpv\current`, unexpanded, which counts as present; other PHPs, one under `PHPV_HOME`, which is not reported; a launcher in use; a `Deps` without a key, which reads nothing.
- Commands, through `internal/app`: text and `--json`, compared with golden files, in English and Spanish; exit codes 0, 1 and 2.

**Do not.** The migration (tasks 3 and 4).

**Close.** Touched checks of `platform`, `setup` and `app`; the full checks.

```check
file internal/setup/setup.go
tested internal/setup/setup.go
file internal/setup/other_php.go
tested internal/setup/other_php.go
file internal/setup/commands.go
file internal/setup/errors.go
file internal/i18n/locales/en/setup.toml
file internal/i18n/locales/es/setup.toml
matches internal/platform/user_env_windows.go /func \(e UserEnv\) PathEntries\(/
file internal/platform/programs.go
tested internal/platform/programs.go
matches internal/app/app.go /UserEnvKey/
```

### [x] Task 3: the migration inside the layers

**Goal.** `phpini` moves the `php.ini` files of a PowerShell phpv installation into layers and regenerates every version, all or nothing.

**Delivery.**

- `internal/phpini/migrate.go`: `Service.Migrate(ctx context.Context) (MigrateResult, error)`, steps 1 to 3 of the spec's Migration, under one lock:
  - The imports are those of `phpv ini import`, computed without writing, for every version whose `php.ini` has no `phpv-hash` line.
  - The common values go to the global layer only while `config\global.toml` does not exist; a value is common when every imported version has it, with the same value.
  - One change of every layer, as `ApplyChanges` makes it, with `Force`, since a `php.ini` without a hash counts as edited, and inside the lock of the migration, since the lock of `PHPV_HOME` is not re-entrant. The backups are written only after every check passes; a failure writes nothing.
  - `MigrateResult` holds the imported versions, as `ini import` reports them, and the names that went to the global layer.
- `phpini.PowerShellBlock(text []byte) bool`: the `php.ini` has no `phpv-hash` line and holds a comment line that starts with `; phpv:`.

**Tests.**

- With the fake PHP: two versions with the PowerShell block and the same extensions, which go global; an extension in one version only, which stays in its layer; a directive in both with different values, which stays in each; a `config\global.toml` that exists, so nothing goes global; a version without `php.ini`, regenerated; a startup failure, which writes no layer, no `php.ini` and no backup; a second run, which imports nothing.
- `PowerShellBlock`: with and without the comment line, with a `phpv-hash` line.

**Do not.** The user `PATH` and the old launchers (task 4).

**Close.** Touched checks of `phpini`; the full checks.

```check
file internal/phpini/migrate.go
tested internal/phpini/migrate.go
matches internal/phpini/migrate.go /func \(s \*Service\) Migrate\(/
matches internal/phpini /func PowerShellBlock\(/
```

### [x] Task 4: phpv setup migrates a PowerShell phpv

**Goal.** `phpv setup` recognizes a PowerShell phpv installation and migrates it: layers, `PATH`, old launchers, and the folder of the old script named.

**Delivery.**

- `internal/setup/recognize.go`: the three artifacts of the spec; `recognize` reads the user `PATH` through `UserEnv.PathEntries`.
- `internal/setup/migrate.go`: when recognized, `phpini.Service.Migrate`, then step 4 through `UserEnv.RemoveFromPath`, then step 5. Step 3 of `phpv setup` in the spec's order, with the one broadcast of step 1 covering every `PATH` change.
- The `migration` field of the document, under the Common contract.
- Keys in `setup.toml`: `migrated_version`, a version whose `php.ini` moved into layers, and its backup; `migrated_global`, the names that went to the global layer; `old_launchers_deleted`, the files deleted; `old_script`, the folder of the old script, which can be deleted.
- `internal/app/e2e_real_setup_test.go`: the acceptance test "`phpv setup` migrates a PowerShell phpv installation", with PHP 8.4 and 8.5 installed by phpv and turned into a PowerShell installation: each `php.ini` rewritten as the spec's table says, `config\` removed, `composer\composer.bat` and `composer\composer` created, and a throwaway registry key whose `PATH` holds a folder with `phpv.cmd`, whose parent holds `phpv.ps1`, and `%PHPV_HOME%\composer`. After `phpv setup`, `php -m` and `ini_get_all()` of each version are those from before, the old entries are gone from that `PATH`, and a second run migrates nothing.

**Tests.**

- Recognition: each artifact alone; none.
- Use case: a full migration; only the old launchers; only the `PATH` entry; a failed migration, which leaves the `PATH` and the old launchers as they were.
- Commands: the text and the document of a migration, compared with golden files, in English and Spanish.

**Do not.** Touch the folder of the old script.

**Close.** Touched checks of `setup` and `app`; the real end-to-end test of this task, alone; the full checks.

```check
file internal/setup/recognize.go
tested internal/setup/recognize.go
file internal/setup/migrate.go
tested internal/setup/migrate.go
matches internal/i18n/locales/en/setup.toml /^old_script = /
file internal/app/e2e_real_setup_test.go
```

### [x] Task 5: a double click on phpv.exe

**Goal.** Started from Explorer, phpv says in the user's language that it is a command-line tool, and names `phpv setup` and `phpv --help`.

**Delivery.**

- `internal/app`: cobra's `MousetrapHelpText` from the key `app.mousetrap`, in English and Spanish; the display lasts five seconds.

**Tests.**

- The text in both languages, set before the root command runs; the key exists in both files.

**Do not.** Run `phpv setup` on a double click.

**Close.** Touched checks of `app`; the full checks.

```check
matches internal/i18n/locales/en/app.toml /^mousetrap = /
matches internal/i18n/locales/es/app.toml /^mousetrap = /
matches internal/app /MousetrapHelpText/
```

## Debts

- Task 1, open reading: the version of `phpv --version` is now `Deps.Version`, and empty takes the build version, because a test binary has none and the refresh needs a release to be tested. `cmd/phpv/main.go` leaves it empty.
- Task 1, open reading: the paths of `bin\composer.exe` and `bin\.launcher-version` are `home.Home.LauncherPath` and `LauncherVersionPath`, since `home` owns the paths of the tree.
- Task 1, open reading: the `--verbose` line of a refresh that fails goes through a new `console.Console.Trace`, because only `console` prints. It is English, prefixed `phpv: `, and needs no translation key.
- Task 1, finding outside the scope: at the baseline, `TestText_TimeoutsCutAnAttemptAndAreRetried/headers_never_sent` of `internal/download` failed once on the shared machine and passed alone.
- Task 2, open reading: `UserEnv.SetFolderVariable(name, folder)` is new in `internal/platform`, beside `PathEntries`. It saves `PHPV_HOME` only when the variable does not name the folder yet, compared as `PrependPath` compares, so a second run writes nothing and broadcasts nothing.
- Task 2, open reading: `platformtest.UserEnvKey`, a throwaway key below `HKEY_CURRENT_USER\Software` with a unique name, deleted at cleanup, is new in `internal/platform/platformtest`; the use-case and app tests use it, and none touches `HKCU\Environment`.
- Task 2, open reading: the broadcast goes out once, after every step, and also when a later step failed, so what an earlier step wrote is announced. A broadcast that fails does not fail `phpv setup`, since a slow window often makes `SendMessageTimeout` report failure and the next sign-in reads the change anyway; the error shows only with `--verbose`, through `console.Console.Trace`.
- Task 2, open reading: `Service.Run` takes no `context` yet, and `Result.Migration` is a placeholder that stays `null`; task 4 adds the context with the migration.
- Task 2, open reading: the text mode prints one block on stdout, one line per step that has something to say, and `new_terminal` always last; stderr stays empty.
- Task 3, open reading: `Migrate` imports nothing, and writes nothing, when no installed version has a `php.ini` without a `phpv-hash` line; a version without a `php.ini` is regenerated only when the migration imports another one, since then the global layer changes and reaches every installed version.
- Task 3, open reading: a `php.ini` that phpv generated and someone edited (its hash does not match) is not part of the migration, and `Force` would overwrite it, so `Migrate` stops with an `*EditedError` that names it, before it writes anything.
- Task 3, open reading: `ImportedVersion.Imported` of a migration lists what stayed in the layer of the version; what went to the global layer is in `MigrateResult.Global` alone. `LeftOut` is what `ini import` says, so every version lists `extension_dir` as reserved, since the block of the PowerShell phpv sets it.
- Task 3, open reading: a backup that cannot be written removes the backups that the run wrote before it, so a failed migration leaves nothing behind. Inside `phpini`, `apply` gained a variant, `applyThen`, that runs a step between the PHP check and the first write; `ApplyOptions` did not change.
- Task 4, open reading: `platform.ExpandFolder(folder, getenv)` is now exported, it was `expandFolder`, so recognition expands the raw `PATH` entries as `FindPrograms` does; `PHPV_HOME` takes the phpv folder when the variable is empty.
- Task 4, open reading: `setup.Options` gained nothing. `Run` takes the `context`, `Result.Migration` is a `*Migration`, and the migration builds `phpini.New(home)` itself, since `Migrate` needs nothing else.
- Task 4, open reading: `RemoveFromPath` receives the raw entries, as they are in the registry, and `path.removed` lists them the same way. The `%PHPV_HOME%\composer` entry is not an artifact: it leaves the `PATH` only when another artifact recognized the installation.
- Task 4, open reading: one text key beyond the four of the plan, `path_removed`, so text mode tells which entries left the `PATH`. The lines of a migration come in this order: versions, global layer, `PATH`, old launchers, old script.
- Task 4, open reading: an old launcher that cannot be deleted stops the migration with an error that maps to `unexpected`; the `PATH` is already clean and the next run finishes the deletion, since the other launcher or the `php.ini` files still recognize the installation. What was deleted before stays in the document.
- Task 4, open reading: any artifact starts `Migrate`, which acts on every `php.ini` without a `phpv-hash` line, as step 1 of the spec says, so a machine with only the old `PATH` entry imports the `php.ini` files that carry the PowerShell block.
- Task 4, open reading: the real end-to-end test installs phpv in an ASCII folder. PHP reads the absolute `extension_dir` of the PowerShell `php.ini` through the ANSI functions, so in a folder like `phpv José` it would load no extension before the migration, and the test would compare nothing. It compares `php -m` and `ini_get_all()` of each version except `extension_dir`, which phpv sets to `ext` and a layer cannot change.
- Task 4, open reading: `realPHPVIn` of the real end-to-end helpers takes optional changes to `app.Deps`, so the test sets the throwaway key, the running binary and the broadcast counter without a second helper.
- Task 5, open reading: `app.Deps.ExplainDoubleClick` is new, and `cmd/phpv` sets it. cobra keeps the text of a double click in package variables that its own hook reads in every run on Windows, so a run that wrote them would race with the parallel runs of the tests under `go test -race`. Only a run with the field set writes them, and the tests that set it do not call `t.Parallel`. cobra still detects Explorer, prints the text and exits, so no command, `phpv setup` included, runs on a double click.
- Task 5, open reading: the text of the key `app.mousetrap` holds no final line break, and `explainDoubleClick` adds the one that cobra does not. `MousetrapDisplayDuration` is set to five seconds, which is also cobra's default, so the spec's figure does not depend on it.
- Task 5, not run: no gcc on the machine of this part, so the race detector never ran here, and the double click itself, which needs Explorer, was not exercised: tests check what cobra receives.
- Fix round, open reading: the old script that lives in the phpv folder, or in a folder that holds it, is named by its two files, `phpv.ps1` and `phpv.cmd`, with their paths, in a new line `setup.old_files`; `old_script` of the document says `null` then, since no folder can be deleted, and the document holds no field for the two files. Setup leaves the `bin` and `current` folders of phpv on the `PATH` even when the old command lives in them, and `path.removed` never lists them.
