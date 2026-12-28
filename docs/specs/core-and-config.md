# phpv: core and php.ini configuration

This document answers one question: what does the first release of phpv build, and why?

phpv installs PHP versions on Windows, switches the active one, and manages each version's `php.ini` and Composer. This spec covers sub-project 1 of 5. The other four have their own specs later (see [Out of scope](#out-of-scope)).

Status: design approved on 2026-12-09. It is built in the parts of [the plans index](../plans/README.md).

## Problem

An earlier version of phpv is a PowerShell script. It installs and switches PHP versions well, but it leaves `php.ini` to the user:

- Each installed version has its own `php.ini`, edited by hand. Versions drift apart. A setting added to one version never reaches the others.
- Nothing shows which extensions exist, which are on, or in which version.
- Composer fails with errors like `ext-gd * -> it is missing from your system`, and the user must find the right `php.ini` and the right line.
- Composer calls `php` from the `PATH`. Another `php.exe` earlier in the `PATH` wins, and Composer runs with the wrong version.

## Goals

- Do everything the PowerShell phpv does: install, update, switch, list and uninstall versions, and set up the `PATH`.
- Manage `php.ini` in layers: one global layer for every version, and one layer per version.
- Do everything with commands, and with one terminal screen that also shows the extensions and settings of every version side by side.
- Run Composer always with the right PHP, and keep Composer up to date.
- Leave a project ready to run: the PHP and the extensions its `composer.json` and `composer.lock` ask for.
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

All decisions were taken on 2026-12-09, unless one says otherwise.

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

### D5. One full screen manages PHP, in any folder

