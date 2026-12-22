# Parte 32: Los ajustes, como PHP los usa

**Objetivo:** que lo que phpv dice de una directiva sea lo que PHP usa. `phpv ini list` enseña el valor que usa el PHP de cada versión, marcado donde lo fijó el usuario; `phpv ini path`, `ini edit` e `ini import` imprimen sus pantallas aprobadas; y ningún texto de `phpv ini` ni de `phpv ext` habla de capas, como pide [D18](../specs/core-and-config.md#d18-phpv-shows-what-php-loads-not-its-layers).

**Qué queda fuera:** la pantalla completa, que sigue con su matriz hasta la parte 36; `phpv ext list`, que no cambia; las descripciones del manual de PHP (parte 36); los textos de los demás paquetes (parte 34).

**Arquitectura:**

- `phpini` gana una lectura de los ajustes que le pregunta al PHP de cada versión, junto a la matriz de la pantalla.
- `console` gana una celda de dos tonos y una línea tenue cuyo `■` va en acento, que pide la pantalla `ini-list`.
- Los casos de uso de `ini edit` e `ini import` hacen lo mismo que hoy: cambia lo que cuentan.
- Ningún paquete nuevo y ningún borde de importación nuevo.

**Tecnologías:** Go 1.27.5 y los módulos de `go.mod`, sin módulos nuevos.

**Especificación:**

- [D18](../specs/core-and-config.md#d18-phpv-shows-what-php-loads-not-its-layers), [D19](../specs/core-and-config.md#d19-every-list-is-whole-and-can-be-searched) y [D22](../specs/core-and-config.md#d22-cada-versión-cuenta-su-resultado); [Settings](../specs/core-and-config.md#settings), [Edits keep comments](../specs/core-and-config.md#edits-keep-comments), [Import](../specs/core-and-config.md#import) y [Writing safely](../specs/core-and-config.md#writing-safely); y la entrada *Your settings* del [glosario](../specs/core-and-config.md#glossary), que dice cómo nombra un texto los ajustes de todas las versiones, los de una y un valor que nadie fijó.
- [terminal.md](../specs/terminal.md#every-other-command): las filas de `phpv ext enable`, `disable`, `phpv ini set`, `unset`, `get`, `list`, `path`, `edit` e `import`.
- Pantallas de `docs/specs/screens`: `ini-list`, `ini-path`, `ini-edit` e `ini-import`, nuevas; `ini-set` e `ini-get`, que conservan sus pruebas.
- Los skills `go-architecture`, `go-code-style`, `go-testing`, `terminal-design`, `plan-execution` y `git-workflow`.

**Restricciones globales:**

- Rama `feat/settings-as-php-reads`: la crea el orquestador desde `origin/main`, con la parte 30 ya fusionada y las cuatro pantallas en su primer commit. La prueba de `internal/conventions` que busca una pantalla sin su prueba sale roja hasta la tarea 4: la tarea 1 da la suya a `ini-list`, la 2 a `ini-path`, la 3 a `ini-edit` y la 4 a `ini-import`. Un commit por tarea. Sin push: el orquestador sube y abre el pull request.
- Las pruebas en esta máquina corren con `-p 2` y `GOMAXPROCS=6`, un `go test` a la vez, en carpetas de phpv temporales.
- El lint corre dos veces: como ve el código esta máquina, y con `GOOS=linux`, con un `golangci-lint` compilado para esta máquina fuera del repositorio. Un ayudante que solo usan pruebas `_windows_test.go` vive en un archivo `_windows_test.go`.
- La pantalla completa conserva `SettingMatrix`, `ExtensionMatrix` y sus pestañas.
- El estado `INHERITS` conserva sus textos, `console.state_inherits`, y su fila en la spec: los quita el orquestador al cerrar la parte.

## Bibliotecas

| Pieza | Candidato | Decisión | Razón |
|---|---|---|---|
| El valor de cada directiva en una versión | `build.settings`, de `internal/phpini/build.go` | Se usa | Corre el PHP de una versión una sola vez con su `php.ini`, o sin ninguno, y da `ini_get_all()` con los valores que una terminal cambia como los tiene el `php.ini`, igual que `phpv ini get`. |
| Qué fija cada archivo de ajustes | `readOrderedLayer`, de `internal/phpini/setting_order.go` | Se usa | Lee un archivo que puede no existir, como la matriz. |
| Qué versiones están atrasadas | `(*Service).Stale`, de la parte 30 | Se usa | Es la única definición. |
| Una celda de dos tonos | `console.Cell`, de `internal/console/table.go` | Se cambia | Hoy tiene un texto y un tono; `ini-list` dibuja `■` en acento y el valor en fuerte en una celda. |
| Un dato que cabe en su línea | `(*Console).LeaderFits`, de `internal/console/leader.go` | Se usa | `phpv doctor` ya lo usa para poner un conteo donde no caben los nombres. |
| Una lista de versiones en una frase | `console.Names`, de `internal/console/names.go` | Se usa | Une los nombres como lo hace cada idioma. |
| Textos en plural | `Translator.Plural`, de `internal/i18n/plural.go` | Se usa | Elige `<nombre>_one` o `<nombre>_many`. |
| Dependencia nueva | ninguna | Ninguna | Nada aquí pide código que phpv no tenga. |

## Piezas

| Pieza | Paquete | Archivo | Qué hace |
|---|---|---|---|
| `Service.SettingList`, `SettingList`, `SettingValues` | `phpini` | `settings_list.go` (nuevo) | El valor que usa el PHP de cada versión para cada directiva, y quién lo fijó. |
| `phpv ini list` | `phpini` | `commands_ini.go`, `commands_ini_list.go` | Lee la lista e imprime la pantalla `ini-list`. |
| Celda de dos tonos y leyenda de `■` | `console` | `table.go`, `block.go` | Dibujan lo que pide `ini-list`, para toda orden. |
| `phpv ini path` | `phpini` | `commands_ini.go` | Imprime la pantalla `ini-path`. |
| El informe de `phpv ini edit` | `phpini` | `commands_ini_edit.go`, `edit.go` | Imprime la pantalla `ini-edit`. |
| El informe de `phpv ini import` | `phpini` | `commands_ini_import.go` | Imprime la pantalla `ini-import`. |
| `phpv ini unset`, `ini get`, `ext enable`, `ext disable` | `phpini` | `commands_writing.go`, `commands_ini_get.go` | Dicen qué pasó sin nombrar una capa. |
| Los textos de `phpini` | `i18n` | `locales/en/phpini.toml`, `locales/es/phpini.toml` | Hablan de los ajustes del usuario. |

## Hechos

- **Los valores que cambia una terminal.** PHP en una terminal se da `max_execution_time`, `max_input_time`, `output_buffering`, `implicit_flush`, `html_errors` y, hasta PHP 8.4, `register_argc_argv`, por encima de cualquier `php.ini`. `phpexec.PHP.Settings`, de `internal/phpexec/php.go`, que llama `build.settings`, ya los da como los tiene el `php.ini` ([Settings](../specs/core-and-config.md#settings)).
- **`«` y `»`** caben en un texto: `textPunctuation`, de `internal/conventions/terminal_test.go`, los deja pasar, con `¿` y `¡`.
- **Lo que una prueba de pantalla deja variar** es lo que trae cada corrida: los números, cuánto tardó un paso y, por eso, cuántos puntos llenan una línea ([Approved screens](../specs/terminal.md#approved-screens)). Una ruta no: `ini-path` se dibuja desde `C:\Users\ana\AppData\Local\phpv`.

## Tareas

### [ ] Task 1: `phpv ini list` enseña lo que usa cada PHP

- **Objetivo:** `phpv ini list [texto]` imprime la pantalla `ini-list`: todas las directivas, con el valor que usa el PHP de cada versión y un `■` donde lo fijó el usuario.
- **Entrega:**
  - `(*Service).SettingList(ctx context.Context, version string) (SettingList, error)`, en `internal/phpini/settings_list.go`. Las columnas son todas las versiones instaladas, en orden numérico, o solo `version` cuando no está vacía; una que no está instalada es un `*NotInstalledError`, y una dañada, un `*home.DamagedError`. Corre el PHP de cada columna una vez; uno que no arranca es un `*PHPError`. Las filas son todas las directivas que conoce el PHP de alguna columna, o que fijan los ajustes de todas las versiones o los de una columna, por nombre. Sin versiones instaladas, no da columnas ni filas.
  - `SettingList` tiene `Versions []string` (`json:"versions"`), `Settings []SettingValues` (`json:"settings"`) y `Notices []Notice` (`json:"notices"`), los tres impresos como listas también vacíos. `SettingValues` tiene `Directive string` (`json:"directive"`); `Values map[string]*string` (`json:"values"`), por columna, el valor que usa su PHP, o `null` cuando no conoce la directiva; y `SetBy map[string]string` (`json:"set_by"`), por columna: `SettingFromVersion` (`version`) cuando la fijan los ajustes de esa versión, `SettingFromGlobal` (`global`) cuando la fijan los de todas y no los de esa, y `SettingFromBase` (`base`) en otro caso.
  - `phpv ini list` lee `SettingList` con la versión de `--php` e imprime, como dice su [fila de terminal.md](../specs/terminal.md#every-other-command):
    - El Topic `AJUSTES`: sin texto, `phpini.ini_list_title` con cuántas filas hay; con texto, `phpini.ini_list_matching`, en plural, con cuántas filas lo tienen, de cuántas, y el texto; sin versiones instaladas, `phpini.ini_list_empty` (no hay directivas que listar) y nada más.
    - La tabla, cuando hay filas: el encabezado `phpini.header_directive` y cada versión, la más antigua primero; una fila por directiva cuyo nombre tiene el texto, sin distinguir mayúsculas. Una celda es el valor; `""` cuando está vacío; o `phpini.load_absent`, tenue, cuando su PHP no conoce la directiva. Una celda que fijó el usuario empieza con `■` en acento y un espacio, y su valor va en fuerte; `phpini.load_absent` sigue tenue detrás del `■`.
    - Cuando se ve algún `■`, la línea tenue `phpini.ini_list_marked`, con `■` en acento.
    - Los avisos `php_ini_stale` de la parte 30, uno por versión atrasada.
    - La línea tenue `phpini.ini_list_change`, con la orden `phpv ini set memory_limit 256M` en acento.
    - Con `--json`, `SettingList` con solo las filas que tienen el texto.
  - `console.Cell` lleva trozos con su propio tono, y la tabla mide una celda por todos ellos; una celda de un texto y un tono se imprime como hoy. `console` da una línea tenue donde `■` va en acento. Cada una tiene su archivo golden en `internal/console`.
  - `--changed` sale, con `flagChanged`, `SettingMatrixRequest.Changed` y los textos `phpini.flag_changed`. `phpv ini list --changed` es un mal uso, con salida 2. Un texto que ningún código usa después sale de los dos idiomas; uno que usa la pantalla completa, como `phpini.header_global`, se queda.
- **Pruebas:**
  - La pantalla `ini-list` con `consoletest.Screen`: versiones 8.4 y 8.5 cuyos PHP dan las seis directivas de la pantalla, `max_memory_limit` conocida solo por 8.5, `memory_limit` en `-1` para todas las versiones y en `512M` para 8.5, y el texto `memory`.
  - Sin texto, el título cuenta todas las filas. Un texto que ningún nombre tiene imprime el título y la línea de `phpv ini set`, sin tabla ni leyenda. Una lista sin marcas no tiene leyenda.
  - `--php 8.5` da una columna. Una directiva fijada para todas las versiones que el PHP de 8.4 no conoce lee `■` y `no existe` en 8.4.
  - Un `php.ini` atrasado: la celda tiene el valor que usa PHP, no el de los ajustes, y sale el aviso.
  - Sin versiones: `phpini.ini_list_empty`, y `{"versions":[],"settings":[],"notices":[]}` con `--json`.
  - `--json` tiene `values` con `null` donde un PHP no conoce la directiva, y `set_by` con sus tres valores.
  - Un PHP que no arranca: salida 1 y ninguna línea antes del error.
  - Ventanas de 50, 80 y 160 columnas.
- **No hacer:** cambiar `SettingMatrix`, `Service.SettingMatrix`, la pantalla completa ni `phpv ext list`.
- **Cierre:** los controles de `./internal/phpini/...` y `./internal/console/...`.

```check
file internal/phpini/settings_list.go
tested internal/phpini/settings_list.go
contains internal/phpini/settings_list.go "json:\"set_by\""
matches internal/phpini /Screen\(t, "ini-list"/
absent internal/phpini/commands_ini.go "flagChanged"
contains internal/i18n/locales/es/phpini.toml "ini_list_matching_many"
contains internal/i18n/locales/en/phpini.toml "ini_list_marked"
absent internal/i18n/locales/es/phpini.toml "flag_changed"
```

### [ ] Task 2: `phpv ini path` nombra los archivos de tus ajustes

- **Objetivo:** `phpv ini path` imprime la pantalla `ini-path`.
- **Entrega:**
  - El Topic `AJUSTES` con `phpini.ini_path_title` y la carpeta de phpv, entera.
  - Las filas, cada una con su archivo desde la carpeta de phpv como dato, en tono normal: `phpini.path_global` (tus ajustes de todas las versiones) con `config\global.toml`; y, para la versión activa o la de `--php`, `phpini.path_version` (tus ajustes de esa versión) con su archivo, y `phpini.path_php_ini` (el `php.ini` que lee ese PHP) con el suyo. Sin versión activa y sin `--php`, solo la primera fila.
  - `--json` imprime `Paths` como hoy, byte por byte. Los textos `phpini.path_global_layer` y `phpini.path_version_layer` salen, y `phpini.path_php_ini` lleva solo la versión.
- **Pruebas:**
  - La pantalla `ini-path` con `consoletest.Screen`, desde `C:\Users\ana\AppData\Local\phpv` con 8.5 activa, en un archivo `_windows_test.go`.
  - Sin versión activa y sin `--php`: el Topic y la primera fila. `--php 8.4` da los archivos de 8.4. `--php 7.4` sin instalar termina como hoy.
  - Su documento `--json`, como hoy.
- **No hacer:** cambiar `Service.Paths` ni su documento.
- **Cierre:** los controles de `./internal/phpini/...`.

```check
matches internal/phpini /Screen\(t, "ini-path"/
contains internal/i18n/locales/es/phpini.toml "ini_path_title"
contains internal/i18n/locales/en/phpini.toml "path_global ="
absent internal/i18n/locales/es/phpini.toml "path_global_layer"
```

### [ ] Task 3: `phpv ini edit` imprime su pantalla

- **Objetivo:** `phpv ini edit` dice dónde se abre la copia antes de abrirla, la comprueba en un paso y termina con cuántas versiones tomaron los ajustes, como la pantalla `ini-edit`.
- **Entrega:**
  - Antes de abrir el editor, un bloque INFO: `phpini.edit_opening_notepad_every` (tus ajustes, en el Bloc de notas) o `phpini.edit_opening_notepad_only` (lo mismo, con tus ajustes de una versión) cuando el `Editor` no espera; `phpini.edit_opening_editor_every` y `phpini.edit_opening_editor_only`, con «tu editor de texto», cuando espera. Sale una sola vez, también cuando la copia se vuelve a abrir.
  - La pregunta `phpini.edit_apply`, como hoy, solo con el Bloc de notas.
  - El paso `phpini.edit_step_check` (comprobar la copia): LISTO cuando la copia pasa lo que [Edits keep comments](../specs/core-and-config.md#edits-keep-comments) revisa antes de escribir, que son las reglas del formato, la DLL de una extensión que activan los ajustes de una versión y un PHP que arranca con cada `php.ini` nuevo; FALLÓ cuando algo de eso falla, antes de la razón y de la pregunta para volver a abrir la copia, o antes del error cuando la pregunta no llega al usuario. Un alto por otra razón, como un `php.ini` editado a mano, no imprime el paso.
  - Ninguna línea por cambio. Una fila por `php.ini`, con su tiempo, como hoy; NO ESCRITO cuando no se pudo reemplazar, y el error detrás.
  - LISTO: `phpini.edit_applied`, en plural, con cuántos `php.ini` se escribieron; sin versiones instaladas, `phpini.edit_saved` (tus ajustes se guardaron). Una copia que quedó como estaba no imprime el paso: con algún `php.ini` escrito de nuevo, por atrasado o por ausente, sus filas y `phpini.edit_unchanged_written` (tus ajustes no cambiaron, y los `php.ini` de arriba se volvieron a escribir); sin ninguno, `phpini.edit_unchanged`, como hoy. Una copia no aplicada: `phpini.edit_declined`, como hoy. La nota de una copia guardada: `phpini.edit_kept`, como hoy.
  - Los avisos de la parte 29 sobre una versión dañada salen después de las filas.
  - `--json` imprime el `Writing` como hoy. El texto `phpini.edit_unchanged_layer` sale.
- **Pruebas:**
  - La pantalla `ini-edit` con `consoletest.Screen`: el Bloc de notas, la respuesta `sí`, los ajustes de todas las versiones, y 8.4 y 8.5.
  - El INFO está en la salida antes de llamar a `Editor.Open`. Con un `Editor` que espera, nombra tu editor de texto y no hay pregunta. Con `--php 8.5`, dice tus ajustes de PHP 8.5.
  - Una copia que rompe el formato: el paso FALLÓ, la razón y la pregunta; con la respuesta sí y la copia arreglada, el paso LISTO y ningún INFO más.
  - Una copia que quedó como estaba, con y sin un `php.ini` por escribir; una copia no aplicada; ninguna versión instalada.
  - Un `php.ini` que no se pudo reemplazar: la fila NO ESCRITO, ningún LISTO final, y el error.
- **No hacer:** cambiar lo que `Service.Edit` revisa o escribe, ni la copia que guarda.
- **Cierre:** los controles de `./internal/phpini/...`.

```check
matches internal/phpini /Screen\(t, "ini-edit"/
contains internal/i18n/locales/es/phpini.toml "edit_step_check"
contains internal/i18n/locales/en/phpini.toml "edit_opening_editor_only"
contains internal/i18n/locales/es/phpini.toml "edit_applied_many"
absent internal/i18n/locales/es/phpini.toml "edit_unchanged_layer"
```

### [ ] Task 4: `phpv ini import` imprime su pantalla

- **Objetivo:** `phpv ini import` enseña una fila por versión, con lo que pasó a sus ajustes, como la pantalla `ini-import`.
- **Entrega:**
  - INFO: `phpini.import_searching_every` (buscando ediciones a mano en cada `php.ini`); con `--php`, `phpini.import_searching_only`, lo mismo en el `php.ini` de esa versión.
  - Una fila por versión del resultado, la más antigua primero, con la etiqueta `phpini.import_version`:
    - Con ediciones a mano: los nombres de `Imported`, separados por «, » en su orden, en tono normal, y LISTO. Cuando no caben, según `LeaderFits`, su conteo, `phpini.import_moved`, en plural. Cuando nada pasó, el dato tenue `phpini.import_nothing_moved` y LISTO.
    - Sin ediciones y con el `php.ini` atrasado: el dato tenue `phpini.import_refreshed`, de la parte 30, y LISTO.
    - Sin ediciones y al día: el dato tenue `phpini.import_unedited` y OMITIDO.
    - Una cuyo `php.ini` no se pudo reemplazar: NO ESCRITO.
  - Un AVISO por cada entrada que quedó fuera, con `WarnLeftOut`, después de las filas.
  - LISTO, cuando ningún error detuvo la orden: `phpini.import_done_directives`, en plural, cuando todo lo que pasó son directivas; `phpini.import_done_changes`, en plural, cuando también pasó una extensión; las versiones que las tomaron van unidas con `console.Names`. `phpini.import_done_nothing` cuando algún `php.ini` tenía ediciones y ninguna pasó. `phpini.import_done_refreshed`, en plural, cuando no había ediciones y algún `php.ini` atrasado se puso al día. `phpini.import_none`, como hoy, cuando no había nada que hacer.
  - Después de LISTO, la línea tenue `phpini.import_backup` por cada versión con copia, con su ruta desde la carpeta de phpv, como `versions\8.5\php.ini.phpv-bak`, en una línea.
  - `--json` imprime `ImportResult` como lo dejó la parte 30. El texto `phpini.import_not_edited` sale.
- **Pruebas:**
  - La pantalla `ini-import` con `consoletest.Screen`: 8.4 sin ediciones y 8.5 con `memory_limit` y `upload_max_filesize` editadas a mano.
  - Una extensión que pasó; nombres que no caben, donde sale el conteo; una versión con solo entradas fuera, con `nothing_moved`, su AVISO y `import_done_nothing`; ninguna edición, con todas las filas OMITIDO e `import_none`; una atrasada y ninguna editada; una atrasada y una editada; `--php 8.5`, con una fila.
  - Un `php.ini` que no se pudo reemplazar: NO ESCRITO, ningún LISTO final, y el error.
- **No hacer:** cambiar lo que `Service.Import` lee, pasa o escribe, ni `phpv setup`, que también llama a `WarnLeftOut`.
- **Cierre:** los controles de `./internal/phpini/...` y `./internal/setup/...`.

```check
matches internal/phpini /Screen\(t, "ini-import"/
contains internal/i18n/locales/es/phpini.toml "import_searching_every"
contains internal/i18n/locales/en/phpini.toml "import_done_changes_many"
contains internal/i18n/locales/es/phpini.toml "import_unedited"
absent internal/i18n/locales/es/phpini.toml "import_not_edited"
```

### [ ] Task 5: `phpv ini` y `phpv ext` hablan de tus ajustes

- **Objetivo:** ninguna salida de `phpv ini` ni de `phpv ext`, con su ayuda, nombra una capa, la base o un valor heredado.
- **Entrega:**
  - `phpv ini unset`: la fila de la directiva da el valor que tenía, `→` y la palabra `phpini.value_removed`, en fuerte, como `ini-set` dibuja el valor nuevo, y LISTO.
  - `phpv ini get`: cuando nadie fijó la directiva, el dato de `phpini.get_set_by` es `phpini.get_by_default` (PHP 8.5 de fábrica), sin archivo, en lugar de `phpini.get_layer_base`. Su documento conserva `"layer": "base"`.
  - `phpv ext enable` y `disable`: un nombre que sale de los ajustes de una versión, porque los de todas ya dan lo pedido, imprime ACTIVADA para `enable` y DESACTIVADA para `disable`.
  - `console.Inherits` sale, con todos sus usos.
  - Todos los textos de `phpini.toml`, en los dos idiomas, con la ayuda de `phpv ini`, `phpv ext` y cada orden suya, hablan de tus ajustes como los nombra el glosario: tus ajustes de todas las versiones, tus ajustes de PHP 8.5, PHP 8.5 de fábrica. Un texto nombra un archivo, como `config\8.5.toml`, donde el usuario necesita su ruta. Los comentarios de los archivos de textos sí pueden nombrar capas.
  - Una prueba de `internal/phpini` falla cuando un texto de `phpini`, en cualquier idioma, tiene una de estas palabras, entera y sin distinguir mayúsculas: `layer`, `layers`, `inherit`, `inherits`, `inherited`, `base`, `capa`, `capas`, `hereda`, `heredan`, `heredado`. Su mensaje nombra la clave y la palabra. La parte 34 la lleva a los demás paquetes.
- **Pruebas:**
  - `phpv ini unset memory_limit --php 8.5`, con `512M` en los ajustes de 8.5: el valor, la flecha, la palabra y LISTO. Quitar una directiva que esos ajustes no fijan sigue con `(YA ESTABA)`.
  - `phpv ini get` de una directiva que nadie fijó: de fábrica, sin archivo.
  - `phpv ext enable gd --php 8.5`, con `gd = true` para todas y `gd = false` para 8.5: ACTIVADA, y los ajustes de 8.5 sin `gd`. Lo mismo con `disable` al revés: DESACTIVADA.
  - La prueba de las palabras, roja con un texto que tiene `capa`.
  - Las pantallas `ini-set` e `ini-get` siguen pasando.
- **No hacer:** cambiar un texto de otro paquete; quitar los textos del estado `INHERITS`; quitar `phpini.cell_inherit`, que dibuja la pantalla completa.
- **Cierre:** los controles de `./internal/phpini/...`, `./internal/console/...`, `./internal/setup/...` e `./internal/i18n/...`.

```check
absent internal/phpini/commands_writing.go "console.Inherits()"
absent internal/console/state.go "func Inherits()"
contains internal/i18n/locales/es/phpini.toml "value_removed"
contains internal/i18n/locales/en/phpini.toml "get_by_default"
no-match internal/i18n/locales/es/phpini.toml /^[a-z_]+ = ".*\b([Cc]apas?|[Hh]ereda)/
no-match internal/i18n/locales/en/phpini.toml /^[a-z_]+ = ".*\b([Ll]ayers?|[Ii]nherit)/
```

## Debts
