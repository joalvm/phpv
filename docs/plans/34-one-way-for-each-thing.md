# Parte 34: Una sola forma de hacer cada cosa

**Objetivo:** que cada tarea tenga una orden, la ayuda las nombre todas, y ninguna orden borre lo que el usuario escribió. Hoy hay dos puertas a la pantalla (`phpv` y `phpv config`) y dos nombres para `phpv sync`; `phpv list --remote` esconde versiones detrás de `--all`; la ayuda calla `current`, `completion` y todo lo que hay debajo de `ext` e `ini`; `phpv doctor` revisa el proyecto, que es trabajo de `phpv sync`; y `--force` borra la única copia de un `php.ini` editado a mano.

**Qué queda fuera:** las pestañas y los textos de la pantalla completa (partes 35 y 36), salvo la pregunta de la tarea 3; la ventana de `phpv sync`, con el final de `--dry-run` y `--php` (parte 38).

**Arquitectura:**

- `app` es dueño de la ayuda y de abrir la pantalla. Las órdenes que salen no dejan un alias.
- `phpini` guarda la copia en el mismo paso que escribe, así que ninguna orden puede olvidarla. La pantalla solo pregunta.
- `phpbuild` da el soporte de cada versión con la fecha en que termina.
- `doctor` mira esta máquina y nada de la carpeta.
- Ningún paquete nuevo y ningún borde de importación nuevo.

**Tecnologías:** Go 1.27.5 y los módulos de `go.mod`, sin módulos nuevos.

**Especificación:**

