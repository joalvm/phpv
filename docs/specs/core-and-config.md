# phpv: core and php.ini configuration

This document answers one question: what does the first release of phpv build, and why?

phpv installs PHP versions on Windows, switches the active one, and manages each version's `php.ini` and Composer. This spec covers sub-project 1 of 5. The other four have their own specs later (see [Out of scope](#out-of-scope)).

Status: design approved on 2026-12-09. Implementation not started.

## Problem

An earlier version of phpv is a PowerShell script. It installs and switches PHP versions well, but it leaves `php.ini` to the user:

- Each installed version has its own `php.ini`, edited by hand. Versions drift apart. A setting added to one version never reaches the others.
- Nothing shows which extensions exist, which are on, or in which version.
- Composer fails with errors like `ext-gd * -> it is missing from your system`, and the user must find the right `php.ini` and the right line.
- Composer calls `php` from the `PATH`. Another `php.exe` earlier in the `PATH` wins, and Composer runs with the wrong version.

## Goals

- Do everything the PowerShell phpv does: install, update, switch, list and uninstall versions, and set up the `PATH`.
- Manage `php.ini` in layers: one global layer for every version, and one layer per version.
- Turn extensions on and off and change settings with commands, and with one terminal screen that shows every version side by side.
- Run Composer always with the right PHP, and keep Composer up to date.
- Turn on the extensions a project's `composer.json` and `composer.lock` ask for.
- Ship as one binary, with messages in English and Spanish.

## Out of scope

