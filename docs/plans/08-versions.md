# Plan 08: versions

## Goal

phpv does everything the PowerShell phpv does with versions, in one binary: `phpv install`, `update`, `use`, `list`, `current` and `uninstall`, with a `php.ini` generated from the layers from the first install, and the offer to install the VC++ runtime when it is missing or old. Questions take their answer from `--yes` in scripts, and `--force` lets `update` overwrite a `php.ini` edited by hand. Real end-to-end tests against downloads.php.net start here, every night.

Today `phpv` has only its help, `--version` and completion. Every base piece these commands need exists: `platform`, `home`, `phpbuild`, `download`, `phpexec` and the `phpini` engine.

Out of scope: `phpv ext`, `phpv ini` and `phpv ini import` (part 09); Composer, its offer on install and its update with `phpv update` (part 10); `phpv setup` and the migration from the PowerShell phpv (part 11); `phpv doctor` (part 13).

## Architecture

- `internal/versions` is a feature package (`go-architecture`, Inside a feature): one file per use case, `commands.go` for cobra, `errors.go` for its error contract. Its texts live in `internal/i18n/locales/<language>/versions.toml` (spec D14).
- Use cases never print and never ask. A use case that needs an answer, like installing the VC++ runtime, returns what it found, and `commands.go` asks through `console` and calls the next use case.
- `versions` imports `phpini` (allowed edge), and the base packages `home`, `phpbuild`, `download`, `phpexec` and `platform`.
- What tests cannot reproduce comes in through `app.Deps`, as the UI language does today: the product version of a `php.exe`, the VC++ runtime check, the signature check and the elevated run of the VC++ installer, and the URLs of downloads.php.net and of the VC++ installer, where empty means the real one. `cmd/phpv` passes the `platform` functions; tests pass their own, so a fake build needs no version resource and no real runtime.
- Every command that writes takes the lock of `home` for its whole run, and first cleans what earlier runs left (spec, Set-aside folders).
- `console` gains the question: yes or no, with `--yes`, and no without a terminal. `platform` tells whether a file is a terminal.

## Technologies

- Go go1.27.5, from `go.mod`.
- `github.com/spf13/cobra` v1.10.2, Apache-2.0, already required, still the latest on 2026-12-10. It has had no release since 2025-12-03; it stays because every command of phpv is built on it since part 02, and this part needs nothing newer.
- `golang.org/x/sys` v0.51.0, BSD-3-Clause, published 2026-12-02, the latest on 2026-12-10, a direct requirement since part 04: `WinVerifyTrustEx`, `CryptQueryObject`, `CertGetNameString` and `GetConsoleMode` exist; `ShellExecuteExW` and its structure do not, and are declared in the file that loads them from `shell32.dll`.
- `actions/cache` v6.1.0, MIT, published 2026-06-26, commit `55cc8345863c7cc4c66a329aec7e433d2d1c52a9`, the latest on 2026-12-10.
- Standard library: `archive/zip`, `net/http/httputil` for the proxy of the real end-to-end tests.

## Specification

- Spec `docs/specs/core-and-config.md`: Commands (Versions, Common rules), Versions on disk (every subsection), The VC++ runtime, PHP builds, Errors, Messages and languages, Testing (Fast end-to-end, Real end-to-end), CI (`e2e-real.yml`).
- Skills: `go-architecture`, `go-code-style` (Errors, User-facing text), `go-testing` (Attacks by piece: Install and update, Paths, Commands; Fast tests), `plan-execution`, `git-workflow`.

## Global constraints

- Work in the folder and on the branch the orchestrator gives you, `feat/versions`. A draft pull request is open on it. Part 07, `phpini`, is on `main` and merged into the branch.
- One commit per task, as `git-workflow` says, with the scope `versions` when only that feature changes, then `git push`. CI runs on every push, with the coverage gate on `versions`: before reporting, read `gh pr checks` of the pull request, and fix any red job.
- The fast end-to-end tests run the root command in-process from `internal/app`, in the external package `app_test`, against a temporary `PHPV_HOME`, the fake downloads.php.net of `phpbuildtest`, fake builds holding the fake `php.exe` of `phpexectest` and DLLs of `platformtest`, and fake system functions in `app.Deps`. Only the tests of task 7 reach the real downloads.php.net, under the build tag `e2e`.
- Every message has its key in `locales/en/versions.toml` and `locales/es/versions.toml`; `--json` keys and error codes are English and stable.
- No skill, spec, `AGENTS.md` or README change.