- [D5](../specs/core-and-config.md#d5-one-full-screen-manages-php-in-any-folder), [D17](../specs/core-and-config.md#d17-phpv-sync-is-the-only-command-that-reads-a-project), [D18](../specs/core-and-config.md#d18-phpv-shows-what-php-loads-not-its-layers), [D19](../specs/core-and-config.md#d19-every-list-is-whole-and-can-be-searched) y [D26](../specs/core-and-config.md#d26-la-pantalla-pregunta-antes-de-pisar-un-phpini-editado-a-mano), que mandan sobre lo que difiera.
- Pantallas de `docs/specs/screens`: `help`, `list-remote` y `doctor`, que reemplazan a las de hoy; `completion`, `current` y `self-update`, nuevas; y `screen-diagnosis`, la de hoy sin la sección del proyecto. El orquestador las deja ahí, aprobadas, antes de que empiece la parte.
- Los skills `go-architecture`, `go-code-style`, `go-testing`, `terminal-design`, `plan-execution` y `git-workflow`.

**Restricciones globales:**

- Rama `feat/one-way-for-each-thing`: la crea el orquestador desde `origin/main`, con las partes 32 y 33 ya fusionadas y las pantallas en su primer commit. La prueba que busca una pantalla sin su prueba sale roja hasta la tarea 4, y las de `list-remote`, `help`, `doctor` y `screen-diagnosis` hasta la suya. Un commit por tarea. Sin push: el orquestador sube y abre el pull request.
- Las pruebas en esta máquina corren con `-p 2` y `GOMAXPROCS=6`, un `go test` a la vez, en carpetas de phpv temporales.
- Lo que una tarea deja sin uso sale en esa misma tarea, con sus textos en los dos idiomas y sus pruebas: `go tool deadcode -test ./...` no encuentra nada al cerrar la parte.

## Bibliotecas

| Pieza | Candidato | Decisión | Razón |
|---|---|---|---|
| Fechas de soporte | `https://www.php.net/releases/branches.php`, que phpv ya lee | Se usa | El mismo documento trae `active_support_end` y `security_support_end`. |
| Guardar el `php.ini` anterior | `keepIni`, de `internal/phpini/backup.go` | Se usa | Ya elige un nombre libre y no repite una copia igual. |
| La copia al actualizar | `(*phpini.Service).KeepIni`, de la parte 29 | Se usa | Guarda en otra carpeta el `php.ini` que el usuario tocó. |
| La pregunta de sí o no | `m.ask`, de `internal/screen/notice.go` | Se usa | Es la que ya pregunta antes de eliminar una versión. |
| Dependencia nueva | ninguna | Ninguna | Nada aquí pide código que phpv no tenga. |

## Piezas

| Pieza | Paquete | Archivo | Qué hace |
|---|---|---|---|
| `SupportPeriod` | `phpbuild` | `support.go` | El soporte de una versión y el día en que termina. |
| `openScreen` | `app` | `open_screen.go` (nuevo; reemplaza a `config.go`) | Abre la pantalla cuando `phpv` corre solo en una terminal. |
| La copia de `Force` | `phpini` | `apply_changes.go`, `writing.go` | Guarda el `php.ini` editado antes de escribir encima. |
| La pregunta por un `php.ini` editado | `screen` | `edited.go` (nuevo) | Pregunta, y repite el cambio con `Force` cuando dicen que sí. |
| Los grupos de la ayuda | `app` | `help.go` | Nombran todas las órdenes. |
| La prueba de palabras | `conventions` | `words_test.go` (nuevo) | Ningún texto habla de capas. |

## Hechos

- `branches.php` da una lista de objetos con `branch`, `state` (`stable`, `security`, `eol` o `null`), `active_support_end` y `security_support_end`, las dos en RFC 3339, como `2028-12-31T00:00:00+00:00`, o `null`. Leído el 2026-12-22: 25 versiones, de la 3.0 a la 8.6.
- `FetchSupport` tiene tres usos, los tres en `internal/versions`: `list.go`, `install.go` y `commands_change.go`.
- `phpv ext` con una palabra que no es suya responde `console.unknown_command`, código `usage`, salida 2, y propone la orden parecida o `phpv ext --help`. Es lo que responderán `phpv config` y `phpv ext sync`.
- `applyThen`, en `internal/phpini/apply_changes.go`, ya corre un paso entre el último PHP y la primera escritura; `phpv ini import` y la migración de `phpv setup` guardan ahí sus copias. Con `Force`, `ApplyChanges` escribe sin guardar nada.
- `phpv update --force` prepara el parche nuevo en otra carpeta y cambia una por otra: el `php.ini` editado queda en la carpeta que se borra.
- El bloque que phpv escribe en `php.ini` empieza con un comentario que nombra `phpv config` (`internal/phpini/render.go`). Solo lo lee una persona: phpv reconoce su bloque por el `phpv-hash`.

## Tareas

### [x] Task 1: `phpv list --remote` muestra todas, con su fecha

- **Objetivo:** quien elige una versión ve hasta cuándo tiene soporte, sin otra opción que aprender.
- **Entrega:**
  - `phpbuild.FetchSupport` devuelve `map[string]SupportPeriod`. `SupportPeriod` tiene `State Support` y `Until string`: el día, `AAAA-MM-DD`, en que termina ese estado, que es `active_support_end` con `supported` y `security_support_end` con `security`. Una fecha ausente, `null` o que no es RFC 3339 deja `Until` vacío; con `eol` y `unknown` siempre está vacío.
  - `phpv list --remote` imprime la pantalla `list-remote`: todas las versiones publicadas, de la más nueva a la más antigua. El soporte dice `versions.support_supported_until` o `versions.support_security_until`, con la fecha; sin fecha, las claves de hoy.
  - Termina con `versions.remote_install`, que nombra la versión más nueva que no está instalada y conserva soporte, o cuyo soporte no se sabe. Sin ninguna, la línea no sale. Las líneas de `remote_update_next` siguen antes.
  - `publishedVersion` gana en `--json` el campo `support_until`: la fecha, o `null`.
  - Salen `--all`, `errFlagNeedsRemote` con su código `flag_needs_remote`, y las claves `flag_all`, `flag_needs_remote`, `flag_needs_remote_hint` y `list_hidden_one|many`. `remote_support_unread` deja de decir que la lista no omite ninguna versión.
- **Pruebas:** `consoletest.Screen` con `list-remote`; una fecha `null`, una vacía, una con otro formato y una con zona horaria distinta de UTC, que da el día escrito en ella; el documento que no se puede leer; todas instaladas; solo faltan las que no tienen soporte; `--all`, que es una opción desconocida; ventanas de 50, 80 y 160 columnas; el fuzz de hoy del documento, que ya no puede fallar por una fecha.
- **No hacer:** enseñar las fechas en la pestaña Versiones (parte 35).
- **Cierre:** los controles de `./internal/phpbuild/...`, `./internal/versions/...`, `./internal/project/...`, `./internal/screen/...` y `./internal/app/...`.

```check
matches internal/phpbuild/support.go /^type SupportPeriod struct/
matches internal/versions/list.go /json:"support_until"/
contains internal/i18n/locales/es/versions.toml "remote_install"
absent internal/i18n/locales/es/versions.toml "list_hidden_many"
no-match internal/versions /errFlagNeedsRemote/
```

### [x] Task 2: Salen `phpv config` y `phpv ext sync`

- **Objetivo:** la pantalla tiene una puerta, `phpv`, y el proyecto otra, `phpv sync`.
- **Entrega:**
  - Las dos responden como cualquier palabra que phpv no conoce: `console.unknown_command`, código `usage`, salida 2.
  - `openScreen`, `screenAvailable`, `startingTab` y `workingFolder` pasan a `internal/app/open_screen.go`. Sin terminal, o con `--json`, `phpv` solo imprime la ayuda, como hoy; `errNoTerminal` y su código `no_terminal` ya no tienen quien los use.
  - Salen `project.ExtSync`, `addSyncAlias` y las claves `config_short`, `config_long`, `flag_force`, `no_terminal` y `no_terminal_hint` de `app`.
  - Las pruebas de hoy que abren la pantalla con `phpv config` la abren con `phpv` y van a la pestaña Extensiones con su tecla. No se pierde ningún caso.
- **Pruebas:** `phpv config`, `phpv config --force`, `phpv ext sync` y `phpv ext sync --yes`, en los dos idiomas y con `--json`; `phpv` sin terminal en la entrada, sin terminal en la salida y con `--json`; el autocompletado, que no propone ninguna de las dos.
- **No hacer:** cambiar en qué pestaña se abre la pantalla, ni quitar la pestaña Proyecto (parte 35).
- **Cierre:** los controles de `./internal/app/...`, `./internal/project/...` y `./internal/screen/...`.

```check
no-file internal/app/config.go
file internal/app/open_screen.go
tested internal/app/open_screen.go
no-match internal/project /ExtSync/
absent internal/i18n/locales/es/app.toml "config_short"
```

### [x] Task 3: Escribir encima de un `php.ini` editado guarda una copia

- **Objetivo:** nadie pierde lo que escribió a mano, ni con `--force` ni desde la pantalla.
- **Entrega:**
  - En `phpini`, un cambio con `Force` guarda cada `php.ini` editado a mano que va a reemplazar, a su lado y con la regla de `keepIni`, después de que PHP arrancó con los nuevos y antes de la primera escritura. Si la copia no se puede guardar, no se escribe nada. Un `php.ini` que nadie editó no deja copia. La importación y la migración guardan la suya por el mismo camino, una sola vez.
  - `RegeneratedVersion` gana `backup`: la ruta de la copia, o `null`. Lo llevan los documentos de `phpv ext enable|disable`, `phpv ini set|unset|edit` y `phpv sync`. En texto, después del bloque LISTO, sale la línea tenue `phpini.import_backup` por cada copia.
  - `phpv update --force` guarda el `php.ini` editado en la carpeta del parche nuevo con `KeepIni`, llena el campo `backup` de `versionUpdate` y dice la ruta con `versions.repaired_backup`.
  - Los textos `flag_force` de `phpini`, `project` y `versions`, `phpini.php_ini_edited_hint` y `doctor.php_ini_edited_hint` dicen que `--force` reemplaza el archivo y deja una copia, y que `phpv ini import` conserva los cambios.
  - En la pantalla, guardar en Extensiones, en Ajustes o en Proyecto con un `php.ini` editado a mano abre una pregunta de sí o no, `screen.edited_question_one|many`: nombra las versiones, dice que se guarda una copia y que `phpv ini import` conserva esos cambios. Sí repite el mismo cambio con `Force`; no y `esc` no escriben nada, y los cambios siguen marcados. Después del LISTO, la franja lleva la línea de cada copia.
  - Salen `screen.Options.Force`, `matrix.Options.Force` y la clave `screen.hint_edited`.
- **Pruebas:** cada orden con `--force` y dos versiones, una editada y otra no; dos ediciones seguidas con `--force`, que dejan dos copias, y la misma edición dos veces, que deja una; un nombre de copia ocupado; una copia que no se puede escribir; un PHP que no arranca con el cambio, que no deja copia; un `php.ini` de solo lectura, que `--force` no salta; `update --force` con el `php.ini` editado mientras la descarga corría; en la pantalla, sí, no y `esc` en las tres pestañas, con una y con dos versiones, y un `php.ini` editado otra vez mientras la pregunta espera; ventanas de 50 y 80 columnas.
- **No hacer:** importar los cambios desde la pantalla; preguntar en la ventana de `phpv sync` (parte 38).
- **Cierre:** los controles de `./internal/phpini/...`, `./internal/versions/...`, `./internal/project/...`, `./internal/screen/...` y `./internal/app/...`.

```check
matches internal/phpini/writing.go /json:"backup"/
file internal/screen/edited.go
tested internal/screen/edited.go
contains internal/i18n/locales/es/screen.toml "edited_question_one"
absent internal/i18n/locales/es/screen.toml "hint_edited"
no-match internal/screen/matrix/model.go /Force/
```

### [x] Task 4: La ayuda nombra todo

- **Objetivo:** todo lo que phpv sabe hacer se encuentra en `phpv help`.
- **Entrega:**
  - `phpv help`, `phpv --help` y `phpv` sin terminal imprimen la pantalla `help`: primero `phpv` solo, sin título, y los cinco grupos, con cada orden de `ext` y de `ini` en su línea. Los títulos «Extensiones» y «Ajustes» son las claves nuevas `app.group_extensions` y `app.group_settings`. El texto de cada línea es el corto (`Short`) de esa orden, que es también el que imprime la ayuda de su grupo. Los textos de la pantalla son los de `es`; los de `en` dicen lo mismo.
  - `phpv completion --help` imprime la pantalla `completion`: el texto largo y el uso, sin las secciones de opciones, porque ninguna cambia el script.
  - Las pantallas `current` y `self-update` ganan su prueba en el paquete que las imprime.
  - Salen `unlistedCommands` y las claves `help_sync`, `help_ext_ini` y `group_configuration`. La prueba que compara los grupos con las órdenes de phpv recorre todas, las de `ext` e `ini` incluidas, y no admite excepciones: `help` y los grupos sin acción propia no cuentan como orden.
- **Pruebas:** `consoletest.Screen` con las cuatro pantallas; las tres formas de pedir la ayuda; `phpv ext` y `phpv ini` solos, y `phpv help ini`; ventanas de 50, 80 y 160 columnas; una orden inventada que falta en los grupos, que pone roja la prueba.
- **No hacer:** cambiar el nombre de una orden o de una opción.
- **Cierre:** los controles de `./internal/app/...`, `./internal/versions/...`, `./internal/selfupdate/...`, `./internal/phpini/...`, `./internal/project/...` y `./internal/conventions/...`.

```check
absent internal/app/help_test.go "unlistedCommands"
matches internal/app/screens_test.go /"completion"/
matches internal/selfupdate /Screen\(t, "self-update"/
matches internal/versions /Screen\(t, "current"/
contains internal/i18n/locales/es/app.toml "group_settings"
```

### [x] Task 5: `phpv doctor` revisa esta máquina, y nada más

- **Objetivo:** `phpv doctor` dice lo mismo en cualquier carpeta.
- **Entrega:**
  - Sale el control `project_extensions`, con su sección, sus claves de `doctor`, `Options.Getwd` y los atajos que solo usaba él (`Result.Ways`, `way_*`, `phpini.HasExtensionDLL`). El documento de `--json` pierde ese control; quien revisaba un proyecto en CI usa `phpv sync --check`.
  - `doctor.title` dice que revisa PHP, Composer y esta máquina, como la pantalla `doctor`.
  - `php_ini_read_none_hint` nombra `phpv ini import`, que escribe el `php.ini` que falta.
- **Pruebas:** `consoletest.Screen` con `doctor` y con `screen-diagnosis`; el mismo resultado en una carpeta con `composer.json`, en una sin él y en una que no se puede leer; un `composer.json` roto, que ya no cambia nada; el paso de `php_ini_read` sin `php.ini`, corrido como lo dice el texto, que deja el control en bien.
- **No hacer:** mover ese control a otra orden: `phpv sync --check` ya lo cubre.
- **Cierre:** los controles de `./internal/doctor/...`, `./internal/screen/...`, `./internal/phpini/...` y `./internal/app/...`.

```check
no-file internal/doctor/project.go
no-match internal/doctor/doctor.go /Getwd/
absent internal/i18n/locales/es/doctor.toml "project_extensions"
absent internal/i18n/locales/es/doctor.toml "phpv config"
```

### [x] Task 6: Ningún texto de las órdenes habla de capas

- **Objetivo:** quien usa phpv lee «tus ajustes», para todas las versiones o para una, y no cómo los guarda phpv.
- **Entrega:**
  - Los textos de `app`, `composer`, `console`, `doctor`, `phpini`, `picker`, `project`, `selfupdate`, `setup` y `versions` dejan de usar las palabras que la parte 32 prohibió en `phpini`, en los dos idiomas. Un ajuste es «de todas las versiones» o «solo de PHP 8.5».
  - La prueba de esas palabras pasa a `internal/conventions/words_test.go`, lee todos los catálogos de `internal/i18n/locales` y nombra el archivo, la clave y la palabra. `screen` es su única excepción, escrita en la prueba con su razón: la parte 36 la quita. `console.state_inherits` ya no existe.
  - El comentario que abre el bloque de `php.ini` dice `; ---- Generated by phpv. Do not edit: use phpv, phpv ext or phpv ini.`.
- **Pruebas:** la prueba de palabras con un texto que las trae, en mayúsculas y pegadas a un signo; un catálogo nuevo, que también se lee; un `php.ini` escrito por v0.2.0, con el comentario de antes, que no cuenta como editado ni como atrasado, y que la siguiente orden que escribe pone al día; los textos largos de `phpv sync`, `phpv install`, `phpv update` y `phpv uninstall` en ventanas de 50 columnas.
- **No hacer:** cambiar los nombres del código, de los archivos `.toml` de capas ni de los campos de `--json`.
- **Cierre:** los controles de `./internal/...`.

```check
file internal/conventions/words_test.go
absent internal/phpini/render.go "phpv config"
absent internal/i18n/locales/es/versions.toml "capa"
absent internal/i18n/locales/es/setup.toml "capa"
absent internal/i18n/locales/es/project.toml "capa"
absent internal/i18n/locales/es/doctor.toml "capa"
```

## Debts

- Tarea 1: `docs/specs/terminal.md` (tabla de órdenes y la nota de `--json`) y `docs/specs/core-and-config.md` («Commands» y «phpv list and phpv current») todavía nombran `phpv list --remote --all`, que ya no existe.
