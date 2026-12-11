# 10. Composer

**Goal.** phpv installs and updates its own `composer.phar`, offers it with PHP and updates it with `phpv update`. The phpv binary, started under the name `composer`, runs Composer with the active PHP. `phpv ext sync` turns on the extensions that a project's `composer.json` and `composer.lock` ask for.

**Pain today.** A `composer` from Composer-Setup runs whatever `php` comes first in the `PATH`. phpv has no command to install or update Composer, nor to find the extensions a project needs.

**Limit.** Copying the launcher to `bin\composer.exe`, putting `bin` in the user `PATH`, and refreshing a stale launcher wait for part 11. `phpv doctor`'s report of another `composer` waits for part 13.

## Architecture

- `composer`, a new feature package: the release list of getcomposer.org, `phpv composer install` and `update`, the launcher, and the `ext-*` names of a project. It imports no other feature (depguard `composer-imports`).
- `phpexec` gets two runs of PHP: a PHP file whose output phpv reads, and the launcher's run, with the console passed through.
- `versions` offers Composer on install and updates it with `phpv update`, through `composer.Service`, an edge that `go-architecture` allows.
- `phpini` gets `ext sync`, which reads the project through `composer`, an edge that `go-architecture` allows.
- `app` tells the launcher by the name of its executable, and wires the `composer` group, its error table and its Service. `cmd/phpv` reads the path of the executable and the working directory.

## Technologies

Go 1.27.5, from `go.mod`. Every module this part uses is in `go.mod` already, at the version there: cobra v1.10.2, go-cmp v0.7.0. JSON, signals and processes come from the standard library. No module enters.

## Specification

Read before the first task:

- `AGENTS.md`, and the skills `go-architecture`, `go-code-style`, `go-testing`, `plan-execution` and `git-workflow`.
- `docs/specs/core-and-config.md`:
  - Composer, every subsection; phpv install, step 8; phpv update, step 10;
  - Commands: Composer, Extensions and Common rules;
  - Messages and languages, Errors, Testing, and the acceptance tests of `composer` and `ext sync`.
- The code the part builds on:
  - `internal/home`: `paths.go` (`CurrentPath`, `ComposerDir`, `ComposerPharPath`), `lock.go`, `home.go` (`Resolve`);
  - `internal/download`: `client.go` (`Text`, `File`), `errors.go`;
  - `internal/phpexec`: `php.go`, `run.go`, and the fake PHP of `phpexectest/fakephp`;
  - `internal/phpbuild/phpbuildtest/server.go`, the model of a fake server;
  - `internal/versions`: `install.go`, `update.go`, `commands_install.go`, `commands_update.go`, `commands_vc_runtime.go`, the model of an offer, and `commands.go`, the model of a feature's commands and error table;
  - `internal/phpini`: `extensions.go`, `writing.go`, `commands.go`, `commands_ext.go`;
  - `internal/console`: `usage.go`, with the usage error of an unknown subcommand;
  - `internal/app`: `app.go`, `root.go`, and the tests `ext_test.go`, `e2e_real_test.go`, `e2e_real_helpers_test.go`, `e2e_real_cache_test.go`;
  - `cmd/phpv/main.go` and `cmd/phpv/main_test.go`.

## Global constraints

- Work in the worktree and on the branch that the orchestrator names. One commit per task (`git-workflow` skill). After each task's commit, push the branch; the first push is `git push -u origin feat/composer`. Open no pull request.
- No skill, spec, `AGENTS.md` or README changes: they belong to the orchestrator.
- Every real end-to-end test of this part sits in `internal/app/e2e_real_composer_test.go`, with the build constraint of `e2e_real_test.go`, and is named `TestRealPHP_<...>`, the pattern that `.github/workflows/e2e-real.yml` runs.
- Names you choose, like unexported helpers, the split of a use case into functions, test helpers and golden file names, are yours, under the skills. The names, files, codes, keys and documents below are fixed.

## Libraries

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| The release list, `composer.json` and `composer.lock` | `encoding/json` | In | Standard library; the three are plain JSON. |
| Downloads | `internal/download` | In, already there | `net/http` lives only in `download` (`go-architecture`), with its timeouts, retries, proxy and checksum. |
| Comparing Composer versions | `golang.org/x/mod/semver` v0.43.0, indirect in `go.mod` | Out | It wants a `v` prefix, and phpv compares only plain versions under one rule of a dozen lines. |
| Ctrl+C on Windows | `os/signal`, `Notify` for `os.Interrupt` | In | pkg.go.dev/os/signal, section Windows: after `Notify` for `os.Interrupt`, Ctrl+C sends on the channel and the program does not exit. |
| Running PHP for the launcher | `os/exec`, in `phpexec` | In | `os/exec` lives only in `phpexec` and `platform` (`go-architecture`). |

