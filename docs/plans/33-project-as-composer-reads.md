# Parte 33: El proyecto, como lo lee Composer

**Objetivo:** que `phpv sync` acepte y rechace lo mismo que `composer install`, no toque nada cuando el PHP no sirve y nadie puede elegir otro, y tenga `--check` para CI. Hoy dice «El proyecto tiene todo lo que pide.» en cinco casos que Composer rechaza, manda a buscar `pcntl` en PECL, y con un PHP incompatible activa extensiones en todas las versiones y sale con 0.

**Qué queda fuera:** la ventana nueva de `phpv sync` (parte 38), que también retira `--dry-run` y `--php`; el control del proyecto de `phpv doctor`, que sale en la parte 34; instalar extensiones de PECL (subproyecto 2).

**Arquitectura:**

- `composer` le pregunta a `composer.phar` qué plataforma ve, y lee del proyecto todos los requisitos de plataforma, con su restricción y quién los pide.
- `project` cruza las dos cosas y da un veredicto por requisito. Es el único lugar que decide si un proyecto cumple.
- `phpbuild` dice de dónde sale una extensión que las builds de Windows no traen.
- Ningún paquete nuevo y ningún borde de importación nuevo.

**Tecnologías:** Go 1.27.5 y los módulos de `go.mod`, sin módulos nuevos. Composer 2.11.4 en las pruebas reales.

**Especificación:**

