# Planes

phpv, el subproyecto 1 de [la spec](../specs/core-and-config.md), se construye en las partes de abajo, en este orden. Las partes 01 a 15 construyeron el primer release. Las 16 a 22 pagaron lo que dejó abierto. Las 23 a 25 construyeron lo que ve un usuario, como lo diseña [terminal.md](../specs/terminal.md). Las 26 y 28 empezaron el rediseño del 2026-12-17: lo que PHP carga en lugar de las capas, y Composer en la carpeta de phpv. Las 27 y 29 a 39 llevan a [v0.3.0](#camino-a-v030). Cada parte se apoya en las que necesita, y ninguna toca una posterior.

- **La parte en curso** es la primera que no está `done`.
- **Los planes de v0.3.0 están todos escritos,** contra el código del 2026-12-22. Al abrir una parte, el orquestador vuelve a leer su plan contra el código que dejaron las anteriores, y corrige lo que no cuadre antes de que empiece el executor.
- **Un plan terminado se borra** cuando la parte se revisa y se cierra. Su entrada queda aquí, marcada `done`, y dice qué entregó.
- **Cómo:** el skill `plan-writing` escribe, revisa y cierra un plan; el skill `plan-execution` lo construye. En los planes en español, Objetivo, Entrega, Pruebas, No hacer y Cierre son Goal, Delivery, Tests, Do not y Close.
- **Dibujos que esperan.** Las pantallas de una parte que todavía no se construye están en [screens](screens), con el formato de [las aprobadas](../specs/screens). El orquestador mueve cada una a `docs/specs/screens` en la rama de su parte, antes de que empiece el executor.

## Camino a v0.3.0

Esta sección sale del índice cuando v0.3.0 esté publicado.

### Orden

Primero los controles, porque hoy la prueba real está en rojo en `main` y detiene cualquier release. Después lo que puede perder datos o mentir, luego el rediseño que falta, y al final el release.

| Parte | Rama | Tareas | Necesita | Puede ir al lado de |
|---|---|---|---|---|
| [27. Controles confiables](27-trusted-checks.md) | `build/trusted-checks` | 5 | — | — |
| [29. Versiones dañadas](29-damaged-versions.md) | `fix/damaged-versions` | 6 | 27 | 31 |
| [30. Un resultado por versión](30-results-per-version.md) | `fix/results-per-version` | 6 | 29 | 31 |
| [31. Composer y promesas](31-composer-and-promises.md) | `fix/composer-credentials` | 4 | 27 | 29 y 30 |
| [32. Ajustes como los lee PHP](32-settings-from-php.md) | `feat/settings-as-php-reads` | 5 | 30 | 33 |
| [33. El proyecto como lo lee Composer](33-project-as-composer-reads.md) | `fix/project-as-composer-reads` | 6 | 30 | 32 |
| [34. Una sola forma de hacer cada cosa](34-one-way-for-each-thing.md) | `feat/one-way-for-each-thing` | 6 | 31, 32 y 33 | — |
| [35. La pantalla para cualquier carpeta](35-screen-for-any-folder.md) | `feat/screen-for-any-folder` | 5 | 34 | — |
| [36. Extensiones y Ajustes con el manual](36-settings-with-the-manual.md) | `feat/settings-with-the-manual` | 6 | 35 | — |
| [37. Paquetes globales](37-global-packages.md) | `feat/global-packages` | 5 | 36 | — |
| [38. La ventana de phpv sync](38-sync-window.md) | `feat/sync-window` | 6 | 37 | — |
| [39. Publicar v0.3.0](39-release-v0.3.0.md) | `build/release-v0.3.0` | 5 | 38 | — |

Dos partes que van al lado comparten solo archivos de textos: la segunda en fusionarse se pone al día con `main` y corre otra vez sus controles.

### Antes de empezar cada parte

- `go version`, en la raíz, dice la versión de `go.mod`. El 2026-12-19 un antivirus puso en cuarentena el `go.exe` de esa versión, que es un falso positivo. Si vuelve a pasar, el executor se detiene y lo dice: no apaga el antivirus ni le agrega una exclusión, que lo decide el dueño.
- La rama del orquestador ya tiene las pantallas aprobadas y la spec al día que dice la entrada de la parte.

### Por aprobar

El dueño aprueba esto antes de que se abra la parte que lo usa. Todo está escrito como propuesta en la spec, o dibujado en [screens](screens).

| Qué | Dónde | Lo usa |
|---|---|---|
| Una versión está instalada cuando tiene su `php.exe`; la dañada se nombra y `phpv install` la repara | [D21](../specs/core-and-config.md#d21-una-versión-está-instalada-cuando-tiene-su-phpexe) | 29 |
| Cada versión cuenta su resultado, y un `php.ini` atrasado se dice | [D22](../specs/core-and-config.md#d22-cada-versión-cuenta-su-resultado) | 30 |
| `--json` nunca acaba en texto | [D23](../specs/core-and-config.md#d23---json-nunca-acaba-en-texto) | 31 |
| Quitar Composer conserva `auth.json` y `config.json`. Cambia lo que [D6](../specs/core-and-config.md#d6-phpv-manages-composer-and-starts-it-with-a-native-launcher) aprobó el 2026-12-19 | [D24](../specs/core-and-config.md#d24-quitar-composer-conserva-las-credenciales) | 31 |
| `phpv sync` le pregunta a Composer qué ve, y no toca nada cuando el PHP no sirve y nadie puede elegir otro | [D25](../specs/core-and-config.md#d25-phpv-sync-le-pregunta-a-composer-qué-ve) | 33 |
| La pantalla pregunta antes de pisar un `php.ini` editado a mano, y todo lo que se pisa deja una copia | [D26](../specs/core-and-config.md#d26-la-pantalla-pregunta-antes-de-pisar-un-phpini-editado-a-mano) | 34 |
| Para leer la rueda, la pantalla lee el mouse: seleccionar texto pide Mayús | Precisión de [D19](../specs/core-and-config.md#d19-every-list-is-whole-and-can-be-searched) | 35 |
| Qué toma phpv del manual de PHP, y el crédito que va en `NOTICE` | Precisión de [D20](../specs/core-and-config.md#d20-sections-and-descriptions-from-the-php-manual) | 36 |
| Con qué orden de Composer se agrega y se actualiza un paquete, y cómo se identifica phpv ante packagist.org | Precisión de [D6](../specs/core-and-config.md#d6-phpv-manages-composer-and-starts-it-with-a-native-launcher) | 37 |

Los dibujos nuevos o cambiados: `list-damaged` (29); `doctor` y `screen-diagnosis`, con dos filas más (29 y 30); `uninstall-composer-kept` (31); `sync-check-refused` (33); `screen-versions`, `screen-versions-installing`, `screen-versions-remove` y `screen-versions-behind` (35); `screen-extensions`, `screen-extensions-changed`, `screen-settings`, `screen-settings-changed` y `screen-settings-edit` (36); `screen-composer`, `screen-composer-adding` y `screen-composer-updating` (37); `sync-settings`, `sync-not-met`, `sync-choose-php-refused`, `sync-installing`, `sync-saved`, `sync-closed`, `sync-plain`, `sync-does-not-load` y `sync-ready` (38). Los demás ya están aprobados.

### Qué corrige cada parte

Una revisión del producto, del 2026-12-22, encontró 16 fallos. Cada uno se comprobó en el código, o con phpv compilado de `main`, antes de escribir su plan. Ninguno era falso; la tabla dice cuáles eran ciertos a medias.

| Fallo | Veredicto | Parte |
|---|---|---|
| Una orden decide qué versiones cambia antes de recuperar la que quedó a medias | Cierto, y más amplio: una versión dañada detiene a todas | 29 |
| `phpv update` puede pisar un `php.ini` de solo lectura | Cierto | 29 |
| Una carpeta vacía cuenta como un PHP instalado, y `phpv use` la activa | Cierto, y peor: puede perderse la única copia buena | 29 |
| Una escritura a medias se cuenta distinto en texto, en `--json` y en la pantalla | Cierto | 30 |
| Después de esa escritura, `sync`, `ext list` y `doctor` dan tres explicaciones | Cierto | 30 |
| `phpv ext enable` dice «ya activa» de una extensión cuya DLL falta | Cierto, y sin `--php` ni siquiera avisa | 30 |
| La pantalla distingue un avance de un resultado por los puntos suspensivos | Cierto en el diseño, menor en sus efectos | 30 |
| Quitar Composer borra las credenciales | Cierto en el daño, aunque era lo aprobado: pide la decisión D24 | 31 |
| Los comandos globales de Composer pueden usar otro PHP | Cierto a medias: Composer los crea así, y phpv lo dice en vez de envolverlos | 31 |
| Algunas órdenes aceptan `--json` y responden texto | Cierto | 31 |
| Los README olvidan una carpeta del `PATH` al desinstalar | Cierto | 31 |
| `phpv sync` dice que está todo cuando Composer rechaza el proyecto | Cierto: los dos se contradicen en seis de los siete casos repetidos, y el otro era el de control | 33 |
| Un proyecto que el PHP no cumple cambia los ajustes de los demás | Cierto | 33 y 38 |
| Una extensión que falta en Windows se manda a buscar a PECL aunque no exista ahí | Cierto | 33 |
| CI no corre todos los objetivos de fuzz | Cierto: 2 de 11 quedaban fuera | 27 |
| La lista de versiones de Composer se lee sin fuzz | Cierto, menor | 27 |

Al repetirlos aparecieron otros que también entran: la prueba real en rojo en `main` y la puerta de cobertura sin `project` (27); `phpv doctor` que no ve un `php.ini` atrasado (30); quien actualiza desde v0.2.0 y no tiene en el `PATH` los comandos globales de Composer (31); y `--force`, que borra la única copia de un `php.ini` editado a mano (34).

### Qué cambió en el orden

| Antes | Ahora |
|---|---|
| 27, ajustes por su nombre | 32, las órdenes; 36, el catálogo del manual, que nace con la pantalla que lo enseña |
| 29, una sola forma de hacer cada cosa | 34 |
| 30, la pantalla | 35, el marco, las versiones y el diagnóstico; 36, Extensiones y Ajustes; 37, Composer |
| 31, `phpv sync` | 33, lo que lee y `--check`; 38, la ventana |
| WinGet y una grabación de la pantalla, sin plan | 39. La grabación pasa a ser una imagen que hacen las pruebas |

### Lo que no entra en v0.3.0

- **Comparar todas las versiones instaladas con un proyecto.** La ventana de `phpv sync` ya dice qué versiones cumplen y qué falta en la activa (38). Decir qué falta en cada una pide arrancar todos los PHP; espera a que alguien lo pida.
- **Explicar por qué un valor no es el que pediste.** phpv dice quién lo fijó (32) y cuándo un `php.ini` está atrasado (30). Una vista de detalle espera un caso que eso no resuelva.
- **Deshacer un cambio.** Nada se pisa sin copia (34). Un historial de cambios es otro producto.
- **Comparar los módulos antes y después de `phpv update`.** Hoy el PHP nuevo se prueba con tu `php.ini` antes de reemplazar al viejo. Comparar más espera el primer caso real.
- **Una configuración de equipo en el repositorio.** Choca con [D17](../specs/core-and-config.md#d17-phpv-sync-is-the-only-command-that-reads-a-project): el proyecto ya dice lo que pide en su `composer.json`.

## Partes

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

- **Delivers:** `phpv composer install` and `update`, now `phpv install composer` and `phpv update`, the `composer.exe` launcher that always runs the active PHP, the offer to install Composer with PHP, `phpv update` updating Composer too, and `phpv ext sync` for the extensions a project's `composer.json` and `composer.lock` ask for.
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

### [x] 26. What PHP really loads

- **Delivers:** the state of each extension in each installed version, read from that version's PHP ([D18](../specs/core-and-config.md#d18-phpv-shows-what-php-loads-not-its-layers)): active, off, built in, missing, does not load, or does not exist. `phpv ext list [text]` prints one table of every extension, with its state in each version, keeps the ones whose name holds the text, and warns about what a PHP does not load. `phpv list` counts the extensions that each version's PHP loads. `phpv ext enable` and `disable` with `--php` keep a version layer to what differs from the global layer, and know an extension that a PHP builds in as always on. `phpv ext reset` leaves.
- **For users:** what phpv says about an extension is what PHP does with it.
- **Needs:** 25.
- **Status:** `done`

### [ ] 27. Controles confiables

- **Entrega:** la prueba real contra downloads.php.net vuelve a verde, y corre en cada pull request que cambia Go y antes de cada release. CI descubre sola los objetivos de fuzz y los paquetes con puerta de cobertura, `project` incluido. La lista de versiones de Composer tiene su fuzz.
- **Para quien usa phpv:** ningún release sale con una prueba en rojo.
- **Necesita:** nada. Va primero: hoy detiene cualquier release.
- **Al cerrar, el orquestador:** revisa en el skill `go-testing` las secciones de fuzz y de cobertura.
- **Plan:** [27-trusted-checks.md](27-trusted-checks.md)
- **Estado:** `planned`

### [x] 28. Composer in phpv's folder

- **Delivers:** Composer and its [global packages](../specs/core-and-config.md#global-packages) live in the phpv folder ([D6](../specs/core-and-config.md#d6-phpv-manages-composer-and-starts-it-with-a-native-launcher)). The launcher sets `COMPOSER_HOME` to `%PHPV_HOME%\composer`, so `composer global require` installs there, and `phpv setup` puts `composer\vendor\bin` in the user `PATH` right after `current`. `phpv install composer` installs Composer, `phpv uninstall composer` removes it with its launcher and its global packages, and `phpv composer install` and `phpv composer update` leave. `phpv setup` copies the launcher only when Composer is installed, and `phpv doctor` skips the launcher without it.
- **For users:** the command of a global package, like `laravel`, runs with the active PHP in any terminal, as `php` and `composer` do, and one command takes all of Composer away.
- **Needs:** 25.
- **Status:** `done`

### [ ] 29. Versiones dañadas

- **Entrega:** una versión está instalada cuando tiene su `php.exe` ([D21](../specs/core-and-config.md#d21-una-versión-está-instalada-cuando-tiene-su-phpexe)). La que no lo tiene se nombra en `phpv list` y en `phpv doctor`, no detiene a las demás, y `phpv install <versión>` la repara con una copia del `php.ini` que el usuario tocó. phpv recupera lo que dejó una orden cortada antes de decidir qué versiones cambia, y nunca borra la única copia buena. `phpv update` respeta un `php.ini` de solo lectura.
- **Para quien usa phpv:** un corte a mitad de una actualización se arregla con una orden, y no deja sin servicio a las otras versiones.
- **Necesita:** 27.
- **Al abrir, el orquestador:** deja en `docs/specs/screens` la pantalla `list-damaged`, y agrega a `doctor` y a `screen-diagnosis`, las de hoy, la fila «Versiones de PHP».
- **Al cerrar, el orquestador:** pone al día en la spec [Installed versions](../specs/core-and-config.md#installed-versions), las secciones de `install`, `update`, `uninstall`, `use` y `list`, [Set-aside folders](../specs/core-and-config.md#set-aside-folders), la tabla de `phpv doctor` y el glosario; y en los README, «Solución de problemas».
- **Plan:** [29-damaged-versions.md](29-damaged-versions.md)
- **Estado:** `planned`

### [ ] 30. Un resultado por versión

- **Entrega:** una orden que escribe en varias versiones cuenta qué pasó en cada una, igual en texto, en `--json` y en la pantalla ([D22](../specs/core-and-config.md#d22-cada-versión-cuenta-su-resultado)). phpv dice cuándo un `php.ini` no tiene tus ajustes, y `phpv ini import` lo pone al día. La falta de una DLL deja de confundirse con un `php.ini` atrasado.
- **Para quien usa phpv:** cuando algo queda a medias, todas las órdenes dan la misma explicación y el mismo arreglo.
- **Necesita:** 29.
- **Al abrir, el orquestador:** agrega a `doctor` y a `screen-diagnosis` la fila «Al día con tus ajustes».
- **Al cerrar, el orquestador:** pone al día en la spec [Errors](../specs/core-and-config.md#errors), [Import](../specs/core-and-config.md#import), [Common rules](../specs/core-and-config.md#common-rules) y la tabla de `phpv doctor`.
- **Plan:** [30-results-per-version.md](30-results-per-version.md)
- **Estado:** `planned`

### [ ] 31. Composer y promesas

- **Entrega:** `phpv uninstall composer` conserva `auth.json` y `config.json` y lo dice ([D24](../specs/core-and-config.md#d24-quitar-composer-conserva-las-credenciales)). Una orden sin datos responde a `--json` con un documento de error ([D23](../specs/core-and-config.md#d23---json-nunca-acaba-en-texto)). `phpv doctor` dice si la terminal encuentra los comandos globales de Composer, y qué PHP los corre.
- **Para quien usa phpv:** reinstalar Composer no pierde un token, y un script recibe siempre un documento.
- **Necesita:** 27. Puede construirse al lado de 29 y 30.
- **Al abrir, el orquestador:** deja en `docs/specs/screens` la pantalla `uninstall-composer-kept`.
- **Al cerrar, el orquestador:** pone al día en la spec [phpv uninstall composer](../specs/core-and-config.md#phpv-uninstall-composer), [Common rules](../specs/core-and-config.md#common-rules) y la línea de `phpv uninstall composer` de [Acceptance tests](../specs/core-and-config.md#acceptance-tests). En los README: qué órdenes aceptan `--json`; que los comandos globales corren con el PHP de phpv mientras ningún otro vaya antes en el `PATH`; que las credenciales se conservan; las tres carpetas del `PATH` que quita quien desinstala todo; y que quien viene de v0.2.0 corre `phpv setup` una vez.
- **Plan:** [31-composer-and-promises.md](31-composer-and-promises.md)
- **Estado:** `planned`

### [ ] 32. Ajustes como los lee PHP

- **Entrega:** `phpv ini list [texto]` muestra el valor que cada PHP usa en cada directiva, marcado donde lo fijó el usuario, y `--changed` sale. `phpv ini path`, `ini edit` e `ini import` imprimen sus dibujos. Ningún texto de `phpv ini` ni de `phpv ext` habla de capas ([D18](../specs/core-and-config.md#d18-phpv-shows-what-php-loads-not-its-layers)).
- **Para quien usa phpv:** lo que phpv dice de una directiva es lo que PHP hace con ella.
- **Necesita:** 30. Puede construirse al lado de 33.
- **Al abrir, el orquestador:** mueve a `docs/specs/screens` las pantallas `ini-list`, `ini-path`, `ini-edit` e `ini-import`.
- **Al cerrar, el orquestador:** pone al día en la spec [Settings](../specs/core-and-config.md#settings) y el comentario del bloque de [Rendering php.ini](../specs/core-and-config.md#rendering-phpini); en [terminal.md](../specs/terminal.md#states), el estado `INHERITS`; y en los README, las órdenes de ajustes, sin `--changed`.
- **Plan:** [32-settings-from-php.md](32-settings-from-php.md)
- **Estado:** `planned`

### [ ] 33. El proyecto como lo lee Composer

- **Entrega:** `phpv sync` acepta y rechaza lo mismo que `composer install`, porque le pregunta a Composer qué ve ([D25](../specs/core-and-config.md#d25-phpv-sync-le-pregunta-a-composer-qué-ve)): versiones de extensiones, `lib-*`, `require-dev` y `config.platform`. `phpv sync --check` no escribe nada y sale con 1 cuando falta algo. Un PHP que no cumple, sin nadie que elija otro, no cambia nada y sale con 1. phpv dice si una extensión que falta existe para Windows, está en PECL o no se sabe.
- **Para quien usa phpv:** «todo listo» quiere decir que `composer install` va a pasar, también en CI.
- **Necesita:** 30. Puede construirse al lado de 32.
- **Al abrir, el orquestador:** mueve a `docs/specs/screens` las pantallas `sync-check` y `sync-check-refused`.
- **Al cerrar, el orquestador:** pone al día en la spec [phpv sync](../specs/core-and-config.md#phpv-sync) y [The project](../specs/core-and-config.md#the-project); en `terminal.md`, [What the project asks for](../specs/terminal.md#what-the-project-asks-for) y [Constraints](../specs/terminal.md#constraints); y en los README, la promesa de leer el proyecto como Composer y el uso de `--check`.
- **Plan:** [33-project-as-composer-reads.md](33-project-as-composer-reads.md)
- **Estado:** `planned`

### [ ] 34. Una sola forma de hacer cada cosa

- **Entrega:** salen `phpv config`, `phpv ext sync` y `phpv list --remote --all`. `phpv list --remote` muestra todas las versiones publicadas, con la fecha en que termina su soporte. La ayuda nombra todas las órdenes. `phpv doctor` revisa PHP, Composer y la máquina en cualquier carpeta, y no el proyecto. Escribir encima de un `php.ini` editado a mano guarda antes una copia, y la pantalla lo pregunta ([D26](../specs/core-and-config.md#d26-la-pantalla-pregunta-antes-de-pisar-un-phpini-editado-a-mano)). `phpv self-update`, `phpv current` y `phpv completion` imprimen sus dibujos.
- **Para quien usa phpv:** cada tarea tiene una orden, la ayuda las dice todas, y ninguna borra lo que escribiste.
- **Necesita:** 31, 32 y 33.
- **Al abrir, el orquestador:** deja en `docs/specs/screens` las pantallas `help`, `list-remote`, `doctor`, `completion`, `current` y `self-update`, y `screen-diagnosis` con el marco de hoy, sin la sección «Proyecto» y con «Nada que arreglar.».
- **Al cerrar, el orquestador:** pone al día en la spec [Commands](../specs/core-and-config.md#commands) y sus secciones, `--force` en [Common rules](../specs/core-and-config.md#common-rules), [Import](../specs/core-and-config.md#import) y la tabla de `phpv doctor`; en `terminal.md`, [Every other command](../specs/terminal.md#every-other-command) y [Help](../specs/terminal.md#help); y en los README, `phpv config`, `--all`, `phpv doctor` y que `--force` guarda una copia.
- **Plan:** [34-one-way-for-each-thing.md](34-one-way-for-each-thing.md)
- **Estado:** `planned`

### [ ] 35. La pantalla para cualquier carpeta

- **Entrega:** la pantalla de [D5](../specs/core-and-config.md#d5-one-full-screen-manages-php-in-any-folder): encabezado sin proyecto y cinco pestañas, Versiones, Extensiones, Ajustes, Composer y Diagnóstico. Una sola lista, con búsqueda a la vista y rueda del mouse, que comparten todas ([D19](../specs/core-and-config.md#d19-every-list-is-whole-and-can-be-searched)). Versiones las muestra todas, con el fin de su soporte. Composer dice si está al día y qué paquetes globales hay.
- **Para quien usa phpv:** la misma pantalla en cualquier carpeta, con todo PHP a la vista.
- **Necesita:** 34.
- **Al abrir, el orquestador:** reescribe [The full screen](../specs/terminal.md#the-full-screen) y la parte de [Terminal UI](../specs/core-and-config.md#terminal-ui) que le toca. Deja en `docs/specs/screens` `screen-versions`, `screen-versions-installing`, `screen-versions-remove`, `screen-versions-behind`, `screen-composer-missing` y `screen-diagnosis`, y quita las cuatro `screen-project*`, `screen-extensions`, `screen-extensions-changed` y `screen-settings`. Agrega `screen/list` al mapa de `go-architecture`.
- **Al cerrar, el orquestador:** prueba la pantalla en Windows Terminal y en la consola de Windows, con la rueda. En los README, cambia «La pantalla completa» y dice que Mayús selecciona texto.
- **Plan:** [35-screen-for-any-folder.md](35-screen-for-any-folder.md)
- **Estado:** `planned`

### [ ] 36. Extensiones y Ajustes con el manual

- **Entrega:** las dos pestañas muestran todo lo que tiene cada PHP, con el valor que usa, la sección y una línea del manual de PHP, en inglés y en español ([D20](../specs/core-and-config.md#d20-sections-and-descriptions-from-the-php-manual)). Un alcance elige entre todas las versiones y una sola, sin nombrar capas. Los cambios se marcan, se editan y se guardan juntos.
- **Para quien usa phpv:** cada directiva y cada extensión dice qué es, y se cambia ahí mismo.
- **Necesita:** 35.
- **Al abrir, el orquestador:** deja en `docs/specs/screens` `screen-extensions`, `screen-extensions-changed`, `screen-settings`, `screen-settings-changed` y `screen-settings-edit`. Pone al día [Extensions and Settings](../specs/terminal.md#extensions-and-settings) y [Terminal UI](../specs/core-and-config.md#terminal-ui). En `go-architecture`, agrega `phpmanual` y `screen/config`, y quita `screen/matrix`.
- **Antes de fusionar, el dueño:** pone en `NOTICE` el crédito del manual de PHP, bajo Creative Commons Attribution 3.0.
- **Al cerrar, el orquestador:** quita de los README lo que habla de capas en la pantalla.
- **Plan:** [36-settings-with-the-manual.md](36-settings-with-the-manual.md)
- **Estado:** `planned`

### [ ] 37. Paquetes globales

- **Entrega:** la pestaña Composer dice qué paquetes globales tienen una versión nueva, los actualiza, los quita, busca otros en packagist.org y los agrega, y quita Composer. Avisa cuando el PHP activo es más viejo que el que piden ([Global packages](../specs/core-and-config.md#global-packages)).
- **Para quien usa phpv:** `laravel`, `pint` y los demás se manejan desde la misma pantalla que PHP.
- **Necesita:** 36.
- **Al abrir, el orquestador:** deja en `docs/specs/screens` `screen-composer`, `screen-composer-platform`, `screen-composer-updating`, `screen-composer-remove`, `screen-composer-add` y `screen-composer-adding`, y pone al día la pestaña en `terminal.md`.
- **Al cerrar, el orquestador:** agrega packagist.org a los sitios que phpv contacta, en los README, y cuenta ahí la pestaña.
- **Plan:** [37-global-packages.md](37-global-packages.md)
- **Estado:** `planned`

### [ ] 38. La ventana de phpv sync

- **Entrega:** la ventana de [D17](../specs/core-and-config.md#d17-phpv-sync-is-the-only-command-that-reads-a-project): lo que el proyecto pide de PHP y Composer, las listas de Extensiones y Ajustes con lo pedido arriba, y la elección de cualquier versión de PHP. Todo lo que guarda va al PHP activo. Sin terminal imprime un informe. Salen `--dry-run`, `--php` y las cajas de preguntas.
- **Para quien usa phpv:** un proyecto queda listo en una ventana, sin tocar los demás.
- **Necesita:** 37.
- **Al abrir, el orquestador:** reescribe [phpv sync](../specs/terminal.md#phpv-sync). Deja en `docs/specs/screens` las once `sync*` que nombra el plan, y quita `sync-applied`, `sync-left`, `sync-php-chosen` y `sync-unmarked`. En `go-architecture`, agrega `screen/window` y `screen/syncwindow`, quita `picker`, y ajusta la regla de Bubble Tea.
- **Al cerrar, el orquestador:** pone al día [phpv sync](../specs/core-and-config.md#phpv-sync) y [A box](../specs/terminal.md#a-box); y en los README, la sección «Un proyecto».
- **Plan:** [38-sync-window.md](38-sync-window.md)
- **Estado:** `planned`

### [ ] 39. Publicar v0.3.0

- **Entrega:** una prueba que compara los README con las órdenes de phpv; imágenes de la pantalla y de la ventana de `phpv sync`, hechas por las pruebas; el binario del release corrido y revisado con Microsoft Defender en CI; un workflow que instala el release publicado en un Windows limpio, también como actualización del anterior; el envío a WinGet, si ya aceptó phpv; y la lista de «Publicar», con las notas.
- **Para quien usa phpv:** v0.3.0, instalable y actualizable, con unos README que dicen la verdad.
- **Necesita:** 38.
- **Al abrir, el orquestador:** lee los dos README enteros contra phpv: «Actualizar phpv» con Scoop y WinGet, «Verificar un release» con la versión nueva, y «Lo que viene».
- **Al cerrar, el orquestador y el dueño:** siguen «Publicar», en el plan. El plan se borra después del release.
- **Plan:** [39-release-v0.3.0.md](39-release-v0.3.0.md)
- **Estado:** `planned`

## Sin plan

Trabajo que no necesita un executor, o que espera algo de fuera del código:

- [x] **Contributions.** CLA Assistant asks a contributor's pull request for the signature of `CLA.md` ([spec D13](../specs/core-and-config.md#d13-contributions-under-a-cla-and-the-name-under-trademarksmd)). Issue forms for a bug and a proposal, a pull request template and the Code of Conduct, Contributor Covenant 3.0, say what a contribution needs.
- [ ] **WinGet acepta phpv.** El pull request del dueño, [microsoft/winget-pkgs#505711](https://github.com/microsoft/winget-pkgs/pull/505711), propone `joalvm.phpv` 0.2.0 ([D10](../specs/core-and-config.md#d10-scoop-and-an-install-script-first-winget-next)). El 2026-12-22 tenía la validación en verde y esperaba a un moderador. Cuando se acepte, los README dan `winget install joalvm.phpv`, y la parte 39 envía cada release con un token clásico del dueño que solo tiene `public_repo`. Si no llega antes de v0.3.0, ese envío queda aquí, y el release no lo espera.
- [ ] **Bucket Extras de Scoop.** Decisión del dueño, cuando phpv cumpla los criterios del bucket: un pedido allí reemplaza el enlace del release en los README.
- [ ] **Sitio web.** Decisión del dueño. En GitHub Pages del repositorio, con su propio diseño primero.
- [ ] **Firma de código.** Abierta como [Q4 de la spec](../specs/core-and-config.md#open-questions). La parte 39 baja el riesgo mientras tanto: ningún release se publica si Microsoft Defender lo marca.