## CLI contract

Every command takes a minor version, like `8.5`. A value that is not one is bad usage: exit code 2, code `version_invalid`. Every command takes the global `--json`, `--verbose` and `--yes`. Writing commands take the lock: a lock still busy after 10 seconds is code `locked`, naming the lock.

| Command | Text output | `--json` output | Errors (code) |
|---|---|---|---|
| `phpv list` | One line per installed version, sorted as numbers: `*` for the active one, the minor version and its patch. With none: a line that says so and suggests `phpv install 8.5`. | `{"versions": [{"minor", "patch", "active"}]}` | — |
| `phpv list --remote` | One line per published minor version, with its latest patch, marked when installed, and with the `phpv update` to run when the installed patch is older. | `{"versions": [{"minor", "patch", "installed_patch"}]}`, `installed_patch` empty when not installed | `download_failed` |
| `phpv current` | The active patch, like `8.5.13`. | `{"minor", "patch"}` | `no_active_version`, hint `phpv use` |
| `phpv use <version>` | The active version and its patch, then a warning when `php` in the `PATH` is not the active version: with no `php.exe` in the `PATH`, run `phpv setup` and open a new terminal; when the first one is outside `current`, its folder. | `{"minor", "patch", "path_warning", "other_php"}`: `path_warning` is `""`, `php_not_in_path` or `other_php_first` | `version_not_installed` (hint `phpv install`), `current_not_junction` (hint: move that folder) |
| `phpv install <version>` | The URL it downloads; the installed patch and its folder, or that it was already installed, with its patch and `phpv update`; the merge notices; the VC++ question and its outcome; the active version when it became active. | `{"minor", "patch", "path", "already_installed", "active", "notices", "vc_runtime"}` | `build_not_found` (hint `phpv list --remote`), `download_failed`, `checksum_mismatch`, `php_startup_failed` (PHP's line), `missing_dll`, `locked` |
| `phpv update [version] [--force]` | One line per version: up to date, updated from one patch to the other, or kept on its patch with how to free its folder; a note when a set-aside folder stays for a running process; the VC++ question and its outcome. | `{"versions": [{"minor", "from", "to", "status"}], "vc_runtime"}`, `status` one of `current`, `updated`, `kept` | `version_not_installed`, `no_versions` (hint `phpv install 8.5`), `php_ini_edited` (hint `--force`; `phpv ini import` joins it with part 09), `php_startup_failed`, `download_failed`, `checksum_mismatch`, `locked`; exit code 1 when any version is `kept` |
| `phpv uninstall <version>` | That the version was removed, and a note when a running process keeps its files until later. | `{"minor", "removed"}` | `version_not_installed`, `version_active` (hint `phpv use` with another version), `version_in_use` (hint: close the terminals open in its folder), `locked` |

`vc_runtime` is `{"needed", "installed", "enough", "outcome"}`: the versions as `14.40`, `installed` empty when missing, and `outcome` one of `""` (nothing to do), `installed`, `restart_pending`, `newer_present`, `refused`, `bad_signature` and `failed`. A VC++ outcome never changes the exit code: the version is installed either way, and the text output warns.

Questions, like the VC++ runtime offer, print on stderr and read one line from stdin. Warnings and notices, like those of `use`, the merge notices and the VC++ warning, print on stderr too (Common rules, Streams). Enter and the yes words of the language answer yes; anything else, and the end of input, answer no. `--yes` answers yes without asking. With `--json`, or when stdin is not a terminal, phpv never asks: the answer is `--yes`, or no.

Keys of `versions`, with what each text says. A message or a hint ends without a period, as in every translation file.

| Key | Text |
|---|---|
| `versions.<command>_short`, `versions.<command>_long`, for `install`, `update`, `use`, `list`, `current` and `uninstall` | What the command does, in one line and in a paragraph. |
| `versions.flag_remote`, `versions.flag_force` | What each flag does. |
| `versions.list_none` | No version is installed, and `phpv install 8.5` installs one. |
| `versions.remote_installed`, `versions.remote_update` | A published version is installed; an installed version has an older patch, and the `phpv update` that brings the new one. |
| `versions.use_done` | Which patch is active now. |
| `versions.use_not_in_path`, `versions.use_other_first` | No `php.exe` in the `PATH`, so run `phpv setup` and open a new terminal; another `php.exe` comes first in the `PATH`, from its folder. |
| `versions.install_download` | The URL phpv downloads. |
| `versions.install_done`, `versions.install_already`, `versions.install_active` | The installed patch and its folder; the version was already installed, with its patch and `phpv update`; the version is active now. |
| `versions.notice_missing_dll` | A version skips an extension the global layer turns on, because its build lacks the DLL. |
| `versions.update_current`, `versions.update_done`, `versions.update_kept` | A version is up to date; a version moved from one patch to another; a version keeps its patch, and how to free its folder. |
| `versions.aside_later` | A running process still uses an old folder, and phpv removes it later. |
| `versions.uninstall_done` | A version was removed. |
| `versions.vc_missing`, `versions.vc_old`, `versions.vc_question` | The runtime PHP needs and none installed; the runtime PHP needs and the one installed; the question to install it. |
| `versions.vc_installed`, `versions.vc_restart`, `versions.vc_newer`, `versions.vc_failed`, `versions.vc_bad_signature`, `versions.vc_warning` | One per outcome of the installer, and the warning, with the download link, that this PHP does not start without the runtime. |
| `versions.<code>`, `versions.<code>_hint`, for every error code above | The message and the hint of the error. |

Keys of `console`: `console.question_choices`, the choices printed after a question, like `[Y/n]`, and `console.yes_words`, the words that answer yes, separated by commas.

## Libraries before code

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| Unzipping builds | `archive/zip` | Take | Standard library; each entry is checked to stay inside the staging folder. |
| Terminal detection | `GetConsoleMode` in `platform`, and the character-device mode elsewhere | Take | `x/sys/windows` already has it; one function in `platform`. |
| Terminal detection | `golang.org/x/term` v0.49.0 | Discard | A module for one call that `platform` makes with what it has. |
| Signature check | `WinVerifyTrustEx`, `CryptQueryObject`, `CertGetNameString` of `x/sys/windows` | Take | The system's own check of an Authenticode signature, and the signer's name. |
| Elevated run | `ShellExecuteExW` with the `runas` verb, loaded from `shell32.dll` | Take | The documented way to show the UAC prompt and wait for the process. |
| Zips kept between nightly runs | `actions/cache` v6.1.0 | Take | GitHub's own cache action; `setup-go` keeps the Go caches, not arbitrary folders. |
| The caching proxy of the real end-to-end tests | `net/http/httputil.ReverseProxy` | Take | Standard library; the test adds a folder of zips in front of it. |

## Pieces

| Piece | Package, file | Responsibility |
|---|---|---|
| Terminal | `internal/platform/terminal_windows.go`, `terminal_other.go` | Whether a file is an interactive terminal. |
| Question | `internal/console/question.go` | Asks yes or no, with `--yes` and without a terminal. |
| Service | `internal/versions/versions.go` | The package doc, `Service`, its dependencies and constructor. |
| List and current | `internal/versions/list.go` | Installed versions with their patch and the active one, and the published ones. |
| Use | `internal/versions/use.go` | Switches `current`, and checks `php` in the `PATH`. |
| Install | `internal/versions/install.go`, `internal/versions/unzip.go` | Stages, checks and puts a new version in place. |
| Update | `internal/versions/update.go` | Moves each version to its latest patch. |
| Uninstall | `internal/versions/remove.go` | Removes a version that is not active. |
| VC++ runtime | `internal/versions/vc_runtime.go`, `internal/platform/signature_windows.go`, `internal/platform/elevate_windows.go` (and their `_other.go` files) | Checks the runtime, and downloads, verifies and runs its installer. |
| Commands | `internal/versions/commands.go` | The cobra commands, their questions, output and error table. |
| Errors | `internal/versions/errors.go` | The sentinels and error types of the feature. |
| Texts | `internal/i18n/locales/en/versions.toml`, `internal/i18n/locales/es/versions.toml` | Every text of the feature. |
| Real end-to-end tests | `internal/app/e2e_real_test.go`, `.github/workflows/e2e-real.yml` | Install, use, update and uninstall against downloads.php.net. |

## Tasks

### [x] Task 1: questions and --yes

**Goal:** a command can ask the user yes or no, and a script answers with `--yes`, or gets no without a terminal.

**Delivery:** `platform.IsTerminal(f *os.File) bool`; `console` asks as the CLI contract's last paragraph says, with its texts in `locales/<language>/console.toml`; `app` declares the global `--yes` and passes it, with stdin and the terminal state, to `console`. `app.Deps` gains stdin.

**Tests:** yes, no, Enter, the Spanish yes words in Spanish, an unknown answer as no, end of input as no; `--yes` answers without printing the question; `--json` never asks; stdin not a terminal never asks. `--yes` appears in the help of every command, in both languages, and the help golden files change only by that line.

**Do not:** ask anything yet (tasks 4 to 6).

**Close:** touched checks on `./internal/platform/... ./internal/console/... ./internal/app/... ./internal/i18n/...`, then the full checks of `AGENTS.md` once, with the task marked.

```check
file internal/platform/terminal_windows.go
file internal/platform/terminal_other.go
tested internal/platform/terminal_windows.go
file internal/console/question.go
tested internal/console/question.go
matches internal/app/flags.go /"yes"/
```

### [x] Task 2: list, current and use

**Goal:** a user sees the installed and published versions and the active one, and switches the active version.

**Delivery:** the `versions` package with `versions.go`, `list.go`, `use.go`, `errors.go` and `commands.go`; the commands `phpv list`, `phpv list --remote`, `phpv current` and `phpv use` of the CLI contract, with their texts in `versions.toml` of both languages; `app` adds the commands and passes `versions` what it needs, the product version reader through `app.Deps`. `use` follows phpv use; the `PATH` it checks is the one `Deps.Getenv` gives. `home` exports its check of a minor version, so every command refuses a bad argument before any work.

**Tests**, fast end-to-end from `internal/app`: list with none, one and two installed versions, the active one marked; `--remote` against the fake server, with an installed older patch; `current` with and without an active version; `use` of an installed version, of a missing one, and with `current` as a real folder; `use` with no `php.exe` in the `PATH`, and with another one first; every command in English and Spanish, with `--json`, and each exit code.

**Do not:** install, update or uninstall (tasks 4 and 5).

**Close:** touched checks on `./internal/versions/... ./internal/app/... ./internal/i18n/...`, then the full checks once, with the task marked.

```check
file internal/versions/versions.go
file internal/versions/list.go
tested internal/versions/list.go
file internal/versions/use.go
tested internal/versions/use.go
file internal/versions/commands.go
tested internal/versions/commands.go
file internal/i18n/locales/en/versions.toml
file internal/i18n/locales/es/versions.toml
```

### [x] Task 3: warnings on stderr, a patch that cannot be read, and no home

**Goal:** a script that reads stdout gets only results, a version whose patch cannot be read never shows as its own patch, and a user with neither `PHPV_HOME` nor `LOCALAPPDATA` learns what to set.

**Delivery:**

- `internal/console`: `(*Console) Warn` prints a warning or a notice on stderr, as Common rules, Streams says. `use` prints its `PATH` warnings through it; with `--json`, they stay fields of the result and nothing goes to stderr.
- `internal/versions`: a version whose patch cannot be read shows its minor version once: `use` says that 8.5 is active, never `8.5 (8.5)`.
- `internal/app`: `home.ErrNoRoot` maps to the code `no_home`, whose message says that neither `PHPV_HOME` nor `LOCALAPPDATA` is set and whose hint is to set `PHPV_HOME`, in both languages.

**Tests:** `use` with no `php.exe` in the `PATH` prints the result on stdout and the warning on stderr; with `--json`, one JSON object on stdout and nothing on stderr. `use` of a version whose `php.exe` has no version resource. A version command with neither variable set exits 1 with `no_home`, in English, in Spanish and with `--json`.

**Do not:** move the usage error of a wrong number of arguments, or the on/off flags, into `console` (part 09).

**Close:** touched checks on `./internal/console/... ./internal/versions/... ./internal/app/... ./internal/i18n/...`, then the full checks once, with the task marked.

```check
matches internal/console /^func \(\w+ \*Console\) Warn\(/
matches internal/i18n/locales/en/app.toml /^no_home = /
matches internal/i18n/locales/es/app.toml /^no_home = /
matches internal/i18n/locales/en/app.toml /^no_home_hint = /
```

### [x] Task 4: install

**Goal:** `phpv install 8.5` downloads the latest 8.5 build, gives it a `php.ini` from the layers, and leaves nothing behind when any step fails.

**Delivery:** `install.go` and `unzip.go` follow phpv install, steps 1 to 5 and 7, with the lock and the cleanup first. `platformtest` gains the bytes of a PE file, beside `WritePE`, for the DLLs inside the zips of fake builds. The first global layer is written when `config\global.toml` is missing and no version is installed yet. The `php.ini` comes from `phpini.Generate`. `unzip.go` refuses an entry whose path leaves the staging folder. The command prints as the CLI contract says.

**Tests**, fast end-to-end: a first install creates the global layer, the version folder with a `php.ini` that loads the global layer's extensions the build has, and `current`; a second version does not become active; installing an installed version reports it and still runs the checks; a wrong checksum, a cut download and a 500 each leave no staging folder or zip; a build whose `php.ini` fails PHP's startup check leaves nothing; a zip with a `..` entry is refused; two installs at once, the second waits for the lock.

**Do not:** offer the VC++ runtime (task 6); offer Composer (part 10).

**Close:** touched checks on `./internal/versions/... ./internal/app/...`, then the full checks once, with the task marked.

```check
file internal/versions/install.go
tested internal/versions/install.go
file internal/versions/unzip.go
tested internal/versions/unzip.go
```

### [x] Task 5: update and uninstall

**Goal:** `phpv update` moves each version to its latest patch, even while a `php.exe` of the old patch runs, and `phpv uninstall` removes a version that is not active.

**Delivery:** `update.go` follows phpv update, steps 1 to 8, with `--force` for a `php.ini` edited by hand, and the exit code 1 when a version is kept. `remove.go` follows phpv uninstall. Both print as the CLI contract says.

**Tests**, fast end-to-end: update of one version and of all; an up-to-date version; a DLL added by hand to the old `ext` reaches the new one; a `php.ini` edited by hand stops the update before any download, until `--force`; on Windows, a helper process with its current folder inside the version keeps it on its patch, with exit code 1, while the other versions update; uninstall of the active version, of a missing one, and of one in use; the version layer stays after an uninstall.

**Do not:** update Composer (part 10).

**Close:** touched checks on `./internal/versions/... ./internal/app/...`, then the full checks once, with the task marked.

```check
file internal/versions/update.go
tested internal/versions/update.go
file internal/versions/remove.go
tested internal/versions/remove.go
```

### [x] Task 6: the VC++ runtime offer

**Goal:** install and update tell the user when the VC++ runtime is missing or too old for the build, and install it with their consent, as The VC++ runtime says.

**Delivery:** `vc_runtime.go` checks the runtime with `platform.CheckVCRuntime` after install and update, and installs it: the installer downloaded to a temporary file, its signature checked, run elevated, its exit code read, the file deleted. `platform` gains the signature check, which needs a valid Authenticode signature from Microsoft Corporation, and the elevated run that waits for its exit code; both return `errors.ErrUnsupported` on other systems. `commands.go` asks before installing, and prints the outcome of each exit code, or the warning with the download link.

**Tests:** with fake system functions in `app.Deps`: an enough runtime asks nothing; a missing one asked with `--yes` downloads from the fake server, checks the signature and runs the installer, for exit codes 0, 3010, 1638 and 1; a refused question prints the warning and the link; a bad signature never runs the installer and deletes it; without a terminal and without `--yes`, nothing is asked or installed. On Windows, the signature check accepts a file signed by Microsoft from the system folder and refuses the unsigned test binary (`signature_windows_test.go`).

**Do not:** run the real installer in any test.

**Close:** touched checks on `./internal/versions/... ./internal/platform/... ./internal/app/...`, then the full checks once, with the task marked.

```check
file internal/versions/vc_runtime.go
tested internal/versions/vc_runtime.go
file internal/platform/signature_windows.go
tested internal/platform/signature_windows.go
file internal/platform/elevate_windows.go
```

### [x] Task 7: real end-to-end tests

**Goal:** a change in downloads.php.net, or in what PHP does with a generated `php.ini`, shows within a day.

**Delivery:**

- `internal/app/e2e_real_test.go`, under the build tag `e2e`, runs the root command in-process with the real system functions, against a temporary `PHPV_HOME` and the real downloads.php.net: `install 8.4`, `install 8.5`, `use`, `current`, `list`, `list --remote`, `update`, `uninstall 8.4`, and `php -m` of the active version through `phpexec`, which must list the global layer's extensions. The ext, ini, Composer and migration steps of the spec's real end-to-end tests come with their parts.
- Before the first install, the test writes a global layer whose settings cover each side of Rendering php.ini, Values: an expression, a path under `Program Files (x86)`, a UNC path, a value with `$` and `${`, and a value that ends in `\`, each on a string directive PHP does not check at startup, like `error_log` or `user_agent`. The real PHP must read each one back through `phpexec`, as text, or as the number of the expression.
- The cache of the spec's Testing table: the test reaches downloads.php.net through a local proxy that passes the listings and `sha256sum.txt` through, and keeps each zip in a folder named by an environment variable of the test, so a cached zip is still checked against the live checksums. Without the variable, nothing is cached.
- `.github/workflows/e2e-real.yml` runs it on Windows every night, on demand, and on a push to `main` that changes Go code, with the same pinned actions and permissions as `ci.yml`, and keeps the zip folder between runs with `actions/cache`, at its latest release pinned by SHA.

**Tests:** the e2e test itself, run on this machine without the cache and then with it, with both results in the report; `go tool actionlint`. A workflow added by a pull request cannot run on demand before it reaches `main`, so its first run comes after the merge.

**Do not:** run these tests in `ci.yml`; cache the listings or the checksums.

**Close:** `go tool actionlint`, `go vet -tags e2e ./...`, then the full checks once, with the task marked.

```check
file internal/app/e2e_real_test.go
file .github/workflows/e2e-real.yml
contains internal/app/e2e_real_test.go "//go:build e2e"
```

### [x] Task 8: a phpv folder with letters beyond ASCII

**Goal:** a user whose phpv folder has a letter beyond ASCII, like `C:\Users\José\AppData\Local\phpv`, installs a version whose extensions load.

**Delivery:**

- `internal/phpini`: The three layers, `extension_dir`, as amended: every `php.ini` sets `extension_dir = "ext"`. `Generate` checks and writes the same text, so the copy whose `extension_dir` pointed at the staging folder goes.
- `internal/app/e2e_real_test.go`: its `PHPV_HOME` has a letter beyond ASCII. It also installs 7.4, the oldest line that comes from `archives/`, and `php -m` of every installed version lists the global layer's extensions.

**Tests:** the render goldens show `extension_dir = "ext"`; a staged build is still checked against its own DLLs, and its `php.ini` names no path of the staging folder. The real end-to-end test passes on this machine, without and with the zip cache, and the report gives both runs.

**Do not:** convert paths to 8.3 short names or to the ANSI code page: the relative folder makes both unneeded.

**Close:** touched checks on `./internal/phpini/... ./internal/versions/... ./internal/app/...`, `go vet -tags e2e ./...`, then the full checks once, with the task marked.

```check
matches internal/phpini/testdata /^extension_dir = "ext"$/
matches internal/app/e2e_real_test.go /é/
```

### [x] Task 9: busy files, update's notices, and the real end-to-end test under lint

**Goal:** an antivirus that holds a new `php.exe` for a moment no longer fails an install, update tells the user what each new build skips, and a change that breaks the real end-to-end test fails on its pull request.

**Delivery:**

- `internal/platform/rename_windows.go` and `rename_other.go`: a rename that follows Errors, Busy files: on Windows it tries again on access denied or a sharing violation until a wait runs out, 2 seconds in production and milliseconds in tests. `home.WriteFile`, `Staging.Commit`, `SetAside` and the `php.ini` renames of `phpini.Apply` use it.
- `internal/versions`:
  - `update` prints the merge notices of each version on stderr, and its JSON gives `notices` and `aside_later` for each version;
  - `install` warns when `current` is a real folder, as phpv install, step 7, now says.
- `.golangci.yml`: lint also reads the files under the build tag `e2e`, so `lint (windows)` compiles the real end-to-end test on every pull request.

**Tests:**

- A rename refused while another handle holds the file without delete sharing succeeds once the handle closes within the wait. Held longer, it fails as before.
- An update whose new build lacks a DLL that the global layer turns on prints the notice, and `--json` lists it.
- An update that leaves a set-aside folder for a running process gives `aside_later` in JSON.
- An install with `current` as a real folder warns on stderr, and the version stays inactive.

**Do not:** retry removals: a running `php.exe` keeps its folder, as Set-aside folders says.

**Close:** touched checks on `./internal/platform/... ./internal/home/... ./internal/phpini/... ./internal/versions/...`, `go tool golangci-lint run ./...`, then the full checks once, with the task marked.

```check
file internal/platform/rename_windows.go
file internal/platform/rename_other.go
tested internal/platform/rename_windows.go
matches internal/versions /json:"aside_later/
matches .golangci.yml /build-tags/
```

## Debts