## Pieces

| File | Responsibility |
|---|---|
| `internal/composer/composer.go` | `composer.Service` and `composer.New(h home.Home, client *download.Client, baseURL string) *Service`; an empty `baseURL` is `https://getcomposer.org`. |
| `internal/composer/releases.go` | Reads the release list and the checksum of a release. |
| `internal/composer/install.go` | `phpv composer install`. |
| `internal/composer/version.go` | Reads and compares Composer versions. |
| `internal/composer/update.go` | `phpv composer update`. |
| `internal/composer/launcher.go` | The launcher. |
| `internal/composer/project.go` | The `ext-*` names of a project folder. |
| `internal/composer/errors.go` | The error types of `composer`. |
| `internal/composer/commands.go` | `composer.Commands`, which returns the `composer` group, and `composer.ErrorTable`. |
| `internal/composer/composertest/server.go` | A fake getcomposer.org for tests, which can fail on purpose. |
| `internal/phpexec/php.go` | `PHP.Script`: runs a PHP file and returns what it printed. |
| `internal/phpexec/attach.go` | `PHP.Attach`: the launcher's run of PHP, with the console passed through. |
| `internal/phpini/sync.go` | `phpv ext sync`. |
| `internal/versions/commands_composer.go` | The Composer steps of `phpv install` and `phpv update`. |
| `internal/i18n/locales/en/composer.toml`, `internal/i18n/locales/es/composer.toml` | The texts of `composer`. |

## Common contract

**The phar.** `composer.phar` is `home.ComposerPharPath()`. A command that writes it holds the lock of the phpv folder (`home.Home.Lock`) from its first read of the file to the rename, creates `home.ComposerDir()` when it is missing, and downloads through `download.Client.File`, which writes beside the target and renames it once the SHA-256 matches. A failure leaves `composer.phar` byte for byte as it was. Before each download, phpv tells on stderr which URL it downloads, as `versions` does.

**The release list.** `<base>/versions`, where `<base>` is `https://getcomposer.org`, or the `baseURL` of `composer.New`, which `app` takes from `Deps.ComposerURL` for tests. A release list is valid when its `stable` array has at least one entry whose `version` is a version without suffix, under Versions below, and whose `path` starts with `/`; invalid entries and the other arrays are ignored. A release's file is `<base><path>`, and its checksum `<base><path>.sha256sum`, whose first field is 64 hexadecimal digits. A list or a checksum that breaks these rules stops with `composer_releases_invalid`.

**Versions.** A Composer version is three numbers joined by dots, `MAJOR.MINOR.PATCH`, with an optional suffix after a `-`, like `2.12.0-RC1`. Two versions compare by their numbers. With the same numbers, a version with a suffix is older than one without, and two with a suffix are equal. Anything else, like `2.11`, `v2.11.4` or a commit hash, is not a version.

**Documents.** The `--json` result of `phpv composer install`:

```json
{"version": "2.11.4", "path": "C:\\phpv\\composer\\composer.phar", "already_installed": false}
```

- `version` is the release installed now, and `""` when `composer.phar` existed: phpv runs no PHP to read it.
- `path` is `composer.phar`.

The `--json` result of `phpv composer update`:

```json
{"from": "2.10.1", "to": "2.11.4", "updated": true, "path": "C:\\phpv\\composer\\composer.phar"}
```

- `from` is the installed version, `""` when it is unknown. When the checksum shows that `composer.phar` is the target, `from` is the target's version.
- `to` is the target's version. `updated` reports that the file was replaced.

**Errors.** `composer.ErrorTable` maps every error type of `composer`; `app` appends it after `phpini.ErrorTable`. The rows of `versions` for `home.LockedError` and `download.ChecksumError` already read right for Composer and stay where they are. Each task adds the rows of the codes its commands meet first: task 1 `composer_releases_invalid` and `download_failed`; task 2 `composer_not_installed`; task 3 `no_active_version` and `php_failed`; task 5 `composer_json_missing` and `composer_json_invalid`, and `no_versions` in `phpini.ErrorTable`.

