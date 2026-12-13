# Plans

The first release of phpv, sub-project 1 of [the spec](../specs/core-and-config.md), is built in the parts below, in this order. Each part stands on the ones it needs, and none reaches into a later one.

- **The part in progress** is the first one that is not `done`.
- **A plan is written when its part opens,** anchored against the code the earlier parts left. A part marked `no plan` waits for its plan; its line "Before its plan" names what the orchestrator settles first.
- **A finished plan is deleted** when the part is reviewed and closed. Its entry stays here, marked `done`, saying what it delivered.
- **How:** the `plan-writing` skill writes, reviews and closes a plan; the `plan-execution` skill builds it.

## Parts

### [x] 01. Toolchain and gates

- **Delivers:** the Go module, with golangci-lint, govulncheck, deadcode and actionlint pinned in it as tools, and the checks that guard every change: format, lint with the size, complexity, error and architecture rules of the skills, the repository conventions in `internal/conventions`, unused code, vulnerabilities and workflow files. CI runs them on Windows, Linux and macOS and ends in the `ci` job that the ruleset on `main` requires. CodeQL scans the Windows build, and Dependabot and `go-version.yml` keep Go, every module and every action at their latest version.
- **For users:** nothing to run yet. Every later part is checked from its first line.
- **Needs:** nothing.
- **Status:** `done`

### [x] 02. The phpv command, in two languages

- **Delivers:** the `phpv` command with its help, `--version`, `help` and shell completion for PowerShell, bash, zsh and fish. Every text comes in English and Spanish, chosen from `PHPV_LANG`, the shell or the Windows UI language, through `internal/i18n`, and a test keeps both catalogs of each package in step. Errors print through `internal/console` as one line that says what happened and what to do, `--json` gives results and errors a stable shape with an English `code`, `--verbose` adds the error chain, and the exit codes are 0, 1 and 2.
- **For users:** `phpv` installs and answers in their language, with nothing to manage yet.
- **Needs:** 01.
- **Status:** `done`

### [x] 03. Translations as files, faster checks

- **Delivers:** every text of phpv in TOML translation files, `internal/i18n/locales/<language>/<package>.toml`, embedded in the binary. `internal/i18n` holds the list of languages, English first as the fallback and the reference, and `i18n.New` builds the translator of one language from its files. A test checks every language of the list against English: the same files, the same keys and the same arguments in each text, and no folder outside the list. The language choice reads the list. `console` takes any translator, so its tests keep texts of their own. The tests of `cmd/phpv` build phpv once, and each CI job keeps a Go cache of its own, saved by one run on `main` when `go.mod` or `go.sum` changes: the format step of a lint job went from about a minute to a few seconds.
- **For users:** nothing changes on screen. A new language is a folder of files and one line in a list, with no other code.
- **Needs:** 02.
- **Status:** `done`

### [x] 04. Windows platform

