<div align="center">

<img src="docs/assets/logo.svg" width="96" height="96" alt="">

# phpv

**The PHP version manager for Windows.**
Install official PHP builds, switch versions in one command, and never hand-edit `php.ini` again.

[![Release](https://img.shields.io/github/v/release/joalvm/phpv?sort=semver)](https://github.com/joalvm/phpv/releases/latest)
[![CI](https://github.com/joalvm/phpv/actions/workflows/ci.yml/badge.svg)](https://github.com/joalvm/phpv/actions/workflows/ci.yml)
[![License](https://img.shields.io/github/license/joalvm/phpv)](LICENSE)
![Windows 10 and 11](https://img.shields.io/badge/Windows-10%20%7C%2011-0078D4)
[![Sponsor](https://img.shields.io/badge/Sponsor-phpv-db61a2?logo=githubsponsors&logoColor=white)](https://github.com/sponsors/joalvm)

[Install](#install) · [Usage](#usage) · [How configuration works](#how-configuration-works) · [Sponsor](#sponsor-phpv) · [Leer en español](README.es.md)

</div>

```text
$ phpv install 8.5

  INFO  Installing PHP 8.5.13 for Windows x64.

  Download the zip ...................................... 32.7 MB in 2.4 s DONE
  Check its SHA-256 checksum ............................................. DONE
  Check the Visual C++ Redistributable ............................. 14.50 DONE
  Write and test php.ini .......................................... 104 ms DONE

  DONE  PHP 8.5.13 installed.

  DONE  PHP 8.5.13 is the active version in every terminal.

$ phpv ext enable gd

  INFO  Turning on in every version.

  gd ................................................................ TURNED ON
  php.ini of 8.5 ................................................... 95 ms DONE

$ composer install
# runs with PHP 8.5, whatever else is in your PATH
```

phpv is one small binary that gives Windows what `nvm` and `pyenv` give other languages: every PHP version you need, side by side, and one command to move between them. It also owns the part that hurts most on Windows, `php.ini`: you say which extensions and settings you want, once, and phpv writes a working `php.ini` for every version.

## Quick start

```powershell
scoop install https://github.com/joalvm/phpv/releases/latest/download/phpv.json
phpv setup
phpv install 8.5
```

Open a new terminal, and `php -v` and `composer -V` run PHP 8.5. No Scoop? See [Install](#install) for the one-line script.

## Why phpv

| On Windows today | With phpv |
|---|---|
| Composer says `ext-gd * -> it is missing from your system`, and you go looking for the right `php.ini` line. | `phpv sync` reads your project, changes to the PHP it asks for, and turns on the extensions it needs. |
| You raise `memory_limit` in 8.4, switch to 8.5, and it is back to 128M. | Settings live in layers: set it once, and every version gets it. |
| Another `php.exe` sits earlier in your `PATH`, and Composer quietly runs it. | The `composer` command always runs the active PHP, and `phpv doctor` names the PHP that gets in the way. |
| A full stack like XAMPP, or an installer with services, just to get a `php.exe`. | One binary. No services, no web server, no admin rights. |
| Each new patch means downloading a zip and copying your `php.ini` over. | `phpv update` moves every version to its latest patch, and rebuilds `php.ini` from your layers. |

### phpv and the other ways

| | What it is | `php.ini` |
|---|---|---|
| **phpv** | The PHP of your command line, your IDE and Composer. No web server, no database. | Built from layers: a setting you give once reaches every version. |
| [Laravel Herd](https://herd.laravel.com/docs/windows) | A desktop app with PHP and nginx, which serves your sites on `.test` domains. Its setup needs admin rights. | [One file per version](https://herd.laravel.com/docs/windows/technology/php-settings), which you edit. |
| [Laragon](https://laragon.org/docs/) | A full stack: web servers, databases and several languages. [Free for non-commercial use](https://laragon.org/docs/faq.html). | One file per version. Its menu turns extensions on and opens the file. |
| [pvm](https://github.com/hjbdev/pvm) | A command that installs and switches PHP versions, like phpv. | One file per version. Its commands turn on an extension the file already lists. |
| A zip from [php.net](https://www.php.net/downloads.php) | The same official build that phpv installs. | You write it, and copy it at each patch. |

Pick Herd or Laragon when you want something that serves your sites too. They can live beside phpv: `phpv doctor` tells you which `php.exe` your terminal runs.

## Features

**Your projects**

- **`phpv sync`, and the project runs.** It reads `composer.json` and `composer.lock`, says whether your PHP meets them, and shows every extension they ask for and who asks. In a window you choose the PHP, the extensions and the settings, and phpv saves it all at once.
- **Read as Composer reads it.** Version constraints, `config.platform.php` and what your packages require count as they do for `composer install`.

**Everything in one screen**

- **Run `phpv`.** Your project, your versions, the extensions and settings of each one side by side, and the diagnosis, in five tabs that work with the arrows. What you do every day with commands, you do here with a key.

**Versions**

- **Official builds only.** The NTS x64 builds that the PHP project publishes on [downloads.php.net](https://downloads.php.net/~windows/releases/), checked against their SHA-256 before they touch your disk. When that host is down, phpv reads the index from www.php.net and takes the same zip from the next source, a mirror included, still checked against the official SHA-256.
- **One switch, everywhere.** `phpv use 8.4` changes PHP for every open terminal, your IDE and Composer at once, through one stable path.
- **Painless updates.** `phpv update` installs the newest patch in the same folder, so no path in your IDE or scripts ever changes.
- **The Visual C++ runtime, handled.** phpv checks the runtime each build needs, and offers Microsoft's installer, signed and verified, when it is missing.

**`php.ini` and extensions**

- **Layers, not edits.** A global layer for every version and a layer per version for the exceptions, in plain TOML that keeps your comments.
- **Safe writes.** phpv checks that PHP starts with the new `php.ini` before it saves it, and never overwrites a `php.ini` you edited by hand unless you say so.
- **Extensions in one command.** `phpv ext enable gd intl`, `phpv ext disable xdebug --php 8.4`.

**Composer and diagnostics**

- **Composer, done right.** phpv installs and updates Composer, and runs it with the active PHP in cmd, PowerShell and Git Bash.
- **`phpv doctor`.** Finds a competing PHP or Composer in your `PATH`, a `PATH` entry that pins one version, a missing VC++ runtime, a hand-edited `php.ini`, a stale launcher, or a phpv folder that other accounts can change, and says what to do.

**Built to trust**

- **Verified downloads.** PHP builds, Composer and phpv itself are checked against SHA-256 checksums from their publisher.
- **Signed releases.** The `checksums.txt` of each release is signed with [Sigstore](https://www.sigstore.dev/), from the workflow that built it. See [Verify a release](#verify-a-release).
- **No telemetry.** phpv contacts downloads.php.net and www.php.net, getcomposer.org, packagist.org when you look for a global package or for its updates, Microsoft's download links, GitHub, and the [php-builder-windows](https://github.com/shivammathur/php-builder-windows) mirrors on GitHub and Cloudsmith when the official host fails, and only when a command needs them.
- **Your language.** Every message, in English and Spanish, chosen from your system.
- **Scriptable.** Every command that gives data takes `--json`, with stable error codes.

## Install

You need Windows 10 or 11, 64-bit.

With [Scoop](https://scoop.sh) (recommended):

```powershell
scoop install https://github.com/joalvm/phpv/releases/latest/download/phpv.json
phpv setup
```

Scoop remembers that link, so `scoop update phpv` brings each new release. `phpv setup` puts phpv, the active PHP and the commands of Composer's global packages first in your user `PATH`, and adds the `composer` command once Composer is installed. Running it again changes nothing that is already in place.

Or with the install script, in PowerShell:

```powershell
irm https://github.com/joalvm/phpv/releases/latest/download/install.ps1 | iex
```

Then open a new terminal and install a version:

```powershell
phpv install 8.5
```

The first version you install becomes the active one; for any other, phpv asks whether to use it from now on. If the Visual C++ runtime or Composer is missing, phpv offers to install them. The runtime installer asks for admin rights once. If the runtime is still missing, `phpv install` stops before PHP runs, and `phpv update` keeps the old patch of a version whose new build needs it.

## Usage

### A project

Run `phpv sync` in the folder of a project that has a `composer.json`:

```text
  SYNC  acme/shop-api

  PHP it asks for ........................................................ ^8.3
  Active PHP ..................................................... 8.5.13 MEETS
  Composer ............................................................. 2.11.4
  Extensions it asks for ........................................ 24, 3 missing

  1 Extensions   2 Settings
  ════════════
  / search                                                        65 extensions
      extension       in PHP 8.5    asked for by
    Asked for by the project
  › ■ gd              turns on      phpoffice/phpspreadsheet, +1
    ■ intl            turns on      composer.json
    ! redis           missing       composer.json
    ■ mbstring        active        laravel/framework, +6
    ● ctype           built in      laravel/framework, +3

  gd: phpoffice/phpspreadsheet and intervention/image ask for it.

  ─────────────────────────────────────────────────────────────────────────────
  space mark  ctrl+s save 2  v change PHP  ? help  q quit
```

It opens a window with what the project asks for, and phpv has already marked what is missing. Mark or unmark extensions, change settings in the other tab, and save it all at once with `ctrl+s`: it goes to the active PHP and to no other version. `v` shows every PHP version, installed or not, and says which ones meet the project; the one you choose is installed, if needed, and activated. When your PHP does not meet the project, that list opens by itself.

An extension that the settings of that PHP turn off stays off until you mark it.

```text
phpv sync                 open the window
phpv sync --yes           turn on what is missing, change a PHP that does not meet it, and ask nothing
phpv sync --check         say whether the project can run: exit code 1 when it cannot
```

In a script or a pipe, sync asks nothing: it turns on what is missing, and changes the PHP only with `--yes`. When your PHP does not meet the project and there is no `--yes`, it changes nothing and exits with code 1. It asks Composer which versions it sees, so it accepts what `composer install` accepts, and it says where a missing extension comes from: PECL, or nowhere, because Windows does not have it. When PHP cannot load the DLL of one, sync turns on the rest, prints what PHP says about it, and exits with code 1.

### Versions

```text
phpv install 8.4          install the latest 8.4 patch
phpv use 8.4              switch every terminal, the IDE and Composer to 8.4
phpv list                 installed versions, how many extensions each one loads, and which one is active
phpv list --remote        versions you can install, which ones have a new patch, and until when PHP supports them
phpv current              the active patch, like 8.4.16
phpv update               update every installed version, and Composer
phpv update 8.4           update only 8.4
phpv uninstall 8.4        remove a version that is not active
```

Versions are minor versions, like `8.4`. phpv always installs the latest patch of each one, and `update` replaces it in the same folder, so paths never change. When one version cannot be updated, `phpv update` goes on with the rest, and names it at the end.

`phpv list --remote` shows every published version, and says which ones get fixes, which get only security fixes, until which day, and which get none, from the [support dates](https://www.php.net/supported-versions.php) that php.net publishes. A download that takes a while shows its progress in the terminal.

### Extensions

```text
phpv ext list                      every extension of every version, as its PHP loads it
phpv ext list pdo                  only the ones whose name holds pdo
phpv ext enable gd intl            turn on, in every version
phpv ext disable xdebug --php 8.4  turn off, only in 8.4
```

A version layer keeps only what differs from the global layer: when the global layer turns xdebug on, `phpv ext enable xdebug --php 8.4` lets 8.4 follow it again. An extension that a PHP builds in, like `json`, is always on.

### Settings

```text
phpv ini get memory_limit                       the value that PHP uses, and who set it
phpv ini set memory_limit 512M                  in every version
phpv ini set max_execution_time 120 --php 8.5   only in 8.5
phpv ini unset max_execution_time --php 8.5     let 8.5 follow the other versions again
phpv ini list                                   every setting, with the value each PHP uses
phpv ini list memory                            the settings whose name holds "memory"
phpv ini edit                                   open your settings in $EDITOR, or Notepad
phpv ini import                                 move hand edits of php.ini into your settings
phpv ini path                                   where your settings and php.ini are
```

In `phpv ini list`, a `■` marks what you set. Everything else is what PHP has by default.

### The full screen

Run `phpv` with nothing after it, in any folder:

```text
   PHPV                                                       active PHP 8.5.13

  1 Versions   2 Extensions   3 Settings   4 Composer   5 Diagnosis
  ══════════
      version    patch       support                          state
    ○ 8.6        8.6.0       full until 2028-12-31            can be installed
    ● 8.5        8.5.13      full until 2027-12-31            ACTIVE
  › ● 8.4        8.4.28      full until 2026-12-31            installed
    ○ 8.3        8.3.37      security only until 2027-12-31   can be installed
    ○ 8.2        8.2.36      security only until 2026-12-31   can be installed

  8.4: full support until 2026-12-31, and security fixes until 2028-12-31.

  ─────────────────────────────────────────────────────────────────────────────
  enter use  u update  x remove  ? help  q quit
```

`tab` goes to the next tab, the numbers go to one, and `?` shows every key. Lists move with the arrows and with the mouse wheel. To select text with the mouse, hold Shift.

Extensions and Settings list everything that each PHP has, with what it uses and what the PHP manual says of it. `→` and `←` choose whether a change is for every version or for one, and nothing is written until you press `ctrl+s`. If PHP would not start with your changes, phpv shows you why and writes nothing. If someone edited a `php.ini` by hand, it asks before it replaces the file, and leaves a copy.

### Composer

```text
phpv install composer     install Composer if you do not have it
phpv update               update Composer too, to the newest release of its line
phpv uninstall composer   remove Composer, with its global packages, and keep your credentials
```

The `composer` command that phpv installs always runs with phpv's active PHP, even when another `php.exe` comes first in your `PATH`. Its global packages live in the phpv folder: after `composer global require laravel/installer`, the `laravel` command runs with the active PHP in every terminal opened after `phpv setup`, as long as no other `php.exe` comes first in the `PATH`; when one does, `phpv doctor` says so.

The Composer tab of the full screen shows them with the versions that are out, and adds, updates and removes them.

Removing Composer keeps `auth.json` and `config.json`, with your credentials and settings, and Composer uses them again if you install it back.

If you come from phpv 0.2.0, run `phpv setup` once: it puts the commands of the global packages in your `PATH`.

### Doctor

```text
phpv doctor
```

Run it when something feels off. It tells you what is wrong and what to do. It only reads, so it is safe to run at any time, and it exits with code 1 when it finds a problem.

### Update phpv

```text
phpv self-update
```

It installs the newest version of phpv, checked against its SHA-256, and refreshes the `composer` command. If you installed phpv with Scoop, run `scoop update phpv` instead; `phpv self-update` tells you so.

What changed in each version is in its [release notes](https://github.com/joalvm/phpv/releases).

### Shell completion

`phpv completion` prints a script that completes the commands and flags of phpv. In PowerShell, add this line to your profile, which `notepad $PROFILE` opens:

```powershell
phpv completion powershell | Out-String | Invoke-Expression
```

`phpv completion --help` has the line for bash, zsh and fish.

## Verify a release

Scoop and `phpv self-update` check the SHA-256 of what they download. To check a file by hand, there are two ways.

**With cosign.** Each release publishes `checksums.txt`, with the SHA-256 of its files, and `checksums.txt.sigstore.json`, its keyless [cosign](https://docs.sigstore.dev/cosign/) signature. The signature proves that the release workflow of this repository wrote `checksums.txt`, for that tag. In the folder that holds both and the zip:

```powershell
cosign verify-blob checksums.txt --bundle checksums.txt.sigstore.json `
  --certificate-identity "https://github.com/joalvm/phpv/.github/workflows/release.yml@refs/tags/v0.1.0" `
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
(Get-FileHash phpv_0.1.0_windows_amd64.zip -Algorithm SHA256).Hash
```

The first command prints `Verified OK`; the hash must match the line of that zip in `checksums.txt`. Use the tag and file names of the release you downloaded.

**With the GitHub CLI.** Releases after v0.2.0 also carry a build attestation of each file, and list `install.ps1` in `checksums.txt`. One command checks a zip or the install script:

```powershell
gh attestation verify install.ps1 --repo joalvm/phpv
```

## How configuration works

phpv builds each version's `php.ini` from three layers. For each key, the strongest layer wins:

1. **Base:** the `php.ini-development` that comes with the PHP build.
2. **Global layer:** `%PHPV_HOME%\config\global.toml`, for every version.
3. **Version layer:** `%PHPV_HOME%\config\8.5.toml`, for one version.

```toml
[extensions]
gd = true
pdo_mysql = false

[settings]
memory_limit = "-1"
```

Commands change the global layer unless you add `--php <version>`. You can edit the layer files by hand too, and phpv keeps your comments. `phpv ini edit` opens your settings for you, or the ones of a version with `--php`, and checks them before it saves.

Edited `php.ini` directly? phpv notices and does not overwrite your changes. Run `phpv ini import` to move them into your settings, or add `--force` to a command to replace the file: phpv leaves a copy of it, and says where.

## Set up your IDE

Point your IDE to `current\php.exe` inside phpv's folder, as a full path like `C:\Users\you\AppData\Local\phpv\current\php.exe`. That path always leads to the active version, so it never changes with `use` or `update`.

- **VS Code:** `php.validate.executablePath`, and the PHP path setting of your PHP extension.
- **PhpStorm:** Settings › PHP › CLI Interpreter.

## Environment variables

| Variable | What it does |
|---|---|
| `PHPV_HOME` | Where phpv keeps everything. Default: `%LOCALAPPDATA%\phpv`. |
| `PHPV_LANG` | `en` or `es`. Default: your system's language. |
| `EDITOR` | The text editor of `phpv ini edit`, with its arguments. Default: Notepad. |
| `NO_COLOR` | Turns color off, as does `--no-color`. |
| `HTTPS_PROXY`, `NO_PROXY` | Proxy for downloads. |

Every command that gives data takes `--json`, for scripts: a command that reads prints its data, one that writes prints what changed, and an error prints a stable `code`. The ones without data, like `phpv ext` alone or `--help`, answer `--json` with an error, never with text.

## Where things live

```text
%PHPV_HOME%
├── bin\           composer.exe, and phpv.exe if you used the install script
├── versions\8.5\  PHP 8.5 and its generated php.ini
├── current        link to the active version
├── config\        your layers: global.toml, 8.5.toml, …
└── composer\      composer.phar, and Composer's global packages
```

## Troubleshooting

- **`phpv` or `php` is not recognized.** Open a new terminal after `phpv setup`. Terminals opened before it do not see the new `PATH`.
- **Another PHP wins.** Windows puts the system `PATH` before yours. Run `phpv doctor`: it names the folder to remove.
- **`php.exe` does not start, or `VCRUNTIME140.dll` is missing.** Install the Visual C++ runtime from <https://aka.ms/vc14/vc_redist.x64.exe>, or run `phpv install <version>` again so phpv offers it.
- **A version lacks `php.exe`.** It happens when something interrupts an update or deletes files. `phpv list` shows it with PROBLEM, and `phpv install <version>` repairs it: it keeps the DLLs you added, and a copy of your `php.ini` if you edited it.
- **An extension is `missing`.** That PHP build does not include it. Extensions like xdebug come from PECL, which phpv will support soon.
- **SmartScreen warns about phpv.exe.** phpv is not code-signed yet. Installing with Scoop avoids the warning.

## Uninstall

```powershell
scoop uninstall phpv      # if you installed with Scoop
```

Then delete phpv's folder (`%LOCALAPPDATA%\phpv` by default), remove its `bin`, `current` and `composer\vendor\bin` folders from your user `PATH`, and delete the `PHPV_HOME` user variable that `phpv setup` saved.

## Roadmap

- PECL extensions: `phpv ext install xdebug`.
- A PHP version per project, with a `.php-version` file.
- Linux and macOS.
- Composer 2.2 LTS for old PHP versions.

## Sponsor phpv

phpv is free and stays free. One developer builds and maintains it in their spare time. If phpv saves you or your team time, [sponsoring it on GitHub](https://github.com/sponsors/joalvm) keeps it moving. Sponsorship pays for:

- **A code-signing certificate for `phpv.exe`.** Windows SmartScreen and antivirus engines are wary of unsigned programs, and a signed release earns their trust.
- **Every new PHP release, tested on the day it ships**, on x64 and arm64.
- **Time for the roadmap above**, starting with PECL extensions.

A one-time sponsorship helps as much as a monthly one, and a company can sponsor from its GitHub organization, with its logo in this README. Can't sponsor? A star, a bug report or a word to a colleague helps too.

## Contributing

Issues and pull requests are welcome. Your first pull request asks you to sign the [CLA](CLA.md), once: you keep the copyright of your work, and the project can change its license later. Everyone who takes part follows the [Code of Conduct](CODE_OF_CONDUCT.md). [CONTRIBUTING.md](CONTRIBUTING.md) says what a contribution needs, and contributors and coding agents start at [AGENTS.md](AGENTS.md).

## License

[Apache-2.0](LICENSE). Copyright 2026 Alejandro Vilchez. See [NOTICE](NOTICE).

The name "phpv" is not covered by the license: see [TRADEMARKS.md](TRADEMARKS.md).