| Code | Exit | When |
|---|---|---|
| `usage` | 2 | A wrong number of arguments, an unknown flag, an unknown subcommand of the group (`console`). |
| `composer_releases_invalid` | 1 | The release list or a checksum breaks the rules of the release list: the message names the URL. |
| `download_failed` | 1 | A download from getcomposer.org failed: the message names the URL. |
| `checksum_mismatch` | 1 | The downloaded file does not match its checksum (the existing row of `versions`). |
| `locked` | 1 | Another phpv holds the lock (the existing row of `versions`). |
| `composer_not_installed` | 1 | `phpv composer update`, or the launcher, without `composer.phar`. |
| `no_active_version` | 1 | The launcher without `current\php.exe`. |
| `php_failed` | 1 | The launcher could not start PHP: the message names its `php.exe`. |
| `composer_json_missing` | 1 | `ext sync` in a folder with neither `composer.json` nor `composer.lock`. |
| `composer_json_invalid` | 1 | `ext sync`: a file that is not valid JSON; the message names the file. |
| `no_versions` | 1 | `ext sync` with no version installed (`phpini`). |

**Texts.** Each code above has its message key, `<package>.<code>`, and its hint key, `<package>.<code>_hint`, in the translation file of the package whose table maps it: `composer.toml`, except `usage`, `checksum_mismatch` and `locked`, which keep their rows and texts, and `no_versions`, which lives in `phpini.toml`. Every text is in English and Spanish. Each command has the keys `<command>_short` and `<command>_long`, and each flag `flag_<name>`, where `<command>` joins the group and the command with `_`, like `composer_install_short`. A task lists the other keys it adds, with what each tells the user.

## Tasks

### [x] Task 1: the release list and phpv composer install

**Goal.** `phpv composer install` downloads the newest stable Composer into `composer.phar`, checked against its checksum, and downloads nothing when the file is there.

**Delivery.**

- `internal/composer`: `composer.go`, `releases.go`, `install.go` and `errors.go`, under the Common contract and the spec's Install and update. `Service.Install` returns the document of `phpv composer install`. It takes the highest version of `stable`, whatever its place in the array.
- `internal/composer/commands.go`: `composer.Commands`, built like `versions.Commands`: the translator, the console, and a function that builds the `Service` when a command runs, so the help needs no phpv folder. It returns the `composer` group with `install`, which takes no argument. The group alone prints its help, and an unknown word after it is the usage error of `console.GroupArguments`, as for `phpv ext`. `composer.ErrorTable`.
- `internal/composer/composertest/server.go`: a fake getcomposer.org built like `phpbuildtest.NewServer`. It serves `/versions` with the releases a test gives, in the test's order, and each release's file and `.sha256sum`. It can fail on purpose: a status 500 for a path, a checksum that does not match, a body cut short, a release list that is not JSON.
- `internal/app`: `Deps.ComposerURL`, the base URL of getcomposer.org, empty for the real one; the `composer` group in the root command; `composer.ErrorTable` after `phpini.ErrorTable`. The help of `phpv` lists `composer`: its goldens change by that line alone.
- Keys in `composer.toml`, besides the codes and the help:
  - `downloading`: the URL phpv downloads;
  - `install_done`: the version installed and the path of `composer.phar`;
  - `install_present`: the path of the `composer.phar` that exists, and that `phpv composer update` brings the newest release.
- `internal/app/e2e_real_composer_test.go`: `phpv composer install` from the real getcomposer.org writes `composer.phar`; a second run reports it present.

**Tests.**

- Release list: entries out of order, where the highest wins; an LTS entry first; no `stable`; an empty `stable`; an entry without `path`, or with a `version` that has a suffix or is not a version, beside a valid one; a list that is not JSON; a status 500. A checksum whose first field is short or not hexadecimal.
- Install: a wrong checksum, which ends with `checksum_mismatch` and leaves no file; a body cut short once, which `download` retries; a present `composer.phar`, for which the fake server gets no request; a missing `composer` folder; the lock held by another phpv; a phpv folder with spaces and letters beyond ASCII in its path.
- Commands, through `internal/app` in `composer_test.go`: exit codes 0, 1 and 2, an unknown subcommand included; the documents with `--json`, compared with golden files; English and Spanish.
- Real end-to-end: the test above.