Decided on 2026-12-17, in place of the decision of 2026-12-15. `phpv` alone opens a screen with five tabs: the versions, the extensions, the settings, Composer and the diagnosis. The tab Composer was added on 2026-12-19. It shows the same in any folder: it never reads the project of the folder, and it always opens on the versions. Every action of the screen is also a command. See [The full screen](terminal.md#the-full-screen).

- **Why:** the owner manages the whole of PHP from any terminal. A screen that changed with the folder tied that work to a project. A project has one door, `phpv sync` ([D17](#d17-phpv-sync-is-the-only-command-that-reads-a-project)).
- **Why the commands stay:** scripts, CI and the users who prefer them. Both call the same use cases, so neither can do what the other cannot.
- **Discarded:** the decision of 2026-12-15: a Project tab, the name of the project in the header, and `phpv config`, a second door to the same screen that opened on Extensions.
- **Discarded:** the first decision, one screen for `php.ini` alone, with versions and Composer only in commands. It saved the progress of a download inside the screen, its costliest part, at the price of a screen that does a third of phpv.
- **Discarded:** a screen in place of the commands. Nothing could then run phpv without a person.
- **Review when:** a tab repeats another, or users ask for a screen that manages several projects.

### D6. phpv manages Composer and starts it with a native launcher

phpv installs its own `composer.phar` and starts it through `composer.exe`, a copy of the phpv binary. See [Composer](#composer).

- **Discarded:** using the Composer the user already has. That Composer calls `php` from the `PATH`, which is the bug this decision fixes.
- **Discarded:** a `composer.bat` launcher. Ctrl+C asks "Terminate batch job (Y/N)?", and arguments with `^`, `%` or `!` break.
- **How it arrives and stays current:** `phpv install` offers it with a version of PHP, `phpv install composer` installs it later, and `phpv update` brings it to its latest version. Decided on 2026-12-17: `phpv composer install` and `phpv composer update` leave, because each one repeated one of those.
- **How it leaves:** decided on 2026-12-19. `phpv uninstall composer` removes Composer, its launcher and its global packages ([phpv uninstall composer](#phpv-uninstall-composer)).
- **Its global packages:** decided on 2026-12-19. They live in `%PHPV_HOME%\composer`: the launcher sets `COMPOSER_HOME` there, and `phpv setup` puts its `vendor\bin` in the user `PATH`, so the command of a global package, like `laravel`, runs with the active PHP in any terminal. The tab Composer of the full screen lists, adds, updates and removes them. See [Global packages](#global-packages), and [the research](../research/composer-global-packages.md).
- **Why there:** one folder that phpv owns and removes whole, and a Composer-Setup installation left as it is. The command of a global package calls the `php` of the `PATH`, so it follows `phpv use` as `php` does.
- **Discarded for them:** Composer's own home, `%APPDATA%\Composer`, which may be Composer-Setup's, so phpv could not remove it. One home per version, whose commands would vanish at each `phpv use` and need a second junction. `COMPOSER_BIN_DIR`, which moves the commands of every project too.
- **Precisión del 2026-12-24:** cómo cambia la pestaña Composer los paquetes globales.
  - `u` lleva un paquete a la versión que anuncia su fila. Si cabe en lo que pide el `composer.json` global, corre `composer global update <paquete> --with-dependencies`. Si no cabe, como un salto de la 1 a la 2, pregunta antes y corre `composer global require <paquete> --with-dependencies`, que cambia lo que pide. `a` agrega con esa misma orden.
  - Un cambio de Composer no se corta a la mitad: salir de la pantalla espera a que termine. Matarlo deja `vendor` incompleto y `composer.json` ya cambiado.
  - Toda descarga de phpv se identifica como `phpv/<versión> (+https://github.com/joalvm/phpv)`, porque packagist.org pide saber a quién contactar. No lleva nada del usuario ni de su máquina.
  - **Por qué las dependencias:** sin ellas, un paquete se queda en su versión cuando la nueva pide otra más nueva.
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
- **Review when:** someone offers a third language. [D14](#d14-texts-live-in-translation-files-one-folder-per-language) makes adding it a folder of files and one line in a list.

### D9. One global active version, through a junction

`%PHPV_HOME%\current` is a junction to the active version, and the `PATH` holds `current`. The PowerShell phpv made this choice, and phpv keeps it.

- **Why:** the IDE needs a real `php.exe` and must see a switch without restarting.
- **Review when:** sub-project 3 adds per-project versions, which need launchers or a shell hook ([Q2](#open-questions)).

### D10. Scoop and an install script first, WinGet next

Each release carries a Scoop manifest and an install script among its assets, and WinGet follows the first release. See [Distribution](#distribution), and the sourced research in [`docs/research/scoop-distribution.md`](../research/scoop-distribution.md).

- **Why a manifest in the release:** Scoop installs from the URL of a manifest, keeps that URL, and reads it again on every `scoop update`, so the manifest of the latest release keeps a user current with no bucket repository and no token. A bucket repository of phpv's own was discarded: one more repository and one more credential, for one manifest. A `bucket` folder in this repository was discarded too: the ruleset on `main` refuses the push of a release.
- **Why no official bucket yet:** Main asks for at least 500 stars and/or 150 forks, and Extras for 100 stars and/or 50 forks. Review when phpv gets there: an official bucket then replaces the manifest URL.
- **WinGet:** the portable zip package `joalvm.phpv`, submitted by hand to `microsoft/winget-pkgs` after the first release; a later release automates the submission. From the first release on, `phpv self-update` leaves a phpv that WinGet installed to WinGet, which refuses to upgrade a file that changed.
- **Discarded:** MSI installers, which need signing work that the first release does not.
- **Review when:** Authenticode signing exists ([Q4](#open-questions)).

### D11. Feature-first packages

Each user-facing capability owns one package, with its use cases, its commands and the keys of its messages: `versions`, `phpini`, `composer`, `setup`, `doctor`, `selfupdate`. The texts of those keys live in translation files ([D14](#d14-texts-live-in-translation-files-one-folder-per-language)). Shared mechanics live in base packages below them, and imports only point down. See [Architecture](#architecture) and the `go-architecture` skill.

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

Decided on 2026-12-09. Every contributor signs the CLA in `CLA.md` once, through CLA Assistant, before their first pull request is merged. CLA Assistant, at cla-assistant.io, reads the agreement from the public gist `joalvm/f4ebb6b0f78764db493daff91bf0f3d9`, which holds the same text as `CLA.md`, and a contributor signs with their GitHub account. It leaves out the owner, `dependabot[bot]` and `github-actions[bot]`. Its check, `license/cla`, is not required by the ruleset of `main`, so an outage of CLA Assistant blocks no merge: the owner merges a pull request from another author only when that check is green. A change to `CLA.md` changes the gist in the same step, and CLA Assistant then asks every contributor to sign the new text. `TRADEMARKS.md` says what others may do with the name "phpv".

- **Why:** the CLA leaves contributors their copyright and gives the owner a license to use each contribution under any terms, so the project can change its license without asking every past contributor. Section 6 of Apache-2.0 says only that the license grants no rights to the name; `TRADEMARKS.md` says what a fork may and may not do with it.
- **Discarded:** the DCO. It certifies where the code comes from, but gives no right to relicense it.
- **Discarded:** copyright assignment. Contributors give up their own work, which keeps many of them away.
- **Review when:** the CLA keeps contributors away, or the project moves to a foundation with its own agreement.

### D14. Texts live in translation files, one folder per language

Decided on 2026-12-09. Every text a user reads lives in a TOML file under `internal/i18n/locales/<language>/`, one file per package with texts, like `locales/es/app.toml`, and the binary embeds the folder. Code holds only keys. A list in `internal/i18n` names the languages phpv speaks. See [Messages and languages](#messages-and-languages).

- **Why:** adding a language is copying `locales/en` to a new folder, translating it, and adding its code to the list. No package changes. A translator works in one folder of plain text with comments, and a test names every file and key still missing.
- **Discarded:** Go maps in each feature, `messages_en.go` and `messages_es.go`, the first form of the catalogs. Every new language needs a Go file in every package, and code that registers it.
- **Discarded:** a folder of translation files inside each feature, like `internal/versions/locales/es.toml`. It keeps each text beside its feature, but a new language needs one file in every feature folder, about nine.
- **Discarded:** a translation library, like go-i18n, or gettext files. They bring the plural rules of every language and their own formats, at the cost of a dependency and of rewriting every text. English and Spanish need two forms, which two keys give ([Messages and languages](#messages-and-languages)).
- **Review when:** a language needs more than two plural forms, or a translation platform needs another format.

### D15. Fallback sources for downloads, with official checksums

Decided on 2026-12-13. When `downloads.php.net` fails, phpv reads the release index from `www.php.net` and downloads a build from the next source of a fixed list; the VC++ installer comes from the next Microsoft link of its own list. A build from a source outside the PHP project is installed only with an official SHA-256. See [Download sources](#download-sources).

- **Why:** phpv had one host for builds and one link for the runtime, and an outage of either stopped every install. The PHP project has no second host: `windows.php.net` redirects to `downloads.php.net`, and both are pull zones of one origin ([research](../research/download-sources.md)). The only copy with storage of its own is `shivammathur/php-builder-windows`, a third party, so its files are trusted for their checksum, never for their host.
- **Discarded:** asking before a third-party source, or a setting that turns those sources on. The official checksum already decides whether a file is the official build; a question adds a step and no safety.
- **Discarded:** a direct `download.visualstudio.microsoft.com` link pinned in phpv for the runtime. It ages with every runtime, and Microsoft does not promise that it lasts. The Authenticode signature, not the host, decides whether an installer runs.
- **Review when:** the PHP project publishes builds on a second host, or `php-builder-windows` stops publishing.

### D16. The look of the Laravel and Composer consoles

Decided on 2026-12-15. Every command prints blocks with a badge, leader lines with dots, and what to do next; a choice among several things is made in a window, with the arrows. [terminal.md](terminal.md) holds the rules and what each command prints.

- **Why:** phpv's users know `artisan`, Laravel Prompts and Composer, and read them without effort. The first output of phpv was loose lines, with no difference between a fact, a step and a warning.
- **Why the report goes whole to stdout,** warnings included: a report that is split between two streams loses its order in a file. A script reads `--json`, which keeps stdout for one document.
- **Discarded:** a prompts library, like huh. Its lists have one text per row, and phpv needs a table, with rows that cannot change.
- **Discarded:** icons and emoji. Consolas, the font of the classic console, lacks them.
- **Review when:** users ask for another look, or for a terminal that the 16 colors do not serve.

### D17. `phpv sync` is the only command that reads a project

Decided on 2026-12-17, in place of the decision of 2026-12-15. `phpv sync` opens a window of its own for the project of the current folder: what it asks of PHP and Composer, a choice of any version of PHP, and the whole lists of extensions and settings of the active PHP, with the extensions the project asks for first. What it saves applies to the active PHP. `phpv sync --check` changes nothing, prints the report and exits 1 when the project lacks something. Every other command, and `phpv` alone, does the same in any folder. See [phpv sync](terminal.md#phpv-sync).

- **Why one door:** phpv manages PHP, and a project only asks things of it. Commands that changed with the folder hid that, and surprised whoever ran them inside a project.
- **Why any version can be chosen:** the choice is the user's. phpv marks the versions the project admits, points at the lowest one, and says that `composer install` refuses the others, but never blocks one.
- **Why it changes the global version:** there is one active version ([D9](#d9-one-global-active-version-through-a-junction)). phpv says so beside the choice, and never changes it without a user who chooses, or `--yes`.
- **Why what it saves applies to the active PHP:** phpv keeps no settings per project, and the active PHP is the one that runs the project.
- **Why `--check` exits 1:** CI needs a failing exit when the project lacks something. `--dry-run` exited 0 and printed a run that did not happen.
- **Discarded:** `phpv ext sync`, its old name, and `--php`, which read as choosing the PHP when it chose a layer.
- **Discarded:** a Project tab in the full screen ([D5](#d5-one-full-screen-manages-php-in-any-folder)).
- **Review when:** sub-project 3 adds a version per project. `phpv sync` then sets that one.

### D18. phpv shows what PHP loads, not its layers

Decided on 2026-12-17. The state of an extension in a version, and the value of a directive, come from that version's PHP. The states are active, off, built in, missing, does not load, and does not exist. The layers stay the way phpv writes `php.ini` ([D3](#d3-phpini-is-generated-from-toml-layers)): what phpv prints speaks of every version, of one version, and of PHP's own value, never of a layer, the base, or an inherited value.

- **Why:** a report built from the layers counted 8 active extensions where `php -m` gave 35 to 39, showed OPcache, built into PHP 8.5, as missing, and said that a directive of an extension that was off did not exist.
- **Why the layers leave the screen:** whoever wants gd thinks of versions, not of files.
- **Discarded:** the matrix of the layers, with `·` for a value that a layer inherits. Reading it meant learning the layers first.
- **Review when:** starting the PHP of every version makes a listing or the screen slow.

### D19. Every list is whole, and can be searched

Decided on 2026-12-17. A list of phpv, of versions, extensions, directives or Composer's global packages, on the full screen and in `phpv sync`, shows every item and marks the active or changed ones. It scrolls with the arrows and with the mouse wheel, and the lists of extensions, directives and global packages have a search bar always in sight. A key does one thing everywhere: space marks, enter edits or runs the action of its row, delete removes the user's value, ctrl+s saves, and ←→ change the scope.

- **Why:** the owner wants to look by eye or to filter, as each moment asks. A list cut to what phpv found relevant hid the rest behind a search by name.
- **Discarded:** lists of only the changed items or the project's, with the rest reachable by name.
- **Discarded:** `phpv list --remote --all`. The list of published versions is whole.
- **Discarded:** a key with one meaning in one tab and another in the next, like space that marked in one tab and cycled three states in another.
- **Review when:** users ask for a list cut to what changed.
- **Precisión del 2026-12-24.** Para leer la rueda, la pantalla lee el mouse. Mientras está abierta, seleccionar o pegar texto con el mouse pide Mayús, en Windows Terminal y en la consola de Windows. La lista de teclas de `?` lo dice.

### D20. Sections and descriptions from the PHP manual

Decided on 2026-12-17. phpv carries the section and a one-line description of every directive and every extension, in English and Spanish, taken from the PHP manual. The manual is under the Creative Commons Attribution 3.0 license, and `NOTICE` credits it.

- **Why:** a whole list of about 250 directives is usable only with sections, and with a line that says what each one does.
- **Discarded:** descriptions written by hand. They age with each release of PHP.
- **Review when:** the license or the sources of the manual change.
- **Precisión del 2026-12-24:**
  - **La línea de una directiva** es la primera frase de su entrada en el manual que dice qué hace, al pie de la letra: nadie la acorta ni la reescribe. Se salta la frase que solo dice desde qué versión existe, cuál es su valor por defecto o que mire otra directiva, y la que termina en dos puntos.
  - **La línea de una extensión** es el título de su libro en el manual. Cuando ese título es una sola palabra, es la primera frase de su introducción, con la misma regla.
  - **En la pantalla** ocupa hasta dos renglones y termina en `…` cuando no cabe.
  - **Las secciones** de las directivas del núcleo son las del manual, en su orden. Las demás son el título del libro de su extensión, por orden alfabético, y al final va «Otras directivas». El manual en inglés decide en qué sección y en qué orden va cada directiva, y cada idioma pone sus títulos y sus líneas.
  - **Una directiva sin entrada en el manual** va en la sección de otra con su mismo prefijo, como `mail.`; sin ninguna, el prefijo es el título; y sin prefijo va en «Otras directivas». No tiene línea. De las 297 directivas que conoce PHP 8.5 con todas sus DLL, 286 tienen línea en inglés y 285 en español.
  - **Los dibujos aprobados** llevan descripciones escritas a mano, que esta decisión descarta, así que se dibujan otra vez con el texto del manual.

### D21. Una versión está instalada cuando tiene su `php.exe`

Decidida el 2026-12-24. `versions\<minor>` es una versión **instalada** cuando dentro hay un `php.exe` que es un archivo, también a través de un enlace. Está **dañada** cuando la carpeta existe sin ese archivo, o cuando la carpeta falta y queda una `.prev-<minor>-*` que sí lo tiene, que es lo que deja una actualización cortada. Cuando Windows no deja mirar `php.exe`, la versión cuenta como instalada y su error sale al usarla.

- **Quien la pide lo sabe.** `phpv use`, `phpv current`, `--php`, `phpv sync` y el lanzador de Composer responden con el error `version_damaged` y salida 1: «A PHP 8.4 le falta php.exe.», con `phpv install 8.4` como arreglo.
- **No detiene a las demás.** Una orden que cambia los ajustes de todas las versiones sigue con las sanas y avisa, también en `--json`, de que la dañada los toma al repararse. `phpv list` y `phpv doctor` la muestran con el estado PROBLEMA y la orden que la repara.
- **Se repara con las órdenes que ya existen.** `phpv install <minor>` y `phpv update` ponen la última compilación publicada, y conservan las DLL que el usuario agregó a `ext` y las copias de `php.ini`. Un `php.ini` editado a mano o de solo lectura que quedó en la carpeta dañada no las detiene: pasa a ser una copia `php.ini.phpv-bak`, y phpv dice dónde quedó. `phpv uninstall` quita la versión.
- **Recuperar va antes de decidir.** Toda orden que escribe limpia los restos apenas tiene el bloqueo, y después lee qué versiones hay. Una `.prev-<minor>-*` con `php.exe` vuelve a su sitio cuando su carpeta falta o está vacía. phpv no la borra mientras la versión siga sin `php.exe`, porque puede ser la única copia buena. Cuando Windows no deja devolverla, la versión queda dañada y la orden sigue con las demás. Las órdenes que solo leen o simulan no mueven nada.
- **`phpv update` respeta un `php.ini` de solo lectura** de una versión instalada: se detiene con `file_read_only` antes de descargar, y `--force` no lo salta, como en las demás órdenes que escriben.
- **Por qué:** con una carpeta vacía llamada `8.4`, `phpv use 8.4` respondía LISTO y ninguna versión podía cambiar sus ajustes. Con una actualización cortada, `phpv ini set` no veía la versión que iba a recuperar un paso después, y la dejaba con el valor viejo.
- **Descartado:** borrar o reemplazar una carpeta dañada sin que nadie lo pida. Puede guardar DLL o copias del usuario.
- **Revisar cuando:** phpv guarde las versiones de otra forma.

### D22. Cada versión cuenta su resultado

Decidida el 2026-12-24. Una orden que escribe en varias versiones dice qué pasó en cada una, igual en texto, en `--json` y en la pantalla completa, aunque una falle.

- **El documento sale entero cuando algo se escribió.** `phpv ext enable|disable`, `phpv ini set|unset|edit|import`, `phpv sync` y `phpv setup` imprimen su documento `--json` aunque un `php.ini` no se haya podido reemplazar. Cada elemento de `versions` lleva `error`: `null`, o `code`, `message` y `hint` en la versión que falló, con `written: false`. La salida es 1. Un fallo anterior a la primera escritura sigue siendo el documento de error de [Common rules](#common-rules).
- **La pantalla enseña lo que enseña la orden:** las filas de cada versión, los avisos y el error, juntos.
- **Un `php.ini` atrasado se dice.** Está atrasado cuando phpv lo escribió y ya no pone las directivas y extensiones que dan los ajustes, o cuando falta. `phpv ext list`, `phpv ini get`, `phpv ini list`, `phpv sync` y `phpv doctor` lo dicen, y `phpv ini import` lo pone al día, también sin `--php`. Un cambio que solo toca el orden o los comentarios del bloque de phpv no lo atrasa. Un `php.ini` editado a mano es otro caso, que dice `phpv doctor`.
- **«No carga» significa una sola cosa:** el `php.ini` que PHP lee pide la extensión y PHP no la carga. Cuando los ajustes la piden y ese `php.ini` todavía no la tiene, la extensión está apagada y el `php.ini` está atrasado.
- **Una DLL que falta se dice siempre.** `phpv ext enable gd --php 8.3` es un error cuando PHP 8.3 no trae la DLL, aunque los ajustes ya la pidan. Sin `--php` es un aviso, que sale en texto y en `--json` aunque nada haya cambiado.
- **Por qué:** con un `php.ini` retenido por otro programa, el texto contaba el éxito de PHP 8.3 y el fallo de PHP 8.5, `--json` callaba el éxito, y después `phpv sync`, `phpv ext list` y `phpv doctor` daban tres explicaciones distintas.
- **Descartado:** guardar un registro de lo solicitado y lo aplicado. Los ajustes, el `php.ini` y PHP ya lo dicen al leerlos, y un registro se desactualiza en cuanto alguien toca un archivo.
- **Revisar cuando:** una orden escriba en algo más que `php.ini`.

### D23. `--json` nunca acaba en texto

Decidida el 2026-12-24. Una orden que da datos acepta `--json`. Las que no los dan responden con el documento de error, `code` `usage` y salida 2: `phpv` a solas, `phpv ext` y `phpv ini` a solas, `phpv help` y `--help` de cualquier orden, y `phpv completion <shell>`.

- **Por qué:** esas órdenes imprimían la ayuda o un script y salían con 0, y un programa que lee JSON fallaba lejos de la causa.
- **Descartado:** un documento con la ayuda. Nadie lo pide, y sería un contrato más que mantener.
- **Revisar cuando:** un editor o una herramienta necesite la lista de órdenes como datos.

### D24. Quitar Composer conserva las credenciales

Decidida el 2026-12-24; precisa [D6](#d6-phpv-manages-composer-and-starts-it-with-a-native-launcher). `phpv uninstall composer` quita Composer, su lanzador y los paquetes globales, y conserva `auth.json` y `config.json` de `phpv\composer`. Lo dice en el texto y en el campo `kept` de `--json`, y solo cuando alguno existe.

- **Los dos archivos no se mueven nunca:** se aparta todo lo demás. Cuando Windows retiene algo, lo apartado vuelve y Composer queda entero.
- **Composer está instalado cuando existe `composer.phar`.** Es la única definición, para todas las órdenes. `phpv uninstall composer` también quita lo que haya quedado sin él, y responde `composer_not_installed` cuando no queda nada que quitar.
- **Los comandos de los paquetes globales, como `laravel`, corren con el primer `php` del `PATH`.** Composer los crea así y phpv no los envuelve. `phpv doctor` dice, junto a otra `php.exe` que va antes, que también corre esos comandos, y los README ponen la condición. Cuando hay comandos y la terminal no los encuentra, como le pasa a quien actualiza desde v0.2.0, `phpv doctor` lo da como problema y nombra `phpv setup`.
- **Por qué:** `auth.json` guarda credenciales de servicios privados, que un paquete global no tiene. Se perdían sin aviso, también al reinstalar Composer para arreglarlo.
- **Descartado:** una opción que también las borre. Quien quiere quitarlas borra dos archivos que phpv nombra.
- **Descartado:** un lanzador de phpv por cada paquete global. Envolvería programas que phpv no controla.
- **Revisar cuando:** Composer guarde sus credenciales en otro sitio.

### D25. `phpv sync` le pregunta a Composer qué ve

Decidida el 2026-12-24. Lo que un proyecto pide se compara con lo que Composer ve en el PHP activo: `composer show --platform --format=json` da el nombre y la versión de cada extensión, biblioteca y API, sin red y en un cuarto de segundo. phpv compara con eso cada restricción, y no supone la versión de nada.

- **Se lee lo mismo que lee `composer install`:** `php`, `ext-*`, `lib-*` y los paquetes de Composer mismo, de `require`, de `require-dev`, de `composer.lock` y de `config.platform`, donde `false` quita un paquete de la plataforma. La plataforma simulada es la que guardó `composer.lock`, que es la que usa `composer install`. Sin ese archivo, es la de `composer.json` o, cuando no dice ninguna, la del `config.json` de Composer.
- **Una extensión activa fuera de su restricción no cumple,** y phpv no propone activarla ni apagarla, porque ningún ajuste lo arregla. La versión de una extensión apagada se sabe al activarla: `phpv sync` lo comprueba después de guardar.
- **`config.platform` se dice.** Cuando el proyecto le simula a Composer otra plataforma, phpv compara con la simulada lo que hará `composer install` y con el PHP activo lo que correrá después, y nombra la que falla.
- **«El proyecto tiene todo lo que pide.» sale solo cuando todo se comprobó y cumple.** Sin Composer, o cuando Composer no responde, phpv comprueba el PHP y las extensiones activas, y nombra lo que quedó sin comprobar.
- **Sin quien elija, un PHP que no cumple no se toca.** Cuando el PHP activo no sirve para el proyecto y nadie puede elegir otro, `phpv sync` no escribe nada y sale con 1.
- **phpv dice de dónde sale una extensión que falta.** `pcntl`, `posix`, `sysvmsg`, `sysvsem` no existen en Windows. Las que PECL publica con DLL para Windows se nombran con su dirección. De cualquier otra, phpv dice que no la conoce.
- **Por qué:** phpv decía que un proyecto tenía todo lo que pedía en 5 casos que `composer install` rechazaba, y proponía descargar `pcntl` de PECL. En un proyecto incompatible activaba extensiones en todas las versiones y salía con 0.
- **Descartado:** traducir a mano las versiones de las extensiones como lo hace Composer. `mysqlnd` es `0`, `dom` es `20031129`, y esas reglas cambian con Composer.
- **Descartado:** `composer check-platform-reqs`. No mira `config.platform`, y necesita `composer.lock` o las dependencias instaladas.
- **Revisar cuando:** Composer cambie ese documento.

### D26. La pantalla pregunta antes de pisar un `php.ini` editado a mano

Decidida el 2026-12-24. Al guardar en la pantalla completa o en la ventana de `phpv sync`, un `php.ini` editado a mano abre una pregunta de sí o no que nombra el archivo y dice que `phpv ini import` conserva esos cambios. Con sí, phpv guarda una copia y escribe. Con no, no se escribe nada y los cambios siguen marcados.

- **`--force` guarda la misma copia, en toda orden.** Antes de escribir encima de un `php.ini` editado a mano, phpv lo copia a su lado con los nombres de [Import](#import) y dice dónde quedó. `phpv update --force` deja la copia en la carpeta del parche nuevo.
- **Por qué:** `phpv config` desaparece ([D5](#d5-one-full-screen-manages-php-in-any-folder)), y con él `phpv config --force`, que era la única forma de guardar desde la pantalla en ese caso. Y `--force` borraba la única copia de una edición hecha a mano.
- **Descartado:** `phpv --force`. Decide antes de abrir la pantalla lo que solo se sabe al guardar.
- **Revisar cuando:** la pantalla aprenda a importar esos cambios.

## Architecture

phpv is one Go binary, organized feature-first ([D11](#d11-feature-first-packages)): each capability owns one package with its use cases, its commands and its messages. Shared mechanics live in base packages below the features. The `go-architecture` skill holds the rules: what goes where, which package may import which, and how files split.

```text
phpv/
├── cmd/phpv/main.go     builds the dependencies and runs app
├── internal/
│   ├── app/             root command, global flags; opens the screen when there are no arguments
│   ├── screen/          the full screen: its frame and its tabs; config/ holds Extensions and Settings, list/ the list of every tab, window/ what its two windows share, and syncwindow/ the one of phpv sync
│   ├── project/         feature: phpv sync, the PHP and the extensions of a project
│   ├── versions/        feature: install, update, use, uninstall, list, current
│   ├── phpini/          feature: layers, render, apply, import, ext and ini commands
│   ├── composer/        feature: composer.phar, the launcher, install and update, what a project asks for
│   ├── setup/           feature: user PATH, PHPV_HOME, launcher copy, migration
│   ├── doctor/          feature: phpv doctor
│   ├── selfupdate/      feature: phpv self-update
│   ├── home/            base: PHPV_HOME paths, lock, atomic writes, staging, set-aside folders
│   ├── phpbuild/        base: downloads.php.net index, the build of each patch; the Source interface
│   ├── download/        base: every HTTP download, with timeout, retries, proxy and SHA-256 check
│   ├── phpexec/         base: runs php.exe: php -m, ini_get_all(), startup check, the launcher's PHP
│   ├── platform/        base: junction, user PATH (registry), VC++ runtime, PE headers, UI language, editor
│   ├── console/         base: blocks, leader lines, tables, --json output, questions, errors with hints, exit codes
│   ├── i18n/            base: language choice, message lookup, the translation files in locales/
│   ├── installscript/   script: install.ps1, the install script of every release, and the tests that run it
│   └── conventions/     tests only: repository rules no linter covers
├── .golangci.yml
└── .goreleaser.yaml
```

- **One path for every client.** A feature's use cases never print and never import cobra or Bubble Tea. Its `commands.go` and the screen both call the same use cases.
- **`phpbuild.Source`** is an interface. In this spec only downloads.php.net for Windows implements it. Linux and macOS plug in there in sub-project 4 without changing any feature.
- **`platform`** keeps everything Windows-specific behind build tags. CI also compiles Linux and macOS so that the boundary does not rot.

### PHPV_HOME

`PHPV_HOME` defaults to `%LOCALAPPDATA%\phpv`, as in the PowerShell phpv, so an existing installation keeps its versions.

When phpv or the install script creates the `PHPV_HOME` folder, it gives it an access list of its own. That list grants full control to the user, SYSTEM and Administrators, and takes nothing from the parent. It is set as the folder is created. Otherwise a folder like `C:\phpv` would take from the drive root that Authenticated Users may change what it holds. Every other local user could then replace `php.exe`, `phpv.exe`, a layer or a `php.ini`. Each parent that phpv or the script creates on the way, like `C:\tools` for `C:\tools\phpv`, gets the same list: whoever can rename it can put a folder of their own in its place. A folder that already exists keeps its access list: `phpv doctor` reports it when other accounts can change what it holds ([Versions](#versions)).

```text
%PHPV_HOME%
├── bin/               composer.exe, and phpv.exe when installed by the script
├── versions/8.5/      the build of the latest 8.5 patch, with its generated php.ini
├── current            junction to versions/8.5
├── config/global.toml the global layer
├── config/8.5.toml    the 8.5 layer
├── composer/          composer.phar, and Composer's global packages and cache
└── .lock              taken while a command writes
```

`config/` sits outside `versions/`, so `update` and `uninstall` never touch the layers. Uninstalling a version keeps its layer file; installing it again uses it.

### Tools

| Tool | What it does here | Why it is simple | Part used |
|---|---|---|---|
| cobra, pflag | Commands, flags, help, shell completion. pflag's typed errors name a bad flag without reading English text. | The common Go CLI library. Writing completion for four shells by hand costs more. | Commands, flags, `completion`. |
| Bubble Tea, Bubbles, Lip Gloss (v2, `charm.land/...`) | The full screen, and the window of `phpv sync`. | One model, one update function, one view. Bubbles gives the table and text input. | Table, text input, spinner, styles. |
| go-toml v2 | Reads layer files and translation files. | Strict parser, no reflection tricks. | Decoding only. phpv edits layer files with its own line editor (see [Edits keep comments](#edits-keep-comments)). |
| go-cmp | Compares structs in tests. | One function, `cmp.Diff`, with readable diffs. | `cmp.Diff`. |
| golangci-lint | Format, lint, size limits, import direction (depguard). | One runner and one config file for every linter and formatter. | The linters and limits of the `go-code-style` and `go-architecture` skills. |
| govulncheck | Reports known vulnerabilities in the code paths phpv calls. | The Go team's own tool. | `./...` scan. |
| deadcode | Reports functions that nothing reachable from `main` or the tests calls. | The Go team's own tool; `unused` only sees unexported code inside one package. | `-test ./...`. |
| actionlint | Checks the GitHub Actions workflows: syntax, expressions, job references, runner names. | One binary; without it, a broken workflow only shows after a push. | The default checks, run on `.github/workflows`. |
| golang.org/x/sys/windows | Registry for the `PATH`, the user UI language, `DeviceIoControl` for junctions. | Official Go package. | `registry`, a few kernel32 calls. A junction is about 60 lines of own code, so phpv does not add a junction library. |
| GoReleaser | Builds, archives, checksums, the GitHub Release, the Scoop manifest. | One YAML file replaces a hand-written release script. | `builds`, `archives`, `checksum`, `signs`, `scoops`, `changelog`. |
| cosign | Signs `checksums.txt` without a stored key. | Keyless: GitHub Actions proves its identity through OIDC. | `sign-blob`. |
| teatest | Tests the terminal UI with golden files. | From the Bubble Tea authors. | Final output and model state. |

Translations are TOML files read with go-toml, not a translation library ([D14](#d14-texts-live-in-translation-files-one-folder-per-language)).

golangci-lint, govulncheck, deadcode and actionlint run as Go tools: `go.mod` lists them with `tool` directives, and `go tool <name>` runs them. Their versions live in `go.mod`, so Dependabot updates them with every other dependency, and no one installs them by hand.

Versions follow [D12](#d12-always-the-latest-go-and-dependencies): every plan reads the latest stable version of each module when it adds it. Checked on 2026-12-09: Go go1.27.5, released 2026-12-04 ([go.dev/VERSION](https://go.dev/VERSION?m=text)); Bubble Tea v2.3.0, module `charm.land/bubbletea/v2` ([pkg.go.dev](https://pkg.go.dev/charm.land/bubbletea/v2)); cobra v1.10.2; golangci-lint v2.16.0. The sources for each are in [docs/research/go-architecture-and-style.md](../research/go-architecture-and-style.md).

## Commands

The decisions of 2026-12-17, [D5](#d5-one-full-screen-manages-php-in-any-folder) and [D17](#d17-phpv-sync-is-the-only-command-that-reads-a-project) to [D20](#d20-sections-and-descriptions-from-the-php-manual), and the ones proposed on 2026-12-22, [D21](#d21-una-versión-está-instalada-cuando-tiene-su-phpexe) to [D26](#d26-la-pantalla-pregunta-antes-de-pisar-un-phpini-editado-a-mano), change this section part by part. Where a decision and this section differ, the decision wins until its part updates the text. The [index of plans](../plans/README.md) names what each part changes, and the approved drawings of what they print wait in [docs/plans/screens](../plans/screens) until their part builds them.

### The project

```text
phpv sync                       a window with what the project of the current folder asks for:
                                its PHP, its extensions and the settings of that PHP
phpv sync --yes                 take a PHP that meets it, turn its extensions on, and ask nothing
phpv sync --check               whether that project can run, without changing anything
```

[phpv sync](terminal.md#phpv-sync) has what it asks and prints, and [its section here](#phpv-sync) what it turns on.

### Versions

```text
phpv install <version>          install the latest patch of a minor version, like 8.5;
                                offer the VC++ runtime and Composer when missing
phpv update [version]           latest patch of one version, or of all of them; without a version, also Composer
phpv use <version>              switch the active version
phpv list [--remote]            installed versions, or published ones
phpv current                    the active patch, like 8.5.1
phpv uninstall <version>        remove a version that is not active
phpv setup                      put phpv, the active version and Composer's global commands in the user PATH
phpv doctor                     report problems; see below
phpv self-update                update phpv itself; see Distribution
```

Commands take a minor version, like `8.5`, never a patch.

`phpv doctor` runs the checks below, in this order. Each one has a result, `ok`, `problem` or `skipped`, and what it found; a problem also says how to fix it. [phpv doctor](terminal.md#phpv-doctor) has how it prints them.

- **Read only.** It changes nothing, takes no lock and downloads nothing. The launcher refresh that runs before other commands does not run before it, so a stale launcher shows in its report.
- **Exit code.** It exits 1 when a check finds a problem, after the whole report and with no error line, and 0 otherwise.
- **`--json`.** The report is the output, with `--json` too.
- **A check that cannot run** is a problem with the error's message, so one broken check never hides the others.

| Check | `id` | A problem when | The fix it names | Skipped when |
|---|---|---|---|---|
| PHP in the `PATH` | `php_in_path` | The first `php` program that the terminal's `PATH` finds, as `phpv setup` finds them, is not `%PHPV_HOME%\current\php.exe`, or there is none. The `php.exe` of an installed version, found in its own folder below `%PHPV_HOME%\versions` and not through `current`, is a problem too: that entry pins one version, whatever `phpv use` chooses. | For another PHP: remove its folder from the `PATH`, or uninstall it; the system `PATH` needs an administrator. For none: open a new terminal when the user `PATH` already holds `current`, and run `phpv setup` otherwise. For an entry of phpv that Windows did not expand: write it in full in the user `PATH`, then open a new terminal. For a pinned version: remove its folder from the `PATH`, run `phpv setup`, then open a new terminal. | No version is active. |
| Composer in the `PATH` | `composer_in_path` | The first `composer` program is not `%PHPV_HOME%\bin\composer.exe`, or `composer\vendor\bin` holds a command and the terminal's `PATH` does not have that folder ([D24](#d24-quitar-composer-conserva-las-credenciales)). | As for PHP. Composer-Setup puts its `composer.bat` in the system `PATH`, and its uninstaller removes it. | `bin\composer.exe` does not exist. |
| The launcher | `launcher` | `bin\composer.exe` does not exist, or `bin\.launcher-version` differs from phpv's version. | Run `phpv setup`, with Composer closed. | phpv's version is not a release ([The launcher](#the-launcher)), or Composer is not installed ([phpv uninstall composer](#phpv-uninstall-composer)). |
| The versions of PHP | `versions` | A version is [damaged](#installed-versions). | `phpv install <minor>`, one step per damaged version. | There is no version, installed or damaged. |
| VC++ runtime | `vc_runtime` | An installed version needs a newer runtime than the installed one, or none is installed. | Install the runtime from Microsoft's link. | No version is installed. |
| The `php.ini` that PHP reads | `php_ini_read` | The active version, started as a shell starts it, loads another file than that version's `php.ini`, loads none, or parses additional `.ini` files; or the active version is damaged. | A damaged version: `phpv install <minor>`. Another file: when it is a `php-cli.ini`, which PHP reads in place of any `php.ini` ([The configuration file](https://www.php.net/manual/en/configuration.file.php)), delete or rename that file; otherwise unset `PHPRC` when it is set; otherwise, the `IniFilePath` value below `HKEY_LOCAL_MACHINE\SOFTWARE\PHP` names it. No file: `phpv ini import`, which writes it. Additional files: unset `PHP_INI_SCAN_DIR`. | No version is active. |
| Your settings in `php.ini` | `php_ini_current` | The `php.ini` of an installed version is [behind](#writing-safely). It starts no PHP. | `phpv ini import`. | No version is installed. |
| Edited `php.ini` | `php_ini_edited` | The `php.ini` of an installed version was edited by hand. | `phpv ini import` keeps the edits in your settings; `--force` on the next change replaces the file and leaves a copy of it. | No version is installed. |
| The phpv folder | `home_access` | The access list of the `PHPV_HOME` folder lets an account other than the user, SYSTEM and Administrators change what the folder holds. | Run the two `icacls` commands of the report, which leave the folder as phpv creates it ([PHPV_HOME](#phpv_home)). | The folder does not exist. |

Both `PATH` checks read the terminal's `PATH` as a shell does: each entry as it is written, so an entry that still holds `%VAR%` text finds nothing. When phpv's `current` or `bin` is in the `PATH` only through such an entry, the check names that entry. A path that reaches phpv's own `php.exe` or `composer.exe` under another spelling, like an 8.3 short name, counts as phpv's, and `current` under another spelling is still `current`. An `ok` names the program by the path that the `PATH` finds it at.

`PHPRC` and `PHP_INI_SCAN_DIR` reach every PHP that a terminal runs, `composer` included, and phpv leaves them in place when it runs PHP as a shell does. So phpv does not remove them: `php_ini_read` names them when they change what PHP reads.

**The start of PHP.** `php_ini_read` starts the active version once. phpv starts it as a shell does, with no `-n` and no `-c` and the environment unchanged, and with the four `-d` flags of [Writing safely](#writing-safely), step 4, which make PHP print its startup lines, and an empty `disable_functions`, since a hardened `php.ini` may take away the functions that the report calls. None changes a file that PHP reads or a module that it loads. That start reports the `php.ini` that PHP loaded, the `.ini` files that it parsed besides it, and the folders that it scans for them.

**An extension that does not load.** A startup line `Unable to load dynamic library '<library>'` or `Failed loading Zend extension '<library>'` names an extension when `<library>` is its name or the name of its DLL, `php_<name>.dll` with or without the `.dll`, whatever the case. An `extension=` line names one the same way; `<name>.dll` names none, because PHP looks for that file and for `php_<name>.dll.dll`. A build has the DLL of an extension when `phpv sync` would find it: a `php_<name>.dll` that exports what PHP looks for ([Rendering php.ini](#rendering-phpini)).

**The phpv folder.** `home_access` reads the access list of the `PHPV_HOME` folder itself, not of what it holds nor of the folders above it. An account counts when an allow entry of that list grants it a right that changes the folder or what it holds: `FILE_ADD_FILE`, `FILE_ADD_SUBDIRECTORY`, `FILE_DELETE_CHILD`, `DELETE`, `WRITE_DAC`, `WRITE_OWNER`, `GENERIC_WRITE` or `GENERIC_ALL` ([File access rights constants](https://learn.microsoft.com/en-us/windows/win32/fileio/file-access-rights-constants)). An inherited entry counts, and so does one that applies only to what the folder holds. Five accounts never count: the user, SYSTEM (`S-1-5-18`), Administrators (`S-1-5-32-544`), TrustedInstaller (`S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464`) and `CREATOR OWNER` (`S-1-3-0`), which stands for whoever creates a file there. A folder with no access list lets every account in: it is a problem, reported as Everyone (`S-1-1-0`). The report names each account as Windows names it, with its SID, like `Everyone (S-1-1-0)`, or by its SID alone when Windows has no name for it. Its fix is these two commands, one after the other:

```text
icacls "<folder>" /reset
icacls "<folder>" /inheritance:r /grant:r "*<SID of the user>:(OI)(CI)F" "*S-1-5-18:(OI)(CI)F" "*S-1-5-32-544:(OI)(CI)F"
```

The first drops every entry of the folder's own list, and the second drops what it inherits and lets in those three accounts alone. One command cannot do both: `/remove:g` fails for a SID that no account of the machine has, with exit code 1332, and then changes nothing at all, and `/reset` takes no other switch. The report puts a word, and no period or comma, right after each command, so it can be copied whole. On 2026-12-15, on Windows 11 build 26300, the two commands left a folder that Everyone and an account without a name could change, through its own entries or through its parent, with full control for those three accounts alone, protected from its parent, and what it held inherited the same. phpv itself never changes the access list of a folder that exists ([PHPV_HOME](#phpv_home)).

### Extensions

```text
phpv ext list [text]            every extension, with its state in each installed version;
                                with text, the ones whose name holds it
phpv ext enable <ext...>        turn on
phpv ext disable <ext...>       turn off (gd = false)
```

**The state of an extension.** `phpv ext list` reads it from each installed version's PHP ([D18](#d18-phpv-shows-what-php-loads-not-its-layers)): it runs that PHP with `-n -m`, for what its build holds, and with `-c` and the version's `php.ini` and `-m`, for what it loads, both as [Writing safely](#writing-safely) runs PHP, without `PHPRC` or `PHP_INI_SCAN_DIR`. A version without its `php.ini` loads what its build holds, and its PHP runs once. A name of `php -m` is read as the name of its DLL: in lowercase, with `Zend OPcache` as `opcache`. An extension has the first of these states that holds:

| State | `--json` | In Spanish | Tone | When |
|---|---|---|---|---|
| Built in | `built_in` | `integrada` | Normal | `php -n -m` lists it. |
| Active | `active` | `activa` | Good | `php -m` with its `php.ini` lists it. |
| Does not load | `not_loaded` | `no carga` | Bad | The layers turn it on and the build has its DLL. |
| Off | `off` | `apagada` | Faint | The build has its DLL. |
| Missing | `missing` | `falta` | Warning | The layers turn it on. |
| Does not exist | `absent` | `no existe` | Faint | None of the above. |

- **The layers turn it on** when the version layer says `true`, or says nothing and the global layer says `true`. The build has its DLL when it holds a `php_<name>.dll` that exports what PHP looks for ([Rendering php.ini](#rendering-phpini)).
- **The rows** are every name that some version builds in, loads or has the DLL of, or that the global layer or a version layer turns on, sorted by name.
- **How many a version loads** is how many of its extensions are built in or active. `phpv ext list` says it for each version in its title, newest first, and `phpv list` beside each version.
- **A text** keeps the rows whose name holds it, in any case. The title then says how many rows hold it, of how many, and the text. A text that no name holds prints the title and no table.
- **An extension that does not load** in some version gets a `WARNING` that names those versions and says that a DLL is missing, which is the usual cause: a library that its DLL needs. Its `→` turns it off with `phpv ext disable`.
- **`--json`** prints `versions`, the installed versions sorted as numbers; `loaded`, how many each one loads; and `extensions`, each with its `name`; its `states`, a state per version; its `set_by`, per version: `version` when the version layer says whether that PHP turns it on, `global` when the global layer says it and the version layer does not, and `base` otherwise; and its `global`, `true` or `false` as the global layer says, or `null` when it says nothing. A text keeps the rows that hold it, and `loaded` stays whole. A PHP that does not run stops the command with exit code 1, before any line.

**A version layer stays small.** `phpv ext enable` and `disable` with `--php` write in the version layer only what differs from the global layer. An extension that the version already has as asked, by its own key or by the global layer, stays as it is. Any other loses its key in the version layer when the global layer gives what was asked, and gets its key otherwise. So an extension follows the global layer again with the same command that turned it on or off, and no command removes a key by hand. Without `--php` they write the global layer, as before.

**A built-in extension.** A version whose PHP builds an extension in always loads it, and no layer changes that. So `phpv ext enable` writes nothing for a name that every version it reaches builds in, and reports it `ALREADY ACTIVE`; a name that a version it reaches builds in is a known name. `phpv ext disable` of a name that every version it reaches builds in stops with exit code 1, names those versions, and writes nothing. When only some of them build it in, it writes, and warns for each of those versions that the extension stays active. A version that builds in an extension that the global layer turns on skips it without a warning: it already loads it.

### Settings

```text
phpv ini get <directive>        the value that PHP uses, and who sets it
phpv ini set <directive> <value>
phpv ini unset <directive>
phpv ini list [text]            every directive, with its value in each installed version;
                                with text, the ones whose name holds it
phpv ini edit                   open your settings in $EDITOR, or Notepad; check and apply on close
phpv ini import                 move hand edits of php.ini into your settings
phpv ini path                   where your settings and each php.ini are
```

**The value of a directive.** `phpv ini list` reads it from each installed version's PHP ([D18](#d18-phpv-shows-what-php-loads-not-its-layers)): it runs that PHP once, with the version's `php.ini`, or with none when it has none, as [Writing safely](#writing-safely) runs PHP, and takes the value that `ini_get_all()` gives, as `phpv ini get` does. PHP in a terminal gives itself some settings over any `php.ini`: `max_execution_time`, `max_input_time`, `output_buffering`, `implicit_flush`, `html_errors` and, up to PHP 8.4, `register_argc_argv`. phpv shows those as the `php.ini` has them, which is how a web script runs, here, in `phpv ini get` and in the full screen.

- **The columns** are the installed versions, sorted as numbers. With `--php`, that version alone.
- **The rows** are every directive that the PHP of a column knows, or that the global layer or the layer of a column sets, sorted by name.
- **A cell** shows the value that the PHP of its column uses, `""` for the empty value, or that this PHP does not know the directive. A `■` marks a cell that the user set: the version layer sets the directive, or the global layer sets it and the version layer does not. A marked cell can say that its PHP does not know the directive.
- **A text** keeps the rows whose name holds it, in any case. The title then says how many rows hold it, of how many, and the text; without a text, how many rows there are. A text that no name holds prints the title and no table.
- **With no version installed** the title says that there is no directive to list, and nothing follows.
- **`--json`** prints `versions`, the columns, and `settings`, each with its `directive`; its `values`, a value per column, `null` where that PHP does not know the directive; its `set_by`, per column: `version` when the version layer sets the directive, `global` when the global layer sets it and the version layer does not, and `base` otherwise, as the `layer` of `phpv ini get` names them; and its `global`, the value in the global layer as the user wrote it, or `null` when it has none. It also has `notices`, with a `php_ini_stale` per version whose `php.ini` is [behind](#writing-safely). A text keeps the rows that hold it. A PHP that does not run stops the command with exit code 1, before any line.

The other reading commands:

- **`phpv ini get`** reads the value from PHP in the active version, or in the `--php` version, and says who sets it: the user's settings of that version, the user's settings of every version, or, when neither sets it, that PHP has it by default. A directive that no layer sets and that PHP does not know stops with exit code 1.
- **`phpv ini edit`** says that it opens a copy of the settings before it opens it, checks the copy in a step, prints a line per `php.ini` that it writes, and ends with how many versions took the settings ([its drawing](screens/ini-edit.txt)). What it checks and writes is in [Edits keep comments](#edits-keep-comments).
- **`phpv ini path`** prints the phpv folder and, from that folder, the file of the global layer and, for the active version or the `--php` version, the file of its layer and its `php.ini`. Its `--json` keeps `global_layer`, `version`, `version_layer` and `php_ini`, with whole paths.
- **`phpv ini import`** imports every installed version whose `php.ini` was edited by hand or, with `--php`, that version alone, as [Import](#import) says. A `php.ini` that phpv wrote and nobody edited has no hand edits: phpv imports nothing from it, makes no backup, and regenerates it when it is behind, also without `--php`.

### Composer

```text
phpv install composer           download composer.phar if missing
phpv uninstall composer         remove Composer, its launcher and its global packages;
                                keep the credentials and settings of Composer
```

`phpv install composer` takes the place of `phpv composer install`, and `phpv update` the place of `phpv composer update` ([D6](#d6-phpv-manages-composer-and-starts-it-with-a-native-launcher)).

### Common rules

- **Scope.** `ext` and `ini` change the global layer. `--php 8.4` changes the 8.4 layer instead. The flag is `--php`, not `--version`, because `phpv --version` prints phpv's own version.
- **Target version.** `--php` must name an installed version: a value that is not a minor version is bad usage, exit code 2, and a version that is not installed stops with exit code 1. With `--php`, turning off an extension that the version lacks writes `false` and prints a notice, because it is harmless. Turning one on follows [Rendering php.ini](#rendering-phpini). Turning on an extension that no installed version has stops with exit code 1, so a typo never reaches a layer; with no version installed, the global layer takes any name.
- **Flags.** `--json` on every command that gives data: a reading command prints its data, a writing command prints what changed, also when some version failed, and an error prints as described in [Errors](#errors). Where there is no data to give, `--json` answers with the error document, `code` `usage` and exit code 2, and never with text ([D23](#d23---json-nunca-acaba-en-texto)): `phpv` alone, `phpv ext` and `phpv ini` alone, `phpv help`, `--help` of any command, and `phpv completion <shell>`. `--force`, on `phpv update` and on every command that changes a layer, replaces a `php.ini` that was edited by hand, and leaves a copy of it first ([Writing safely](#writing-safely)). `--yes` answers yes to every question. [Questions](terminal.md#questions) has how phpv asks, and what it answers when no one can: without a terminal, or with `--json`, phpv asks nothing, and the answer is no unless `--yes` is given. Color shows only on a terminal: `--no-color` turns it off, as does a `NO_COLOR` environment variable that is not empty. `--verbose` shows the full error chain and PHP's output.
- **Streams.** The report of a command goes to stdout, and the questions, the progress of a download ([Download sources](#download-sources)) and the error that ends a command go to stderr ([Streams](terminal.md#streams)). With `--json`, stdout has one document, and warnings and notices are fields of it.
- **No arguments.** `phpv` alone opens the [full screen](terminal.md#the-full-screen) in an interactive terminal, and prints the help otherwise. An interactive terminal is a terminal on stdin and on stdout. With `--json`, it answers `usage`, as Flags says.
- **Completion.** `phpv completion powershell|bash|zsh|fish`.
- **Exit codes.** 0 success, 1 error, 2 bad usage, like a missing or extra argument, an unknown flag, or an unknown command. `phpv ext` alone prints its help, and `phpv ext enabel` is an unknown command.

## Versions on disk

What the version commands do in `%PHPV_HOME%\versions`, step by step. The steps follow the PowerShell phpv, except where a step says otherwise.

### Installed versions

- A minor version is installed when `versions\<minor>` has a `php.exe` that is a file, also through a link, and the name of the folder is a minor version, like `8.5`. Other names, like `.tmp-8.5`, `.old-8.4-<random>` or `.prev-8.4-<random>`, are not versions. When Windows does not let phpv look at `php.exe`, the version counts as installed, and its error shows when it is used.
- A minor version is damaged when its folder exists without that file, or when the folder is missing and a `.prev-<minor>-<random>` with a `php.exe` is left, which is what an interrupted update leaves ([D21](#d21-una-versión-está-instalada-cuando-tiene-su-phpexe)).
  - **Who asks for it is told.** `phpv use`, `phpv current`, `--php`, `phpv sync` and the launcher stop with code `version_damaged` and exit code 1, and name `phpv install <minor>`.
  - **It does not stop the others.** A command that changes the settings of every version goes on with the installed ones, and warns, in `notices` with `--json`, that the damaged one takes the settings once it is repaired.
- The installed patch is the product version in the version resource of `php.exe`, read without running PHP, as the PowerShell phpv does. A missing VC++ runtime does not hide it.
- The active version is the folder that `current` points to.

### phpv install

1. Check that the argument is a minor version, like `8.5`.
2. Remove what earlier runs left: see [Set-aside folders](#set-aside-folders).
3. If the version is installed, say which patch it has and suggest `phpv update <minor>`. Steps 6 to 8 still run, so an offer refused earlier comes back.
4. Otherwise, find the latest patch of the minor version in the [release index](#the-release-index), and stage it:
   1. Remove a staging folder `versions\.tmp-<minor>` that an interrupted run left.
   2. Download the zip beside it, as `versions\.tmp-<minor>.zip`, and check its [checksum](#checksums).
   3. Extract the zip into `versions\.tmp-<minor>`, and delete the zip.
   4. Check the [VC++ runtime](#the-vc-runtime) that the staged `php.exe` needs, and offer to install it when it is missing or old. PHP refuses to start without it, so this comes before PHP runs. When the runtime still does not serve the build after the offer, because the answer was no, the installer did not pass its checks or it failed, stop with code `vc_runtime_missing` and exit code 1: the message names the runtime PHP needs and the one installed, and the hint gives the download link and says to run the command again.
   5. Generate its `php.ini` from the layers, and check that PHP starts with it, as [Writing safely](#writing-safely), steps 4 and 5, does. `extension_dir` is `ext`, beside the staged `php.exe`, so the check loads the DLLs of the staged build, and the same file serves the final folder. The PowerShell phpv wrote a fixed `php.ini` instead.

   When a step fails, phpv removes the staging folder and the zip: nothing is left.
5. When the version is [damaged](#installed-versions), repair it, as below. Otherwise rename the staging folder to `versions\<minor>`. Windows refuses it while a program holds a file inside, as an antivirus that checks the new files does: try again for 2 seconds, then stop with code `build_in_use` and exit code 1, and suggest running the command again in a moment.
6. When the version was installed already (step 3), check the [VC++ runtime](#the-vc-runtime) of its `php.exe`, and offer to install it when it is missing or old, so an offer refused earlier comes back. A refusal here only warns, as The VC++ runtime, step 8, says.
7. When no version is active, make this one active, as `phpv use` does. When another version is active and this run installed the version, ask whether to use it from now on: yes makes it active. When `current` is a folder that `phpv use` refuses, warn as it would, ask nothing, and leave the version installed but inactive.
8. Offer Composer when `composer.phar` is missing ([Install and update](#install-and-update)).

**The repair of a damaged version** starts from the staged build, once it is downloaded, checked and has its `php.ini`:

1. Copy into it what the damaged folder has of the user: the DLLs of `ext` that the build lacks, and the backups `php.ini.phpv-bak*`. A `php.ini` that was edited by hand, that phpv did not generate or that is read-only becomes one more backup, and phpv says where it is.
2. Rename the staging folder to `versions\.prev-<minor>-<random>`, set the damaged folder aside, rename the new one to `versions\<minor>`, and remove what was set aside. When a rename fails, the damaged folder goes back to its place. A run that is cut short in between loses nothing: the next clean-up puts the new folder in place ([Set-aside folders](#set-aside-folders)).

It prints what an install prints. It asks nothing about using the version from now on: with no active version it becomes the active one, and when `current` points to it already, it stays active. With `--json`, `repaired` is `true`, `already_installed` is `false`, and `backup` holds the path of the copy or `null`. When the repair cannot finish, like when no build is published (`build_not_found`) or a program holds the folder (`version_in_use`), the damaged folder stays as it was.

### phpv update

1. Remove what earlier runs left: see [Set-aside folders](#set-aside-folders).
2. With a minor version, it must be installed or damaged; otherwise stop and suggest `phpv install <minor>`. Without one, update every installed version and repair every damaged one; with none of either, stop and suggest `phpv install`. A repair is the one of [phpv install](#phpv-install): the version has the status `updated`, with `from` empty and `repaired` `true`.
3. Read the release index once. Before any download, check the `php.ini` of every version that has a newer patch, as [Writing safely](#writing-safely), step 3, does: when one was edited by hand, stop and name it. `--force` goes on, and keeps that `php.ini` as a copy in the folder of the new patch, whose path the command prints. When one is read-only, stop with code `file_read_only`, which `--force` does not skip. The `php.ini` of a damaged version is not checked: the repair keeps a copy.
4. For each version: when its installed patch is the latest, say that it is up to date, and go on with the next version.
5. Stage the new patch as `phpv install` does, the VC++ runtime check of its step 4.4 included. When the runtime does not serve the new build after the offer, remove the staging folder, report that this version keeps its patch because it needs that runtime, and go on with the next version. The runtime is offered at most once per command: after a no, every later version that needs it keeps its patch for the same reason, without a second question. Then copy into the staged `ext` folder every DLL of the old `ext` folder that the new build lacks, like a `php_xdebug.dll` added by hand, until sub-project 2 manages them, and every backup of the old `php.ini` ([Import](#import), step 4). `php.ini` is generated from the layers, never copied.
6. Check the `php.ini` again as step 3 does, because the download and the question about the runtime leave time to edit it: without `--force`, an edit fails this version, and a read-only file fails it always. Then set the old folder aside, as `versions\.prev-<minor>-<random>` ([Set-aside folders](#set-aside-folders)). A `php.exe` that runs from it keeps running. When Windows refuses, as when a terminal has its current folder inside it, remove the staging folder, report that this version keeps its patch and how to free its folder, and go on with the next version.
7. Rename the staging folder to `versions\<minor>`, as step 5 of `phpv install` does. When that rename fails, put the old folder back, remove the staging folder, and report that this version keeps its patch.
8. Remove the set-aside folder if no process uses it; otherwise say that phpv removes it later. The version is updated all the same.
9. Without a minor version, update Composer too, when `composer.phar` exists, as [Install and update](#install-and-update) says.

Steps 5 to 8 can also fail for a reason of their own, like a download that fails from every source or a new build that does not start with its `php.ini`. That version keeps its patch, with nothing staged left behind:

- **Without a minor version,** phpv reports the version as failed, with the message and the hint of its error, and goes on with the next version and with step 9. With `--json`, the version has the status `failed`, its `reason` is the code of the error, and its `error` holds the `code`, the `message` and the `hint`, as [Errors](#errors) gives them; `error` is `null` for every other status.
- **With a minor version,** the failure is the error of the command.
- **A command that the user stops** stops at once, whatever the argument.

The command ends with exit code 1 when any version kept its old patch or failed.

### phpv uninstall

1. Remove what earlier runs left: see [Set-aside folders](#set-aside-folders).
2. The version must be installed or damaged, and it must not be the active one: then stop, and suggest `phpv use` with another version first.
3. Rename each `.prev-<minor>-*` folder that is left, one that a program still runs from, to `.old-<minor>-<random>`. Otherwise the next clean-up would take it for an interrupted update and bring the version back. When Windows refuses, stop as in step 4: the version stays installed.
4. Set the version folder aside, when there is one. When Windows refuses, stop: name the version, and suggest closing the terminals open in its folder.
5. Remove the set-aside folder if no process uses it; otherwise say that phpv removes it later.
6. Keep `config\<minor>.toml`: installing the version again uses it.

### phpv use

1. The version must be installed. A damaged one stops with code `version_damaged`.
2. When `current` exists and is not a junction, stop: it is a real folder, and phpv never removes a folder it did not create. An empty one is the exception, because it holds nothing to lose and a phpv that ended while it created `current` leaves one: it becomes the junction.
3. Point `current` at `versions\<minor>`, in one step ([Junction](#junction)).
4. Say which patch is active now.
5. Warn when `php` in the `PATH` is not the active version, as [`phpv doctor`](#versions) finds it: the first program that a terminal runs for `php`, so a `php.bat` counts too. With none in the `PATH`, suggest `phpv setup` and a new terminal. When the first one is not the `php.exe` of `current`, name its folder; the folder of a version counts as another one, because it stays first whatever version is active.

### phpv list and phpv current

- `phpv list` gives the installed versions, each with its patch, and says which one is active. It also gives the damaged ones, with the state PROBLEM and the `phpv install` that repairs each ([its drawing](screens/list-damaged.txt)), and leaves them out of the count. A version whose PHP does not answer has no count of extensions, and the others keep theirs. With none installed or damaged, it says so and suggests `phpv install 8.5`. With `--json`, each version has `damaged`, and a damaged one has an empty `patch`; `phpv list --remote --json` has `damaged` too, with an empty `installed_patch`.
- `phpv list --remote` gives the published minor versions, each with its latest patch and its support state. It says which ones are installed, and for an installed version with an older patch it names the `phpv update` that brings the new one. It prints every one, with the day when its support ends ([Every other command](terminal.md#every-other-command)). `--json` has that day in `support_until`, or `null`.
  - **Support state.** `full support`, `security fixes only` or `no support`, as the PHP project gives it at `https://www.php.net/releases/branches.php`: a JSON list with one entry per branch, whose `branch` is the minor version, like `8.5`, and whose `state` is `stable`, `security` or `eol`. On 2026-12-14 it listed 25 branches: 8.4 to 8.6 `stable`, 8.2 and 8.3 `security`, and every older one `eol`. With `--json`, each version has `support`: `supported`, `security`, `eol` or `unknown`.
  - **Unknown.** A branch that the document lacks, and a state that is none of those three, is `unknown` and prints no support. When the document cannot be read, every version is `unknown`: the list prints after a warning that says so, and still exits 0. The document has no other source, because the list is whole without it.
- `phpv current` prints the active patch, like `8.5.13`. With no active version, it stops with exit code 1 and suggests `phpv use`, and with a damaged one, with code `version_damaged`.

### Set-aside folders

Windows lets a folder be renamed while a program runs from it, but not deleted. So phpv never deletes a version folder in place:

1. Rename it: `phpv uninstall` renames it to `versions\.old-<minor>-<random>`, and `phpv update` to `versions\.prev-<minor>-<random>`. A running `php.exe` keeps running from it.
2. Delete its `.exe` files first. Windows refuses to delete the executable of a running process; then phpv stops there and leaves the rest of the folder intact for that process.
3. Delete the rest of the folder. Windows also refuses to delete a DLL that a program loaded, like the `php8ts.dll` of a web server that runs PHP inside itself; then phpv leaves what remains.

A folder that stays is no error of the command, which did its work before: a later run removes it, and `--verbose` names it and why it stays.

Every command that writes in the phpv folder first deals with what an interrupted run left, as soon as it has the lock and before it reads which versions there are, so a version that comes back is one more for that command. A command that only reads, or that simulates, moves nothing. In this order:

1. A `.prev-<minor>-*` folder with a `php.exe` while `versions\<minor>` is missing or empty is the only good copy of that version: an update or a repair stopped between setting the old folder aside and moving the new one in. phpv renames it back to `versions\<minor>`, so `current` and the version work again, and the user runs `phpv update` again. When several are left for one minor version, it takes the one whose `php.exe` has the highest product version. A folder without its `php.exe`, which a removal already started on, is never put back. When Windows refuses the rename, the version stays damaged, and the command goes on.
2. Then it removes, the same way, the set-aside folders, `.old-*` and `.prev-*`, that no process uses anymore, and the staging folders and zips, `.tmp-*`. A `.prev-<minor>-*` with a `php.exe` stays while `versions\<minor>` lacks its own, because it may be the only good copy.

## PHP builds

phpv installs the builds that the PHP project publishes for Windows, NTS and x64, at `https://downloads.php.net/~windows/releases/`, as the PowerShell phpv does.

### The release index

1. Read two HTML listings: `releases/`, with the latest patch of each minor version still built, and `releases/archives/`, with earlier patches. On 2026-12-09, `releases/` listed 7.4 to 8.6, and `archives/` listed 183 NTS x64 builds, the current ones included.
2. Find every file name of the form `php-<major>.<minor>.<patch>-nts-Win32-<compiler>-x64.zip`, where `<compiler>` is `vc` or `vs` and digits, like `vc15`, `vs16`, `vs17` or `vs18`, in any case: `archives/` writes `VC14` and `VC15` for PHP 7.0 to 7.3, and the PowerShell phpv matched them too. A later compiler of that form is accepted too, but none older than `vc14`: PHP 5.5 and 5.6, built with `VC11`, need the VC++ 2012 runtime, which phpv does not check. Debug packs, developer packs, thread-safe builds, 32-bit builds and republished builds, with a suffix like `-1` after the patch, do not match; on 2026-12-09 no republished build was the latest patch of its minor version.
3. A patch listed in `releases/` comes from there. `archives/` adds only the patches that `releases/` lacks.
4. When one patch has builds for two compilers, the higher compiler number wins. The PowerShell phpv took the first one listed.
5. The latest patch of a minor version is the highest patch number, compared as numbers: 8.5.13 is newer than 8.5.9.
6. A minor version with no build stops `phpv install` with code `build_not_found` and exit code 1. Its hint names every published minor version, sorted as numbers, like `7.4, 8.0, 8.1`, so a version that PHP never published shows beside the ones that exist. With no published version, the hint names `phpv list --remote`.
7. When a listing or `sha256sum.txt` cannot be read, read the index from `https://www.php.net/backend/win-releases.json`, the same bytes as `releases/releases.json` through another pull zone of the CDN ([D15](#d15-fallback-sources-for-downloads-with-official-checksums)). For each minor version, its `nts-<compiler>-x64` entry gives the zip and its SHA-256; when a minor version has two, the higher compiler wins. That index holds only the minor versions that `releases/` lists, so a minor version that only `archives/` has is missing from it. A document phpv cannot read stops the index, as a `sha256sum.txt` does.

### Checksums

`releases/sha256sum.txt` has one line per file, `<64 hexadecimal digits> *<file name>`. A build is checked against its line, and a mismatch stops the install. A build of `releases/` without a line stops the install too, with code `checksum_source` and before any download: on 2026-12-15 each of its eight builds had one. A line phpv cannot read stops the index, so a change of format never turns the check off. The index from `win-releases.json` gives the same SHA-256 in its `sha256` field.

A build of `archives/` has no line. Its checksum comes from its SPDX document, `archives/<zip>.spdx.json`: the package whose `packageFileName` is the zip's name, and its `SHA256` checksum. The builds of 8.2.33, 8.3.33, 8.4.24, 8.5.10, 8.6.0 and later carry one (checked on 2026-12-12). A missing document, a 404, leaves the build without a checksum, and its download depends on HTTPS from `downloads.php.net` only, as in the PowerShell phpv; a document phpv cannot read, or without a package of that name, stops the install. A build without a checksum never downloads from a source outside the PHP project.

### Download sources

A build downloads from the first source of this list that gives it whole, with its checksum ([D15](#d15-fallback-sources-for-downloads-with-official-checksums)):

1. Where the index found it: `releases/<zip>` or `releases/archives/<zip>`.
2. `releases/archives/<zip>`, when the index found it in `releases/`: a patch leaves `releases/` for `archives/` when the next one comes out.
3. `https://github.com/shivammathur/php-builder-windows/releases/download/php<major>.<minor>/<zip>`, only with a checksum. It holds only the latest patch of each minor version.
4. `https://dl.cloudsmith.io/public/shivammathur/php-builder-windows/raw/files/<zip>`, only with a checksum.

phpv moves to the next source after a network error, a timeout or a 4xx or 5xx status, once the retries of that source are spent, and after a file whose SHA-256 does not match, which it deletes. When a source fails, it warns with its URL and the one it tries next. The URL of a source that works shows only with `--verbose`. When every source fails, the error names the last failure and the hint lists every URL tried; when each source that has the file gave another SHA-256, the error is `checksum_mismatch`, because something on the way changes the downloads. A source that answers 404 does not have the file. A download that starts on `https` never follows a redirect to `http`. `--json` gives the URL that served the build in `source`.

**Progress.** While phpv downloads a file, like a build, the VC++ installer, `composer.phar` or its own zip, it shows how far the download is, in one line of stderr that it rewrites in place: the megabytes received and, when the server gives the size of the file, a bar, the percentage and that size. The percentage is a whole number, rounded down, so 100 shows only when every byte arrived. [Progress](terminal.md#progress) has how the line looks.

- **When.** Only when stderr is a terminal and without `--json`. Otherwise phpv prints what it prints without it, so a log holds only whole lines.
- **How.** The line changes ten times a second at most. It is written with a carriage return and spaces, and with no escape sequence but those of its colors, so it shows with `--no-color` too. It carries no URL, so it stays shorter than a terminal line.
- **End.** phpv erases the line when the download ends or fails, and before any other line it prints.


### Running PHP

phpv runs a version's `php.exe` for itself to list its modules, read its settings and check that it starts with a `php.ini`. Each of those runs starts in the folder of that `php.exe`, never in the user's current folder. Windows looks for the libraries that an extension imports in the current folder too, after the folder of `php.exe` and the system folders ([DLL search order](https://learn.microsoft.com/en-us/windows/win32/dlls/dynamic-link-library-search-order)), so a project could plant one: `php_pdo_firebird.dll` imports `fbclient.dll`, which the 8.5 build does not ship (checked on 2026-12-12). The Composer launcher is the one exception: Composer works on the current folder, so its PHP starts there.

Each of those runs ends after 30 seconds at most, far above the fraction of a second that PHP takes to start, and no later than a second after that when a program that PHP started still holds its output. A PHP that still runs then, like one that a debugger holds while it waits for an IDE, is stopped, so it never keeps the lock of the phpv folder. The command stops with code `php_timeout` and exit code 1: the message names that `php.exe` and the wait, and the hint says to turn off what holds PHP, like a debugger that starts with every request, and to run the command again. `phpv doctor` reports it on the check that started that PHP, as it reports any check that could not run, with that message and that hint. The Composer launcher has no bound: Composer runs for as long as its command takes.

## Windows platform

### Junction

`%PHPV_HOME%\current` is a junction ([D9](#d9-one-global-active-version-through-a-junction)). phpv creates it when it is missing. It points an existing junction at another version by rewriting its target in place, in one step, so `current` never disappears in between; the PowerShell phpv deleted it and created a new one. On other systems, until sub-project 4, a symbolic link has the same role, switched by renaming a new link over the old one, so the portable tests run everywhere. On macOS, a `stat` that follows the link while the new one is renamed over it can fail with `EINVAL`, though the link never goes missing; sub-project 4 decides whether those systems need another switch.

A junction needs a local volume that holds reparse points, as NTFS does: exFAT and FAT32 hold none ([`FILE_SUPPORTS_REPARSE_POINTS`](https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-getvolumeinformationw)), and a junction links folders of local volumes only ([Hard links and junctions](https://learn.microsoft.com/en-us/windows/win32/fileio/hard-links-and-junctions)), so a network drive holds none either. On Windows, when the phpv folder is on such a volume, `phpv install`, before it downloads anything, and `phpv use`, before it changes anything, stop with code `junction_unsupported` and exit code 1: the message names the phpv folder, and the hint says to set `PHPV_HOME` to a folder on a local NTFS drive and to run `phpv setup` again. A junction that cannot be created leaves no `current` folder behind.

### The user PATH

phpv adds folders at the front of the user `PATH` as the PowerShell phpv does, with one fix in step 3:

1. Read the `Path` value of `HKCU\Environment` raw, without expanding its variables, like `%USERPROFILE%`.
2. Split it at `;`, and drop the empty entries. A `;` between double quotes belongs to its entry, as in the `PATH` that phpv searches for programs. The quotes are not part of the folder that the entry names, and phpv writes each entry back as it read it.
3. Add each folder that is not in it yet, in the order given: right after the folder that comes before it in that order, and at the front for the first one. So `composer\vendor\bin` never goes ahead of `bin` and `current`, whose `composer.exe` and `php.exe` must win over a global command of the same name. An entry names the same folder when it matches without case, without a trailing `\`, and with its variables expanded; the expansion is only for the comparison. The PowerShell phpv compared the raw text, so `%LOCALAPPDATA%\phpv\current` and its expanded form counted as two folders.
4. Only when something changed, write the list back, joined with `;`, as `REG_EXPAND_SZ`, so the variables of the other entries stay unexpanded.
5. Save `PHPV_HOME` as a user variable, the same way.
6. Tell Windows that the environment changed, with a `WM_SETTINGCHANGE` broadcast for `Environment`, so new terminals and Explorer see the change. Open terminals keep their old `PATH`.

Removing a folder, for the migration, follows the same steps and the same comparison.

The code that reads and writes the user environment takes the name of its registry key, so tests use a key of their own ([Testing](#testing)). It refuses a key with no name before it opens anything: an empty name is the root of `HKCU`.

### The VC++ runtime

Every PHP build needs the Microsoft Visual C++ Redistributable, and PHP refuses to start with a runtime older than its build needs. phpv checks it as the PowerShell phpv does, with the comparison PHP makes at startup:

1. Read the linker version of `php.exe` from the optional header of its PE header, like 14.44.
2. The runtime it needs has the same major version, and the minor version rounded down to its ten: 14.44 needs 14.40.
3. Read the linker version of `vcruntime140.dll` in the Windows system folder, `System32` for a 64-bit phpv. When the file is missing, the runtime is not installed.
4. The runtime is enough when its major version is the same and its minor version, rounded down to its ten, is not lower. So a 14.50 runtime serves a PHP linked with 14.51, and a 14.44 runtime does not.
5. When the runtime is missing or old, say which version PHP needs and which one is installed, and ask to install it. Without a terminal and without `--yes`, the answer is no.
6. On yes, download the installer to a temporary file from the first of Microsoft's links that gives it ([D15](#d15-fallback-sources-for-downloads-with-official-checksums)): `https://aka.ms/vc14/vc_redist.x64.exe`, the permanent link to the latest v14 x64 runtime; `https://aka.ms/vs/18/release/vc_redist.x64.exe`, the same file on 2026-12-12; and, only when PHP needs 14.40 or less, `https://aka.ms/vs/17/release/vc_redist.x64.exe`, which serves 14.44. Every installer, from any link, passes the check below; the check after step 7 catches a link that served a runtime older than PHP needs. Two checks decide whether it runs. Its Authenticode signature must be valid and from Microsoft Corporation, and the version resource of the file must name the installer of the Redistributable: its `OriginalFilename` is `VC_redist.x64.exe`, whatever the case. Microsoft signs many programs, and only this one may run with administrator rights for phpv. A file that fails either check is deleted and never run; with `--json`, the `outcome` of `vc_runtime` is `bad_signature` for the first check and `not_the_runtime` for the second. The signature check reads no revocation list, which would need the network. On 2026-12-14, the installer 14.51.36247.0 carried that `OriginalFilename`; its product name changes from one version to the next ([download-sources.md](../research/download-sources.md)), so phpv does not read it.
   - **The checked file is the file that runs.** phpv opens the installer for reading, shared for reading only, before the first check, and keeps it open until the installer ends. Meanwhile Windows refuses to write, delete or rename the file, and to rename its folder, so no other program puts another file in its place between the check and the run. On 2026-12-14, on Windows 11 build 26300, a program held so still started, through `CreateProcess` and through `ShellExecute`.
7. Run it as administrator, which shows the UAC prompt, with `/install /passive /norestart`, and wait. Exit code 0 means installed; 3010, installed with a restart of Windows pending; 1638, a newer runtime was already there. Any other code, or a refused UAC prompt, is a failure.
8. Delete the installer. One that another program still holds after the wait for [busy files](#errors), like an antivirus, fails nothing: it stays for the clean-up of a later run, and `--verbose` names it. When the runtime still does not serve PHP, `phpv install` and `phpv update` stop before PHP runs, as their steps say. For a version installed already, warn that this PHP does not start without it, and give the download link.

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

- **Extension names** match the DLL name without `php_` and `.dll`: `gd` for `php_gd.dll`. Their case does not matter, as that of a file name does not to Windows, so `GD` is `gd`, and a table that holds both does not read.
- **Setting values** are strings. phpv also accepts TOML integers and floats as their decimal text, so `1.10` is `1.1`, and booleans as `On` or `Off`. A number that must stay as written goes in quotes. A value with a line break or a double quote is rejected. Each value reaches `php.ini` as [Rendering php.ini](#rendering-phpini), Values, says.
- **Encoding.** A layer is UTF-8. A byte order mark at its start, which some Windows editors write, is read past, and phpv keeps it when it edits the layer.
- **`extension_dir`** is always `ext`, set by phpv. A layer cannot set it. PHP looks for that folder beside its `php.exe`, never in the current folder, so one `php.ini` works in a staging folder, in `versions\<minor>` and through `current`. An absolute path would break a phpv folder with letters beyond ASCII, like `C:\Users\José\...`: PHP loads extensions through Windows' ANSI functions, and reads such a path in a UTF-8 `php.ini` as another one. Checked with PHP 8.4.28 and 8.5.13 on 2026-12-10.
- **`extension` and `zend_extension`**, in any case, are not settings. An extension is on or off in `[extensions]`, and phpv writes its line with the DLL file name, as [Rendering php.ini](#rendering-phpini) says. PHP reads these two names without case, and a setting line like `extension = gd` would load `ext\gd.dll` from the current folder too. A layer that holds one does not read. `phpv ini set` and the screen refuse them with `extension_directive`, and the hint names `phpv ext enable`.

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

Project-specific extensions, like a database driver, come from `phpv sync` in the project folder.

### Rendering php.ini

phpv writes `php.ini` as the base, then one marked block. PHP keeps the last value it reads for a directive, so the block wins over the base.

```text
<php.ini-development, unchanged>

; ---- Generated by phpv. Do not edit: use phpv, phpv ext or phpv ini.
; phpv-hash: <sha256>
extension_dir = "ext"
extension=php_curl.dll
zend_extension=php_xdebug.dll
memory_limit = -1
```

- **File names.** phpv writes each extension by the file name of its DLL, `php_<name>.dll`, never by its short name. With `extension=curl`, PHP first asks Windows for `ext\curl.dll`, a relative path that Windows looks for in the folder of `php.exe`, then the system folders, then the current folder ([DLL search order](https://learn.microsoft.com/en-us/windows/win32/dlls/dynamic-link-library-search-order)): a project that ships `ext\curl.dll` would run its code in every PHP started from it. `ext\php_curl.dll` is found in the folder of `php.exe` first. Shown with PHP 8.5.13 on 2026-12-12: an `ext\curl.dll` in the current folder replaced curl in `php -m`, and an `ext\php_curl.dll` there did not.
- **`extension` or `zend_extension`.** phpv reads the DLL's export table. A DLL that exports `zend_extension_entry` is a Zend extension; one that exports `get_module` is a normal extension. No fixed list.
- **Missing DLL.** Builds differ: for example, the 8.4 build has `php_opcache.dll` and the 8.5 build does not (checked on 2026-12-09 in the `ext` folders of both builds). If the global layer turns on a DLL that a version lacks, that version skips it and phpv prints a notice. If a version layer turns on a DLL that its version lacks, phpv stops with an error.
- **The hash.** `phpv-hash` is the SHA-256 of the file without that line. phpv uses it to notice hand edits.
- **Values.** PHP reads a bare value as an expression, and a value in double quotes as text. phpv writes a string bare only when it is an expression by this grammar, so `128M`, `On`, `-1` and `E_ALL & ~(E_NOTICE | E_DEPRECATED)` keep the meaning they have in a `php.ini` written by hand:

  ```text
  expression = word
             | expression ("&" | "|" | "^") expression
             | ("~" | "!") expression
             | "(" expression ")"
  word       = 1*(ALPHA | DIGIT | "_" | "." | "-")    ; ASCII letters and digits
  ```

  Spaces may surround an operator or a parenthesis, but never start or end the value. The words `true`, `false`, `on`, `off`, `yes`, `no`, `none` and `null`, in any case, are an expression only as the whole value: PHP reads them as `1` or as empty there, and as a syntax error beside another word, an operator or a parenthesis, like `yes please` or `(On)`. Every other string, the empty one included, goes inside double quotes. Bare, `phpstorm://open?file=%f&line=%l` or `C:\Program Files (x86)\php\error.log` is a syntax error, and PHP drops every directive after it, and a constant between spaces is its value: `PHP_VERSION bot` is `8.5.13 bot`. Checked with PHP 8.5.13 on 2026-12-16, with 130,000 random values: PHP gets each one as the layer holds it.

  Inside the quotes, `$` becomes `\$`, and a `\` doubles when the next character is `\`, `$` or the closing quote, because PHP reads those pairs as escapes and `${` as a variable. Every other `\` stays, so a path reads as written: `C:\php\ext`, `\\server\share` and `C:\$x` reach PHP whole. phpv never expands `${...}`. Checked with PHP 8.5.13 on 2026-12-10.

### Writing safely

Every change to a layer follows the same steps. The layers are the source of truth, and `php.ini` is derived from them:

1. Take `%PHPV_HOME%\.lock`, so the terminal UI and a command never write at the same time.
2. Apply the change to the layer in memory. The layer file does not change yet.
3. For each affected version, if the current `php.ini` hash does not match, someone edited it by hand. Stop, and name every such version. Suggest `phpv ini import`, or `--force`, which replaces the file. With `--force`, phpv copies each edited `php.ini` that it is about to replace next to it, named as step 4 of [Import](#import) says, once PHP has started with the new ones and before the first write, and prints where each copy is; when a copy cannot be written, nothing is. A `php.ini` that nobody edited leaves none. The full screen [asks first](terminal.md#extensions-and-settings) in place of `--force` ([D26](#d26-la-pantalla-pregunta-antes-de-pisar-un-phpini-editado-a-mano)). A version without a `php.ini` has no edit to lose. A layer file or a `php.ini` that the change would replace and that is read-only stops the command here too, as [Errors](#errors) says, before anything is written.
4. For each affected version, render the new `php.ini` into a temporary file in the version folder, and run `php.exe -c <temporary file> -d display_startup_errors=1 -d display_errors=stderr -d error_reporting=-1 -d log_errors=0 -r "echo 1;"`.
5. If any output has a `PHP Startup` line, a warning or a syntax error, delete every temporary file, show the exact line and its version, and stop. PHP prints a path in the ANSI code page and a message of Windows in UTF-8, even in one line: phpv shows both as UTF-8. Nothing changes: not the layer, not any `php.ini`. `phpv sync` alone goes on without an extension that does not load ([`phpv sync`](#phpv-sync), step 5). A deprecation passes, even one that names `PHP Startup`, like `Deprecated: PHP Startup: Directive 'report_memleaks' is deprecated`: PHP 8.5 still starts.
6. Otherwise, look at each `php.ini` once more, as step 3 does: an edit that someone made while PHP started stops the command here. Then write the layer file, and rename each temporary file over its `php.ini`. Each write is one atomic step. A change of several layers, as `ctrl+s` in the terminal UI makes, writes them one after the other: if one cannot be written, the ones before it stay written, no `php.ini` changes, and the same change again finishes the job.
7. If a rename fails, for example because a file is locked, phpv names the versions that kept their old `php.ini`. Running the same command again finishes the job: a command whose change leaves every layer as it was still regenerates each affected `php.ini` that differs from what the layers render, and each one that is missing. A `php.ini` that matches starts no PHP. One edited by hand, or without a phpv hash, is regenerated only with `--force`.

**A `php.ini` that is behind** is missing, or is one that phpv wrote and whose directives and extensions are no longer the ones that the layers give ([D22](#d22-cada-versión-cuenta-su-resultado)). A change of order, of comments or of the base alone does not leave it behind, and one edited by hand is another case. `phpv ext list`, `phpv ini list` and `phpv ini get` warn of it, with the code `php_ini_stale` in `notices`; the full screen and the window of `phpv sync` warn of it too, `phpv doctor` reports it, and `phpv ini import` regenerates it. While it is behind, an extension that only the layers turn on is off: it is one that does not load only when the `php.ini` on disk asks for it.

**A DLL that is missing is always said.** `phpv ext enable gd --php 8.3` stops with code `missing_dll` when PHP 8.3 has no DLL for it, even when the layers turn it on already. Without `--php`, it is a warning, `dll_missing` in `notices`, once per name and version, even when nothing changed.

`phpv ini set` on a directive that no installed version knows (no match in `ini_get_all()`) prints a warning and still writes it, because the directive may belong to an extension that is not on yet.

### Edits keep comments

A TOML library loses comments and order when it writes. phpv therefore reads layers with go-toml and edits them with its own line editor. To set a key, the editor replaces that key's line inside its table, or adds a line at the end of the table. To remove a key, it deletes the line. Comments and order survive. `phpv ini edit` opens a copy of the layer file in a text editor, and holds the lock until it is done. The text editor is the program of the `EDITOR` environment variable, with its arguments, and phpv waits until it exits, as Git does. Without `EDITOR`, it is Notepad, and phpv waits instead for Enter in the terminal: a window program can return before its window closes. When the text editor is done, phpv checks the copy with the parser and applies it as [Writing safely](#writing-safely) says. Off Windows, until sub-project 4, phpv splits `EDITOR` at spaces, so a program path with spaces does not work there. A copy that breaks a rule of the layer format, stops PHP, or, in a version's layer, turns on an extension that the version lacks changes nothing: phpv shows why and offers to open it again. An error that stops the command keeps a copy with changes, and the hint of the error ends with its path, so what the user wrote is never lost: phpv removes the copy only when it was applied, was left as it was, or the user chose not to apply it. A copy that a program still holds by then stays in the temporary folder, and fails nothing. The layers that the change does not touch are read before the text editor opens, so one that breaks the format stops the command before the user writes anything. A copy left as it was writes no layer, and regenerates as step 7 of [Writing safely](#writing-safely) says.

### Import

`phpv ini import` moves the hand edits of a version's `php.ini` into its version layer:

1. Read the effective directives of the current `php.ini`: every assignment that is not a comment, last value wins, plus every `extension=` and `zend_extension=` line, its name read without case, as PHP reads it.
2. Read the same way the `php.ini` that phpv renders for that version from the layers as they are now. With no layers yet, as in a migration, that is the base.
3. Every difference goes to the version layer, except `extension_dir`: a new or changed directive with its value, an extension that appears as `true`, and an extension that disappears as `false`. A directive that disappears, and an entry that no layer can hold, like an extension loaded by its path, an extension whose DLL the version lacks, a value with a double quote, a line break or a character that is not UTF-8, a bare text that PHP works out, a text in quotes that PHP reads as something else without them, or an entry of a section whose name starts with `PATH` or `HOST`, in any case, which PHP applies only to some paths or hosts, stays out with a notice that names it.

   A bare text that PHP works out is one that has an operator, a parenthesis or a single quote and is no expression of [Rendering php.ini](#rendering-phpini), Values, or one with a constant between spaces: phpv would write it in quotes, as another value. A tab around an operator is the space that PHP reads it as.

   A value in quotes matters because a layer has none: [Rendering php.ini](#rendering-phpini), Values, writes an expression bare. `session.cookie_samesite = "None"` is the text None, and bare it is empty; `"E_ALL"` and `"1 | 2"` are texts too, and bare they are numbers. A text like `"Lax"` or `"128M"` reads the same both ways, and moves. The constants that count are the ones that PHP has before any extension loads: those that start with `E_`, `PHP_`, `ZEND_`, `PEAR_`, `DEBUG_BACKTRACE_` or `UPLOAD_ERR_`, and `DEFAULT_INCLUDE_PATH`. Checked on 2026-12-15 with every constant of PHP 8.4.28 and 8.5.13 as a bare value.
4. Back up the old file as `php.ini.phpv-bak` and regenerate, as [Writing safely](#writing-safely) says. A backup may be the only copy of what an import left out, so phpv never writes over one: the next ones are `php.ini.phpv-bak.2` and so on, and an old file that a backup already holds needs no other. A `php.ini` that someone changed since step 1 stops the import, with nothing written. When PHP does not start cleanly with the new `php.ini`, the import stops with `php_startup_failed` and changes nothing, and the hint names the `php.ini` to import: a warning that PHP gives with the new one, it most times gave with the old one. `phpv update` keeps the backups with the new patch.

### Migration from the PowerShell phpv

`phpv setup` migrates a PowerShell phpv installation that it recognizes; no other command migrates. It recognizes one by any of its artifacts, never by a missing `config\` folder, because `phpv install` and every `ext` and `ini` command create `config\global.toml` on their first write:

- an installed version whose `php.ini` has no `phpv-hash` line and holds a comment line that starts with `; phpv:`, the block that the PowerShell phpv appended;
- `%PHPV_HOME%\composer\composer.bat` or `%PHPV_HOME%\composer\composer`;
- a folder of the user `PATH` that holds `phpv.cmd`, and whose parent holds `phpv.ps1`.

| Item | Where | Migration |
|---|---|---|
| Versions | `versions\<minor>`: the build, and any DLL the user added to `ext` | Kept. |
| `php.ini` of a version | `php.ini-development`, then a block at the end: a comment line that starts with `; phpv:`, `extension_dir` as the absolute path of the version's `ext` folder, `memory_limit = -1`, and `extension=<name>` for each of curl, fileinfo, intl, mbstring, openssl, pdo_pgsql, pgsql, sodium and zip whose DLL the build has. No `phpv-hash` line. | Imported, backed up and regenerated: steps 1 to 3. |
| Leftovers of an interrupted run | `versions\.tmp-<minor>`, `versions\.old-<minor>-<random>`, `versions\.prev-<minor>-<random>`, `.old-composer-<random>`, `bin\.old-composer.exe-<random>` | Removed by the clean-up of every write, which first puts back a `.prev-` folder whose version has no folder. |
| Active version | `current`, a junction to `versions\<minor>` | Kept. |
| Composer | `composer\composer.phar` | Kept: the launcher runs it. |
| Composer launchers | `composer\composer.bat`, `composer\composer` | Deleted: step 5. |
| User `PATH` | `%PHPV_HOME%\current`; the folder of the old command; `%PHPV_HOME%\composer` | `current` stays. The other two leave: step 4. |
| User variable `PHPV_HOME` | Set by the old setup | Kept. |
| The old script | Its own folder, usually outside `PHPV_HOME` | Never touched: phpv names its folder and says it can be deleted. When that folder is `PHPV_HOME` or holds it, phpv names the files `phpv.ps1` and `phpv.cmd` instead: it never calls a folder that holds its own files deletable, whatever way the `PATH` spells it: folders are compared on disk, not as text. |

Each step runs only for what it finds:

1. Import, as [Import](#import) says and without writing yet, every installed version whose `php.ini` has no `phpv-hash` line.
2. While `config\global.toml` does not exist, every directive or extension with the same value in every imported version goes to the global layer, and the rest stays in each version layer. So the global layer gets the extensions the PowerShell phpv turned on, and a hand-added extension in one version stays in that version's layer. When `config\global.toml` exists, every value stays in its version layer.
3. Back up each imported `php.ini` as step 4 of [Import](#import) says, and regenerate every installed version, as [Writing safely](#writing-safely) says, in one change of every layer: nothing is written, no backup included, unless PHP starts with every new `php.ini`. A `php.ini` with a `phpv-hash` line that someone edited by hand stops the migration before anything is written, and the hint says to keep the edits with `phpv ini import` and run `phpv setup` again: `phpv setup` has no `--force`.
4. Remove from the user `PATH` the folder of the old command and `%PHPV_HOME%\composer`, as [The user PATH](#the-user-path) says. phpv's own `bin` and `current` never leave, even when the old command sits in `bin`.
5. Delete `composer\composer.bat` and `composer\composer`.

After the migration, `php -m` and `ini_get_all()` of every version match the values before it. A second `phpv setup` recognizes nothing, and migrates nothing.

### Update

`phpv update` no longer copies `php.ini`. It regenerates it from the new base and the layers. DLLs added by hand to `ext` are still copied to the new patch until sub-project 2 manages them. [phpv update](#phpv-update) has every step.

## Composer

### The launcher

`phpv setup` copies the phpv binary to `%PHPV_HOME%\bin\composer.exe`, and so does every command that installs or updates Composer when `bin\composer.exe` does not exist ([Install and update](#install-and-update)). The binary is the launcher when the name of its executable, without `.exe` and without case, is `composer`. The launcher reads none of its arguments: it runs `<PHP> %PHPV_HOME%\composer\composer.phar <arguments>`, passes the console through, and returns Composer's exit code.

- **The right PHP.** The launcher never searches the `PATH` for `php`. In this spec it uses `%PHPV_HOME%\current\php.exe` by absolute path. Sub-project 3 makes the same launcher read `.php-version`.
- **As a shell runs it.** PHP gets the launcher's environment, with `COMPOSER_HOME` set to `%PHPV_HOME%\composer` over any value it had ([Global packages](#global-packages)), and reads its `php.ini` as it does when `php` runs from a shell, so `composer` and `php` behave alike. Only phpv's own runs of PHP, which check a `php.ini`, leave out `PHPRC` and `PHP_INI_SCAN_DIR`.
- **The console.** PHP gets the console of the launcher, so Composer's colors and questions work.
- **Errors.** Without `current\php.exe`, the launcher stops with exit code 1 and says that no PHP version is active, with `phpv use` as the way out. Without `composer.phar`, it stops with exit code 1 and names `phpv install composer`. Both read like every phpv error, in the user's language, as text: the launcher has no `--json`.
- **Ctrl+C.** The launcher ignores Ctrl+C and lets PHP handle it, so Composer stops cleanly and no "Terminate batch job" question appears. Go's `os/signal` documents that a Windows program that calls `Notify` for `os.Interrupt` does not exit on Ctrl+C (pkg.go.dev/os/signal, section Windows).
- **Every shell.** cmd, PowerShell and Git Bash all find `composer.exe`.
- **Stale copy.** Before a command runs, phpv compares `bin\.launcher-version` with its own version, and copies itself again as `phpv setup` does when they differ. It does nothing when `bin\composer.exe` does not exist, when phpv runs as the launcher, when the command is `phpv setup`, which copies the launcher itself, or `phpv doctor`, which changes nothing, or when its own version is not a release: a release is exactly `vMAJOR.MINOR.PATCH` with no leading zero, as `phpv --version` prints it in a build from a tag, so a pseudo-version or `(devel)` is not. The `--help` flag, an error in the flags or the arguments, and the text of a double click stop before the command runs, so they refresh nothing. A copy that fails, because Composer is running, is tried again at the next command and never stops the command, and phpv does not wait for that Composer to end; `phpv doctor` reports a stale launcher. So a Scoop upgrade refreshes the launcher on the next `phpv` command.

### Install and update

Composer lists its releases at `https://getcomposer.org/versions`: a JSON object whose `stable` array holds the newest release of each supported line, each with its `version` and its `path`, like `/download/2.11.4/composer.phar`. The checksum of a release is at its path plus `.sha256sum`, as `<SHA-256>  composer.phar`. On 2026-12-10, `stable` held 2.11.4 and the LTS line 2.2.34, and a `.sha256` file existed only for the `latest-*` paths.

- **`phpv install composer`.** When `composer.phar` exists, it says so, names `phpv update`, and downloads nothing. Otherwise it reads the release list, takes the highest version in `stable`, downloads its file, checks it against its checksum, and writes `%PHPV_HOME%\composer\composer.phar`.
- **The update.** `phpv update` without a version updates Composer when `composer.phar` exists, and leaves it out otherwise:
  1. Read the installed version: run the active PHP, with its `php.ini`, on `composer.phar --version --no-ansi`, and take the version from the stdout line `Composer version <version> ...`, which Composer's `Application::getLongVersion` prints. The version is unknown when no version is active, when PHP or Composer fails, or when it is not `MAJOR.MINOR.PATCH` with an optional `-` suffix.
  2. Choose the target in `stable`: the release with the installed version's major and minor, so a user who chose the LTS line with `composer self-update --2.2` stays on it. Otherwise, or when the version is unknown, the highest version.
  3. Composer is up to date when the installed version is the target's or newer, where a version with a suffix, like `2.12.0-RC1`, is older than the same version without one; or when the SHA-256 of `composer.phar` is the target's checksum. Otherwise, download the target as install does, and replace the file.

  So a preview newer than the latest stable stays, a damaged `composer.phar` is replaced, and a snapshot, whose version is a commit, becomes the latest stable.
- **Writing.** The install and the update hold the lock of the phpv folder, write beside `composer.phar`, and rename it in one atomic step once its checksum matches. A new file that still cannot take the place of `composer.phar` after the retries of busy files ([Errors](#errors)) stops `phpv install composer` with exit code 1: the message says that Composer may be running, and the old file stays.
- **`phpv install`** offers Composer when `composer.phar` is missing, after the VC++ runtime. Yes installs it as `phpv install composer` does. With no terminal, or with `--json`, it asks nothing and installs only with `--yes`. A failure prints a warning and never changes the exit code.
- **`phpv update`** prints a failure of the update as a warning, which never changes the exit code.
- **The launcher with Composer.** `phpv install composer`, and the Composer of `phpv install <version>` and `phpv update`, copy the launcher as `phpv setup` does when `bin\composer.exe` does not exist, once `composer.phar` is in place: downloaded, already there, or up to date. A download or an update that fails copies nothing. So `composer` works at once in any open terminal whose `PATH` holds `bin`, with no new terminal and no `phpv setup`. The copy prints no line of its own and adds nothing to `--json`. A copy that fails stops `phpv install composer` with the error of the file, and is a warning of `phpv install <version>` and `phpv update`, which never changes their exit code. An existing `bin\composer.exe` stays as it is: only the stale copy of [The launcher](#the-launcher) refreshes it.
- `composer self-update` keeps working, because the phar is writable.

### Global packages

Decided on 2026-12-19 ([D6](#d6-phpv-manages-composer-and-starts-it-with-a-native-launcher)). Composer keeps the global packages of a user in its home folder: `composer global require laravel/installer` adds the package to the `composer.json` of that folder, installs it in its `vendor`, and puts its command, `laravel`, in `vendor\bin`, as a `.bat` that runs the `php` of the `PATH` ([the research](../research/composer-global-packages.md)). phpv makes that folder its own:

- **The home.** The launcher sets `COMPOSER_HOME` to `%PHPV_HOME%\composer` in the environment of the PHP it starts, over any value it had, and changes nothing else. So Composer keeps there the global `composer.json`, `composer.lock`, `vendor`, `auth.json` and `config.json`, and its cache in `cache`. phpv reads nothing of `%APPDATA%\Composer`: a token or a setting that another Composer saved there is saved again with `composer config --global`.
- **The commands.** The `.bat` of a global command runs the first `php` of the `PATH`: `current\php.exe`, so it runs with the active PHP and follows `phpv use`, unless another PHP comes first. `phpv doctor` then says that the other PHP runs those commands too. `phpv setup` puts `composer\vendor\bin` in the user `PATH` right after `current`, also before the folder exists: Windows looks for a command in the folders of the `PATH` when it runs, so a terminal opened after `phpv setup` finds a command that a later `composer global require` adds, with no restart. phpv sets no `COMPOSER_BIN_DIR`.
- **What phpv counts.** The global packages are the keys of `require` in `composer\composer.json` that name a package, that is that hold a `/`, in their order there; `php`, `ext-*` and the other platform names are none. A `composer.json` that is missing or is not valid JSON has none.
- **What the full screen does with them.** The tab Composer lists them with their installed version, with whether each one is up to date, as `composer global outdated` says. It adds one found on packagist.org with `composer global require`, updates one with `composer global update <name>`, or with `composer global require <name>` when the new version is not one that `composer.json` asks for, after a question, and removes one with `composer global remove <name>`. It runs them as the launcher does, so it does what the user would type, and it never stops Composer halfway: leaving the screen waits for it.
- **One lock for every version.** Composer resolves the global packages for the PHP that runs it, and the platform check of their autoloader stops a global command under a PHP below the highest one that a package asks for, with exit code 104 ([runtime](https://getcomposer.org/doc/07-runtime.md)). `composer global update` under the active PHP takes them to versions for it, and the tab Composer says so when the active PHP is below that floor.

### phpv uninstall composer

Composer is installed when `composer.phar` exists, for every command of phpv. The files `auth.json` and `config.json` of `%PHPV_HOME%\composer` hold the credentials and the settings of the user, and stay ([D24](#d24-quitar-composer-conserva-las-credenciales)).

1. When `bin\composer.exe` does not exist and the folder `composer` holds nothing but those two files, or does not exist, stop with exit code 1, say that Composer is not installed, and name `phpv install composer`. Anything else is there to remove, even without `composer.phar`.
2. Hold the lock of the phpv folder, and count the global packages, as [Global packages](#global-packages) says.
3. Set aside `bin\composer.exe`, and then every entry of the folder `composer` but the files `auth.json` and `config.json`, whatever the case of their names, into a folder `.old-composer-<random>` of the phpv folder. Those two never move, so no interruption can lose them. Without either, the folder `composer` leaves too. When Windows refuses a move, because Composer or a global command runs, put back what moved, stop with exit code 1, and say to close Composer: it stays whole.
4. Remove `bin\.launcher-version` and what was set aside. A set-aside entry that a process still holds stays for a later run, as [Set-aside folders](#set-aside-folders) says, and a later clean-up of the phpv folder removes it.
5. Keep the `PATH` entry of `composer\vendor\bin`: `phpv setup` owns it, and a folder that does not exist costs a terminal nothing.

It prints `DONE` with how many global packages left with it, `Composer removed, with its 3 global packages.`, or `Composer removed.` with none, and a faint line with `phpv install composer` ([its drawing](screens/uninstall-composer.txt)). When a file stayed, a faint line before that one names it ([its drawing](screens/uninstall-composer-kept.txt)). `--json` gives `{"global_packages": ["laravel/installer", "phpstan/phpstan"], "kept": ["auth.json", "config.json"]}`, each an empty list with none. `phpv install composer` uses the files that stayed.

### phpv sync

What `phpv sync` turns on. [terminal.md](terminal.md#phpv-sync) has its window, how it chooses a PHP, and what it prints.

1. Read the project in the current folder: the `ext-*` keys of `require` and `require-dev` in `composer.json`, and of `platform`, `platform-dev` and the `require` of each package in `packages` and `packages-dev` in `composer.lock`. One of the two files may be missing; with neither, stop with exit code 1. A file that is not valid JSON stops with exit code 1 and names the file. A name is the key without `ext-`, in lowercase; `zend-opcache` is `opcache`, the name of its DLL. A name with a character other than ASCII letters, digits, `_`, `.` and `-` names no extension: phpv skips it, so no text of a project reaches the terminal raw. Composer accepts a project without an extension that a package of `composer.lock`, or `composer.json` itself, names in `provide` or `replace`, as a polyfill does, or that `config.platform` sets to a version, as a project on Windows does with `ext-pcntl` ([platform](https://getcomposer.org/doc/06-config.md#platform)). When the build has no DLL of such a name, the project does not ask for it.
2. The target is the active version, and no other: phpv writes its layer and its `php.ini`, and reads and writes nothing of the rest. With no version installed, stop with exit code 1 and suggest `phpv install`.
3. A name is built into the version when its `php -n -m` lists it, read as Composer names extensions: in lowercase, with spaces as `-`, like `json`, `ctype` or `tokenizer`. There is nothing to turn on for it.
4. The pending names are the ones that the version has a DLL for, that its layer does not turn off, and that no layer turns on. The window saves the ones that the user leaves marked, with whatever else they changed in its two lists; without the window, phpv turns them all on. They go in the layer of the version, as `phpv ext enable --php` writes them. A run where some name has a DLL also finishes a `php.ini` that a failed rename left.
5. PHP checks the new `php.ini` before phpv writes, as [Writing safely](#writing-safely) says. A name that this run turns on and that a startup line says PHP could not load ([Versions](#versions), an extension that does not load) is left out: phpv takes it out of the change and checks again, until PHP starts clean or a check names no such name. It then writes the rest, says which names it left out, with PHP's line for each, and ends with exit code 1. Any other startup problem, like a name that was on before and does not load, or a setting that PHP refuses, stops the change with nothing written, also when no name is left to turn on. A run that turns on nothing starts no PHP, as step 7 of [Writing safely](#writing-safely) says, so an extension that was on before and does not load gets a warning, and stays. With `--json`, the document lists them in `not_loaded`, each as `{"name": "pdo_firebird", "version": "8.5", "reason": "<PHP's line>"}`, sorted by name; the list is empty when every name loaded.
6. For each name that is neither built in nor has a DLL, say where it comes from: from PECL, when PECL publishes DLLs of it for Windows; from nowhere, for the four extensions that Windows does not have; or that phpv does not know the name. The names of PECL are a list inside phpv, read from [its releases](https://downloads.php.net/~windows/pecl/releases/). Sub-project 2 installs those. They do not change the exit code.
7. Without the window, when the active PHP does not meet the project, steps 4 to 6 do not run: the command writes nothing and ends with exit code 1, as [terminal.md](terminal.md#without-the-window) says.

### Another Composer in the PATH

`phpv doctor` reports any other `composer` that wins over `%PHPV_HOME%\bin` in the `PATH`, like one from Composer-Setup in the system `PATH`, and explains how to remove it. Windows puts the system `PATH` before the user `PATH`, so phpv cannot win by order alone.

## Terminal UI

The [full screen](terminal.md#the-full-screen) has five tabs. This section owns what two of them do, Extensions and Settings; [terminal.md](terminal.md#extensions-and-settings) owns how they look.

- **What they list.** Every extension and every directive of the installed versions, the rows of [`phpv ext list`](#extensions) and of [`phpv ini list`](#settings), with the state or the value that each PHP uses. Extensions go by name. Directives go in the sections of the PHP manual, and each row has its line of the manual ([D20](#d20-sections-and-descriptions-from-the-php-manual)). With no version installed there is nothing to list, and the tab says that a version is installed in Versions.
- **The scope.** Both tabs share it: every version, which is where the screen opens, or one installed version. What the user marks, edits or removes is for the scope. When its version is uninstalled, the scope is every version again.
- **Every version** shows what a version without a setting of its own uses:
  - **A directive:** the value of the newest version whose PHP knows it and where the user did not set it for that version alone. With none, the value that the user set for every version, as they wrote it; with none either, nothing.
  - **An extension:** built in, when it is in every version that has it. Otherwise, its state in the newest version that has it, does not build it in, and where the user did not set it for that version alone. With none, what the user said for every version, or off.
  - **The versions that differ** follow, grouped by what they have, newest first.
- **One version** shows what its PHP uses, and who sets it: the user, for every version or for that one alone, or PHP.
- **Changes wait.** `space` asks for the other state of an extension, `enter` edits a value in its cell, and `delete` removes what the user set for the scope. Nothing is written until `ctrl+s`. A change is of its row and its scope, and it stays when the user goes to another tab, another scope or a search. A change of every version shows in each version that has none of its own, because it reaches them when it is saved. An extension that is built in, or that a version does not have, cannot be marked, and a `WARNING` says why. A value with a line break or a double quote, and `extension_dir`, are refused, as `phpv ini set` does, and the editor stays open.
- **One step saves them.** `ctrl+s` makes one change with everything that waits in both tabs, so each version is checked once, with all of it, as [Writing safely](#writing-safely) says, and nothing is written unless every check passes. In the settings of one version, an extension follows the rule [A version layer stays small](#extensions). Then the tabs read again. When nothing was written, the changes still wait. With nothing to save, `ctrl+s` writes again each `php.ini` that is [behind](#writing-safely), or says that there is none.
- **A check that fails** shows the exact `PHP Startup` line, or the error that stopped the change, and writes nothing. A `php.ini` edited by hand opens a question ([D26](#d26-la-pantalla-pregunta-antes-de-pisar-un-phpini-editado-a-mano)). Every hint says what to do in the screen and names no command, since a user who leaves to follow one would lose their changes. An error that phpv did not expect also shows its error chain, as `--verbose` prints it.
- **Terminals.** Windows Terminal, and the classic console of Windows 10 and 11.
- **One path for changes.** The screen never writes files. It asks `phpini` for the same edits as `phpv ext enable` and `phpv ini set`.

## Messages and languages

- **Translation files.** Every text the user reads lives in `internal/i18n/locales/<language>/<package>.toml`, like `locales/es/versions.toml`, and the binary embeds the folder ([D14](#d14-texts-live-in-translation-files-one-folder-per-language)). A file holds flat `name = "text"` lines, strings only, and comments for the translator. Code reads a text by its key, `<package>.<name>`, like `versions.install_done`, through `internal/i18n`.
- **Arguments.** A text takes its values through `fmt` verbs, like `%s` or `%d`, and may reorder them with explicit indexes, like `%[2]s`.
- **Languages.** A list in `internal/i18n` names the languages phpv speaks, by their two-letter ISO 639-1 code: `en` and `es` ([D8](#d8-two-languages)). English comes first: it is the fallback, and the reference that every other language is checked against.
- **Adding a language.** Copy `locales/en` to `locales/<code>`, translate every text, and add the code to the list. No other code changes. `README.md` and `README.es.md` list the new code beside `PHPV_LANG`.
- **A test** checks every language of the list against English: the same files, the same keys, and the same arguments and commands in each text. It fails, too, on a folder whose language is not in the list, and on a value that is not a string.
- **Gaps.** A text missing in a language falls back to English. A key missing in English prints the key itself, so a gap shows in a test and never stops a command.
- **Plural forms.** A text that counts something has two keys, `<name>_one` for 1 and `<name>_many` for any other number, 0 included. Both languages of the list need no more. A language with other plural forms brings its own rule with it.
- **Commands in a text.** What is between two backticks is a command that the user can type. phpv prints it in the color of a command and without the backticks ([Blocks](terminal.md#blocks)). The texts of the help have none.
- **Language choice,** first match wins:
  1. `PHPV_LANG`, when its language is in the list. Any other value is ignored.
  2. The first of `LC_ALL`, `LC_MESSAGES` and `LANG` that is not empty, in that order, as POSIX reads them. Git Bash sets `LANG`. Its language chooses itself when it is in the list; any other value chooses English.
  3. The Windows user UI language, when its language is in the list.
  4. English.

  The language of a value is its letters before the first `_`, `-`, `.` or `@`, in lowercase: `es_ES.UTF-8`, `es-MX` and `ES` are all `es`.
- **Fixed parts.** `--json` output and its keys are always English, so scripts do not depend on the language. Command names and flags do not change with the language.
- **Started from Explorer.** A double click on `phpv.exe` opens a console that would close at once. phpv shows, for five seconds and in the user's language, that it is a command-line tool, and names `phpv setup` and `phpv --help`.

## Errors

- **Format.** One block to stderr, with what happened and what to do ([Errors](terminal.md#errors)), and exit code 1, or 2 for bad usage, like an unknown flag. With `--json`, the error is `{"error": {"code": "...", "message": "...", "hint": "..."}}` on stdout, the stream of every other `--json` output, so a script reads one stream. A command that writes in several versions prints its whole document once something was written, even when a version fails, and exits with 1: each version has `error`, `null` or the `code`, `message` and `hint` of its failure, with `written` `false`, and no other document follows ([D22](#d22-cada-versión-cuenta-su-resultado)). A failure before the first write prints the error document alone. `code` is stable and English, like `version_active`; `message` and `hint` follow the language, so scripts decide by `code`.
- **A reader that leaves.** When the program that reads the output of phpv through a pipe ends first, as `head` does, phpv drops the rest, finishes its work and exits with the code it would have had.
- **No partial state.** Versions, `php.ini`, `composer.phar` and `self-update` are written to a temporary path and renamed in one step. A `.tmp-*` or set-aside folder left by an interrupted run is removed on the next run. One exception: `phpv self-update` and the launcher copy write in `bin` without the lock, so a `.tmp-*` entry of `bin` that changed less than one minute ago may still be theirs, and stays for a later run. `--verbose` names each entry that a clean-up leaves, and why; the full screen shows no such line, which would land in what it draws.
- **Ctrl-C while a file downloads** ends the command with code `interrupted` and exit code 1: phpv erases the bar, removes what it downloaded, lets go of the phpv folder, and says that the user cancelled the download. No other source is tried, and `phpv update` goes on to no other version. At any other moment Ctrl-C ends phpv at once, and the next run removes what it left.
- **Busy files.** A rename that Windows refuses with access denied or a sharing violation, as an antivirus scanning a new `php.exe` causes, is tried again for up to 2 seconds before it fails, as Go's own tools do on Windows.
- **Read-only files.** A layer file, a `php.ini` or a Composer launcher that phpv would replace and that is read-only, which on Windows is the read-only attribute, is no busy file: phpv does not wait for it. The command stops with code `file_read_only` and exit code 1, names the file, and says to clear its read-only attribute and to run the command again.
- **Files that cannot be written.** A file that this machine does not let phpv write, as on a full disk, in a folder that refuses the user, or over a program that holds it, stops the command with code `write_failed` and exit code 1. The message names the file. No other source of a download is tried, because the file would fail there too.
- **Lock.** Commands that write take `%PHPV_HOME%\.lock`. A second writer waits up to 10 seconds, then stops with a message that names the lock. The lock is an exclusive lock on the file, and the system releases it when its process ends, even in a crash, so a lock never outlives its run.
- **Network.** Every download has a timeout and up to 3 retries with backoff. Proxies come from `HTTPS_PROXY` and `NO_PROXY`.
- **Size bounds.** A file download stops past 512 MiB, and the extraction of a build past 2 GiB, far above any real build: on 2026-12-14 the largest zip of `win-releases.json`, PHP 8.6.0, was 37.82 MB, and an installed PHP 8.5 folder measured 99 MB. A download past its bound is a failed download from that source, with nothing left on disk, and is not tried again from it. An extraction past its bound stops with code `build_too_large` and exit code 1, and removes the staging folder: the message names the zip as the PHP project publishes it and the bound, and the hint says to report it.
- **Checksums.** Builds are checked as [Checksums](#checksums) says. Composer is checked against the `.sha256sum` of its release.
- **VC++ runtime.** Checked, and offered when missing or old, as [The VC++ runtime](#the-vc-runtime) says.

## Distribution

### Releases

A tag `vX.Y.Z` starts the release workflow. Versions follow SemVer and start at `v0.1.0`. Only a tag that is a release, exactly `vMAJOR.MINOR.PATCH` with no leading zero, publishes: the release job stops any other `v*` tag, like `v0.1.0-rc.1`, before it publishes anything.

- GoReleaser builds `phpv.exe` from the tag for Windows on `amd64` and `arm64`, and publishes:
  - `phpv_<version>_windows_amd64.zip` and `phpv_<version>_windows_arm64.zip`, each with `phpv.exe`, `LICENSE` and `NOTICE`, where `<version>` is the tag without its `v`;
  - `checksums.txt`, with the SHA-256 of each zip and of `install.ps1`, so the signature of `checksums.txt` covers the install script too;
  - `checksums.txt.sigstore.json`, the cosign bundle that signs `checksums.txt`, keyless, with the identity of the release workflow;
  - `install.ps1`, the install script;
  - `phpv.json`, the Scoop manifest, which points at the two zips of the release with their SHA-256.
- The release is the tag whose push started the workflow, also when its commit carries another tag: the release job gives GoReleaser that tag in `GORELEASER_CURRENT_TAG`.
- After GoReleaser published the release, the release job attests the build provenance of every file that `checksums.txt` names, with `actions/attest`, so `gh attestation verify <file> --repo joalvm/phpv` checks a downloaded zip or `install.ps1`. An attestation that fails ends the run red and leaves the release published, with its `checksums.txt` signed by cosign as before.
- Linux and macOS binaries are compiled in CI but published only after sub-project 4.
- The `phpv.exe` of a release carries the tag as its module version, which `phpv --version` prints. A release whose binary does not fails before it publishes anything, and the snapshot build of every pull request fails when its binary carries no version.
- The changelog comes from Conventional Commits: `feat` under Features, `fix` under Fixes, and the rest under Other. The release notes end with a line that points to GitHub Sponsors, as the Sponsor button of the repository and both READMEs do.
- GoReleaser writes the Scoop manifest, the release publishes it, and no repository receives it, so the release needs no token beyond its own. When Scoop installs phpv, the manifest prints a line that says to run `phpv setup`: the Scoop manifest of GoReleaser has no field for notes.

### Install

- **Scoop (recommended):** `scoop install https://github.com/joalvm/phpv/releases/latest/download/phpv.json`. Scoop keeps that URL, so `scoop update phpv` reads the manifest of the latest release. `scoop search` does not find phpv until an official bucket lists it ([D10](#d10-scoop-and-an-install-script-first-winget-next)).
- **WinGet**, once `microsoft/winget-pkgs` lists the package: `winget install joalvm.phpv`, then `phpv setup`, since a portable package of WinGet runs nothing after it installs.
- **Script:** `irm https://github.com/joalvm/phpv/releases/latest/download/install.ps1 | iex`. It runs in Windows PowerShell 5.1, the shell of most `irm | iex`, and in PowerShell 7, with TLS 1.2 on.
  - It reads `checksums.txt` of the latest release, and picks the zip of the machine's architecture: `amd64` or `arm64`, from `PROCESSOR_ARCHITEW6432` when it is set, else from `PROCESSOR_ARCHITECTURE`. Any other architecture stops it.
  - It downloads that zip and checks it against `checksums.txt`. A mismatch, a missing zip or a failed download stops it before it writes anything.
  - A download that starts on `https` stays on it: a redirect to an address that is not `https` stops the script before it asks that address for anything, and the error names the address.
  - It puts `phpv.exe` in `%PHPV_HOME%\bin`, or in `%LOCALAPPDATA%\phpv\bin` when `PHPV_HOME` is not set, and runs `phpv setup`.
  - It never calls `exit`, which would close the shell that runs `irm | iex`. A failure throws an error instead, and a `phpv setup` that exits non-zero is such a failure.
  - Its few lines are in English, the one exception to [D14](#d14-texts-live-in-translation-files-one-folder-per-language): phpv's translations come with phpv, and `phpv setup` prints the rest in the user's language.
  - It replaces a `phpv.exe` that runs by renaming it to `phpv.exe.old`, as `phpv self-update` does. When a phpv that still runs holds the `phpv.exe.old` of an earlier update, the script stops before it moves anything: the error names that file, and says to close the phpv that runs and to run the script again.
  - `PHPV_RELEASES_URL` replaces `https://github.com/joalvm/phpv/releases`, for tests and mirrors.
  - `PHPV_INSTALL_RETRY_MS` replaces the 150 milliseconds that the script waits between two tries of a move that Windows refuses, for tests. A value that is not a whole number from 0 up stops the script before it downloads anything, and the error names the variable.

`phpv setup` takes no argument, and runs these steps in order. Each one changes only what is missing, so a second run changes nothing and says so.

1. Put `%PHPV_HOME%\bin`, `%PHPV_HOME%\current` and then `%PHPV_HOME%\composer\vendor\bin` at the front of the user `PATH`, the last one also when it does not exist yet ([Global packages](#global-packages)), and save `PHPV_HOME`, as [The user PATH](#the-user-path) says, with one `WM_SETTINGCHANGE` broadcast at the end, only when something changed.
2. When Composer is installed, that is when `composer\composer.phar` exists, copy the running phpv binary to `%PHPV_HOME%\bin\composer.exe`, beside it and renamed in one step, and write phpv's version to `bin\.launcher-version`. A `composer.exe` that Windows keeps in use stops `phpv setup` with exit code 1, and names Composer to close.
3. Migrate a PowerShell phpv installation, as [Migration from the PowerShell phpv](#migration-from-the-powershell-phpv) says.
4. Warn about every other `php` program, like `php.exe` or `php.bat`, that the `PATH` of the running process finds outside `PHPV_HOME`, with its path: Windows puts the system `PATH` before the user `PATH`, so such a PHP wins. `phpv doctor` explains how to remove it. A program is inside `PHPV_HOME` when a folder above it is the `PHPV_HOME` folder itself, by its file and whatever its spelling, so an 8.3 short name of phpv's own PHP is not another PHP.

It ends by saying that terminals opened before it keep the old `PATH`.

### Self-update

- **Installed by Scoop:** the executable sits below a folder `apps\phpv` whose parent also holds `shims`, which is true of every Scoop root: the default one, a custom `SCOOP` folder and the global one. `phpv self-update` says to run `scoop update phpv`, downloads nothing, and exits 0.
- **Installed by WinGet:** an uninstall entry below `Software\Microsoft\Windows\CurrentVersion\Uninstall`, in `HKCU`, or in either view of `HKLM`, has a `WinGetPackageIdentifier` and an `InstallLocation` that holds the running executable, after the symbolic link of WinGet's `Links` folder is followed. WinGet writes that entry for every portable package; for a zip, it records no other path of the program, and `winget install --location` may put the package in any folder. `phpv self-update` says to run `winget upgrade --id <identifier>`, downloads nothing, and exits 0: WinGet compares each file of a package with the SHA-256 it recorded, and refuses to upgrade one that changed.
- **Not a release:** a phpv whose version is not a release, like `(devel)` or a pseudo-version ([The launcher](#the-launcher)), cannot tell which release is newer. It stops with `not_a_release` and downloads nothing.
- **Installed by the script, or by hand:**
  - phpv reads `checksums.txt` of the latest release, under `releases/latest/download`, and takes the version and the SHA-256 of the zip of its architecture. Without that zip, or with a zip that holds no `phpv.exe`, it stops with `no_release_build`. When that version is not newer than its own, it says it is the newest release and writes nothing.
  - It downloads the zip, checks it against `checksums.txt`, and takes `phpv.exe` out of it, beside the running executable. A new `phpv.exe` that is no Windows program for the architecture of the running phpv, by its PE header, stops the update with `no_release_build`, with the running one untouched. Windows does not let a running executable be overwritten, so phpv renames itself to `phpv.exe.old` and puts the new one in its place. Until the new one is in place, a failure leaves the old one where it was. phpv never waits with no `phpv.exe` in the folder: while Windows refuses the new file as busy, the old one goes back to its name before each wait. A temporary file that another program still holds once the new one is in place, as an antivirus does with the zip, stays and does not fail the update: `--verbose` names it.
  - Before it downloads the zip of a newer release, phpv checks that it can create a file beside the running executable. When it cannot, as in a folder that needs administrator rights, it stops with `folder_not_writable` and exit code 1: the message names the folder, and the hint says to run the command from a terminal that may write there, or to install phpv with the install script, which puts it in the phpv folder.
  - It then refreshes `bin\composer.exe` from the new `phpv.exe`, as the refresh before every command does, so a missing launcher stays missing. A launcher that Composer keeps in use does not fail the update: the next phpv command copies it.
  - Every later phpv command but `phpv doctor`, which changes nothing, deletes `phpv.exe.old`, and the temporary files beside the executable that a stopped update left more than one minute ago. It leaves the file when a phpv started before the update still runs from it. While such a file remains, a new update stops with `phpv_in_use` before it downloads anything.
- **Output:** `phpv updated from v0.1.0 to v0.1.1`, `phpv v0.1.1 is the newest release`, or the Scoop or WinGet line. With `--json`: `{"scoop": false, "winget": false, "current": "v0.1.0", "latest": "v0.1.1", "updated": true, "launcher_copied": true}`, where `latest` is `null` when Scoop or WinGet installed phpv.

## Testing

| Level | What it covers | Where it runs |
|---|---|---|
| Unit | `phpini` merge, render, line editor and import; `phpbuild` index parsing from HTML fixtures; `composer.json` and `composer.lock` parsing; the translation files; the boxes and the screen with teatest. Table-driven tests and golden files. | Every OS. |
| Platform | Junction creation and replacement; `PATH` changes. The registry key is injectable, so tests write under a test key, never under the real `HKCU\Environment`. | Windows. |
| Fast end-to-end | The root command, run in-process by the tests of `internal/app`, against a temporary `PHPV_HOME`, a fake `php.exe` built in Go, which answers `-m`, `-r` and `-c` from fixtures, and an `httptest` server that serves the release index and zips. | Every OS; a case that needs Windows behavior, like a junction, sits in a `_windows_test.go` file. |
| Real end-to-end | Downloads PHP 8.4 and 8.5 from downloads.php.net, with a cache, and runs install, use, ext, ini, composer, update and migration. | Windows, on every pull request that changes Go code, every night, and before a release. |

Coverage is reported on every run. CI fails if it drops under 85 % in any feature package, in `phpbuild` or in `platform`, or if one of them brings no coverage. It finds the feature packages by their commands, so a new one enters the gate with its first command. The coverage comes from the same `go test -race` run on Windows: CI never runs the suite twice for it.

Tests stay fast as phpv grows: a program that tests run, like phpv itself or the fake `php.exe`, is built once and reused, never once per test, and a wait that production counts in seconds is a parameter that a test sets in milliseconds. The `go-testing` skill holds how tests are written.

What phpv reads from outside has a fuzz test: the release index, a layer file, a `php.ini` to import, `composer.json` and `composer.lock`, Composer's list of releases, and `checksums.txt`. Each one proves that its parser ends with a result or an error for any input, never with a panic. `go test` runs their seeds as plain tests, and CI finds each one in the code and fuzzes it for a short fixed time; the `go-testing` skill says where they live and for how long.

## CI and repository protection

### Workflows

- **`ci.yml`**, on every pull request and on demand (`workflow_dispatch`). On the push to `main` only when `go.mod` or `go.sum` changes: the ruleset requires a branch up to date with `main` before it merges, so the pull request already tested the tree the squash lands, and that one run exists for the caches below.
  - lint: `go tool golangci-lint fmt --diff` with no output, `go vet`, `go tool golangci-lint run` for both `GOOS=windows` and `GOOS=linux`, each on a runner of that system because `go tool` builds a tool for `GOOS`, so every file behind a build tag is linted, `go tool deadcode -test ./...`, `go tool govulncheck ./...` and `go tool actionlint`;
  - `go test -race ./...` on `windows-latest`, with the fast end-to-end tests and the coverage gate, in one run;
  - the portable packages and a cross-compile on `ubuntu-latest` and `macos-latest`;
  - the fuzz tests, each for a short fixed time, on `ubuntu-latest` ([Testing](#testing));
  - `goreleaser check` and a snapshot build, from the release plan on;
  - the binaries of that snapshot, on `windows-latest` and `windows-11-arm`: each one runs, and Microsoft Defender finds nothing in it;
  - a final job named `ci` that passes only when every other job passed, and fails when one failed, was cancelled or was skipped. The ruleset on `main` requires this one name, so adding a job never touches the ruleset.
  - **Caches.** Each job keeps a Go cache of its own, keyed on the dependency files: the lint jobs keep the tools that `go tool` builds, and the test jobs keep their test builds. With one cache per system, the job that saved it first decided its content for every job, and the lint jobs rebuilt golangci-lint, about a minute, on every run. A pull request restores the caches of `main`, but the caches it saves stay in its own scope, so the run on `main` after a change of `go.mod` or `go.sum` is the one that saves the caches every later pull request restores.
- **`e2e-real.yml`**, on every pull request that changes Go code, every night, on demand, and from `release.yml`. It catches a change in downloads.php.net early, and a change of phpv that breaks a real PHP before it merges. The ruleset does not require it: a required check with a path filter would leave a pull request that changes only documents waiting forever.
- **`release.yml`**, on a `v*` tag: the real end-to-end tests first, then GoReleaser and cosign, which publish the release with its Scoop manifest, and then the attestation of its files. The snapshot build of `ci.yml` checks that manifest too, since a release without it would stop after it created a draft. Once `microsoft/winget-pkgs` lists phpv, GoReleaser also opens the pull request of the version there; a failure of it never undoes the release.
- **`release-verify.yml`**, called by `release.yml` after it publishes, and on demand with a tag: a clean Windows installs the release with the install script and with Scoop, and updates to it from the release before. A red run never rewrites a release: the fix is a newer one.
- **`codeql.yml`**: CodeQL for Go, on pull requests and pushes to `main` that change Go code, and weekly. The push to `main` is no repeat: the alerts of `main` come only from an analysis of `main`.
- **`go-version.yml`**, weekly and on demand: raises the `go` line of `go.mod` to the latest release, as [D12](#d12-always-the-latest-go-and-dependencies) says, in a pull request of its own. A pull request opened with the workflow token starts no workflow, so `go-version.yml` starts `ci.yml` on its branch through `workflow_dispatch`. The repository setting "Allow GitHub Actions to create and approve pull requests" is on.
- **Dependabot**: weekly for Go modules, tools included, and GitHub Actions.
- **Workflow security:** actions are pinned by commit SHA, with the version in a comment; the default token permission is `contents: read`. A job gets more only when it needs it: the release job `contents: write`, `id-token: write`, `attestations: write` and `artifact-metadata: write`, the `go-version.yml` job `contents: write`, `pull-requests: write` and `actions: write`, and the CodeQL job `security-events: write`.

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
- **Q4. Authenticode signing.** An unsigned Go binary can trigger SmartScreen or a false positive in Defender. A certificate costs money. Scoop mostly avoids the problem. WinGet scans each version it accepts with antivirus engines and with Defender, and a detection blocks that version.
- **Q5. Composer 2.2 LTS (sub-project 5).** Until then, phpv installs the latest stable release. On a PHP older than 7.2.5, Composer itself stops with a clear message, which the launcher passes through: "Composer 2.3.0 dropped support for PHP <7.2.5 … use Composer 2.2 LTS via "composer self-update --2.2"" (`bin/composer`, checked 2026-12-10). A 2.2 chosen that way stays on its line with `phpv update`.
- **Q6. teatest and Bubble Tea v2. Answered on 2026-12-10.** teatest v2, `github.com/charmbracelet/x/exp/teatest/v2` at `v2.0.0-20261206002344-4cc49e817cf1`, whose `go.mod` still names Bubble Tea `v2.0.0-rc.1`, builds and passes with Bubble Tea v2.3.0 on Windows: `NewTestModel`, key presses through `Send`, `WaitFor` on the output, `FinalModel` and `FinalOutput`, five runs green. The screen is tested with teatest, and through its model's `Update` and `View` where a sequence of keys says enough.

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
- **Damaged version:** a version whose folder lacks `php.exe`, or that an interrupted update left only in a `.prev-` folder ([Installed versions](#installed-versions)). `phpv install <minor>` repairs it.
- **depguard:** a golangci-lint linter that fails when a package imports something its rules deny. phpv uses it to keep imports pointing down.
- **Dependabot:** a GitHub bot that opens pull requests when a dependency or an action has a new version.
- **DLL:** a Windows library file. Each PHP extension for Windows is a DLL in the version's `ext` folder, like `php_gd.dll`.
- **Feature package:** a Go package that owns one user-facing capability, with its use cases, commands and messages, like `versions`.
- **Global package:** a package that `composer global require` installs for the user, not for a project, with its command, like `laravel`. phpv keeps them in `%PHPV_HOME%\composer`.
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
- **Scoop:** a command-line installer for Windows. A manifest tells Scoop where to download an app; Scoop installs one from its URL, or from a bucket, a Git repository of manifests.
- **SemVer:** version numbers `MAJOR.MINOR.PATCH`, where a major change can break users, a minor one adds features, and a patch fixes bugs.
- **SHA-256:** a hash function. Comparing a download's SHA-256 with the published one shows whether the file changed.
- **Tool directive:** a `tool` line in `go.mod`, available since Go 1.24, that pins a Go program used during development. `go tool <name>` runs it at the pinned version.
- **TOML:** a configuration file format of tables and `key = value` lines, made to be read and edited by people.
- **TTY:** an interactive terminal. phpv opens its screen only when stdin and stdout are a TTY.
- **SGR:** the escape sequences that set the color and the weight of text in a terminal, like `ESC[32m` for green.
- **TUI (terminal user interface):** an interactive screen drawn with text inside the terminal.
- **VC++ Redistributable:** Microsoft's runtime libraries that every PHP build for Windows needs. Without them, `php.exe` does not start.
- **WinGet:** the Windows Package Manager, `winget`. Its community repository, `microsoft/winget-pkgs`, lists each package under an identifier, like `joalvm.phpv`.
- **workflow_dispatch:** a GitHub Actions trigger that starts a workflow on demand, on a branch, from the web, the API or another workflow.
- **Your settings:** how phpv names the layers to a user ([D18](#d18-phpv-shows-what-php-loads-not-its-layers)). *Your settings for every version* is the global layer, with its file `config\global.toml`, and *your settings for PHP 8.5* is the layer of 8.5, with `config\8.5.toml`. A value that no layer sets is one that *PHP 8.5 has by default*.
- **Zend extension:** a PHP extension that hooks into the engine, like xdebug or OPcache. `php.ini` loads it with `zend_extension=` instead of `extension=`.

## Acceptance tests

Each line names what proves it: a test, a workflow, or who looked at it and when.

- [x] On a clean Windows 11 user, the install script installs phpv; `phpv install 8.5` works, and `php -v` in a new terminal shows 8.5. *Proof: `release-verify`, job `install script`, on `windows-latest`.*
- [x] `scoop install` from the `phpv.json` of the latest release gives the same result, and `scoop update phpv` moves it to a newer release. *Proof: `release-verify`, job `scoop`.*
- [x] On a phpv that WinGet installed, `phpv self-update` names `winget upgrade --id joalvm.phpv` and downloads nothing. *Proof: `TestSelfUpdate_AWinGetInstallIsLeftToWinGet`.*
- [x] `phpv ext enable gd` turns gd on in every installed version that has `php_gd.dll`, and `php -m` lists gd in each. *Proof: `TestRealPHP_ExtensionsTurnOnAndOffInTheLayersThatCarryThem`.*
- [x] `phpv ext disable gd --php 8.4` turns it off only in 8.4. *Proof: `TestRealPHP_ExtensionsTurnOnAndOffInTheLayersThatCarryThem`.*
- [x] A version layer that turns on a missing DLL stops with an error, and the global layer skips it with a notice. *Proof: `TestExtEnable_ForAVersionRefusesAMissingDLLAlsoOfWhatTheSettingsTurnOn` and `TestSync_SaysEachMissingDLLInOneWarning`.*
- [x] A setting that breaks PHP's startup shows the `PHP Startup` line and leaves `php.ini` unchanged. *Proof: `TestRealPHP_ASettingThatBreaksPHPsStartupChangesNothing`.*
- [x] A hand edit to `php.ini` blocks regeneration until `phpv ini import` or `--force`, and `--force` leaves a copy of it. *Proof: `TestRealPHP_AHandEditBlocksRegenerationUntilImportOrForce`.*
- [x] `phpv ini set` keeps the comments and order of the layer file. *Proof: `TestRealPHP_SettingsKeepTheCommentsAndOrderOfTheLayerFile`.*
- [x] `phpv update 8.5` regenerates `php.ini` from the new base and keeps the layers. *Proof: `TestUpdate_MovesEveryVersionToItsLatestPatch` and `TestUpdate_KeepsTheDLLsAddedByHand`.*
- [x] After migrating from the PowerShell phpv, `php -m` and `ini_get_all()` of every version match the values before migration, and the old `phpv.cmd` is out of the `PATH`. *Proof: `TestRealPHP_SetupMigratesAPowerShellPhpvInstallation`.*
- [x] `composer` runs with the active PHP in cmd, PowerShell and Git Bash, even with another `php.exe` earlier in the `PATH`. Ctrl+C stops it with no batch question. *Proof: `TestRealPHP_ComposerRunsWithTheActivePHPEvenWithAnotherPHPFirstInThePath`; the three shells and Ctrl+C, by hand on 2026-12-27.*
- [x] A Scoop upgrade of phpv refreshes `composer.exe` on the next `phpv` command. *Proof: `TestRefreshLauncher_ACommandCopiesTheBinaryOverAStaleLauncher`.*
- [x] After `composer global require laravel/installer`, `laravel --version` runs in a terminal that was open before, with the active PHP, and with the other one after `phpv use`. *Proof: `TestRealPHP_ComposerGlobalPackagesAsTheScreenChangesThem`; `laravel` with PHP 8.4 and 8.5 in the three shells, by hand on 2026-12-27.*
- [x] `phpv uninstall composer` leaves in `%PHPV_HOME%\composer` only `auth.json` and `config.json`, as they were, or no folder without them; no `bin\composer.exe`; and a `%APPDATA%\Composer` as it was. *Proof: `TestUninstall_KeepsTheCredentialsAndNamesThem`.*
- [x] `phpv sync --yes` in a Laravel project turns on every `ext-*` of `composer.lock` that needs a DLL. *Proof: `TestRealPHP_SyncInALaravelProjectTurnsOnEveryExtensionThatNeedsADLL`.*
- [x] The Extensions tab toggles cells, applies with `ctrl+s`, and writes nothing when a check fails. *Proof: `TestRealPHP_TheScreenSavesAnExtensionWithCtrlS` and `TestRealPHP_TheScreenWritesNothingWhenPHPRefusesTheChange`.*
- [x] Messages appear in Spanish with `PHPV_LANG=es` and in English with `PHPV_LANG=en`. *Proof: `TestRun_ChoosesTheLanguageFromDeps`.*
- [x] A copy of `locales/en` under a new language code, plus that code in the list of languages, makes phpv speak it, with no other change in the code. *Proof: `TestNew_ReadsEveryLanguageOfTheList`; a third language in a copy of the code, by hand on 2026-12-27.*
- [x] Tag `v0.1.0` publishes both zips, `checksums.txt`, the cosign bundle, `install.ps1` and the Scoop manifest `phpv.json`. *Proof: the files of [v0.1.0](https://github.com/joalvm/phpv/releases/tag/v0.1.0), looked at on 2026-12-27.*
- [x] The rulesets block a force push to `main` and a `v*` tag from anyone but the owner. *Proof: the ruleset `release tags`, read on 2026-12-27, and the one of `main`.*
- [x] A direct push to `main` is rejected, the owner's included, and a pull request merges only with squash. *Proof: the ruleset `main` and the settings of the repository, read on 2026-12-27.*

After the first release:

- [ ] CLA Assistant keeps its check red on a pull request until its author signs `CLA.md`.
