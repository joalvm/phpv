# Part 28: Composer in phpv's folder

**Goal:** Composer and its global packages live in the phpv folder. The command of a global package, like `laravel`, runs with the active PHP in any terminal, as `php` and `composer` do. `phpv install composer` installs Composer, `phpv uninstall composer` removes it with its launcher and its global packages, and the group `phpv composer` leaves.

**Architecture:**

- `internal/composer` starts PHP with `COMPOSER_HOME` set to `%PHPV_HOME%\composer`, reads the names of the global packages, and removes Composer.
- `internal/platform` adds a missing folder of the user `PATH` right after the folder before it, so `internal/setup` can put `composer\vendor\bin` after `bin` and `current` on a `PATH` that already has them.
- `internal/home` sets aside the launcher and the folder of Composer, and its clean-up removes what a removal left.
- `internal/versions` takes `composer` as the argument of `phpv install` and `phpv uninstall`, and prints both drawings. `internal/app` no longer adds the group `phpv composer`.

**Technologies:** Go and the modules of `go.mod`, with no new module.

**Specification:**

- [core-and-config.md](../specs/core-and-config.md): [D6](../specs/core-and-config.md#d6-phpv-manages-composer-and-starts-it-with-a-native-launcher); [Composer](../specs/core-and-config.md#composer) under Commands, which says that `phpv install composer` and `phpv update` take the place of the group; under Composer, [The launcher](../specs/core-and-config.md#the-launcher), [Install and update](../specs/core-and-config.md#install-and-update), [Global packages](../specs/core-and-config.md#global-packages) and [phpv uninstall composer](../specs/core-and-config.md#phpv-uninstall-composer); [The user PATH](../specs/core-and-config.md#the-user-path); the steps of `phpv setup` under [Install](../specs/core-and-config.md#install); the row `launcher` of the checks of `phpv doctor` under [Versions](../specs/core-and-config.md#versions); [Set-aside folders](../specs/core-and-config.md#set-aside-folders).
- [terminal.md](../specs/terminal.md#every-other-command): the rows of `phpv install composer`, `phpv uninstall composer` and `phpv setup`.
- The approved screens `setup`, `install-composer` and `uninstall-composer` in `docs/specs/screens`.
- The research [composer-global-packages.md](../research/composer-global-packages.md).
- The skills `go-architecture`, `go-code-style`, `go-testing`, `terminal-design`, `plan-execution` and `git-workflow`.

**Global constraints:**

- The branch is `feat/composer-folder`, which holds this plan and the screens `setup`, `install-composer` and `uninstall-composer` as the owner approved them. The test of `internal/conventions` that finds an approved screen without its test is red from the first commit: task 3 gives `setup` its test, task 4 `install-composer` and task 5 `uninstall-composer`. One commit per task. No push: the orchestrator pushes and opens the pull request.
- Tests on this machine run with `-p 2` and `GOMAXPROCS=6`, one `go test` at a time.
- The full screen keeps its row of Composer: part 30 builds the tab Composer. The question of `phpv install <version>` that offers Composer, and the line of Composer in `phpv update`, keep their output. The short texts of `phpv install` and `phpv uninstall`, which the approved screen `help` lists, stay as they are.
- `README.md`, `README.es.md` and the specs belong to the orchestrator, who changes them after the review.

## Libraries

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| The environment of PHP | `phpexec.NewWithEnviron` in `internal/phpexec/php.go` | Use it | It starts PHP from the environment that a function returns, as `phpv doctor` does. |
| One value of a variable | `os/exec` | Rely on it | Task 1 reads the go doc of `Cmd.Env` at the Go version of `go.mod` first: with a name twice, only the last value is used, compared without case on Windows. If the doc says otherwise, the environment that phpv builds holds `COMPOSER_HOME` once. |
| The keys of `composer.json` in their order | `encoding/json`, `Decoder.Token` | Use it | A map loses the order of the keys, and the tokens of a decoder keep it. |
| Setting aside and removing | `Aside`, `removeLeftover` and `Rename` in `internal/home` | Use them | They set a version aside, remove its programs first, and leave what a process holds for a later run, which `Options.Left` hears. |
| A file held open in tests | `platformtest.HoldOpen` in `internal/platform/platformtest/holdopen_windows.go` | Use it | It opens a file without sharing its deletion, as a running PHP holds `composer.phar`. |
| The user `PATH` | `UserEnv.PrependPath` in `internal/platform/user_env_windows.go` | Change it | It already compares folders as [The user PATH](../specs/core-and-config.md#the-user-path) says; only where it puts a missing folder changes. |
| Plural texts | `Translator.Plural` in `internal/i18n/plural.go` | Use it | It picks `<name>_one` or `<name>_many`. |
| A new dependency | none | None | Nothing here needs code that phpv lacks. |

## Pieces

| Piece | Package | File | Does |
|---|---|---|---|
| `Service.Launch` | `composer` | `launcher.go` | Starts PHP with `COMPOSER_HOME` set to the folder of Composer. |
| `Service.GlobalPackages` | `composer` | `global.go` (new) | The names of the global packages, in their order. |
| `UserEnv.PrependPath` | `platform` | `user_env_windows.go` | Puts a missing folder right after the one before it. |
| `Home.ComposerBinDir` | `home` | `paths.go` | The folder of the commands of the global packages. |
| `phpv setup` | `setup` | `setup.go`, `commands_print.go` | Puts that folder in the `PATH`, copies the launcher only with Composer, and prints its drawing. |
| `launcher` of `phpv doctor` | `doctor` | `launcher.go` | Skipped without Composer. |
| `phpv install composer` | `versions` | `commands_install.go`, `commands_composer.go` | Installs Composer and prints its drawing. |
| `Home.SetAsideComposer`, `ComposerAside` | `home` | `aside_composer.go` (new), `clean.go` | Sets aside the launcher and the folder of Composer, and cleans what stays. |
| `Service.Uninstall`, `UninstallResult` | `composer` | `uninstall.go` (new), `errors.go` | Removes Composer. |
| `phpv uninstall composer` | `versions` | `commands_update.go`, `commands_composer.go` | Runs the removal and prints its drawing. |

## Facts

- **Where Composer keeps global packages.** `composer global` works on the `composer.json`, `composer.lock` and `vendor` of `COMPOSER_HOME`, and puts the command `X` of a package in `vendor\bin` as a proxy `X` and an `X.bat` that runs `php` from the `PATH` ([research, section 1](../research/composer-global-packages.md#1-what-composer-global-writes)).
- **A `PATH` entry before its folder.** A terminal that had the entry when it started finds a command that lands in the folder later ([research, section 2](../research/composer-global-packages.md#2-how-the-commands-reach-the-path)).
- **Renaming a running program.** Windows lets a program be renamed while it runs ([Set-aside folders](../specs/core-and-config.md#set-aside-folders)), so the rename of `bin\composer.exe` succeeds while Composer runs. Whether Windows refuses to rename a folder that holds a file opened without sharing its deletion is task 5's first question.

## Tasks

### [x] Task 1: Composer keeps its global packages in the phpv folder

- **Goal:** `composer global require` writes in `%PHPV_HOME%\composer`, whatever `COMPOSER_HOME` the user has, and phpv can read which global packages are there.
- **Delivery:**
  - `Service.Launch` in `internal/composer/launcher.go` starts PHP with the environment of phpv plus `COMPOSER_HOME=<the folder of Composer>` as its last entry, through `phpexec.NewWithEnviron`. Every other entry passes unchanged, in its order. phpv's own runs of PHP, like the version check of `phpv update`, keep the environment they have today.
  - `(*Service).GlobalPackages() ([]string, error)` in `internal/composer/global.go`: the keys of the object `require` of `%PHPV_HOME%\composer\composer.json` that hold a `/`, in their order in the file. `require-dev` and every key without `/`, like `php`, `ext-gd`, `lib-icu` or `composer-plugin-api`, are none. A file that does not exist, that is not valid JSON, or whose `require` is missing or is no object, has none, with no error. A file that cannot be read for another reason is an error that names its path.
- **Tests:**
  - With `COMPOSER_HOME` unset, and with it set to another folder in the environment of phpv, the PHP that `Launch` starts prints the folder of Composer for `env COMPOSER_HOME`, as `TestLaunch_RunsPHPWithTheEnvironmentOfPhpv` reads `PHPRC`; `PHPRC` still reaches it unchanged.
  - `GlobalPackages` keeps the order of the file, `b/tool` before `a/tool`; leaves out `require-dev` and the platform names; gives none for a missing file, for a file that is not JSON, for `{}`, and for a `require` that is a list.
- **Do not:** change the `PATH`, `phpv setup`, or what any command prints.
- **Close:** the touched checks of `./internal/composer/...`.

```check
file internal/composer/global.go
tested internal/composer/global.go
contains internal/composer/global.go "func (s *Service) GlobalPackages() ([]string, error)"
contains internal/composer/launcher.go "COMPOSER_HOME"
contains internal/composer/launcher.go "NewWithEnviron"
```

### [x] Task 2: The commands of the global packages are in the user `PATH`

- **Goal:** after `phpv setup`, a terminal finds the command of a global package that a later `composer global require` adds, and that command never wins over phpv's `composer.exe` and `php.exe`.
- **Delivery:**
  - `UserEnv.PrependPath` in `internal/platform/user_env_windows.go` adds each folder that the `PATH` lacks, in the order given, right after the folder that comes before it in that order, and at the front for the first one, as step 3 of [The user PATH](../specs/core-and-config.md#the-user-path) says. "Right after" is after the first entry that names that folder, with the comparison that finds a folder today. It writes only when it added one, as today.
  - `(Home).ComposerBinDir() string` in `internal/home/paths.go`: `<phpv folder>\composer\vendor\bin`.
  - `putOnPath` in `internal/setup/setup.go` gives `PrependPath` the bin folder, the folder of the active version and `ComposerBinDir`, in that order. The folder needs not exist. `Result.Path.Added` lists what the run added, in the order of the `PATH` after it.
- **Tests:**
  - `PrependPath` on `C:\Windows` with `bin`, `current` and `composer\vendor\bin` gives the three at the front in that order; on `C:\phpv\bin;C:\phpv\current;C:\Windows` it adds only `composer\vendor\bin`, right after `current`; on `C:\Windows;C:\phpv\bin` with `bin` and `current`, `current` goes right after `bin`, behind `C:\Windows`; on a `PATH` that names `current` as `%PHPV_HOME%\current`, the new folder goes right after that entry; with all three there it writes nothing.
  - The case `only_the_missing_folder` of `TestPrependPath_PutsTheMissingFoldersAtTheFront` now wants `C:\phpv\bin;C:\phpv\current;C:\Windows`.
  - `phpv setup` on a `PATH` with `bin` and `current` adds `composer\vendor\bin` right after `current`, with no `composer` folder in the phpv folder, and a second run writes nothing.
- **Do not:** change what `phpv setup` prints, or the launcher.
- **Close:** the touched checks of `./internal/platform/...`, `./internal/home/...` and `./internal/setup/...`.

```check
matches internal/home/paths.go /^func \(h Home\) ComposerBinDir\(\) string/
contains internal/setup/setup.go "ComposerBinDir()"
matches internal/platform /func TestPrependPath_PutsAMissingFolderRightAfterTheOneBeforeIt\(/
```

### [x] Task 3: The launcher goes with Composer, and `phpv setup` prints its drawing

- **Goal:** without Composer, phpv leaves no `composer.exe` that would hide another Composer, and the doctor does not ask for one; `phpv setup` prints the approved screen `setup`.
- **Delivery:**
  - Step 2 of `phpv setup` copies the launcher only when `Composer.Present()` is true. Otherwise it copies nothing, and `LauncherResult` says so in a new field, `Skipped` (`json:"skipped"`), true only then.
  - The report of `phpv setup` in `internal/setup/commands_print.go`: the line of the user `PATH` carries the datum `setup.path_datum`, "bin, current and Composer's globals at the front", whatever its state; the line of the launcher is printed only when the run did not skip it. The states, the other lines and their order stay as today.
  - The check `launcher` of `internal/doctor/launcher.go` is skipped when Composer is not installed (`Composer.Present()` false), after the skip of a phpv that is no release, with the datum `doctor.no_composer`, "Composer is not installed".
- **Tests:**
  - The screen `setup` with `consoletest.Screen`, from a `Result` where every step was done and `PHPV_HOME` is `C:\Users\ana\AppData\Local\phpv`.
  - `phpv setup` without `composer\composer.phar` writes no `bin\composer.exe`, prints no line of the launcher, and its `--json` has `"skipped": true`; with it, it copies the launcher as today, and `"skipped": false`.
  - The doctor without `composer.phar` and without `bin\composer.exe` skips `launcher`; with `composer.phar` and without the launcher, it reports the problem of today.
  - The golden files of `phpv setup` and `phpv doctor` that change are read beside the screen and regenerated.
- **Do not:** remove Composer, or change `CopyLauncher` or `RefreshLauncher`.
- **Close:** the touched checks of `./internal/setup/...` and `./internal/doctor/...`.

```check
matches internal/setup /Screen\(t, "setup"/
contains internal/setup/setup.go "json:\"skipped\""
contains internal/i18n/locales/en/setup.toml "path_datum"
contains internal/i18n/locales/es/setup.toml "path_datum"
contains internal/doctor/launcher.go "no_composer"
```

### [x] Task 4: `phpv install composer`, and the group `phpv composer` leaves

- **Goal:** Composer installs with `phpv install composer`, as the screen `install-composer` shows, and each task has one command ([D6](../specs/core-and-config.md#d6-phpv-manages-composer-and-starts-it-with-a-native-launcher)).
- **Delivery:**
  - `phpv install` takes `composer`, exactly, as its argument, besides a minor version: it runs `composer.Service.Install`, which copies the launcher when it is missing, as it does today. Any other argument keeps today's rule and errors. Its `Use` is `install <version|composer>`, and its long text names Composer.
  - It prints the screen `install-composer`: `INFO` `versions.composer_installing`, "Installing Composer."; the step `versions.composer_step_download`, "Download composer.phar %s", with the release, and the datum `versions.step_download_datum` with the size and the time of the download; the step `versions.step_checksum`, `DONE`; and `DONE` `versions.composer_ready`, "Composer %s installed: composer works now.". When `composer.phar` is there, `DONE` `versions.composer_present`, "Composer is already installed.", and the detail `versions.composer_present_detail`, "Its newest release: `phpv update`". `--json` prints `composer.InstallResult` as `phpv composer install` prints it today: `version`, `path`, `already_installed`. The errors and exit codes are the ones of `phpv composer install` today.
  - `internal/app/root.go` no longer adds `composer.Commands`, so `phpv composer`, `phpv composer install` and `phpv composer update` are unknown commands, exit code 2. The commands of the group and their printing leave `internal/composer`; `ErrorTable` and `userError` stay.
  - Every text that names `phpv composer install` names `phpv install composer`, and every one that names `phpv composer update` names `phpv update`, like `composer.composer_not_installed_hint` and `versions.update_long`, in both languages, comments of the translation files included. `versions.composer_failed_next`, whose `%s` is `install` or `update`, becomes two texts: `versions.composer_failed_next_install`, "Try again with `phpv install composer`", and `versions.composer_failed_next_update`, "Try again with `phpv update`". A key that no code uses after this leaves both languages.
  - The tests that run `phpv composer install` run `phpv install composer`; the behaviors that only `phpv composer update` tests today, like a damaged `composer.phar` or the LTS line, are tested through `phpv update` or `Service.Update`, so none loses its test. The real end-to-end tests of `internal/app` follow the same rule.
- **Tests:**
  - The screen `install-composer` with `consoletest.Screen`, from a Composer server of `composertest` with 2.11.4.
  - `phpv install composer` with `composer.phar` there downloads nothing and prints `composer_present` and its detail; a download that fails ends with `download_failed`, exit code 1, and no launcher; `phpv install composer --json` prints the document.
  - `phpv composer install` is an unknown command, exit code 2; `phpv install 8.5` and `phpv install 8` keep their behavior and errors.
  - The offer of Composer in `phpv install 8.5` that fails ends with `composer_failed_next_install`, and the Composer of `phpv update` that fails with `composer_failed_next_update`.
- **Do not:** change the question of Composer in `phpv install <version>`, the line of Composer in `phpv update`, or the full screen.
- **Close:** the touched checks of `./internal/versions/...`, `./internal/composer/...` and `./internal/app/...`.

```check
matches internal/versions /Screen\(t, "install-composer"/
contains internal/i18n/locales/en/versions.toml "composer_installing"
contains internal/i18n/locales/es/versions.toml "composer_ready"
contains internal/i18n/locales/es/versions.toml "composer_failed_next_update"
absent internal/app/root.go "composer.Commands("
no-match internal/i18n/locales /phpv composer (install|update|%s)/
```

### [x] Task 5: `phpv uninstall composer`

- **Goal:** one command removes Composer, its launcher and its global packages, as [phpv uninstall composer](../specs/core-and-config.md#phpv-uninstall-composer) says, and prints the screen `uninstall-composer`.
- **First question:** with `platformtest.HoldOpen` on `composer\composer.phar`, does Windows refuse the rename of the folder `composer`? The answer, with the error that Windows gives, goes in the report. If it does not refuse, the refusal of step 3 is tested with a folder that `Rename` cannot move for another reason, like a name in the way, and the report says which.
- **Delivery:**
  - `(Home).SetAsideComposer() (ComposerAside, error)` in `internal/home/aside_composer.go`: it renames `bin\composer.exe`, when it exists, to `bin\.old-composer.exe-<random>`, and then the folder `composer`, when it exists, to `.old-composer-<random>` in the phpv folder. When the second rename fails, it renames the first back, and returns the error of the rename, which names its path. `(ComposerAside).Remove()` deletes what was set aside, its programs first, as `Aside.Remove` does: what a process still holds stays, and `Options.Left` hears of it, so `--verbose` names it.
  - `Home.Clean` also removes, the same way, every `.old-composer-*` of the phpv folder and every `.old-composer.exe-*` of `bin`; one that a process holds stays, and `Options.Left` hears of it.
  - `(*Service).Uninstall(ctx context.Context) (UninstallResult, error)` in `internal/composer/uninstall.go`, with the lock of the phpv folder: `ErrNotInstalled` when neither the folder `composer` nor `bin\composer.exe` exists; then `GlobalPackages`, then `SetAsideComposer`, whose error is a new `*runningError` in `errors.go`, with the code `composer_running` in `ErrorTable`, "Could not remove Composer: it, or one of its global commands, is running", and its hint "Close them, then run `phpv uninstall composer` again"; then the removal of `bin\.launcher-version`, which may not exist, and `Remove`. `UninstallResult` has `GlobalPackages []string` (`json:"global_packages"`, an empty list with none). It does not touch the user `PATH`, or any folder outside the phpv folder.
  - `phpv uninstall` takes `composer`, exactly, besides a minor version; its `Use` is `uninstall <version|composer>`, and its long text names Composer. It prints the screen `uninstall-composer`: `DONE` with `versions.composer_removed_with` through `Translator.Plural` and the count, "Composer removed, with its 3 global packages.", or `versions.composer_removed`, "Composer removed.", with none; then the faint line `versions.composer_removed_detail`, "Install it again with phpv install composer.", whose command has no backticks, since the screen draws it faint. `--json` prints `UninstallResult`.
- **Tests:**
  - The screen `uninstall-composer` with `consoletest.Screen`, with three global packages.
  - A `composer.json` with three packages and `php` gives the three names in `--json`; without `composer.json`, `Composer removed.`; with only `bin\composer.exe`, it removes it; with neither, `composer_not_installed`, exit code 1, and nothing changes.
  - With the rename of the folder `composer` refused, as the first question found, `bin\composer.exe` is back in place, the folder is whole, and the error is `composer_running`, exit code 1.
  - A set-aside entry that a process holds stays, the command ends with 0, and a later `Clean` removes it once it is free.
  - A folder outside the phpv folder that stands for `%APPDATA%\Composer` stays as it was.
- **Do not:** change the user `PATH`, `phpv setup`, or the full screen.
- **Close:** the touched checks of `./internal/home/...`, `./internal/composer/...` and `./internal/versions/...`.

```check
file internal/home/aside_composer.go
tested internal/home/aside_composer.go
file internal/composer/uninstall.go
tested internal/composer/uninstall.go
contains internal/composer/uninstall.go "json:\"global_packages\""
matches internal/versions /Screen\(t, "uninstall-composer"/
contains internal/i18n/locales/es/versions.toml "composer_removed_with_many"
contains internal/i18n/locales/en/composer.toml "composer_running"
```

## Debts

- `docs/specs/core-and-config.md` line 717, the table of leftovers, lists `.tmp-`, `.old-` and `.prev-` of `versions` and not `.old-composer-<random>` in the phpv folder nor `.old-composer.exe-<random>` in `bin`, which the clean-up of every write now removes.
- `README.md` and `README.es.md`, lines 247 and 248, still list `phpv composer install` and `phpv composer update`, which left with the install of Composer by `phpv install composer`; they also lack `phpv uninstall composer`.
- `docs/plans/README.md` line 91, the delivery of part 16, still says `phpv composer install` and `update`; part 28 replaced them.