**Do not.** `phpv composer update` (task 2). The launcher (task 3). The offer of `phpv install` (task 4).

**Close.** Touched checks of `composer`, `app` and `i18n`; the new real end-to-end test, alone, with `go test -tags e2e ./internal/app -run <its name>`; the full checks.

```check
file internal/composer/composer.go
file internal/composer/releases.go
tested internal/composer/releases.go
file internal/composer/install.go
tested internal/composer/install.go
file internal/composer/commands.go
tested internal/composer/commands.go
file internal/composer/composertest/server.go
file internal/i18n/locales/en/composer.toml
file internal/i18n/locales/es/composer.toml
file internal/app/composer_test.go
matches internal/app /composer\.ErrorTable\(\)/
matches internal/app/app.go /ComposerURL/
file internal/app/e2e_real_composer_test.go
```

### [x] Task 2: phpv composer update

**Goal.** `phpv composer update` replaces `composer.phar` with the newest release of its line when that release is newer, and learns the installed version by asking Composer.

**Delivery.**

- `internal/phpexec/php.go`: `PHP.Script(ctx context.Context, ini, script string, args ...string) (string, error)`: runs the PHP file `script` with `args`, with the `php.ini` at `ini`, or with none when `ini` is `""`, and returns what it printed on stdout. Like `Modules`, it leaves out `PHPRC` and `PHP_INI_SCAN_DIR`. An exit code other than 0 is an error with what PHP printed on stderr.
- The fake PHP of `phpexectest` runs a script file, so a test stands a fake `composer.phar` in for Composer's. The file tells the fake what to do: print a line on stdout or on stderr, print each of its arguments, print an environment variable, copy its stdin to stdout, wait until a file exists, and exit with a code. Its own tests cover each of these.
- `internal/composer/version.go`: reads and compares versions, under the Common contract.
- `internal/composer/update.go`: `Service.Update`, the three steps of the spec's `phpv composer update`, returning the document of `phpv composer update`. The installed version comes from `PHP.Script` on `composer.phar --version --no-ansi`, run by the `php.exe` of `home.CurrentPath()` with the `php.ini` beside it.
- `internal/composer/commands.go`: `update`, which takes no argument.
- Keys in `composer.toml`, besides the codes and the help:
  - `update_done`: the version replaced and the version installed now;
  - `update_replaced`: the version installed now, over a `composer.phar` whose version phpv could not read;
  - `up_to_date`: the installed version, the newest of its line.
- `internal/app/e2e_real_composer_test.go`: right after `phpv composer install`, `phpv composer update --json` reads the version from the real Composer with the real PHP: `updated` is false and `from` equals `to`.

**Tests.**

- Versions: `2.11.4`, `2.12.0-RC1` and `2.2.34`, and what is not a version, like `2.11`, `v2.11.4`, `2.11.4.1` and a commit hash; each comparison of the Common contract.
- Update, with `stable` holding 2.11.4 and 2.2.34: an installed 2.2.30, which gets 2.2.34; 2.10.0, which gets 2.11.4; 2.11.4, up to date; 2.12.0-RC1, which stays; 2.11.4-RC1, which gets 2.11.4. An unknown version, from no active version, a PHP that exits with 1, a missing line and a commit hash, which gets 2.11.4. An unknown version whose file matches the checksum of 2.11.4: up to date, with no download. A missing `composer.phar`: `composer_not_installed`. A failed download, which leaves `composer.phar` byte for byte. The lock held by another phpv.
- `PHP.Script`: its arguments, a `php.ini` and none, an exit code other than 0, and `PHPRC` left out.
- Commands, through `internal/app` in `composer_test.go`: exit codes 0, 1 and 2; the documents with `--json`, compared with golden files; English and Spanish.
- Real end-to-end: the test above.

**Do not.** The launcher (task 3). Update Composer from `phpv update` (task 4).

**Close.** Touched checks of `composer`, `phpexec`, `app` and `i18n`; the real end-to-end test of this task, alone; the full checks.

```check
file internal/composer/version.go
tested internal/composer/version.go
file internal/composer/update.go
tested internal/composer/update.go
matches internal/phpexec/php.go /func \(p PHP\) Script\(/
matches internal/i18n/locales/en/composer.toml /^composer_not_installed = /
matches internal/i18n/locales/es/composer.toml /^up_to_date = /
matches internal/app/e2e_real_composer_test.go /"update"/
```

