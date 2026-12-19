# Plans

phpv, sub-project 1 of [the spec](../specs/core-and-config.md), is built in the parts below, in this order. Parts 01 to 15 built the first release. Parts 16 to 22 pay what it left open: its follow-ups and the weak points a review of the product found. Parts 23 to 25 build what a user sees, as [terminal.md](../specs/terminal.md) designs it. Parts 26 to 30 rebuild it after the redesign of 2026-12-17: PHP managed from any folder, the project only in `phpv sync`, what PHP loads in place of the layers, and lists that are whole and can be searched ([D5](../specs/core-and-config.md#d5-one-full-screen-manages-php-in-any-folder) and [D17 to D20](../specs/core-and-config.md#d17-phpv-sync-is-the-only-command-that-reads-a-project)). Each part stands on the ones it needs, and none reaches into a later one.

- **The part in progress** is the first one that is not `done`.
- **A plan is written when its part opens,** anchored against the code the earlier parts left. A part marked `no plan` waits for its plan; its line "Before its plan" names what the orchestrator settles first.
- **A finished plan is deleted** when the part is reviewed and closed. Its entry stays here, marked `done`, saying what it delivered.
- **How:** the `plan-writing` skill writes, reviews and closes a plan; the `plan-execution` skill builds it.
- **Drawings that wait.** The screens that the owner approved for a part that is not built yet are in [screens](screens), in the format of [the approved screens](../specs/screens). The orchestrator moves each one to `docs/specs/screens` in the branch of the part that builds it, before the executor starts.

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

### [x] 16. Commands that fail well

- **Delivers:** five failures that today end in a wait without end, a wrong message or lost work.
  - **A PHP that hangs.** Every PHP that phpv starts for itself ends after 30 seconds, with the error `php_timeout`, so a PHP that a debugger holds never keeps the lock.
  - **A read-only file.** A read-only layer or `php.ini` stops the command before it writes anything, with `file_read_only`, where today it reads as a busy file.
  - **A volume without junctions.** `phpv install` and `phpv use` stop with `junction_unsupported` on exFAT, FAT32 or a network drive, before they download or change anything, and a junction that cannot be created leaves no `current` folder.
  - **An update that fails for one version.** `phpv update` reports that version as `failed` and goes on with the others and with Composer.
  - **Size bounds.** A download stops past 512 MiB and the extraction of a build past 2 GiB.
- **For users:** a command that cannot finish says why and what to do, in seconds, and never hangs or loses what it already did.
- **Needs:** 15.
- **Status:** `done`

### [x] 17. A self-update that cannot break phpv

- **Delivers:** `phpv self-update` checks that the new `phpv.exe` is a Windows program for this machine before the swap, never waits with no `phpv.exe` in its folder, and says `folder_not_writable` before it downloads when it cannot write beside its executable. The clean-up of another phpv leaves the files a self-update or a launcher copy still needs, and `--verbose` names each temporary entry a clean-up leaves.
- **For users:** an update either finishes or leaves the phpv that was there, and two phpv at once do not undo each other.
- **Needs:** 15.
- **Status:** `done`

### [x] 18. Install script and release provenance

- **Delivers:** the install script refuses a download that leaves `https`, names a held `phpv.exe.old` and says to close the phpv that runs, and takes its retry wait from `PHPV_INSTALL_RETRY_MS`, so its tests wait milliseconds. `checksums.txt` names `install.ps1`, so the cosign signature covers the script. Each release attests the build provenance of its files, and publishes the tag whose push started it.
- **For users:** every file of a release, the install script included, can be checked against the workflow that built it, with `cosign` or with `gh attestation verify`.
- **Needs:** 15.
- **Status:** `done`

### [x] 19. The VC++ installer and a private phpv folder

- **Delivers:** the VC++ installer that runs elevated is the file that phpv checked, and is the Visual C++ Redistributable, not only any program that Microsoft signed. `platform.NewUserEnv` refuses an empty key instead of opening the root of `HKCU`. `phpv doctor` reports a `PHPV_HOME` that other users can write, like one the user created at the root of a drive before phpv ran.
- **For users:** the one step of phpv that asks for administrator rights runs only Microsoft's runtime installer, and the doctor says when another account of the machine could change what phpv runs.
- **Needs:** 16, which changes `internal/versions` and `internal/platform` first.
- **Status:** `done`

### [x] 20. A sharper doctor and `ext sync`

- **Delivers:**
  - **`php_ini_read`** names a `php-cli.ini` beside `php.exe`, which PHP reads before `php.ini`, instead of the registry's `IniFilePath`.
  - **`project_extensions`** gives PHP's own reason for an extension whose DLL is on but does not load, like `pdo_firebird` without `fbclient.dll`, tells a DLL by its exports, as `phpv ext sync` does, and names an extension's DLL through the rule of `internal/phpini`, not a copy of it.
  - **`php_in_path`** reports a `PATH` entry for `versions\<active>` as a problem, since it pins one version past `phpv use`, and an `ok` names the path that the terminal runs. A `;` inside a quoted `PATH` entry stays part of the folder.
  - **The doctor starts PHP once** for both PHP checks, not twice.
  - **`phpv setup`** tells phpv's own PHP by its file, as the doctor does, so an 8.3 short name of it is not another PHP.
  - **`phpv ext sync`** turns on the extensions it can and reports the one that does not load, instead of stopping on it.
  - **`PHPError.Error()`** names modules and settings, as its text does. Fast tests show that a `PHP_INI_SCAN_DIR` with no `.ini` file is `ok`, and that `php --ini` printed in the ANSI code page reads right.
- **For users:** the doctor names the real cause in the cases where it now points at the wrong file or says `ok`, and `ext sync` gets a project as far as it can.
- **Needs:** 16, which bounds the PHP that the doctor starts.
- **Status:** `done`

### [x] 21. Output that says more

- **Delivers:** `phpv install` and `phpv update` show how far a download is. `phpv list --remote` has a header and says which versions PHP still supports. A version that PHP never published gets a hint with the versions that exist.
- **For users:** a 35 MB download no longer looks like a hang, and the list says which version to pick.
- **Needs:** 16, which changes the download client and the output of `phpv update` first.
- **Status:** `done`

### [x] 22. Steady tests and fuzzing

- **Delivers:**
  - **Short waits.** Every rename, write and lock of a run waits what the run sets, so a test of a held file ends in under two seconds, and two installs at once no longer fail on a busy machine.
  - **No text file started as `php.exe`,** but in one test of `composer`, one of `phpexec` and one of `app`, which run alone: three such starts at once can fail fast on Windows Server 2025. The other tests start the fake PHP, which refuses.
  - **A truer fake PHP.** It loads extension DLLs in the order of the real one, so a test can plant a DLL in the current folder. It never reads the system folders or `PATH`, so no test depends on the machine.
  - **The real end-to-end test of `phpv setup`** checks `old_files`, with the old script in a folder of its own and in the phpv folder.
  - **Fuzzing** of what phpv reads from outside: the release index in `phpbuild`, the layer files and the `php.ini` import in `phpini`, `composer.json` and `composer.lock` in `composer`, and `checksums.txt` in `selfupdate`.
  - **Coverage of `internal/platform`** at the 85 % that the feature packages hold.
- **For users:** nothing changes on screen. A red CI run means a real bug.
- **Needs:** 16, 17 and 20, whose tests land first.
- **Status:** `done`

### [x] 23. Commands that print in blocks

- **Delivers:** the look of [terminal.md](../specs/terminal.md) in every command: a badge that says what kind of message it is, leader lines with the datum and the state on the right, what to do next, and the same words without color in a file. `phpv list` says what each version has on, `phpv list --remote` leaves out the versions at end of life unless `--all` asks for them, `phpv install` shows each step and offers to use the new version, a question shows its default and asks again after a typing mistake, and a misspelled command gets the right one.
- **For users:** the result of any command reads in one look, and says what to do next.
- **Needs:** 21 and 22, whose output and tests it changes.
- **Status:** `done`

### [x] 24. phpv sync

- **Delivers:** `phpv sync`, as [its section](../specs/terminal.md#phpv-sync) says: the PHP that a project asks for, read as Composer reads its constraints; a box to choose another installed or published version, which phpv installs, updates or activates; and a box to choose which extensions to turn on, with who asks for each one. `phpv ext sync` becomes its old name.
- **For users:** one command in the folder of a project leaves its PHP and its extensions ready.
- **Needs:** 23, whose blocks it prints.
- **Status:** `done`

### [x] 25. The full screen

- **Delivers:** `phpv` alone opens [one screen](../specs/terminal.md#the-full-screen) with five tabs: the project, the versions, the extensions, the settings and the diagnosis. It installs, updates, switches and removes versions with their progress, and does in place what each command does. `phpv config` opens it on Extensions.
- **For users:** everything phpv does, in one place, without learning its commands.
- **Needs:** 24, whose project and choices it shows.
- **Status:** `done`

### [ ] 26. What PHP really loads

- **Delivers:** the state of each extension in each installed version, read from that version's PHP ([D18](../specs/core-and-config.md#d18-phpv-shows-what-php-loads-not-its-layers)): active, off, built in, missing, does not load, or does not exist. `phpv ext list [text]` prints one table of every extension, with its state in each version, and keeps the ones whose name holds the text. `phpv list` counts the extensions that each version's PHP loads. `phpv ext reset` leaves.
- **Drawings:** `ext-list` and `list`, in [screens](screens). `ext-enable` stays as approved.
- **For users:** what phpv says about an extension is what PHP does with it.
- **Needs:** 25.
- **Before its plan:** how a built-in extension, one of a DLL, a missing one and one that does not exist tell apart, in the output of `php -m` and `php -n -m` of real builds of PHP 8.4 and 8.5. The `--json` of `phpv ext list` without the matrix of layers.
- **Status:** `no plan`

### [ ] 27. Settings by their name

- **Delivers:** the catalog of [D20](../specs/core-and-config.md#d20-sections-and-descriptions-from-the-php-manual): the section and the description of every directive and extension, in English and Spanish, from the PHP manual, credited in `NOTICE`. `phpv ini list [text]` shows the value of each directive in each version, marked where the user set it. `phpv ini get` names who sets a value as PHP reports it. `phpv ini unset`, `ini path`, `ini edit` and `ini import` print as their drawings say, with no word about layers.
- **Drawings:** `ini-list`, `ini-path`, `ini-edit` and `ini-import`, in [screens](screens). `ini-get` and `ini-set` stay as approved.
- **For users:** every directive has a name a person reads, a section and a line that says what it does.
- **Needs:** 26, which reads each version's PHP.
- **Before its plan:** the sources of the manual in both languages, the text of its license, how many directives and extensions have a Spanish description, and how the catalog is generated and embedded.
- **Status:** `no plan`

### [ ] 28. Composer in phpv's folder

- **Delivers:** Composer and its [global packages](../specs/core-and-config.md#global-packages) live in the phpv folder ([D6](../specs/core-and-config.md#d6-phpv-manages-composer-and-starts-it-with-a-native-launcher)). The launcher sets `COMPOSER_HOME` to `%PHPV_HOME%\composer`, so `composer global require` installs there, and `phpv setup` puts `composer\vendor\bin` in the user `PATH` right after `current`. `phpv install composer` installs Composer, `phpv uninstall composer` removes it with its launcher and its global packages, and `phpv composer install` and `phpv composer update` leave. `phpv setup` copies the launcher only when Composer is installed, and `phpv doctor` skips the launcher without it.
- **Drawings:** `install-composer`, `uninstall-composer` and `setup`, in [screens](screens).
- **For users:** the command of a global package, like `laravel`, runs with the active PHP in any terminal, as `php` and `composer` do, and one command takes all of Composer away.
- **Needs:** 25. It can be built beside 26 and 27.
- **Status:** `no plan`

### [ ] 29. One way to do each thing

- **Delivers:** `phpv config` and `phpv ext sync` leave. `phpv list --remote` lists every published version with the end of its support, and `--all` leaves. The help opens with `phpv` alone and names every command. `phpv doctor` checks PHP, Composer and the machine, in any folder. `phpv self-update`, `phpv current` and `phpv completion` print as their drawings say.
- **Drawings:** `help`, `list-remote`, `current`, `doctor`, `self-update` and `completion`, in [screens](screens).
- **For users:** each task has one command, and the help names them all.
- **Needs:** 28, whose commands of Composer the help names. It can be built beside 26 and 27.
- **Before its plan:** the source of the dates when each version's support ends. What the `--json` of `phpv doctor` loses with the project's check, which `phpv sync --check` takes over in part 31.
- **Status:** `no plan`

### [ ] 30. The full screen, for PHP anywhere

- **Delivers:** the screen of [D5](../specs/core-and-config.md#d5-one-full-screen-manages-php-in-any-folder) and [D19](../specs/core-and-config.md#d19-every-list-is-whole-and-can-be-searched): a header without a project, five tabs, and one list, with a search bar, the mouse wheel and a scope, that Versions, Extensions, Settings and Composer share. Versions lists every version with the end of its support, Extensions and Settings list everything with the description of the catalog, Composer lists Composer and its global packages, adds one found on packagist.org, updates and removes them, and says when the active PHP is older than they ask for, and Diagnosis follows `phpv doctor`.
- **Drawings:** `screen-versions`, `screen-extensions`, `screen-settings`, `screen-composer`, `screen-composer-missing`, `screen-composer-add`, `screen-composer-adding`, `screen-composer-remove`, `screen-composer-platform` and `screen-diagnosis`, in [screens](screens).
- **For users:** all of PHP and Composer, in one screen, the same in any folder.
- **Needs:** 26, 27, 28 and 29.
- **Before its plan:** the mouse wheel in Bubble Tea on Windows Terminal and on the classic console. The states of the tabs that the screen has today, like a version that installs or a change that waits, redrawn with the new header for the owner's approval. For Composer: the search API of packagist.org, its limits and its terms; how to read the installed version of each global package, the newer one that its constraint admits, and the PHP that they ask for together, without starting Composer for each row.
- **Status:** `no plan`

### [ ] 31. phpv sync, a window for a project

- **Delivers:** the window of [D17](../specs/core-and-config.md#d17-phpv-sync-is-the-only-command-that-reads-a-project): what the project asks of PHP and Composer, the tabs Extensions and Settings with the list of part 30, the choice of any version of PHP, saving to the active PHP, `--check` with exit code 1, and the report when no terminal answers. `--dry-run` and `--php` leave.
- **Drawings:** `sync`, `sync-settings`, `sync-choose-php` and `sync-check`, in [screens](screens).
- **For users:** a project shows everything it needs from PHP in one window, and CI fails when something is missing.
- **Needs:** 30.
- **Before its plan:** the states of `phpv sync` that the window keeps, like what it applied or an extension that does not load, redrawn for the owner's approval.
- **Status:** `no plan`

## Without a plan

Work that needs no executor, or that waits for something outside the code:

- [x] **Contributions.** CLA Assistant asks a contributor's pull request for the signature of `CLA.md` ([spec D13](../specs/core-and-config.md#d13-contributions-under-a-cla-and-the-name-under-trademarksmd)). Issue forms for a bug and a proposal, a pull request template and the Code of Conduct, Contributor Covenant 3.0, say what a contribution needs.
- [ ] **WinGet.** The owner's pull request `microsoft/winget-pkgs#505711` submits `joalvm.phpv` 0.2.0 from their own account, which signs the Microsoft CLA, as a portable zip package ([spec D10](../specs/core-and-config.md#d10-scoop-and-an-install-script-first-winget-next)). Once it is accepted, both READMEs give `winget install joalvm.phpv`, and the `winget` pipe of GoReleaser opens the pull request of each later release from a fork, with a classic token that has only `public_repo`.
- [ ] **Official Scoop bucket.** When phpv meets the criteria of the Extras bucket, a package-request issue there replaces the release link in both READMEs.
- [ ] **A recording of the full screen,** for both READMEs. The rest of the documentation is there: the other ways to manage PHP on Windows, shell completion, where the changes of each release are, and how to check a release.
- [ ] **Website.** On the GitHub Pages of the repository. It needs its own design first.
- [ ] **Code signing.** Open as [Q4 of the spec](../specs/core-and-config.md#open-questions): no part depends on it.