- [D25](../specs/core-and-config.md#d25-phpv-sync-le-pregunta-a-composer-qué-ve), que manda sobre lo que difiera; [D17](../specs/core-and-config.md#d17-phpv-sync-is-the-only-command-that-reads-a-project); [phpv sync](../specs/terminal.md#phpv-sync), con su tabla de restricciones.
- Pantallas de `docs/specs/screens`: `sync-check` y `sync-check-refused`, que el orquestador deja ahí, aprobadas; y las diez `sync*` de hoy, que no cambian.
- Los skills `go-architecture`, `go-code-style`, `go-testing`, `terminal-design`, `plan-execution` y `git-workflow`.

**Restricciones globales:**

- Rama `fix/project-as-composer-reads`: la crea el orquestador desde `origin/main`, con la parte 30 ya fusionada y las dos pantallas en su primer commit. La prueba que busca una pantalla sin su prueba sale roja hasta la tarea 6. Un commit por tarea. Sin push: el orquestador sube y abre el pull request.
- Las pruebas en esta máquina corren con `-p 2` y `GOMAXPROCS=6`, un `go test` a la vez, en carpetas de phpv temporales.
- Un proyecto no es de confianza: ningún texto suyo llega a la terminal sin pasar las reglas de hoy (nombres que Composer admite, restricciones en ASCII imprimible).

## Bibliotecas

| Pieza | Candidato | Decisión | Razón |
|---|---|---|---|
| Qué ve Composer | `composer show --platform --format=json` | Se usa | Da nombre y versión de todo, sin red y en un cuarto de segundo. |
| Qué ve Composer | `composer check-platform-reqs` | No | No mira `config.platform` y pide `composer.lock` o las dependencias instaladas. |
| Comparar restricciones | `Constraint`, de `internal/composer/constraint.go` | Se amplía | Ya lee la tabla de restricciones de Composer; le falta comparar versiones que no son de PHP. |
| Comparar restricciones | `github.com/Masterminds/semver/v3` | No | Lee `~` y `^` como npm, no como Composer. |
| Correr PHP | `phpexec.NewWithEnviron` | Se usa | Ya corre `composer.phar` con el entorno de phpv. |
| Dependencia nueva | ninguna | Ninguna | Nada aquí pide código que phpv no tenga. |

## Piezas

| Pieza | Paquete | Archivo | Qué hace |
|---|---|---|---|
| `(*Service).Platform`, `Platform` | `composer` | `platform.go` (nuevo) | Lo que Composer ve en el PHP de una versión. |
| `PackageVersion` | `composer` | `package_version.go` (nuevo) | La versión de una extensión, una biblioteca o una API. |
| `Requirement`, `Simulated` | `composer` | `project_platform.go` (nuevo) | Lo que el proyecto pide de la plataforma y lo que simula. |
| `Check`, `Report.Requirements` | `project` | `platform_check.go` (nuevo) | El veredicto de cada requisito. |
| Los avisos de los requisitos | `project` | `commands_platform.go` (nuevo) | Lo que `phpv sync` dice de ellos. |
| `Source`, `SourceOf` | `phpbuild` | `pecl.go`, `pecl_windows.txt` (nuevos) | De dónde sale una extensión que la build no trae. |
| `phpv sync --check` | `project` | `commands_check.go` (nuevo) | El informe para CI. |

`project` pasa del tamaño en que se revisa un paquete. Se queda en uno: todo es `phpv sync`, y las partes 35 y 38 retiran `panel.go`, `panel_choice.go` y las cajas.

## Hechos

- `composer show --platform --format=json --no-interaction --no-plugins`, con Composer 2.11.4 y PHP 8.5.14, da en 241 a 262 ms `{"platform":[{"name":"ext-dom","version":"20031129",…}]}`, con salida 0 y sin red. Solo lista las extensiones cargadas. Versiones vistas: `0` (`ext-mysqlnd`), `1.4`, `2026.6`, `8.5.14`, `20031129`. Medido el 2026-12-22.
- En una carpeta sin `composer.json`, esa orden no aplica `config.platform`, tampoco el del `config.json` de Composer: da el PHP real. Con `--working-dir`, Composer no busca un `composer.json` en las carpetas de arriba. Comprobado lo primero el 2026-12-22; lo segundo, leído en su `Application.php`, y lo confirma la primera prueba de la tarea 1.
- `composer install` toma la plataforma simulada de `platform-overrides` de `composer.lock`, y los requisitos de `require` y `require-dev` de `composer.json`, de `platform` y `platform-dev` de `composer.lock` y de cada paquete bloqueado (`Installer.php` de Composer 2.11.4). Sin `composer.lock`, la simulada es la de `composer.json`, que reemplaza entera a la de `config.json`: comprobado con `composer update --dry-run` el 2026-12-22.
- Las claves de plataforma son las de `PLATFORM_PACKAGE_REGEX` de Composer: `php`, `php-64bit`, `php-ipv6`, `php-zts`, `php-debug`, `hhvm`, `ext-*`, `lib-*`, `composer`, `composer-plugin-api` y `composer-runtime-api`.
- Solo `pcntl`, `posix`, `sysvmsg` y `sysvsem` tienen `config.m4` y no `config.w32` en `php-src`: no existen en Windows. Leído el 2026-12-22.
- <https://downloads.php.net/~windows/pecl/releases/> tiene una carpeta por extensión de PECL con DLL para Windows: 216 el 2026-12-22, sin contar `1.2.5`, que no es una extensión.
- En cinco de los siete casos de la tarea 3, phpv dice que el proyecto tiene todo y `composer install` lo rechaza; en otro, phpv lo rechaza y Composer lo acepta. Repetido con Composer 2.11.4 el 2026-12-22.

## Tareas

### [x] Task 1: Composer dice qué plataforma ve

- **Objetivo:** phpv sabe la versión de cada extensión, biblioteca y API como la sabe Composer.
- **Entrega:**
  - `(s *Service) Platform(ctx context.Context, minor string) (Platform, error)` corre `composer.phar show --platform --format=json --no-interaction --no-plugins` con el PHP de `minor` y su `php.ini`, con `--working-dir` en la carpeta de phpv, `COMPOSER_HOME` como en `Launch` y sin la variable `COMPOSER` del usuario. La espera es la de `WithPHPWait`.
  - `Platform.Composer string`: la versión del paquete `composer`. `Platform.Version(name string) (PackageVersion, bool)`: la de un paquete por su nombre de Composer, sin distinguir mayúsculas.
  - El documento empieza en la primera línea que comienza con `{`: PHP puede imprimir avisos antes. Un nombre que no es de plataforma o una versión que `PackageVersion` no lee se omiten.
  - `ParsePackageVersion(text string) (PackageVersion, error)` lee de uno a cuatro números separados por puntos, de hasta nueve cifras, con `v` delante o sin ella. Con un sufijo de estabilidad, como `-dev` o `RC1`, la versión se lee y solo `*` la admite: contra otra restricción, phpv no contesta.
  - `(c Constraint) AllowsPackage(v PackageVersion) (allowed, known bool)` compara con cuatro números, donde uno ausente es 0. `Allows` sigue igual.
  - Errores: sin `composer.phar`, `ErrNotInstalled`; un PHP que falla, que sale con otro código o que pasa la espera, `*phpFailedError`; una salida sin documento, un error nuevo que nombra la orden. Ninguno llega al usuario como error de `phpv sync`: la tarea 3 los vuelve aviso.
- **Pruebas:** el documento real, guardado en `testdata` sin rutas de esta máquina; con avisos de PHP delante; cortado, vacío, con una lista en lugar de un objeto, con un nombre repetido; un fuzz del documento y otro de `ParsePackageVersion`; `20031129`, `0`, `77.1`, `7.1.0.18`, `2.0.0-dev` contra `*`, `^7.4`, `>=1.0` y `~8.5`; `COMPOSER` puesta en el entorno; un `composer.json` en la carpeta de arriba con `use-parent-dir`; un PHP que se cuelga.
- **No hacer:** traducir a mano la versión de una extensión; correr Composer en la carpeta del proyecto.
- **Cierre:** los controles de `./internal/composer/...`.

```check
file internal/composer/platform.go
tested internal/composer/platform.go
file internal/composer/package_version.go
tested internal/composer/package_version.go
matches internal/composer/platform_test.go /^func Fuzz/
```

### [x] Task 2: phpv lee todo lo que el proyecto pide de la plataforma

- **Objetivo:** ningún requisito de plataforma que `composer install` revisa se queda sin leer.
- **Entrega:**
  - `Project.Requirements []Requirement`, por paquete y luego por quien lo pide. `Requirement` tiene `Package`, en minúsculas y con las claves de los hechos; `Constraint`; `Conflict`, cuando es de `conflict`; y `RequiredBy`, con el orden y los nombres que hoy tiene `Extension.RequiredBy`. Dos pedidos del mismo paquete con la misma restricción son uno, con todos los que lo piden.
  - Salen de `require` y `require-dev` de `composer.json`, de `platform` y `platform-dev` de `composer.lock`, y de `require` y `conflict` de cada paquete de `packages` y `packages-dev`, y del `conflict` de `composer.json`. Una clave de `platform` que ya pide `composer.json` no se repite.
  - `Project.PHP` cuenta también el `php` y el `php-64bit` de `require-dev`, después de los de `require`: el que se enseña sigue siendo el primero.
  - `Project.Simulated map[string]Simulated`: lo que la plataforma simulada cambia, por nombre de paquete. `Simulated` tiene `Version`, o `Hidden` cuando el valor es `false`. Sale de `platform-overrides` de `composer.lock`; sin ese archivo, de `config.platform` de `composer.json`; y sin ese bloque, del de `config.json` de la carpeta de Composer. Un valor que no es texto ni `false` se omite. `Project.Platform` sale de ahí.
  - `Project.Provided(pkg, constraint string) (met, known bool)`: un paquete que otro provee o reemplaza cumple cuando el otro da `*` o una versión que la restricción admite, no cumple cuando la versión no entra, y queda sin saber con cualquier otro valor.
- **Pruebas:** `require-dev` con `php`, con `ext-gd` y con `lib-curl`; `composer.lock` sin `composer.json`; un `composer.lock` con `platform-overrides` distinto del `composer.json`; `{"ext-json": false}`; un `config.json` de Composer con y sin bloque del proyecto; `conflict` con `ext-psr`; claves con mayúsculas; `zend-opcache`; una clave como `php-foo` o `ext-<script>`, que se omite; una restricción con letras fuera de ASCII; un polyfill con `*`, con `1.6.14` y con `^1.6`.
- **No hacer:** cambiar lo que devuelven `Extensions` y `Packages`, que usa la elección de PHP.
- **Cierre:** los controles de `./internal/composer/...` y `./internal/project/...`.

```check
file internal/composer/project_platform.go
tested internal/composer/project_platform.go
matches internal/composer /platform-overrides/
matches internal/composer/project_platform.go /^type Requirement struct/
```

### [x] Task 3: `phpv sync` juzga cada requisito

- **Objetivo:** `phpv sync` dice qué no cumple y por qué, y solo dice que el proyecto tiene todo cuando lo comprobó.
- **Entrega:**
  - `Report` gana `composer` (la versión que contestó, o `""`) y `requirements`, una lista, nunca `null`. Cada elemento, `Check`, tiene `package`, `constraint`, `conflicts`, `required_by`, `version` (la del PHP real, o `""`), `simulated` (la versión simulada, o `""`), `hidden`, `install` y `run`. `install` dice si `composer install` lo acepta, con la plataforma simulada; `run`, si lo cumple el PHP real; los dos son `null` cuando no se sabe. En un `conflict`, cumplir es no entrar en la restricción.
  - Sin Composer, o cuando falla, phpv sabe `php` y `php-64bit`, y si una extensión está activa o integrada; con una restricción distinta de `*`, su versión queda sin saber, como todo `lib-*` y todo paquete de Composer.
  - Una extensión apagada con DLL tiene `run` en `null` y conserva su estado `pending`: `phpv sync` la activa, vuelve a preguntarle a Composer y juzga con lo que salga. `requirements` dice cómo quedó todo al terminar.
  - El estado de una extensión sale de `phpini.LoadedExtensions` para esa versión: la que PHP carga es `active`, aunque la cargue algo que phpv no escribió; y la que los ajustes activan y PHP no carga es `not_loaded` (`NotLoaded`), un valor nuevo de `state`. Con el `php.ini` atrasado sigue siendo `pending`, como en la parte 30. Una `not_loaded` tiene `run` falso, `phpv sync` no la propone, y su celda «al aplicar» dice `project.apply_not_loaded`.
  - Los avisos salen después del encabezado y de los de PHP, uno por paquete, con sus claves en `project`:
    - `requirement_version`: quién la pide, el paquete con su restricción y la versión que hay. Debajo, tenue, `requirement_more` cuando más paquetes tampoco la admiten, y `requirement_fixed`: ningún ajuste de phpv cambia esa versión.
    - `requirement_absent`: un `lib-*`, un `php-*` o un paquete de Composer que ese PHP no tiene.
    - `requirement_not_loaded`: una extensión activa que PHP no carga. Debajo, `requirement_library`: suele faltar una biblioteca que su DLL necesita.
    - `simulated_passes`: `composer.json` le dice a Composer otra versión, que sí cumple. Debajo, `simulated_run`: lo que corra después usa el PHP real.
    - `simulated_refused`: la simulada no cumple. Debajo, `simulated_fix`: cambia o quita `config.platform`.
    - `unchecked_no_composer` o `unchecked_failed`: qué quedó sin comprobar y por qué. Debajo, `unchecked_next`, con `phpv install composer` en el primer caso.
  - El final: `project.has_everything` solo cuando todo `install` y todo `run` son verdaderos; `project.has_everything_checked`, INFO, cuando nada falla y algo quedó sin comprobar; en otro caso, lo que falta, como hoy, con los requisitos que no se cumplen.
  - Una extensión activa fuera de su restricción nunca se marca como pendiente.
- **Pruebas:** estos casos, con PHP 8.5, y qué contesta `composer install`:

  | Caso | `composer install` | `install` | `run` |
  |---|---|---|---|
  | `ext-json: ^7.4` | rechaza | no | no |
  | `ext-json: *` y `platform` con `ext-json: false` | rechaza | no | sí |
  | `ext-pcntl: ^6` y `platform` con `ext-pcntl: 5.0.0` | rechaza | no | no |
  | `php: ^7.4` en `require-dev` | rechaza | no | no |
  | `php: ^8.1` y `platform` con `php: 7.4.33` | rechaza | no | sí |
  | `php: ^7.4` y `platform` con `php: 7.4.33` | acepta | sí | no |
  | `php: ^8.1` y `ext-json: *` | acepta | sí | sí |

  Cada uno como prueba rápida con un PHP falso, y todos en `TestRealPHP_SyncAnswersAsComposerInstall`, en `internal/app/e2e_real_platform_test.go` (nuevo), que corre `composer install --dry-run` sobre el mismo proyecto y compara la respuesta. Además: `lib-openssl: ^1.1`; `ext-openssl: ^7.4` apagada, que se activa, no cumple y lo dice; una extensión activa que PHP no carga, y otra que carga un `php.ini` editado a mano; Composer ausente, colgado y con salida ilegible; un proyecto sin requisitos; las diez pantallas `sync*` de hoy, que no cambian; `--json` con cada estado.
- **No hacer:** bloquear una versión que el usuario eligió; añadir una fila al encabezado de `phpv sync`, que es de la parte 38.
- **Cierre:** los controles de `./internal/project/...`, `./internal/composer/...`, `./internal/screen/...` y `./internal/app/...`, y `TestRealPHP_SyncAnswersAsComposerInstall` con su etiqueta.

```check
file internal/project/platform_check.go
tested internal/project/platform_check.go
file internal/project/commands_platform.go
contains internal/i18n/locales/es/project.toml "has_everything_checked"
contains internal/i18n/locales/es/project.toml "requirement_not_loaded"
contains internal/i18n/locales/en/project.toml "simulated_refused"
matches internal/app/e2e_real_platform_test.go /^func TestRealPHP_SyncAnswersAsComposerInstall/
```

### [x] Task 4: phpv dice de dónde sale una extensión que falta

- **Objetivo:** nadie busca en PECL una extensión que no está ahí.
- **Entrega:**
  - `phpbuild.SourceOf(extension string) Source`, con `SourcePECL`, `SourceNotOnWindows` y `SourceUnknown`, y `(Source).URL(extension string) string`: la carpeta de la extensión en `downloads.php.net` para PECL, y vacía en los demás casos. Los nombres de PECL viven en `internal/phpbuild/pecl_windows.txt`, embebido, uno por línea, en orden, con su dirección y su fecha en un comentario.
  - Cada elemento de `needs_pecl` gana `source` (`pecl`, `not_on_windows` o `unknown`) y `url`.
  - Los avisos: para PECL, `project.needs_pecl` y `project.needs_pecl_where`, como hoy, porque sus pantallas no cambian en esta parte: la dirección sale en `--json`, y en la terminal con la parte 38; `project.not_on_windows`; `project.unknown_extension`, que dice que phpv no la conoce y que revise el nombre. La celda «al aplicar» de la tabla dice `apply_pecl`, `apply_not_on_windows` o `apply_unknown`.
- **Pruebas:** `redis`, `pcntl`, `noexiste` y `Redis`; el archivo en orden, sin repetidos, con nombres que Composer admite y sin ninguna de las cuatro que no existen en Windows; la pantalla que tiene `redis` en la tabla, que no cambia; `--json` con los tres casos.
- **No hacer:** leer PECL por red; decir que hay DLL para una versión concreta de PHP, que nadie comprobó.
- **Cierre:** los controles de `./internal/phpbuild/...`, `./internal/phpini/...`, `./internal/project/...` y `./internal/app/...`.

```check
file internal/phpbuild/pecl.go
tested internal/phpbuild/pecl.go
file internal/phpbuild/pecl_windows.txt
contains internal/i18n/locales/es/project.toml "apply_not_on_windows"
contains internal/i18n/locales/en/project.toml "unknown_extension"
```

### [ ] Task 5: un PHP que no sirve no se toca sin quien elija

- **Objetivo:** `phpv sync` en un script nunca cambia los ajustes de todas las versiones para un proyecto que no puede correr.
- **Entrega:**
  - Sin `--php`, cuando el PHP activo no cumple y nadie elige otro, `phpv sync` imprime el encabezado, los avisos y `project.php_choose`, no escribe nada y sale con 1. Con `--json`, el documento tiene el informe y las listas de cambios vacías, con salida 1.
  - Nadie elige cuando no hay terminal ni `--yes`, con `--dry-run`, y con `--yes` cuando ninguna versión cumple.
  - Con una terminal, seguir con el PHP activo (`esc` en la caja) es elegirlo, y todo sigue como hoy. Con `--php`, el usuario ya eligió, y todo sigue como hoy.
- **Pruebas:** cada caso de la lista, con los archivos de ajustes y cada `php.ini` iguales byte por byte antes y después; el mismo proyecto con un PHP que cumple, que sigue activando sin preguntar; `sync-plain`, que no cambia.
- **No hacer:** cambiar qué versión elige `--yes`.
- **Cierre:** los controles de `./internal/project/...` y `./internal/app/...`.

```check
matches internal/app /^func Test[A-Za-z_]*SyncWritesNothingWithAPHPThatDoesNotMeet/
```

### [ ] Task 6: `phpv sync --check`

- **Objetivo:** CI, o un usuario que solo mira, sabe con una orden si el proyecto puede correr.
- **Entrega:**
  - `--check` no pregunta, no escribe y no toma el bloqueo de la carpeta de phpv. Imprime el encabezado de las pantallas `sync-check` y `sync-check-refused`, con la fila `project.header_composer` (su versión, o el estado NINGUNO), y la tabla de todas las extensiones: las que no se cumplen, después las activas y después las integradas, por nombre en cada grupo.
  - Las columnas de la tabla son las de los dos dibujos: dos espacios entre ellas; el nombre mide lo que el más largo, y al menos 14; el estado, lo que su celda más larga, y al menos 12; quién la pide toma el resto, y se recorta con `…`. `console.Table` separa con tres y no sirve aquí.
  - Una celda «en PHP 8.5» dice lo que `phpv ext list` (`phpini.load_off`, `load_missing`, `load_active`, `load_built_in`, `load_not_loaded`), `project.cell_version` (la versión que hay y la que pide), `project.cell_not_on_windows` o `project.cell_unknown`.
  - Los avisos de la tarea 3 sobre la plataforma simulada, `lib-*` y lo que quedó sin comprobar. Lo que ya dice una fila no se repite en un aviso.
  - El final:
    - Todo se cumple: LISTO `project.has_everything`, salida 0.
    - Nada falla y algo quedó sin comprobar: INFO `project.has_everything_checked`, salida 0.
    - Solo faltan extensiones, apagadas, sin DLL o que no cargan: ERROR `project.check_lacks`, en plural, como `sync-check`, salida 1.
    - Cualquier otra cosa: ERROR `project.check_refuses`, en plural, con cuántos requisitos no se cumplen y su nombre y restricción, como `sync-check-refused`, salida 1.
    - Debajo del ERROR, en una línea `→`: `project.check_next_php` cuando el PHP no cumple, o `project.check_next_enable` cuando alguna está apagada; y `project.check_next_pecl`, en plural, con las que vienen de PECL. Sin nada que decir, no hay línea. Una que apagan los ajustes de esa versión tiene su propia línea `→`, la que hoy imprime `phpv sync` con `phpv ext enable <nombre> --php <versión>`. Una que no carga, la línea tenue `requirement_library`.
  - `--json` da el informe, sin los campos de los cambios, y `ready`: `true`, `false` o `null` cuando algo quedó sin comprobar.
  - `--check` con `--dry-run` o con `--force` es un mal uso, salida 2. Con `--php` compara con esa versión. Sin PHP activo o sin proyecto, los errores de hoy.
- **Pruebas:** `consoletest.Screen` con las dos pantallas; cada final; una extensión que no carga y otra que apaga la versión; Composer ausente; otra orden de phpv con el bloqueo tomado; ventanas de 50, 80 y 160 columnas; una restricción larga; `--json` de cada final; la carpeta de phpv igual byte por byte antes y después.
- **No hacer:** quitar `--dry-run` ni `--php`; el control de `phpv doctor`.
- **Cierre:** los controles de `./internal/project/...` y `./internal/app/...`.

```check
file internal/project/commands_check.go
matches internal/project /Screen\(t, "sync-check"/
matches internal/project /Screen\(t, "sync-check-refused"/
contains internal/i18n/locales/es/project.toml "check_next_pecl"
contains internal/i18n/locales/en/project.toml "flag_check"
```

## Debts