### [x] Task 3: the launcher

**Goal.** The phpv binary, started under the name `composer`, runs `composer.phar` with the active PHP, passes every argument and the console through, and returns Composer's exit code.

**Delivery.**

- `internal/phpexec/attach.go`: `phpexec.Streams{Stdin io.Reader; Stdout, Stderr io.Writer}` and `PHP.Attach(ctx context.Context, args []string, streams Streams) (int, error)`. It runs PHP with `args` alone, no `-n` and no `-c`, with phpv's environment unchanged, `PHPRC` included, and returns PHP's exit code. A stream that is an `*os.File` reaches PHP as that file, so PHP sees the terminal. The error is for a PHP that cannot start, or that `ctx` stopped.
- `internal/composer/launcher.go`: `Service.Launch(ctx context.Context, args []string, streams phpexec.Streams) (int, error)`, under the spec's The launcher. It runs the `php.exe` of `home.CurrentPath()` (`php` on other systems) on `composer.phar` and every argument as given. Without that `php.exe`: `no_active_version`. Without `composer.phar`: `composer_not_installed`. A PHP that cannot start: `php_failed`. While PHP runs, `signal.Notify` holds `os.Interrupt`, and `signal.Stop` releases it when PHP ends.
- `internal/app`: `Deps.Executable`, the path of the running program, empty when it is unknown. When the base name of `Deps.Executable`, without its extension and without case, is `composer`, `Run` runs the launcher: it reads no global flag and builds no command, and every argument goes to Composer. An error of the launcher prints through the console, as text, with the error table, and the exit code is 1. Otherwise `Run` runs phpv as today.
- `cmd/phpv/main.go`: `Deps.Executable` from `os.Executable()`, empty when it fails.
- `cmd/phpv/main_test.go`: the binary it builds, copied as `composer.exe` (`composer` on other systems), with a phpv folder that holds the fake PHP as `current\php.exe` and a fake `composer.phar`. The exit code of the fake comes back, and every argument reaches it as typed. On Linux and macOS, a `SIGINT` sent to the launcher while the fake waits for a file leaves the launcher running until the fake exits, and its exit code is the fake's. Windows cannot send Ctrl+C to one process in a test, so that case skips there.
- `internal/app/e2e_real_composer_test.go`: the acceptance test "`composer` runs with the active PHP ... even with another `php.exe` earlier in the `PATH`". With another `php.exe` first in `PATH`, `composer --version` through the launcher exits 0, prints `Composer version` on stdout, and names on stderr the patch of the active version. After `phpv use` of another installed version, it names that one.
- Keys in `composer.toml`: the codes of this task.

**Tests.**

- `Run` with `Deps.Executable` named `composer.exe`, `Composer.EXE` and `composer`, which run the launcher, and `phpv.exe`, which runs phpv.
- Through the launcher, in `internal/app/composer_test.go`: arguments with spaces, `^`, `%`, `!` and `"` reach Composer as typed; `--json`, `--verbose` and `--help` reach Composer and change nothing in phpv; stdin reaches Composer; an exit code of Composer, like 3, comes back; `PHPRC` reaches PHP; each error code, in English and Spanish.
- `PHP.Attach`: the arguments, the environment, the exit code, and a `php.exe` that is not a program.
- The `cmd/phpv` and real end-to-end tests above.

**Do not.** Copy the binary to `bin\composer.exe`, or compare `bin\.launcher-version` (part 11). Read `.php-version` (sub-project 3).

**Close.** Touched checks of `composer`, `phpexec`, `app` and `cmd/phpv`; the real end-to-end test of this task, alone; the full checks.

```check
file internal/composer/launcher.go
tested internal/composer/launcher.go
file internal/phpexec/attach.go
tested internal/phpexec/attach.go
matches internal/app/app.go /Executable/
matches cmd/phpv/main.go /os\.Executable\(\)/
matches internal/app/e2e_real_composer_test.go /"--version"/
```

### [x] Task 4: Composer with phpv install and phpv update

**Goal.** `phpv install` offers Composer when `composer.phar` is missing, and `phpv update` without a version updates it.

**Delivery.**