- **Delivers:** the Windows pieces phpv stands on, in `internal/platform`: a junction created, or switched by rewriting its target in place, so it never goes missing; the user `PATH` read raw, changed only when a folder is missing or present, compared without case, trailing `\` or expanded variables, written as `REG_EXPAND_SZ`, and announced to Windows with `WM_SETTINGCHANGE`; a file lock between processes that waits until a context ends and dies with its process; the linker version and the export table of a PE file, on every system; the product version of an executable; the system folder; and the VC++ runtime check. `platformtest.WritePE` builds PE files for tests, so no binary enters the repository. Other systems get a symbolic link, `flock` and `errors.ErrUnsupported` behind the same functions.
- **For users:** nothing to run yet. The versions part switches PHP with these pieces.
- **Needs:** 01, 02, which starts `internal/platform`.
- **Status:** `done`

### [x] 05. PHPV_HOME

- **Delivers:** `internal/home`, the owner of the folder where phpv keeps everything, `PHPV_HOME` or `%LOCALAPPDATA%\phpv`, always absolute: the path of every folder and file in it, with each minor version checked before it becomes a path; the lock on `.lock`, waited for 10 seconds and released by the system when its process ends, where a cancelled wait is the caller's own; `WriteFile`, which writes beside its target and renames in one step; the installed versions, sorted as numbers, and the active one, read from `current`; the staging folder and zip of an install or update, put in place in one rename; version folders set aside while a `php.exe` still runs from them, and removed `.exe` first once nothing does; and the cleanup of every `.tmp-*` and set-aside folder an interrupted run left.
- **For users:** nothing to run yet. An existing PowerShell phpv folder is read where it is.
- **Needs:** 04.
- **Status:** `done`

### [x] 06. PHP builds and running PHP

- **Delivers:** `internal/download`, one client for every download, with a timeout for the headers and one for a silent body, 3 retries with a doubling backoff, the proxy of `HTTPS_PROXY`, and a file written beside its target and renamed in place once its SHA-256 matches. `internal/phpbuild` reads the release index of downloads.php.net, `releases/`, `archives/` and `sha256sum.txt`, into the latest build of each minor version, from PHP 7.0 on. `internal/phpexec` runs a version's `php.exe` to list its modules, read its settings, and check that it starts with a `php.ini`, without the user's `PHPRC` or `PHP_INI_SCAN_DIR`. Tests get a fake downloads.php.net that can fail on purpose, and a fake `php.exe`, built once per machine, that answers as PHP 8.5 does, startup warnings included. CI holds `phpbuild` and every feature package at 85 % coverage, from the same `go test -race` run.
- **For users:** nothing to run yet. Install and update are built on it.
- **Needs:** 01.
- **Status:** `done`

### [x] 07. php.ini from layers

- **Delivers:** `internal/phpini`, the engine behind every configuration command.
  - **Layers.** It reads layer files and refuses what the format forbids, past a byte order mark. It edits them line by line, so comments and order survive.
  - **Merge.** It merges the global and version layers over the DLLs a build has, and tells each extension normal or Zend by its export table. What the global layer turns on and a build lacks is skipped with a notice.
  - **Render.** It renders `php.ini` as the base plus one marked block, with every value written so that PHP reads it as the user meant, and a hash that shows a hand edit.
  - **Apply.** A change goes through `Apply`, under the lock. It removes what earlier runs left and stops on every hand edit unless forced. It checks that PHP starts with each new `php.ini` before it writes anything, and names the versions a failed rename left on their old file.
  - **Install and update.** They get `Generate`, which checks a staged build against its own DLLs, and the first global layer.
- **For users:** nothing to run yet. Versions, extensions and settings all write `php.ini` through it.
- **Needs:** 04, 05, 06.
- **Status:** `done`

### [x] 08. Versions

- **Delivers:** `phpv install`, `update`, `use`, `list`, `current` and `uninstall`, in `internal/versions`.
  - **Install** downloads the latest patch of a minor version, checks its SHA-256 and every zip entry, and gives it a `php.ini` from the layers, checked with PHP before the folder takes its place. The first install writes the global layer and activates its version.
  - **Update** moves each version to its latest patch while a `php.exe` of the old one still runs. It keeps the DLLs added by hand, stops on a hand-edited `php.ini` before any download unless `--force`, and tells what each new build skips.
  - **Uninstall** removes a version that is not active, and keeps its layer.
  - **Use, list and current** switch the `current` junction, warn when another `php.exe` comes first in the `PATH`, and list installed and published versions.
  - **The VC++ runtime** is offered when a build needs a newer one. Its installer is checked for Microsoft's signature, then run elevated.
  - **Every command** answers questions with `--yes` and asks nothing without a terminal. It prints results on stdout and warnings on stderr, and speaks English and Spanish, with `--json` and stable error codes.
  - **`extension_dir`** is `ext`, so a phpv folder with letters beyond ASCII loads its extensions. A rename that an antivirus blocks for a moment is retried for 2 seconds.
  - **Real end-to-end tests** install 7.4, 8.4 and 8.5 from downloads.php.net every night, with the zips cached between runs.
- **For users:** everything the PowerShell phpv does with versions, in one binary.
- **Needs:** 03, 07.
- **Status:** `done`

### [x] 09. Extensions and settings

- **Delivers:** `phpv ext list`, `enable`, `disable` and `reset`, and `phpv ini get`, `set`, `unset`, `list`, `edit`, `import` and `path`, for every version at once or for one with `--php`, and the matrix of layers as text, in color unless `--no-color` or `NO_COLOR` turns it off. Running a command again finishes a `php.ini` that it could not replace.
- **For users:** turning an extension on in every version is one command, and a setting that breaks PHP never reaches `php.ini`.
- **Needs:** 08.
- **Status:** `done`

### [x] 10. Composer

- **Delivers:** `phpv composer install` and `update`, the `composer.exe` launcher that always runs the active PHP, the offer to install Composer with PHP, `phpv update` updating Composer too, and `phpv ext sync` for the extensions a project's `composer.json` and `composer.lock` ask for.
- **For users:** `composer` never runs with the wrong PHP again, and a project's missing extensions are one command away.
- **Needs:** 08, 09.
- **Status:** `done`

### [x] 11. Setup and migration

- **Delivers:** `phpv setup`, which puts phpv and the active version in the user `PATH` and copies the Composer launcher, and copies it again on the next phpv command when `bin\.launcher-version` differs from phpv's version, and the migration from the PowerShell phpv, which moves every hand edit into layers and retires the old command.
- **For users:** a new machine, or an existing PowerShell phpv, is ready with one command.
- **Needs:** 10, 12. The migration changes every layer in one step, which the screen's part builds.
- **Status:** `done`

### [x] 12. Configuration screen

- **Delivers:** `phpv config`, the matrix of extensions and settings against every layer, with batch changes applied in one step, and `phpv` alone opening it in a terminal.
- **For users:** every version's configuration, side by side, changed with the keyboard.
- **Needs:** 09.
- **Status:** `done`

### [x] 13. Doctor

- **Delivers:** `phpv doctor`, which reports another `php.exe` or `composer` earlier in the `PATH`, a missing or old VC++ runtime, a `php.ini` edited by hand, a stale launcher, and the extensions the current project needs and the active version lacks.
- **For users:** one command explains why PHP or Composer misbehaves.
- **Needs:** 11.
- **Status:** `done`

### [x] 14. Releases and self-update

- **Delivers:** the release workflow with GoReleaser, the signed checksums, the Scoop manifest attached to each release, the install script, and `phpv self-update`, which leaves a Scoop or WinGet install to its package manager. The owner's tag `v0.1.0`, under the ruleset on `v*` tags, publishes the first release.
- **For users:** `scoop install` with the link of the release manifest, or one line of PowerShell, installs phpv; one command keeps it current.
- **Needs:** 12, 13.
- **Status:** `done`

### [x] 15. Download fallbacks

- **Delivers:** when `downloads.php.net` fails, the release index from `www.php.net`, and each build from the next source of a fixed list, a third-party mirror included, only with the official SHA-256. A build of `archives/` is checked against the SHA-256 of its SPDX document. The VC++ installer comes from the next of Microsoft's links ([spec D15](../specs/core-and-config.md#d15-fallback-sources-for-downloads-with-official-checksums)).
- **For users:** an outage of `downloads.php.net` or of `aka.ms/vc14` no longer stops `phpv install` and `phpv update`, and an old build is checked like a current one.
- **Needs:** 14.
- **Status:** `done`

## After the first release

Work that waits for `v0.1.0`, with no plan of its own:

- [x] **Contributions.** CLA Assistant asks a contributor's pull request for the signature of `CLA.md` ([spec D13](../specs/core-and-config.md#d13-contributions-under-a-cla-and-the-name-under-trademarksmd)). Issue forms for a bug and a proposal, a pull request template and the Code of Conduct, Contributor Covenant 3.0, say what a contribution needs.
- [ ] **Doctor follow-ups.** `php_ini_read` names a `php-cli.ini` beside `php.exe`, which PHP reads before `php.ini`, instead of the registry's `IniFilePath`. `project_extensions` gives PHP's own reason for an extension whose DLL is on but does not load, like `pdo_firebird` without `fbclient.dll`, and tells a DLL by its exports, as `phpv ext sync` does. The doctor starts PHP once for both PHP checks, not twice. A `;` inside a quoted `PATH` entry stays part of the folder. `phpv setup` tells phpv's own PHP by its file, as the doctor does, so an 8.3 short name of it is not another PHP. A `PATH` entry for `versions\<active>` reaches the same `php.exe` as `current`, so `php_in_path` says `ok`, though that entry pins one version past `phpv use`: it is a problem, and an `ok` names the path that the terminal runs. `PHPError.Error()` names modules and settings, as its text does. Fast tests show that a `PHP_INI_SCAN_DIR` with no `.ini` file is `ok`, and that `php --ini` printed in the ANSI code page reads right.
- [ ] **Release follow-ups.** `phpv self-update` checks that the new `phpv.exe` is a program for this machine before the swap, and stops with `no_release_build` otherwise. `home.Clean` of another phpv leaves the temporary files of a self-update or of a launcher copy while that run still needs them. A held layer, a held set-aside folder and a version that a terminal holds take the short busy wait in tests, as the other held files do. `--verbose` names a temporary entry that `home.Clean` leaves because it is busy or denied. The real end-to-end test of `phpv setup` checks `old_files`. A write beside the executable that fails, like in a folder without rights, has its own error row. A test shows that `versions` takes the busy wait of the run, as the other services do. A release run publishes the tag whose push started it, even when its commit also carries a tag that is not a release. The tests of the install script set its retry wait in milliseconds. When a running phpv holds the `phpv.exe.old` of an earlier update, the install script names that file and says to close that phpv, as `phpv_in_use` does for `phpv self-update`.
- [ ] **Hardening follow-ups.** A test makes the junction write fail and checks that no `current` folder is left, on a `PHPV_HOME` without junctions like exFAT. `phpv self-update` leaves no moment without a `phpv.exe` while the new file is held. Every PHP that phpv starts for itself ends after a bounded time, with an error that names it, so a PHP that hangs, as with Xdebug waiting for an IDE, never holds the lock. A read-only `php.ini` or layer is reported as read-only, not as a busy file or `unexpected`. When one version of a multi-version `phpv update` fails, the versions already updated are reported and the later ones are still tried. The VC++ installer that runs elevated is the file that was checked: phpv holds it open without write or delete sharing, or keeps it in a folder only the user can write to. A download and a build extraction stop past a bound far above any real build. The documentation says what cosign signs and the identity to verify, `.github/workflows/release.yml@refs/tags/<tag>` with issuer `token.actions.githubusercontent.com`, and `install.ps1` is in `checksums.txt` or SECURITY.md says it is not. `phpv ext sync` turns on the extensions it can and reports the one that does not load, instead of stopping on it. `platform.NewUserEnv` refuses an empty key instead of opening the root of `HKCU`. The doctor names an extension's DLL through the rule of `internal/phpini`, not a copy of it. The fake PHP of the tests loads extension DLLs in the order of the real one, so a test can plant a DLL in the current folder. On a volume without junctions, like a network share, exFAT or FAT32, `phpv install` and `phpv use` say that the volume of `PHPV_HOME` cannot hold the link phpv needs and name a local NTFS folder, instead of `unexpected`. The install script refuses a download that left https, as Windows PowerShell 5.1 follows a redirect down to http. `phpv doctor` reports a `PHPV_HOME` that other users can write, like one the user created at the root of a drive before phpv ran. The VC++ installer is checked to be the Visual C++ Redistributable, not only any program signed by Microsoft. The tests of `versions`, `phpini`, `composer`, `phpexec` and `app` still start a text file as `php.exe`, up to nine times a run and some from parallel tests, as the `update` command's Composer step does from three parallel subtests: three such starts at once can fail fast on Windows Server 2025, as the doctor tests did, so these tests read what they check without starting PHP, or start such a file only one at a time. `TestInstall_TwoAtOnceInstallTheVersionOnce` failed once in 18 runs of the whole suite under stress on the CI image, after 16 s: the second `install` waits for the lock only the default 10 s, as the Service of the version commands does not take `Deps.LockWait`, so a first install slowed past that makes it fail; the test gives that wait room for a slow first install.
- [ ] **WinGet.** The owner submits `joalvm.phpv` 0.1.0 to `microsoft/winget-pkgs` from their own account, which signs the Microsoft CLA, as a portable zip package ([spec D10](../specs/core-and-config.md#d10-scoop-and-an-install-script-first-winget-next)). Once it is accepted, both READMEs give `winget install joalvm.phpv`, and the `winget` pipe of GoReleaser opens the pull request of each later release from a fork, with a classic token that has only `public_repo`.
- [ ] **Official Scoop bucket.** When phpv meets the criteria of the Extras bucket, a package-request issue there replaces the release link in both READMEs.