| Sub-project | What it adds | Open question |
|---|---|---|
| 1. Core + configuration | This spec. | — |
| 2. PECL extensions | `phpv ext install xdebug`: download extension DLLs the build does not include. | [Q1](#open-questions) |
| 3. Per-project version | A `.php-version` file and `phpv exec`. | [Q2](#open-questions) |
| 4. Linux and macOS | The same CLI outside Windows. | [Q3](#open-questions) |
| 5. Composer 2.2 LTS | A Composer channel for PHP versions the latest Composer no longer supports. | [Q5](#open-questions) |

Until sub-project 4, phpv runs only on Windows 10 and 11, 64-bit.

## Decisions

All decisions were taken on 2026-12-09.

### D1. phpv is its own public project

phpv lives in its own repository, `github.com/joalvm/phpv`, public, under the author's personal account.

- **Discarded:** keeping it inside a team repository. A multi-platform tool with its own toolchain, CI and releases does not fit a repository built for something else.
- **Discarded:** a private repository. Scoop and the install script need public downloads; a private repository needs a token on every install.
- **Review when:** the project needs an organization, for example when other maintainers join.

### D2. Go

phpv is written in Go.

- **Why:** GoReleaser builds binaries for every OS, the GitHub Release and the Scoop manifest from one file. Bubble Tea is a mature terminal UI library that works on Windows. Go is quick to learn for PHP developers who want to contribute.
- **Discarded:** Rust (ratatui, clap, cargo-dist). Smaller binary and faster start, but a longer learning curve and slower builds. Start time matters only for launchers, and a Go binary starts in a few milliseconds.
- **Discarded:** keeping PowerShell. It cannot ship to Linux and macOS, and a terminal UI in PowerShell is costly to build and test.
- **Review when:** a launcher's start time becomes visible to users.

### D3. `php.ini` is generated from TOML layers

phpv keeps the configuration in small TOML files, one per layer, and writes `php.ini` from them. See [Configuration layers](#configuration-layers).

- **Discarded:** `PHP_INI_SCAN_DIR` with `conf.d` folders. It depends on an environment variable that affects every PHP on the machine. The IDE must restart to see it. PHP cannot skip an extension that one version lacks, so it starts with a warning.
- **Discarded:** editing `php.ini` in place, by commenting and uncommenting lines. It is fragile, it leaves duplicates that cause `Module already loaded`, and it has no global layer.
- **Review when:** users need a setting that TOML key-value pairs cannot express.

### D4. Commands change the global layer by default

`phpv ext` and `phpv ini` change the global layer unless `--php <version>` names a version.

- **Why:** the usual intent is "I want gd", not "I want gd in 8.4 only". A version that lacks the DLL skips it with a notice.
- **Discarded:** the active version's layer by default. It recreates the drift this project exists to remove.
- **Review when:** users often forget `--php` and change every version by mistake.

### D5. The terminal UI is one configuration screen

`phpv config` shows a matrix: extensions or settings in rows, layers in columns. Versions and Composer have commands only. See [Terminal UI](#terminal-ui).

- **Why:** the terminal UI exists to make `php.ini` simple to manage. Seeing every version side by side is the part that text output cannot do as well.
- **Discarded:** a full panel with Versions and Composer tabs. Showing download progress inside the terminal UI is the costliest part to build and test, and those commands run once.
- **Discarded:** no terminal UI. The matrix is the clearest way to compare versions.
- **Review when:** users ask to install or switch versions from the screen.

### D6. phpv manages Composer and starts it with a native launcher

phpv installs its own `composer.phar` and starts it through `composer.exe`, a copy of the phpv binary. See [Composer](#composer).

- **Discarded:** using the Composer the user already has. That Composer calls `php` from the `PATH`, which is the bug this decision fixes.
- **Discarded:** a `composer.bat` launcher. Ctrl+C asks "Terminate batch job (Y/N)?", and arguments with `^`, `%` or `!` break.
- **Review when:** a user needs a Composer version that phpv does not install.

### D7. Apache-2.0

phpv is licensed under Apache-2.0, with a `NOTICE` file that names the author.

- **Why:** anyone who redistributes phpv must keep the `NOTICE` credit. Section 6 gives no rights to the name "phpv". It includes a patent grant.
- **Discarded:** MIT. It only asks to keep the copyright line and does not protect the name.
- **Discarded:** GPL-3.0. It stops closed forks, but it is more than a CLI tool needs to protect authorship.
- **Review when:** someone ships a closed fork that harms the project.

### D8. Two languages

CLI messages and the terminal UI are in English and Spanish. Code, commits, specs and `README.md` are in English; `README.es.md` is in Spanish. See [Messages and languages](#messages-and-languages).

- **Discarded:** Spanish only. It is cheaper, but it reaches fewer people.
- **Discarded:** English only. Spanish-speaking users would read the CLI in their second language.
- **Review when:** someone asks for a third language.

### D9. One global active version, through a junction

`%PHPV_HOME%\current` is a junction to the active version, and the `PATH` holds `current`. The PowerShell phpv made this choice, and phpv keeps it.

- **Why:** the IDE needs a real `php.exe` and must see a switch without restarting.
- **Review when:** sub-project 3 adds per-project versions, which need launchers or a shell hook ([Q2](#open-questions)).

### D10. Scoop first, install script second

Releases ship through a Scoop bucket and an install script. See [Distribution](#distribution).

- **Discarded:** winget and MSI installers. Each adds a review process or signing work that the first release does not need.
- **Review when:** users ask for winget, or after Authenticode signing exists ([Q4](#open-questions)).

### D11. Feature-first packages

Each user-facing capability owns one package, with its use cases, its commands and its messages: `versions`, `phpini`, `composer`, `setup`, `doctor`, `selfupdate`. Shared mechanics live in base packages below them, and imports only point down. See [Architecture](#architecture) and the `go-architecture` skill.

- **Why:** a reader finds code by feature first, then by use case. Small files named for one use case keep each one easy to read. Bourgon, Zien and Kennedy all group Go packages by domain ([research](../research/go-architecture-and-style.md#2-feature-first-versus-layer-first)).
- **Discarded:** layers, like one `core` package for every use case plus `cli` and `tui` packages. A change to one feature then spreads across three packages, and `core` grows without limit.
- **Discarded:** a domain root package with adapters below it (Ben Johnson's layout). It suits an app with one domain model and many storage adapters, and phpv has several small features and almost no domain types.
- **Discarded:** one flat package. It mixes unrelated jobs and grows past the point where a reader can find anything.
- **Review when:** features need many edges to each other, or a feature package keeps growing past about 15 files.

### D12. Always the latest Go and dependencies

`go.mod` requires the latest stable Go release, and every module, Go tools included, stays at its latest stable version.

- **Why:** every Go release brings security fixes and standard library features, and small, frequent upgrades are cheaper than rare big ones.
- **How:** Dependabot opens a pull request every week for Go modules and GitHub Actions. A weekly workflow compares `go.mod` with `https://go.dev/VERSION?m=text`, and opens a pull request that raises the `go` line when a new release exists. CI reads the Go version from `go.mod`. A local Go older than `go.mod` downloads the right toolchain by itself.
- **Discarded:** pinning versions and upgrading when needed. Security fixes arrive late, and the upgrades pile up.
- **Review when:** a new release breaks phpv or a dependency. Then that version waits, with the reason written in the pull request that skips it.

### D13. Contributions under a CLA, and the name under TRADEMARKS.md

Decided on 2026-12-09. Every contributor signs the CLA in `CLA.md` once, through CLA Assistant, before their first pull request is merged. CLA Assistant is linked after the first release; until then, the owner merges no pull request from another author. `TRADEMARKS.md` says what others may do with the name "phpv".

- **Why:** the CLA leaves contributors their copyright and gives the owner a license to use each contribution under any terms, so the project can change its license without asking every past contributor. Section 6 of Apache-2.0 says only that the license grants no rights to the name; `TRADEMARKS.md` says what a fork may and may not do with it.
- **Discarded:** the DCO. It certifies where the code comes from, but gives no right to relicense it.
- **Discarded:** copyright assignment. Contributors give up their own work, which keeps many of them away.
- **Review when:** the CLA keeps contributors away, or the project moves to a foundation with its own agreement.

## Architecture

phpv is one Go binary, organized feature-first ([D11](#d11-feature-first-packages)): each capability owns one package with its use cases, its commands and its messages. Shared mechanics live in base packages below the features. The `go-architecture` skill holds the rules: what goes where, which package may import which, and how files split.

```text
phpv/
├── cmd/phpv/main.go     builds the dependencies and runs app
├── internal/
│   ├── app/             root command, global flags; opens the screen when there are no arguments
│   ├── versions/        feature: install, update, use, uninstall, list, current
│   ├── phpini/          feature: layers, render, apply, import, ext and ini commands, ext sync
│   │   └── screen/      the phpv config screen
│   ├── composer/        feature: composer.phar, the launcher, install and update, a project's ext-*
│   ├── setup/           feature: user PATH, PHPV_HOME, launcher copy, migration
│   ├── doctor/          feature: phpv doctor
│   ├── selfupdate/      feature: phpv self-update
│   ├── home/            base: PHPV_HOME paths, lock, atomic writes, staging, set-aside folders
│   ├── phpbuild/        base: downloads.php.net index, the build of each patch; the Source interface
│   ├── download/        base: every HTTP download, with timeout, retries, proxy and SHA-256 check
│   ├── phpexec/         base: runs php.exe: php -m, ini_get_all(), startup check, the launcher's PHP
│   ├── platform/        base: junction, user PATH (registry), VC++ runtime, PE headers, UI language, editor
│   ├── console/         base: text and --json output, questions, errors with hints, exit codes
│   ├── i18n/            base: language choice and message lookup
│   └── conventions/     tests only: repository rules no linter covers
├── install.ps1
├── .golangci.yml
└── .goreleaser.yaml
```

- **One path for every client.** A feature's use cases never print and never import cobra or Bubble Tea. Its `commands.go` and the screen both call the same use cases.
- **`phpbuild.Source`** is an interface. In this spec only downloads.php.net for Windows implements it. Linux and macOS plug in there in sub-project 4 without changing any feature.
- **`platform`** keeps everything Windows-specific behind build tags. CI also compiles Linux and macOS so that the boundary does not rot.

### PHPV_HOME

`PHPV_HOME` defaults to `%LOCALAPPDATA%\phpv`, as in the PowerShell phpv, so an existing installation keeps its versions.

```text
%PHPV_HOME%
├── bin/               composer.exe, and phpv.exe when installed by the script
├── versions/8.5/      the build of the latest 8.5 patch, with its generated php.ini
├── current            junction to versions/8.5
├── config/global.toml the global layer
├── config/8.5.toml    the 8.5 layer
├── composer/          composer.phar
└── .lock              taken while a command writes
```

`config/` sits outside `versions/`, so `update` and `uninstall` never touch the layers. Uninstalling a version keeps its layer file; installing it again uses it.

### Tools

| Tool | What it does here | Why it is simple | Part used |
|---|---|---|---|
| cobra, pflag | Commands, flags, help, shell completion. pflag's typed errors name a bad flag without reading English text. | The common Go CLI library. Writing completion for four shells by hand costs more. | Commands, flags, `completion`. |
| Bubble Tea, Bubbles, Lip Gloss (v2, `charm.land/...`) | The `phpv config` screen. | One model, one update function, one view. Bubbles gives the table and text input. | Table, text input, spinner, styles. |
| go-toml v2 | Reads layer files. | Strict parser, no reflection tricks. | Decoding only. phpv edits layer files with its own line editor (see [Edits keep comments](#edits-keep-comments)). |
| go-cmp | Compares structs in tests. | One function, `cmp.Diff`, with readable diffs. | `cmp.Diff`. |
| golangci-lint | Format, lint, size limits, import direction (depguard). | One runner and one config file for every linter and formatter. | The linters and limits of the `go-code-style` and `go-architecture` skills. |
| govulncheck | Reports known vulnerabilities in the code paths phpv calls. | The Go team's own tool. | `./...` scan. |
| deadcode | Reports functions that nothing reachable from `main` or the tests calls. | The Go team's own tool; `unused` only sees unexported code inside one package. | `-test ./...`. |
| actionlint | Checks the GitHub Actions workflows: syntax, expressions, job references, runner names. | One binary; without it, a broken workflow only shows after a push. | The default checks, run on `.github/workflows`. |
| golang.org/x/sys/windows | Registry for the `PATH`, the user UI language, `DeviceIoControl` for junctions. | Official Go package. | `registry`, a few kernel32 calls. A junction is about 60 lines of own code, so phpv does not add a junction library. |
| GoReleaser | Builds, archives, checksums, the GitHub Release, the Scoop manifest. | One YAML file replaces a hand-written release script. | `builds`, `archives`, `checksum`, `signs`, `scoops`, `changelog`. |
| cosign | Signs `checksums.txt` without a stored key. | Keyless: GitHub Actions proves its identity through OIDC. | `sign-blob`. |
| teatest | Tests the terminal UI with golden files. | From the Bubble Tea authors. | Final output and model state. |

Message catalogs are plain Go maps, not a translation library. Two languages and a few plural cases do not need one.

golangci-lint, govulncheck, deadcode and actionlint run as Go tools: `go.mod` lists them with `tool` directives, and `go tool <name>` runs them. Their versions live in `go.mod`, so Dependabot updates them with every other dependency, and no one installs them by hand.

Versions follow [D12](#d12-always-the-latest-go-and-dependencies): every plan reads the latest stable version of each module when it adds it. Checked on 2026-12-09: Go go1.27.5, released 2026-12-04 ([go.dev/VERSION](https://go.dev/VERSION?m=text)); Bubble Tea v2.3.0, module `charm.land/bubbletea/v2` ([pkg.go.dev](https://pkg.go.dev/charm.land/bubbletea/v2)); cobra v1.10.2; golangci-lint v2.16.0. The sources for each are in [docs/research/go-architecture-and-style.md](../research/go-architecture-and-style.md).

## Commands

### Versions

```text
phpv install <version>          install the latest patch of a minor version, like 8.5;
                                offer the VC++ runtime and Composer when missing
phpv update [version]           latest patch of one version, or of all of them; without a version, also Composer
phpv use <version>              switch the active version
phpv list [--remote]            installed versions, or published ones
phpv current                    the active patch, like 8.5.1
phpv uninstall <version>        remove a version that is not active
phpv setup                      put phpv and the active version in the user PATH
phpv doctor                     report problems; see below
phpv self-update                update phpv itself; see Distribution
```

Commands take a minor version, like `8.5`, never a patch.

`phpv doctor` reports:

- another `php.exe` or `composer` earlier in the `PATH`;
- a missing or old VC++ runtime;
- a `php.ini` that was edited by hand;
- a stale `composer.exe` launcher;
- `ext-*` that the project in the current folder needs and the active version does not load.

### Extensions

```text
phpv ext list                   every DLL in ext: on, off or missing, and the layer that sets it
phpv ext enable <ext...>        turn on
phpv ext disable <ext...>       turn off (gd = false)
phpv ext reset <ext...>         remove the key from the layer, so the layer below decides
phpv ext sync [--dry-run]       turn on the ext-* of composer.json and composer.lock in the current folder
```

### Settings

```text
phpv ini get <directive>        effective value and the layer that sets it
phpv ini set <directive> <value>
phpv ini unset <directive>
phpv ini list [--changed] [text]
phpv ini edit                   open the layer file in $EDITOR, or Notepad; check and regenerate on close
phpv ini import                 move hand edits of php.ini into the layer
phpv ini path                   paths of php.ini and of the layers
```

`phpv ext list` and `phpv ini list` print the same matrix as the terminal UI, as text.

### Composer

```text
phpv composer install           download composer.phar if missing
phpv composer update            download the latest stable composer.phar if newer
```

### Common rules

- **Scope.** `ext` and `ini` change the global layer. `--php 8.4` changes the 8.4 layer instead. The flag is `--php`, not `--version`, because `phpv --version` prints phpv's own version.
- **Target version.** `--php` must name an installed version; any other value stops with exit code 1. Turning off an extension that a version lacks writes `false` and prints a notice, because it is harmless. Turning one on follows [Rendering php.ini](#rendering-phpini).
- **Flags.** `--json` on every command: a reading command prints its data, a writing command prints what changed, and an error prints as described in [Errors](#errors). `--force`, on every command that regenerates `php.ini`, overwrites a `php.ini` that was edited by hand. `--yes` answers yes to every question. `--no-color` turns color off, as does the `NO_COLOR` environment variable. `--verbose` shows the full error chain and PHP's output.
- **No arguments.** `phpv` alone opens `phpv config` in an interactive terminal, and prints the help otherwise.
- **Completion.** `phpv completion powershell|bash|zsh|fish`.
- **Exit codes.** 0 success, 1 error, 2 bad usage.

## Configuration layers

### The three layers

From weakest to strongest; for each key, the strongest layer that has it wins:

1. **Base:** the `php.ini-development` that comes with the build. phpv never changes it.
2. **Global layer:** `config/global.toml`.
3. **Version layer:** `config/<version>.toml`, like `config/8.5.toml`.

```toml
[extensions]
gd = true
pdo_mysql = false      # false turns it off; a missing key inherits

[settings]
memory_limit = "-1"
"xdebug.mode" = "debug"
```

A layer file has only these two tables and flat keys. phpv rejects nested tables and arrays.

- **Extension names** match the DLL name without `php_` and `.dll`: `gd` for `php_gd.dll`.
- **Setting values** are strings. phpv also accepts TOML integers and floats as written, and booleans as `On` or `Off`. A value with a line break or a double quote is rejected. A value with `;` is written inside double quotes. Other values are written as they are, so expressions like `E_ALL & ~E_DEPRECATED` keep working.
- **`extension_dir`** is always set by phpv to the version's `ext` folder. A layer cannot set it.

### First global layer

When `config/global.toml` does not exist and no earlier phpv installation is found, phpv creates it with a common set, visible and editable:

```toml
[extensions]
curl = true
fileinfo = true
intl = true
mbstring = true
openssl = true
sodium = true
zip = true

[settings]
memory_limit = "-1"
```

Project-specific extensions, like a database driver, come from `phpv ext sync` in the project folder.

### Rendering php.ini

phpv writes `php.ini` as the base, then one marked block. PHP keeps the last value it reads for a directive, so the block wins over the base.

```text
<php.ini-development, unchanged>

; ---- Generated by phpv. Do not edit: use phpv ext, phpv ini or phpv config.
; phpv-hash: <sha256>
extension_dir = "C:\Users\me\AppData\Local\phpv\versions\8.5\ext"
extension=curl
zend_extension=xdebug
memory_limit = -1
```

- **`extension` or `zend_extension`.** phpv reads the DLL's export table. A DLL that exports `zend_extension_entry` is a Zend extension; one that exports `get_module` is a normal extension. No fixed list.
- **Missing DLL.** Builds differ: for example, the 8.4 build has `php_opcache.dll` and the 8.5 build does not (checked on 2026-12-09 in the `ext` folders of both builds). If the global layer turns on a DLL that a version lacks, that version skips it and phpv prints a notice. If a version layer turns on a DLL that its version lacks, phpv stops with an error.
- **The hash.** `phpv-hash` is the SHA-256 of the file without that line. phpv uses it to notice hand edits.

### Writing safely

Every change to a layer follows the same steps. The layers are the source of truth, and `php.ini` is derived from them:

1. Take `%PHPV_HOME%\.lock`, so the terminal UI and a command never write at the same time.
2. Apply the change to the layer in memory. The layer file does not change yet.
3. For each affected version, if the current `php.ini` hash does not match, stop: someone edited it by hand. Suggest `phpv ini import`, or `--force` to overwrite.
4. For each affected version, render the new `php.ini` into a temporary file in the version folder, and run `php.exe -c <temporary file> -d display_startup_errors=1 -d display_errors=stderr -d error_reporting=-1 -d log_errors=0 -r "echo 1;"`.
5. If any output has a `PHP Startup` line, a warning or a syntax error, delete every temporary file, show the exact line and its version, and stop. Nothing changes: not the layer, not any `php.ini`.
6. Otherwise, write the layer file, then rename each temporary file over its `php.ini`. Each write is one atomic step.
7. If a rename fails, for example because a file is locked, phpv names the versions that kept their old `php.ini`. Running the same command again finishes the job, because every command regenerates from the layers.

`phpv ini set` on a directive that no installed version knows (no match in `ini_get_all()`) prints a warning and still writes it, because the directive may belong to an extension that is not on yet.

### Edits keep comments

A TOML library loses comments and order when it writes. phpv therefore reads layers with go-toml and edits them with its own line editor. To set a key, the editor replaces that key's line inside its table, or adds a line at the end of the table. To remove a key, it deletes the line. Comments and order survive. `phpv ini edit` opens the file itself, and checks it with the parser when the editor closes.

### Import

`phpv ini import` moves hand edits into a layer:

1. Read the effective directives of the current `php.ini`: every assignment that is not a comment, last value wins, plus every `extension=` and `zend_extension=`.
2. Read the base the same way.
3. Every directive or extension that differs from the base goes to the version layer, except `extension_dir`.
4. Back up the old file as `php.ini.phpv-bak` and regenerate.

### Migration from the PowerShell phpv

The first run that finds versions in `PHPV_HOME` but no `config/` folder migrates them:

1. Import every installed version as above, but without writing yet.
2. Every directive or extension with the same value in every version goes to the global layer. The rest stays in each version layer. So the global layer gets the extensions the PowerShell phpv turned on, and a hand-added extension in one version stays in that version's layer.
3. Back up each `php.ini` as `php.ini.phpv-bak`, and regenerate.
4. Remove from the user `PATH` any folder that holds the PowerShell `phpv.cmd`, so the old command does not compete.
5. Remove the old `composer\composer.bat` and `composer\composer` launchers.

After migration, `php -m` and `ini_get_all()` of every version must match the values before migration.

### Update

`phpv update` no longer copies `php.ini`. It regenerates it from the new base and the layers. DLLs added by hand to `ext` are still copied to the new patch until sub-project 2 manages them. The rest works as in the PowerShell phpv: stage the new patch in a temporary folder, set the old folder aside, move the new one in, and remove the old one when no process uses it.

## Composer

### The launcher

`phpv setup` copies the phpv binary to `%PHPV_HOME%\bin\composer.exe`. When the binary starts under the name `composer`, it runs `<PHP> %PHPV_HOME%\composer\composer.phar <arguments>`, passes the console through, and returns Composer's exit code.

- **The right PHP.** The launcher never searches the `PATH` for `php`. In this spec it uses `%PHPV_HOME%\current\php.exe` by absolute path. Sub-project 3 makes the same launcher read `.php-version`.
- **Ctrl+C.** The launcher ignores Ctrl+C and lets PHP handle it, so Composer stops cleanly and no "Terminate batch job" question appears.
- **Every shell.** cmd, PowerShell and Git Bash all find `composer.exe`.
- **Stale copy.** phpv writes its own version to `bin\.launcher-version`. On every run, phpv compares the file with its own version, and copies itself again if they differ. So a Scoop upgrade refreshes the launcher on the next `phpv` command, and `phpv doctor` reports a stale launcher.

### Install and update

- `phpv composer install` downloads `https://getcomposer.org/download/latest-stable/composer.phar` and checks it against the published `.sha256`. `phpv install` offers it when it is missing.
- `phpv composer update` reads `https://getcomposer.org/versions`, compares the latest stable version with the installed one, and downloads it only if newer.
- Both write to a temporary file and rename it in one atomic step.
- `phpv update` without a version also updates Composer.
- `composer self-update` keeps working, because the phar is writable.

### `phpv ext sync`

1. Read `ext-*` from `require` and `require-dev` in `composer.json`, and from `platform`, `platform-dev` and each package's `require` in `composer.lock`.
2. Drop the ones the version loads without a DLL, like `json`, `ctype` or `tokenizer`, using `php -m`.
3. Turn on the rest in the global layer, or in a version layer with `--php`. `--dry-run` only prints the changes.
4. For an extension with no DLL in the build, print "not in the build: needs PECL". Sub-project 2 installs those.

### Another Composer in the PATH

`phpv doctor` reports any other `composer` that wins over `%PHPV_HOME%\bin` in the `PATH`, like one from Composer-Setup in the system `PATH`, and explains how to remove it. Windows puts the system `PATH` before the user `PATH`, so phpv cannot win by order alone.

## Terminal UI

`phpv config` has two tabs, Extensions and Settings.

```text
phpv config                                       active: 8.5
 [Extensions]  Settings                           / search

 extension     global   8.4      8.5
 curl          on       ·        ·
 gd            on       off      ·
 pcov          ·        missing  on
 pdo_mysql     off      ·        ·
 xdebug        ·        missing  missing

 space: on / off / inherit   tab: settings   ?: help   q: quit
```

```text
 [Settings]                                       / max_
 directive            global   8.4    8.5    effective 8.5
 memory_limit         -1       ·      ·      -1
 max_execution_time   ·        ·      120    120
 pcov.enabled         ·        ·      0      0
```

- **Cells.** `·` means the layer inherits. `missing` means that version has no such DLL. A `missing` cell in a version column cannot be turned on. In the global column it can, and that version skips it.
- **Batch changes.** Space cycles a cell through on, off and inherit. A changed cell shows `*`. `ctrl+s` applies every pending change: phpv checks each affected version once, as in [Writing safely](#writing-safely), and regenerates. `esc` drops pending changes.
- **Failed check.** The footer shows the exact `PHP Startup` line. Nothing is written, and the pending changes stay so the user can fix them.
- **Settings.** By default the tab lists only the directives some layer sets. `/` searches the union of `ini_get_all()` of every installed version, and adds matches to the list. Enter edits a cell in place; Delete makes it inherit. The `effective` column shows the active version's real value.
- **Opening.** phpv runs each installed version once to read `php -m` and `ini_get_all()`, an estimated 100 ms per version, behind a spinner.
- **Size.** It fits 80 columns. With many versions, `←` and `→` scroll the version columns.
- **Help.** `?` lists every key; the footer shows the basic ones.
- **Terminals.** Windows Terminal, and the classic console of Windows 10 and 11.
- **One path for changes.** The screen never writes files. It builds the same change as `phpv ext enable` or `phpv ini set` and calls the same `phpini` use case.

## Messages and languages

- Every message the user reads comes from its feature's catalogs, `messages_en.go` and `messages_es.go`, with the same keys, looked up through `internal/i18n`.
- **Language choice,** first match wins:
  1. `PHPV_LANG`, when it is `en` or `es`. Any other value is ignored.
  2. The first of `LC_ALL`, `LC_MESSAGES` and `LANG` that is not empty, in that order, as POSIX reads them. Git Bash sets `LANG`. A value that starts with `es` chooses Spanish; any other value chooses English.
  3. The Windows user UI language: Spanish when it starts with `es`.
  4. English.
- **Fixed parts.** `--json` output and its keys are always English, so scripts do not depend on the language. Command names and flags do not change with the language.
- **A test** checks that both catalogs have the same keys and the same format verbs.

## Errors

- **Format.** One line to stderr, `phpv: <what happened>. <what to do>.`, with exit code 1, or 2 for bad usage, like an unknown flag. With `--json`, the error is `{"error": {"code": "...", "message": "...", "hint": "..."}}` on stdout, the stream of every other `--json` output, so a script reads one stream. `code` is stable and English, like `version_active`; `message` and `hint` follow the language, so scripts decide by `code`.
- **No partial state.** Versions, `php.ini`, `composer.phar` and `self-update` are written to a temporary path and renamed in one step. A `.tmp-*` or set-aside folder left by an interrupted run is removed on the next run.
- **Lock.** Commands that write take `%PHPV_HOME%\.lock`. A second writer waits up to 10 seconds, then stops with a message that names the lock.
- **Network.** Every download has a timeout and up to 3 retries with backoff. Proxies come from `HTTPS_PROXY` and `NO_PROXY`.
- **Checksums.** Builds on downloads.php.net are checked against `sha256sum.txt`. Builds in `archives/` have no published checksum, so their download depends on HTTPS only, as in the PowerShell phpv. Composer is checked against its `.sha256`.
- **VC++ runtime.** Checked as in the PowerShell phpv: the linker version in `php.exe`'s PE header against the one in `vcruntime140.dll`. When it is missing or old, phpv offers to download Microsoft's installer, checks its Microsoft signature, and runs it.

## Distribution

### Releases

A tag `vX.Y.Z` starts the release workflow. Versions follow SemVer and start at `v0.1.0`.

- GoReleaser publishes `phpv_<version>_windows_amd64.zip` and `phpv_<version>_windows_arm64.zip`, `checksums.txt`, and its cosign bundle. Linux and macOS binaries are compiled in CI but published only after sub-project 4.
- The changelog comes from Conventional Commits.
- GoReleaser updates the Scoop manifest in `github.com/joalvm/scoop-bucket`, with a fine-grained token limited to that repository.

### Install

- **Scoop (recommended):** `scoop bucket add joalvm https://github.com/joalvm/scoop-bucket`, then `scoop install phpv`.
- **Script:** `irm https://github.com/joalvm/phpv/releases/latest/download/install.ps1 | iex`. It downloads the zip of the latest release, checks it against `checksums.txt`, puts `phpv.exe` in `%PHPV_HOME%\bin`, and runs `phpv setup`.

`phpv setup` puts `%PHPV_HOME%\bin` and then `%PHPV_HOME%\current` at the front of the user `PATH`, saves `PHPV_HOME`, copies the Composer launcher, and warns about any other `php.exe` in the `PATH`.

### Self-update

- **Installed by Scoop:** the executable path is under `scoop\apps\phpv\`. `phpv self-update` prints `scoop update phpv` and stops.
- **Installed by the script:** it downloads the latest release and checks it against `checksums.txt`. Windows does not let a running executable be overwritten, so phpv renames itself to `phpv.exe.old`, writes the new one, and refreshes `composer.exe`. The next run deletes `phpv.exe.old`.

## Testing

| Level | What it covers | Where it runs |
|---|---|---|
| Unit | `phpini` merge, render, line editor and import; `phpbuild` index parsing from HTML fixtures; `composer.json` and `composer.lock` parsing; i18n catalogs; the terminal UI model with teatest. Table-driven tests and golden files. | Every OS. |
| Platform | Junction creation and replacement; `PATH` changes. The registry key is injectable, so tests write under a test key, never under the real `HKCU\Environment`. | Windows. |
| Fast end-to-end | The root command, run in-process by the tests of `internal/app`, against a temporary `PHPV_HOME`, a fake `php.exe` built in Go, which answers `-m`, `-r` and `-c` from fixtures, and an `httptest` server that serves the release index and zips. | Every OS; a case that needs Windows behavior, like a junction, sits in a `_windows_test.go` file. |
| Real end-to-end | Downloads PHP 8.4 and 8.5 from downloads.php.net, with a cache, and runs install, use, ext, ini, composer, update and migration. | Windows, on `main` and every night. |

Coverage is reported on every run. CI fails if it drops under 85 % in any feature package or in `phpbuild`. The `go-testing` skill holds how tests are written.

## CI and repository protection

### Workflows

- **`ci.yml`**, on every pull request and on demand (`workflow_dispatch`). Not on the push to `main`: the ruleset requires a branch up to date with `main` before it merges, so the pull request already tested the tree the squash lands.
  - lint: `go tool golangci-lint fmt --diff` with no output, `go vet`, `go tool golangci-lint run` for both `GOOS=windows` and `GOOS=linux`, each on a runner of that system because `go tool` builds a tool for `GOOS`, so every file behind a build tag is linted, `go tool deadcode -test ./...`, `go tool govulncheck ./...` and `go tool actionlint`;
  - `go test -race ./...` on `windows-latest`, with the fast end-to-end tests;
  - the portable packages and a cross-compile on `ubuntu-latest` and `macos-latest`;
  - `goreleaser check` and a snapshot build, from the release plan on;
  - a final job named `ci` that passes only when every other job passed, and fails when one failed, was cancelled or was skipped. The ruleset on `main` requires this one name, so adding a job never touches the ruleset.
- **`e2e-real.yml`**, on `main` and every night. It catches a change in downloads.php.net early.
- **`release.yml`**, on a `v*` tag: GoReleaser, cosign and the Scoop bucket.
- **`codeql.yml`**: CodeQL for Go, on pull requests and pushes to `main` that change Go code, and weekly. The push to `main` is no repeat: the alerts of `main` come only from an analysis of `main`.
- **`go-version.yml`**, weekly and on demand: raises the `go` line of `go.mod` to the latest release, as [D12](#d12-always-the-latest-go-and-dependencies) says, in a pull request of its own. A pull request opened with the workflow token starts no workflow, so `go-version.yml` starts `ci.yml` on its branch through `workflow_dispatch`. The repository setting "Allow GitHub Actions to create and approve pull requests" is on.
- **Dependabot**: weekly for Go modules, tools included, and GitHub Actions.
- **Workflow security:** actions are pinned by commit SHA, with the version in a comment; the default token permission is `contents: read`. A job gets more only when it needs it: the release job `contents: write` and `id-token: write`, the `go-version.yml` job `contents: write`, `pull-requests: write` and `actions: write`, and the CodeQL job `security-events: write`.

### Repository protection

- **Ruleset on `main`:** no force push, no deletion, linear history, changes only through a pull request with its review threads resolved, merged with squash, and the `ci` job of `ci.yml` must pass on a branch up to date with `main`. No one bypasses it, the owner included. The repository allows only squash merges, takes the squash title and body from the pull request, and deletes the branch after the merge. Only the owner has write access; everyone else contributes through pull requests.
- **`CODEOWNERS`:** `* @joalvm`, so GitHub asks the owner to review every pull request. The ruleset requires no approval, because GitHub does not let the owner approve their own pull requests; only the owner merges.
- **Ruleset on `v*` tags:** only the owner creates releases.
- **`SECURITY.md`**, with GitHub private vulnerability reporting turned on.
- **`CONTRIBUTING.md`**, which points to the CLA, to `TRADEMARKS.md` and to `AGENTS.md`.
- **CLA Assistant**, linked to the repository after the first release, with `dependabot[bot]` and `github-actions[bot]` allowed: its check stays red on a pull request until its author signs `CLA.md` ([D13](#d13-contributions-under-a-cla-and-the-name-under-trademarksmd)). The index of plans keeps it as pending work.
- **`LICENSE`** (Apache-2.0), **`NOTICE`** with the author's copyright, and **`TRADEMARKS.md`**.

## Open questions

- **Q1. PECL source (sub-project 2).** Use PIE, the PHP Foundation's extension installer, or download Windows DLLs directly from each extension's releases?
- **Q2. Per-project version (sub-project 3).** PHP launchers in `%PHPV_HOME%\bin`, which read `.php-version`, or a shell hook that changes the `PATH` on `cd`? It affects D9.
- **Q3. Linux and macOS builds (sub-project 4).** php.net publishes no binaries for them. Options: static-php-cli, which builds extensions in and conflicts with `ext enable`; building from source; or system packages and Homebrew.
- **Q4. Authenticode signing.** An unsigned Go binary can trigger SmartScreen or a false positive in Defender. A certificate costs money. Scoop mostly avoids the problem.
- **Q5. Composer 2.2 LTS (sub-project 5).** Until then, the launcher stops with a clear message when the active PHP is too old for the latest Composer.
- **Q6. teatest and Bubble Tea v2.** teatest v2 is experimental, and on 2026-12-09 its `go.mod` still required a Bubble Tea v2 release candidate. The plan of the screen checks whether it works with the latest Bubble Tea, or tests the screen through its model's `Update` and `View` only.

## Glossary

- **actionlint:** a checker for GitHub Actions workflow files. It finds broken syntax, expressions and job references before a push.
- **Base package:** a Go package that holds shared mechanics, like file locking or running `php.exe`. It never imports a feature.
- **Build:** the official zip of one PHP patch for Windows, NTS and x64, from downloads.php.net.
- **Base:** the `php.ini-development` that comes inside a build. It is the weakest layer.
- **CLA (Contributor License Agreement):** an agreement a contributor signs once. They keep the copyright of their work and give the owner a license to use it under any terms, so the project can change its license later.
- **CLA Assistant:** a GitHub app that asks each new contributor to sign the CLA with a comment on their pull request, records the signature, and reports a check on the pull request.
- **CodeQL:** GitHub's code scanner. It looks for security bugs by querying a database built from the source code.
- **CODEOWNERS:** a GitHub file that names who must review changes to which paths.
- **Conventional Commits:** a commit title format, `type(scope): summary`, like `feat(phpini): add phpv ini import`. Tools read the type to build the changelog.
- **cosign keyless:** cosign signs a file with a short-lived certificate that GitHub Actions gets by proving its identity through OIDC, so there is no private key to store or leak.
- **depguard:** a golangci-lint linter that fails when a package imports something its rules deny. phpv uses it to keep imports pointing down.
- **Dependabot:** a GitHub bot that opens pull requests when a dependency or an action has a new version.
- **DLL:** a Windows library file. Each PHP extension for Windows is a DLL in the version's `ext` folder, like `php_gd.dll`.
- **Feature package:** a Go package that owns one user-facing capability, with its use cases, commands and messages, like `versions`.
- **Golden file:** a file that holds the expected output of a test. The test compares its output with the file, and an update flag rewrites the file on purpose.
- **golangci-lint:** a runner for many Go linters at once, with one configuration file.
- **govulncheck:** the Go team's tool that reports known vulnerabilities in the dependencies the code actually calls.
- **httptest:** a Go standard package that starts a local HTTP server inside a test.
- **Junction:** a Windows folder link. It looks like the folder it points to, needs no administrator rights, and switching its target is instant.
- **Launcher:** a small executable that starts a tool with the right PHP. In this spec, `composer.exe` is the only launcher.
- **Layer:** one source of configuration: the base, the global layer, or a version layer. For each key, the strongest layer wins.
- **Minor version, patch:** in `8.5.1`, `8.5` is the minor version and `8.5.1` the patch. phpv installs one folder per minor version, with its latest patch.
- **NTS (Non-Thread-Safe):** the PHP build for running one request per process, as the CLI does. phpv uses NTS builds.
- **OIDC (OpenID Connect):** a protocol for proving identity with a signed token. GitHub Actions uses it to prove which workflow is running.
- **PE (Portable Executable):** the file format of Windows `.exe` and `.dll` files. Its header holds the linker version, and its export table lists the functions the file offers.
- **PECL:** the repository of PHP extensions that are not part of PHP itself, like xdebug.
- **phar:** a PHP archive, one file that holds a whole PHP application. Composer ships as `composer.phar`.
- **PIE (PHP Installer for Extensions):** the PHP Foundation's extension installer that replaces the `pecl` command.
- **Ruleset:** a set of GitHub rules for branches or tags, like "no force push" or "checks must pass".
- **Scoop:** a command-line installer for Windows. A bucket is a Git repository of manifests that tell Scoop where to download each app.
- **SemVer:** version numbers `MAJOR.MINOR.PATCH`, where a major change can break users, a minor one adds features, and a patch fixes bugs.
- **SHA-256:** a hash function. Comparing a download's SHA-256 with the published one shows whether the file changed.
- **Tool directive:** a `tool` line in `go.mod`, available since Go 1.24, that pins a Go program used during development. `go tool <name>` runs it at the pinned version.
- **TOML:** a configuration file format of tables and `key = value` lines, made to be read and edited by people.
- **TTY:** an interactive terminal. phpv opens its screen only when stdin and stdout are a TTY.
- **TUI (terminal user interface):** an interactive screen drawn with text inside the terminal.
- **VC++ Redistributable:** Microsoft's runtime libraries that every PHP build for Windows needs. Without them, `php.exe` does not start.
- **workflow_dispatch:** a GitHub Actions trigger that starts a workflow on demand, on a branch, from the web, the API or another workflow.
- **Zend extension:** a PHP extension that hooks into the engine, like xdebug or OPcache. `php.ini` loads it with `zend_extension=` instead of `extension=`.

## Acceptance tests

These are pending until the first release:

- [ ] On a clean Windows 11 user, the install script installs phpv; `phpv install 8.5` works, and `php -v` in a new terminal shows 8.5.
- [ ] `scoop install phpv` from the bucket gives the same result.
- [ ] `phpv ext enable gd` turns gd on in every installed version that has `php_gd.dll`, and `php -m` lists gd in each.
- [ ] `phpv ext disable gd --php 8.4` turns it off only in 8.4.
- [ ] A version layer that turns on a missing DLL stops with an error, and the global layer skips it with a notice.
- [ ] A setting that breaks PHP's startup shows the `PHP Startup` line and leaves `php.ini` unchanged.
- [ ] A hand edit to `php.ini` blocks regeneration until `phpv ini import` or `--force`.
- [ ] `phpv ini set` keeps the comments and order of the layer file.
- [ ] `phpv update 8.5` regenerates `php.ini` from the new base and keeps the layers.
- [ ] After migrating from the PowerShell phpv, `php -m` and `ini_get_all()` of every version match the values before migration, and the old `phpv.cmd` is out of the `PATH`.
- [ ] `composer` runs with the active PHP in cmd, PowerShell and Git Bash, even with another `php.exe` earlier in the `PATH`. Ctrl+C stops it with no batch question.
- [ ] A Scoop upgrade of phpv refreshes `composer.exe` on the next `phpv` command.
- [ ] `phpv ext sync` in a Laravel project turns on every `ext-*` of `composer.lock` that needs a DLL.
- [ ] `phpv config` toggles cells, applies with `ctrl+s`, and writes nothing when a check fails.
- [ ] Messages appear in Spanish with `PHPV_LANG=es` and in English with `PHPV_LANG=en`.
- [ ] Tag `v0.1.0` publishes both zips, `checksums.txt`, the cosign bundle, and the Scoop manifest.
- [ ] The rulesets block a force push to `main` and a `v*` tag from anyone but the owner.
- [ ] A direct push to `main` is rejected, the owner's included, and a pull request merges only with squash.

After the first release:

- [ ] CLA Assistant keeps its check red on a pull request until its author signs `CLA.md`.