- `internal/versions`: `versions.Options` gets `Composer *composer.Service`, which `app` builds. `commands_composer.go` holds both steps, under the spec's Install and update:
  - `phpv install`, after the offer of the VC++ runtime, for a version installed already too: when `composer.phar` is missing, it asks with `console.Ask`, and a yes, or `--yes`, installs through `Service.Install`. A failure prints a warning and keeps the exit code.
  - `phpv update` without a version, after the VC++ runtime step: when `composer.phar` exists, `Service.Update`. A failure prints a warning and keeps the exit code, which still ends 1 when a version kept its patch.
- The documents of `phpv install` and `phpv update` get the field `composer`:
  - install: `{"outcome": "present" | "installed" | "refused" | "failed", "version": "2.11.4"}`. `version` is the release installed now, `""` for every other outcome. `refused` covers a no and a question that could not be asked.
  - update: `{"outcome": "absent" | "skipped" | "up_to_date" | "updated" | "failed", "from": "2.10.1", "to": "2.11.4"}`. `skipped` is an update of one version, `absent` a missing `composer.phar`. `from` and `to` are those of `phpv composer update`, `""` for `absent`, `skipped` and `failed`.
- Keys in `versions.toml`:
  - `composer_question`: Composer is not installed; install it now?
  - `composer_installed`: the version installed;
  - `composer_updated`, `composer_replaced`, `composer_up_to_date`: what `update_done`, `update_replaced` and `up_to_date` of `composer` say;
  - `composer_failed`: Composer could not be installed or updated, why, and the `phpv composer` command that tries again.
- The goldens of `phpv install` and `phpv update` change by the `composer` field and its lines alone.

**Tests.**

- Install: a yes, a no, `--yes`, `--json` with and without `--yes`, no terminal; a present `composer.phar`, which asks nothing; a failed download, which warns and exits 0; a version installed already, which still offers.
- Update: each outcome; `phpv update 8.4`, `skipped`; a version that kept its patch, with each outcome, still exit 1.

**Do not.** Ask about Composer in `phpv update`: it updates only what exists.

**Close.** Touched checks of `versions`, `app` and `i18n`; the full checks.

```check
file internal/versions/commands_composer.go
tested internal/versions/commands_composer.go
matches internal/versions/versions.go /composer\.Service/
matches internal/versions/install.go /json:"composer"/
matches internal/versions/update.go /json:"composer"/
matches internal/i18n/locales/en/versions.toml /^composer_question = /
```

### [x] Task 5: phpv ext sync

**Goal.** `phpv ext sync [--php <minor>] [--dry-run] [--force]` turns on the extensions that the project in the working directory asks for and PHP does not build in, and names the ones no build has.

**Delivery.**

- `internal/composer/project.go`: `composer.ProjectExtensions(dir string) ([]string, error)`, step 1 of the spec's `phpv ext sync`, the names sorted and without repeats. The `ext-` prefix of a key is read without case.
- `internal/phpini/sync.go`: `Service.SyncExtensions(ctx context.Context, req SyncRequest) (SyncResult, error)`, steps 2 to 5, with the target rule of `--php` and the writing rules of the other `ext` commands. A version's built-in names come from `phpexec.PHP.Modules` with no `php.ini`. The names to turn on go through the same change as `phpv ext enable`, one change under one lock, names already on included, so running `ext sync` again finishes a `php.ini` that a failed rename left (Writing safely, step 7). With `DryRun`, nothing is written, and the result holds the changes `ext enable` would make.
- `internal/phpini/commands_ext.go`: `sync`, which takes no argument, with `--dry-run`, an on/off flag of `console`, beside the group's `--php` and `--force`.
- `internal/app`: `Deps.Getwd`, which returns the working directory: `os.Getwd` in `cmd/phpv/main.go`, a folder of its own in a test. `ext sync` reads the project there.
- Its `--json` result is `phpini.Writing`, the writing document of `ext enable`, plus three fields:

  ```json
  {"dry_run": false, "built_in": ["ctype", "json"], "needs_pecl": [{"name": "redis", "versions": ["8.4", "8.5"]}]}
  ```

  `built_in` lists the dropped names, sorted. `needs_pecl` has one entry per name, sorted, with the versions that lack it, sorted as numbers. With `--dry-run`, `changed` and `unchanged` say what the command would do, and `versions` is empty.
- Keys in `phpini.toml`, besides the codes and the help:
  - `sync_none`: the project asks for no extension;
  - `sync_built_in`: the names PHP loads without a DLL;
  - `sync_dry_run`: the lines above say what would change, and nothing was written;
  - `notice_needs_pecl`: a name, the versions whose build lacks it, and that it needs PECL, which phpv does not install yet.
