# Composer's global packages on Windows: sourced findings

Verified on 2026-12-19, against Composer 2.11.4, the latest stable release, published on 2026-12-09 ([release](https://github.com/composer/composer/releases/tag/2.11.4)). "Code" means a file of that tag under [`src/Composer/`](https://github.com/composer/composer/tree/2.11.4/src/Composer). Observed behavior gives the test that showed it, run that day on Windows 11 in a temporary folder. **Inferred** marks what no source states.

Four findings matter most:

- **A global package is a project in `COMPOSER_HOME`.** `composer global require` writes `COMPOSER_HOME\composer.json`, its lock and its `vendor` folder, and puts the commands of each package in `COMPOSER_HOME\vendor\bin` (section 1).
- **Those commands call `php` from the `PATH`.** With phpv, that is `current\php.exe`, so every global command follows `phpv use` (section 3).
- **A `PATH` entry that exists before its folder works.** A terminal that had the entry when it started finds a command that lands in the folder later, without a restart (section 2).
- **One lock serves every version of PHP.** A package resolved under PHP 8.5 can stop under 8.4, and `composer global update` under 8.4 is the way out (section 3).

## 1. What `composer global` writes

- **The global project.** `composer global <command>` runs the command "as if" in `COMPOSER_HOME`: its `composer.json`, `composer.lock` and `vendor\` ([cli docs, global](https://getcomposer.org/doc/03-cli.md#global)). Code: `Command/GlobalCommand.php` reads `home` from the configuration, creates the folder when it is missing, changes to it and clears the `COMPOSER` variable. `require` adds to its `composer.json`, `remove` takes a package and its commands out, `update` resolves the whole global project again, and `show` lists it.
- **Where `COMPOSER_HOME` is.** Code: `Factory::getHomeDir` takes the `COMPOSER_HOME` variable when it is set, and on Windows `%APPDATA%\Composer` otherwise ([cli docs, COMPOSER_HOME](https://getcomposer.org/doc/03-cli.md#composer-home)). With neither, it throws. It never falls back to `%LOCALAPPDATA%`.
- **The cache.** Code: `Factory::getCacheDir` takes `COMPOSER_CACHE_DIR`; otherwise, when `COMPOSER_HOME` is set, `%COMPOSER_HOME%\cache`; otherwise, on Windows, `%LOCALAPPDATA%\Composer`.
- **The commands of a package.** Code: `Config.php` sets `bin-dir` to `{$vendor-dir}/bin` by default, so `COMPOSER_HOME\vendor\bin`. A `COMPOSER_BIN_DIR` variable wins over the configuration, in every project too. The docs advise `composer global config bin-dir --absolute` over guessing the path ([vendor binaries](https://getcomposer.org/doc/articles/vendor-binaries.md)).
- **The files of a command on Windows.** Code: `Installer/BinaryInstaller::installBinaries`, where `bin-compat` `auto` means `full` on Windows. For a command `X` it writes:
  - `X`, a proxy without extension. For a PHP command it is a PHP script that includes the real one by a relative path.
  - `X.bat`, five lines: `@ECHO OFF`, `setlocal DISABLEDELAYEDEXPANSION`, `SET "BIN_TARGET=%~dp0/X"`, `SET "COMPOSER_RUNTIME_BIN_DIR=%~dp0"`, `php "%BIN_TARGET%" %*`.
  - A command that is already a `.bat` gets only its `.bat`, and an `.exe` gets `X.exe` and `X.exe.bat`. An `X.bat` that exists stays, with a warning. Windows gets no symbolic links.
- **Removing a package.** Code: `removeBinaries` deletes `X` and `X.bat`, and removes `bin-dir` when it is left empty. The folder can disappear.
- **Authentication and settings.** `auth.json` and `config.json` of the global configuration live in `COMPOSER_HOME` ([private packages](https://getcomposer.org/doc/articles/authentication-for-private-packages.md), [cli docs, config](https://getcomposer.org/doc/03-cli.md#config)).
- **Self-update.** Code: `Command/SelfUpdateCommand.php` rewrites the running phar, `%PHPV_HOME%\composer\composer.phar` under phpv, and keeps its backup `<version>-old.phar` and its keys `keys.*.pub` in the data folder, which is `COMPOSER_HOME`.

## 2. How the commands reach the `PATH`

- **Composer never changes the persistent `PATH`.** A search of the 2.11.4 sources finds no registry write and no `setx`. Code: `EventDispatcher::ensureBinDirIsInPath` changes only the `PATH` of its own process, for scripts. The help of `global` asks the user to add `COMPOSER_HOME/vendor/bin` to the `PATH`.
- **Composer-Setup adds it, for the user that installs.** [`composer/windows-setup`](https://github.com/composer/windows-setup), `src/composer.iss`: `PathAdd(HKCU, GetVendorBinDir(), ...)`, with the fixed path `{userappdata}\Composer\vendor\bin`, which ignores `COMPOSER_HOME`. It writes the expanded path at the end, as `REG_EXPAND_SZ`, broadcasts `WM_SETTINGCHANGE` for `Environment`, and does not check that the folder exists.
- **An open terminal keeps its `PATH`.** Composer's docs say that "the PATH only gets loaded when the terminal starts" ([introduction](https://getcomposer.org/doc/00-intro.md)). A child process inherits the environment of its parent, and a registry change reaches new shells through the `WM_SETTINGCHANGE` broadcast ([environment variables](https://learn.microsoft.com/en-us/windows/win32/procthread/environment-variables), [WM_SETTINGCHANGE](https://learn.microsoft.com/en-us/windows/win32/winmsg/wm-settingchange)).
- **An entry whose folder comes later works.** Observed: a process started with a `PATH` that holds a folder that does not exist; the folder and an `X.bat` in it were created afterwards; cmd.exe, PowerShell 7 and Windows PowerShell 5.1 ran `X`, and Git Bash's `type` found it. Windows tries the extensions of `PATHEXT` in each folder of the `PATH`, `.exe` before `.bat` ([path](https://learn.microsoft.com/en-us/windows-server/administration/windows-commands/path)). **Inferred:** the search happens when a command runs, not when the shell starts.

## 3. Which PHP a global command runs

- **The `php` of the `PATH`.** The `.bat` calls `php` with no path; `%~dp0` only places the proxy. Code: `PHP_BINARY` does not appear in what the proxy runs. Under phpv, `current\php.exe` comes first, so a switch of the junction changes the PHP of every global command at once.
- **One lock for all versions.** The global project has one `composer.json`, one `composer.lock` and one `vendor`. Composer resolves `php` and `ext-*` for the PHP that runs it ([platform packages](https://getcomposer.org/doc/articles/composer-platform-dependencies.md)): the active one at the last `global require` or `global update`.
- **The platform check.** Code: `Autoload/AutoloadGenerator.php::getPlatformCheck` writes one `vendor\composer\platform_check.php`, whose floor is the highest minimum of `php` among every non-dev package. Its default, `php-only`, checks the version alone ([config, platform-check](https://getcomposer.org/doc/06-config.md#platform-check)). When it fails, the command prints "Composer detected issues in your platform" and ends with exit code 104 ([runtime](https://getcomposer.org/doc/07-runtime.md)).
- **After a switch to an older PHP.** A global package that needs PHP 8.5, installed under 8.5, raises the floor of the whole global project, so its commands stop under 8.4. Code: `Installer.php` refuses `composer global install` with a lock that does not fit: "Your lock file does not contain a compatible set of packages. Please run composer update." `composer global update` under the new PHP resolves again. **Inferred:** it moves to older versions that fit, or fails when none does; a self-contained phar may not check its floor.
- **In the ecosystem.** Laravel documents `composer global require laravel/installer` ([installation](https://laravel.com/docs/12.x/installation)). PHPStan and PHP CS Fixer document an install per project ([PHPStan](https://phpstan.org/user-guide/getting-started), [PHP CS Fixer](https://github.com/PHP-CS-Fixer/PHP-CS-Fixer)).

## 4. Where phpv keeps the global project

| | (a) Composer's default | (b) `%PHPV_HOME%\composer` | (c) One per version |
|---|---|---|---|
| **What phpv sets** | A `PATH` entry for `%APPDATA%\Composer\vendor\bin`, or for the `COMPOSER_HOME` of the user | `COMPOSER_HOME` in the environment of the Composer it starts, and a `PATH` entry for `%PHPV_HOME%\composer\vendor\bin` | `COMPOSER_HOME` by active version, and a second junction for the `PATH`, which `phpv use` moves apart from `current` |
| **A switch of PHP** | One floor for every version | One floor for every version | No shared floor, but a command disappears with its version |
| **Removing Composer** | `%APPDATA%\Composer` may be Composer-Setup's: phpv cannot remove it | phpv removes its own folder whole | Each version's folder, as `config\` is kept outside `versions\` |
| **Composer-Setup's data** | Shared: its packages, `auth.json` and `config.json` | Untouched, and not seen: a token is set again | Untouched, and not seen |

- **Why (b).** One fixed folder that phpv owns: nothing outside `PHPV_HOME`, a clean removal, and no change to a Composer-Setup installation. The `.bat` files need no variable: they use relative paths and the `php` of the `PATH`.
- **What (b) moves.** With `COMPOSER_HOME` set, the cache goes to `%PHPV_HOME%\composer\cache`, and `auth.json`, `config.json`, the keys and the self-update backups live beside `composer.phar`. **Inferred:** a program that runs `php composer.phar` without the launcher, like an IDE, uses Composer's default home.
- **Kept out.** `COMPOSER_BIN_DIR`, which would move the commands of every project. A `COMPOSER_HOME` in the registry, which would change every Composer of the user.

## 5. Alternatives looked at

- **[cgr](https://github.com/consolidation/cgr)** gives each global tool a project of its own under `COMPOSER_HOME`, so each has its own floor. Its README does not mention Windows; its latest release is 2.0.5, of 2018-10-03.
- **[composer-bin-plugin](https://github.com/bamarni/composer-bin-plugin)** keeps tools in namespaces inside one project, installed with `require --dev`. It is not global.
- **[PHIVE](https://github.com/phar-io/phive)** installs signed phars per project. Its README declares no Windows support; release 0.16.0, of 2025-04-10. It does not serve `composer global`.