- `internal/app/e2e_real_composer_test.go`: the acceptance test "`phpv ext sync` in a Laravel project turns on every `ext-*` of `composer.lock` that needs a DLL", with a `composer.lock` whose packages require `ext-ctype`, `ext-json`, `ext-tokenizer`, `ext-mbstring`, `ext-openssl`, `ext-fileinfo` and `ext-redis`. `ctype`, `json` and `tokenizer` are built in, `php -m` lists `mbstring`, `openssl` and `fileinfo` afterwards, and `redis` needs PECL.

**Tests.**

- Project: only `composer.json`, only `composer.lock`, both, neither; a file that is not JSON; `ext-zend-opcache`; `EXT-gd`; `php`, `lib-icu` and package names, which are not extensions; `packages-dev`; the same name in both files.
- Sync: a name built into every target version; built into one and with a DLL in another; with a DLL in one target version only; with neither in some versions; `--php`; `--dry-run`, which leaves the layer and every `php.ini` byte for byte; a hand-edited `php.ini`, without and with `--force`; a failed rename, on Windows with the `php.ini` held open, then `ext sync` again once it is released, which finishes it; no version installed; a project with no `ext-*`, which exits 0.
- Commands, through `internal/app` in `ext_test.go`: exit codes 0, 1 and 2; the document with `--json`, compared with golden files; English and Spanish.
- Real end-to-end: the test above.

**Do not.** Install a PECL extension (sub-project 2).

**Close.** Touched checks of `composer`, `phpini`, `app` and `i18n`; the real end-to-end test of this task, alone; the full checks.

```check
file internal/composer/project.go
tested internal/composer/project.go
file internal/phpini/sync.go
tested internal/phpini/sync.go
matches internal/phpini/commands_ext.go /"sync"/
matches internal/app/app.go /Getwd/
matches internal/i18n/locales/en/phpini.toml /^no_versions = /
matches internal/app/e2e_real_composer_test.go /"sync"/
```

## Debts

- The fake PHP of `phpexectest` has one directive that the plan does not list, `setting <name>`, which prints the value of a setting as PHP runs with the `php.ini` it was given. A test of `PHP.Script` and of `Service.Update` reads a value through it to show that the `php.ini` reached PHP, which `stdout` alone cannot show.
- `Service.Update` compares the SHA-256 of `composer.phar` with the checksum of the target only when it could not read the installed version. A readable version that is older than the target cannot be the target's file, and one that is not older stops before the checksum is asked for, so the request list of an update that finds Composer up to date holds the release list alone. The outcome is the one of the spec's three steps. The `from` of that update is the installed version, which can be newer than `to`, like a release candidate of the next version.
- `internal/composer` names the PHP of the active version with `phpName`, `php.exe` on Windows and `php` on other systems, for the launcher as the plan says, and for `Service.Update` too, which the plan of task 2 names `php.exe` for every system: one package runs one PHP by one name. The tests make the fake PHP active under that name.
- The launcher tests of `internal/app` sit in `composer_launcher_test.go`, not in `composer_test.go`, which would pass its size limit. `cmd/phpv/main_test.go` links the binary as `composer`, with a hard link, where the plan says copy: a program that a test writes and runs at once fails with "text file busy" on Linux, and a link opens nothing for writing.
- The real end-to-end test of the launcher runs `composer --version --no-ansi`: a Composer that reads no terminal colors its words all the same, and the test reads them.
- `composer.Service` has one method that the plan does not list, `Present`, which tells whether `composer.phar` is there. `phpv install` has to know that before it asks, and `Install` alone would download first. The launcher and the two services still open the file through `home` only.
- The Composer lines of `phpv install` and `phpv update` go on stdout, with the other lines of the command, because they are the result of the step. A failure goes on stderr as two lines: the error as `phpv: <message>.` that `Console.Explain` prints, then `versions.composer_failed`, which says that phpv left Composer as it was and names the command that tries again. The key holds only the word `install` or `update`, so the one text reads right for both and needs no verb of its own. A refused offer, a missing `composer.phar` at `phpv update`, and an update of one version print nothing.
- Any failure of the step is a warning, a canceled command included, and never changes the exit code. Only an error of the console while it asks is returned as an error, as the offer of the VC++ runtime does.
- `install_long` and `update_long` in both languages now tell that `phpv install` offers Composer and that `phpv update` without a version updates it. The plan does not list them.
- The tests of the new steps sit in `commands_composer_test.go`, `commands_composer_update_test.go` and `commands_composer_windows_test.go` of `internal/versions`, and in `composer_offer_test.go` of `internal/app`. The helper `serviceOf` of the `versions` tests gives a Composer with no reachable getcomposer.org when a test names none, so a test that reaches it fails instead of touching the network. The tests of the VC++ runtime write a `composer.phar` first, so that Composer is present and they keep their own lines. The real end-to-end tests of `phpv install` and `phpv update` expect `refused` and `absent`, because they run with `--json`, with no `composer.phar`.
- `composer.ExtensionName` is exported, because `phpini` reads the module names of `php -m` as Composer names too: `Zend OPcache` becomes `opcache`, like `ext-zend-opcache` of a project. So a PHP that builds Zend OPcache in, like 8.5, drops `opcache` as built in, and a PHP that loads it as a DLL does not list it with `php -n -m`, so it is turned on. The unit of the mapping is one function, in the package that owns the Composer names.
- The fake PHP of `phpexectest` reads one more file, `fakephp-built-in.txt` beside the `php.exe`, whose lines are modules that this build lists besides its fixed ones, and `phpexectest.BuildIn` writes it. A test of `ext sync` needs builds that differ in what they build in, which one fixed list cannot give. The fixed list holds `Zend OPcache`, so a fake build lists `opcache` as built in even when it has `php_opcache.dll`: the tests of `ext sync` take that as it is.
- `SyncExtensions` reads the built-in names with `php -n -m` through `PHPError`, whose text says "settings" though sync reads modules: its code, `php_failed`, is the one of every command that runs a PHP to read, and a second type for one word would only add a row to the table.
- The names that `ext sync` takes from the project are not checked against the rule of the layer names. A name that breaks it is neither built in nor has a DLL, so it goes to `needs_pecl` and is never written to a layer.
- With nothing to turn on, `SyncExtensions` writes nothing and regenerates no `php.ini`, as `ext enable` does not either when the layer already says as asked; a stale `php.ini` is regenerated by the next command that writes. `--dry-run` takes the lock, like a write, and runs no `apply` and no clean-up. It makes the hand-edit check that `apply` makes when the change has a name to turn on: a `php.ini` edited by hand stops it with `php_ini_edited`, unless `--force`; with every name already on, the real run does not stop either, and the dry run does not. It writes no new `php.ini`, so it does not start PHP with one, and a layer that PHP refuses at startup shows only in the real run.
- The error texts of a project name the file by its name alone, `composer.lock`, and the folder by its path, so the one that has the JSON error is the one to fix. The keys are `composer.composer_json_missing` and `composer.composer_json_invalid`, with the hint of each, and `phpini.no_versions` and `phpini.no_versions_hint`; the errors are `composer`'s own unexported types and `phpini.NoVersionsError`, in the style of `NoActiveVersionError`.
- `needs_pecl` goes on stderr as a warning, one line for each name, because it asks the user to do something and never changes the exit code; with `--json` it is the field only. The result lines of `ext sync` also say, with `sync_nothing`, that no extension was left to turn on when the project requires some, a key the plan does not list. `ext_long` now names `sync`.
- The tests of the command sit in `internal/app/ext_sync_test.go`, not in `ext_test.go`, which has 301 lines already. `phpini.Commands` takes the function that returns the working folder as a fourth argument. The test `machine` of `internal/app` has a `project` folder, a new temporary folder of each machine, which `Getwd` returns; `realPHPV` keeps its signature and gives each run a folder of its own through the new `realPHPVIn`.
- A file that was downloaded and checked and could not take the place of `composer.phar` reads as `composer_in_use`, exit 1, a code the table above lacks: its message names `composer.phar` and says that Composer may be running, and its hint says to close Composer and run the same command again. `download.File` now returns that failure as a `*download.ReplaceError`, and renames through `platform.Rename`, so a rename that Windows refuses as busy gets the tries of the spec's Busy files before it fails; it used `os.Rename`. Any failure of the rename is `composer_in_use`, a first `phpv composer install` included: the message says "may be". `phpv update` prints it as it prints any failure of its Composer step, the error line and then `composer_failed`, which carries no hint.
