# Parte 36: Extensiones y Ajustes, con el manual de PHP

**Objetivo:** que las pestañas Extensiones y Ajustes enseñen todo lo que tiene cada PHP, con el valor que usa y una línea que dice qué es. Hoy son una matriz de capas: solo lista lo que alguien ya tocó, una celda `·` obliga a saber qué hereda de qué, y ninguna directiva dice para qué sirve.

**Qué queda fuera:** los mismos editores en la ventana de `phpv sync` (parte 38); las líneas del manual en `phpv ext list`, `phpv ini list` y `phpv ini get`; fijar desde la pantalla una directiva que ningún PHP instalado conoce, que sigue siendo trabajo de `phpv ini set`; importar un `php.ini` editado a mano desde la pantalla.

**Arquitectura:**

- `internal/phpmanual`, un paquete base nuevo, lleva dentro del binario las secciones y las líneas del manual de PHP, en inglés y en español. Lo consume `internal/screen/config`.
- `internal/screen/config`, un paquete nuevo, reemplaza a `internal/screen/matrix`: las dos pestañas, el alcance, los cambios sin guardar y guardarlos. Dibuja con `internal/screen/list`, de la parte 35.
- `phpini` dice quién fija cada extensión, y es el único que decide si la capa de una versión necesita la clave. La pantalla pide un estado, como `phpv ext enable`.
- Bordes de importación nuevos: `screen` → `screen/config`, en lugar de `screen/matrix`, y `screen/config` → `phpini`, `phpmanual`, `screen/list` y los paquetes base. `phpmanual` no importa ningún paquete de phpv.

**Tecnologías:** Go 1.27.5 y los módulos de `go.mod`, sin módulos nuevos.

**Especificación:**

- [D18](../specs/core-and-config.md#d18-phpv-shows-what-php-loads-not-its-layers), [D19](../specs/core-and-config.md#d19-every-list-is-whole-and-can-be-searched), [D20](../specs/core-and-config.md#d20-sections-and-descriptions-from-the-php-manual), [D22](../specs/core-and-config.md#d22-cada-versión-cuenta-su-resultado) y [D26](../specs/core-and-config.md#d26-la-pantalla-pregunta-antes-de-pisar-un-phpini-editado-a-mano), que mandan sobre lo que difiera.
- [Extensions](../specs/core-and-config.md#extensions), [Settings](../specs/core-and-config.md#settings), [Terminal UI](../specs/core-and-config.md#terminal-ui) y [la pantalla completa](../specs/terminal.md#the-full-screen), que el orquestador deja al día antes de empezar.
- Las pantallas `screen-extensions`, `screen-extensions-changed`, `screen-settings`, `screen-settings-changed` y `screen-settings-edit` de `docs/specs/screens`, que el orquestador deja aprobadas.
- Los skills `go-architecture`, `go-code-style`, `go-testing`, `terminal-design`, `plan-execution` y `git-workflow`.

**Restricciones globales:**

- Rama `feat/settings-with-the-manual`: la crea el orquestador desde `origin/main`, con la parte 35 ya fusionada y las cinco pantallas en su primer commit. La prueba que busca una pantalla sin su prueba sale roja hasta la tarea 5. Un commit por tarea. Sin push: el orquestador sube y abre el pull request.
- Hasta la tarea 5 la pantalla sigue usando `internal/screen/matrix`: el paquete nuevo crece a su lado, con sus pruebas, y phpv no cambia para el usuario.
- Las pruebas en esta máquina corren con `-p 2` y `GOMAXPROCS=6`, un `go test` a la vez, en carpetas de phpv temporales.
- Lo que una tarea deja sin uso sale en esa misma tarea, con sus textos en los dos idiomas y sus pruebas: `go tool deadcode -test ./...` no encuentra nada al cerrar la parte.
- `NOTICE` da crédito al manual de PHP antes de que esta parte se fusione. Ese archivo lo cambia el dueño.

## Bibliotecas

| Pieza | Candidato | Decisión | Razón |
|---|---|---|---|
| Leer el manual | `encoding/xml` | Biblioteca estándar | Solo lo lee la prueba que genera los datos. Con `Strict` en `false` y una tabla de entidades lee las piezas que hacen falta sin el DTD de DocBook. |
| Guardar el catálogo | `github.com/pelletier/go-toml/v2` v2.4.3, ya en `go.mod` | Se usa | El mismo formato que las traducciones: un cambio del manual se lee en el diff. |
| Editar un valor en su celda | `charm.land/bubbles/v2/textinput` v2.2.2, ya en `go.mod` | Se usa | Es el editor de hoy. |
| Una tabla de Bubbles en lugar de `screen/list` | `charm.land/bubbles/v2/table` | No | La parte 35 ya decidió la lista: secciones, búsqueda y texto de la fila. |
| Dependencia nueva | ninguna | Ninguna | Nada de esta parte la pide. |

## Piezas

| Pieza | Paquete | Archivo | Qué hace |
|---|---|---|---|
| `Manual`, `Section`, `Open` | `phpmanual` | `manual.go` (nuevo) | Abre los datos de un idioma, da la línea de una directiva o de una extensión, y reparte directivas en secciones. |
| Los datos | `phpmanual` | `manual_en.toml`, `manual_es.toml` (nuevos) | Lo que dice el manual, con su origen, su commit y su licencia. |
| El lector del manual | `phpmanual` | `source_test.go` (nuevo) | Lee las carpetas de `php/doc-en` y `php/doc-es`. |
| La prueba que compara o reescribe los datos | `phpmanual` | `update_test.go` (nuevo) | Con las dos carpetas y `-update`, reescribe los datos. |
| Quién fija una extensión | `phpini` | `loaded.go` | `LoadedRow` gana `SetBy` y `Global`. |
| Lo que el usuario fijó para todas las versiones | `phpini` | `settings_list.go` | `SettingValues` gana `Global`. |
| `TurnExtension` | `phpini` | `apply.go`, `extensions.go` | Pide una extensión activa o apagada, y la capa de la versión guarda la clave solo si hace falta. |
| El modelo de las dos pestañas | `screen/config` | `model.go`, `update.go`, `msgs.go`, `view.go`, `keys.go` (nuevos) | Lee, recibe teclas y dibuja. |
| El alcance | `screen/config` | `scope.go` (nuevo) | Todas las versiones o una, y su línea. |
| Las filas | `screen/config` | `extensions.go`, `settings.go`, `note.go` (nuevos) | De lo que dice `phpini` a filas de `screen/list`. |
| Los cambios sin guardar | `screen/config` | `pending.go`, `edit.go` (nuevos) | Marca, edita, quita y cuenta. |
| Guardar | `screen/config` | `save.go` (nuevo) | De los cambios a `phpini.ApplyChanges`. |
| La columna que cede | `screen/list` | `list.go`, `view.go` | Una columna que se recorta antes que las demás. |

## Hechos

Leídos en el manual, en el código de `main` y en PHP, el 2026-12-22:

- El manual en inglés es `github.com/php/doc-en`, leído en el commit `9729fa9adafc3449c6f31ae2e39c619e023ad6aa`, y el español, `github.com/php/doc-es`, en `568eb66a91a7da0333e5e8d61992ffb97bd01409`. Su licencia es Creative Commons Attribution 3.0 (`appendices/license.xml` de `doc-en`), y sus derechos son de «the PHP Documentation Group» (`bookinfo.xml`).
- Una directiva está en un `<varlistentry xml:id="ini.…">`, con su nombre en `<term><parameter>` y su texto en `<listitem>`. Están en `appendices/ini.core.xml`, dentro de ocho secciones con `<title>`, y en los archivos `ini.xml`, `config.xml` y `setup.xml` de `reference/<carpeta>`. El inglés tiene 352, en 40 archivos, y ninguna repetida. El español repite `session.save_handler` en `reference/igbinary` y `reference/memcache`, y `session.save_path` en `reference/memcache`.
- Una entrada puede empezar con un `<warning>` o un `<note>` antes de su texto, y puede tener un `<para>` vacío: `sys_temp_dir`, `user_ini.cache_ttl`, `user_ini.filename`, `mysqlnd.trace_alloc` y `mbstring.http_output_conv_mimetypes`. Hay entradas dentro de comentarios de XML.
- PHP 8.5.14, con todas las DLL que trae, conoce 297 directivas. Cuatro no tienen entrada: `mail.cr_lf_mode`, `max_multipart_body_parts`, `opcache.jit_max_trace_length` y `report_zend_debug`. Con las reglas de D20, 286 tienen línea en inglés y 285 en español, porque la de `cli.prompt` solo manda a otra página.
- Las frases elegidas usan estas entidades: `&php.ini;`, `&true;`, `&false;`, `&null;`, `&lt;`, `&gt;` y `&amp;`.
- El título de una extensión está en `reference/<carpeta>/book.xml` y, para los controladores de PDO, que no tienen libro, en `reference.xml`. La carpeta se llama como la extensión, salvo `bcmath` (`bc`), `bz2` (`bzip2`), `com_dotnet` (`com`), `date` (`datetime`), `gd` (`image`), `odbc` (`uodbc`) y `sysvshm` (`sem`). `core`, `standard` y `lexbor` no tienen carpeta.
- La introducción de `libxml`, la de `pgsql` y la de `xmlwriter` no dicen qué hacen esas extensiones.
- La primera capa global activa `curl`, `fileinfo`, `intl`, `mbstring`, `openssl`, `sodium` y `zip`, y fija `memory_limit` en `-1` (`internal/phpini/global_layer.go`).
- Con las directivas reales de PHP 8.5, el nombre más largo mide 38 columnas y un valor puede ser una ruta entera. `picker.NewLayout` encoge primero la columna más ancha, así que en 80 columnas recortaría los nombres.

## Tareas

### [x] Task 1: El manual de PHP dentro de phpv

- **Objetivo:** phpv sabe, sin red, en qué sección va cada directiva y qué dice el manual de ella y de cada extensión, en inglés y en español.
- **Entrega:** el paquete base `internal/phpmanual`, sin importar otro paquete de phpv. `.golangci.yml` lo suma a los archivos de la regla `base-imports-no-feature`. Su contrato:
  - `Open(language string) (*Manual, error)` abre los datos de ese idioma. Uno sin datos usa los de inglés.
  - `(*Manual).Directive(name string) string` y `(*Manual).Extension(name string) string` dan la línea, o un texto vacío cuando el manual no la tiene. Una extensión se nombra como en `phpv ext list`, en minúsculas.
  - `(*Manual).Sections(directives []string, others string) []Section` reparte esas directivas, sin perder ni repetir ninguna, en secciones con `Title` y `Directives`, en el orden de [D20](../specs/core-and-config.md#d20-sections-and-descriptions-from-the-php-manual). Dentro de una sección van en el orden del manual y, detrás, por nombre, las que no tienen entrada. `others` es el título de las que no tienen ni entrada ni prefijo.
  - `manual_en.toml` y `manual_es.toml` van dentro del binario. Cada uno empieza con un comentario que dice de qué repositorio y commit sale, su licencia, de quién son sus derechos y qué orden lo reescribe.
- **Entrega, los datos:** los escribe la prueba de `update_test.go`, con la carpeta de cada manual en sus opciones `-manual-en` y `-manual-es`. Con `-update` reescribe los dos archivos; sin `-update`, falla cuando los datos no son lo que dice el manual; sin las carpetas se salta y dice cómo correrla. No usa la red y la CI no le da las carpetas. Los datos del commit de esta tarea salen de los dos commits de «Hechos».
  - El manual en inglés decide en qué archivo está cada directiva, su sección y su orden. El título y la línea de cada idioma salen de ese mismo archivo en su manual; si ahí no está, no hay línea en ese idioma.
  - Las frases siguen las reglas de D20. Ejemplos exactos, en español: `memory_limit`, «Esta opción determina la memoria límite, en bytes, que un script está permitido asignar.»; `memory_hard_limit_percent`, que se salta «Disponible a partir de PHP 8.5.12, 8.4.27, 8.3.36 y 8.2.35.» y queda en «Establece un límite estricto de memoria, expresado como porcentaje de memory_limit.»; `ignore_user_abort`, que se salta «false por omisión.»; `docref_ext` y `opcache.jit`, que quedan sin línea.
  - Un `<warning>`, `<note>`, `<caution>` o `<tip>` no es el texto de una entrada, y un comentario de XML no existe. Los espacios y saltos de línea seguidos son un espacio.
  - Una entidad fuera de la tabla de la herramienta, dentro de un título o una frase elegidos, detiene la generación con el nombre del archivo y de la entidad.
  - `libxml`, `pgsql` y `xmlwriter` están en una tabla cerrada de extensiones sin línea, con su razón.
- **Pruebas:** cada ejemplo de arriba en los dos idiomas; `gd`, «Procesamiento de imágenes y GD»; `zip`, cuyo título es una sola palabra; `pdo_pgsql`, que no tiene libro; `core`, `redis` y un nombre inventado, sin línea. `Sections` con una lista vacía, con una directiva repetida, con `mail.cr_lf_mode`, que va con las de `mail.`, con `xdebug.mode`, cuyo título es `xdebug`, y con `report_zend_debug`, que va al final. Un idioma sin datos. Sobre los datos: los dos idiomas tienen las mismas directivas en las mismas secciones; ninguna línea tiene una etiqueta, una entidad, un carácter de control ni dos espacios seguidos. El lector, contra un manual pequeño de `testdata` con una entrada comentada, un aviso antes del texto, dos nombres en una entrada, un `<para>` vacío, una entidad desconocida, una directiva repetida en español y un archivo que falta en español.
- **No hacer:** descargar el manual; correr la generación en la CI; usar los datos en una pestaña (tarea 3) ni en una orden.
- **Cierre:** los controles de `./internal/phpmanual/...`, y el lint de `./...`.

```check
file internal/phpmanual/manual.go
file internal/phpmanual/manual_en.toml
file internal/phpmanual/manual_es.toml
file internal/phpmanual/source_test.go
file internal/phpmanual/update_test.go
tested internal/phpmanual/manual.go
contains internal/phpmanual/manual_es.toml "568eb66a91a7da0333e5e8d61992ffb97bd01409"
contains internal/phpmanual/manual_en.toml "Creative Commons Attribution 3.0"
contains internal/phpmanual/manual_es.toml "Procesamiento de imágenes y GD"
contains .golangci.yml "**/internal/phpmanual/**"
```

### [x] Task 2: `phpini` dice quién fija cada extensión

- **Objetivo:** quien enseña las extensiones o los ajustes sabe qué fijó el usuario para todas las versiones y qué solo para una, y pide un estado sin decidir en qué capa va.
- **Entrega:**
  - `LoadedRow` gana `SetBy map[string]string` (`json:"set_by"`), con las mismas constantes y las mismas reglas que `SettingValues.SetBy`: `version`, `global` o `base` por cada versión. También gana `Global *bool` (`json:"global"`): lo que dicen los ajustes de todas las versiones, o `null`.
  - `SettingValues` gana `Global *string` (`json:"global"`): el valor que el usuario fijó para todas las versiones, como lo escribió, o `null`.
  - `phpv ext list --json` y `phpv ini list --json` ganan esos campos. Su texto no cambia.
  - `TurnExtension{Name string, On bool}` es una edición de `ApplyChanges`. En la capa global escribe el estado. En la de una versión sigue la regla «A version layer stays small» de [Extensions](../specs/core-and-config.md#extensions), y compara con la capa global tal como queda después del mismo `ApplyChanges`. `phpv ext enable` y `phpv ext disable` deciden con el mismo código.
- **Pruebas:** una extensión fijada para todas, para una versión, para las dos con valores distintos y para ninguna, en las dos estructuras y en los dos `--json`; una versión sin su archivo de ajustes; `TurnExtension` en una versión cuando la global ya lo da, cuando da lo contrario y cuando un cambio de la misma llamada lo deja igual o distinto; pedir dos veces lo mismo, que no toca el archivo; las pruebas de hoy de `phpv ext enable` y `disable`, sin cambios.
- **No hacer:** quitar `SetExtension` ni `RemoveExtension`, que usan `phpv sync` y `phpv ini import`; cambiar qué escribe `phpv ext enable`.
- **Cierre:** los controles de `./internal/phpini/...` y `./internal/project/...`.

```check
matches internal/phpini/loaded.go /json:"set_by"/
matches internal/phpini/loaded.go /json:"global"/
matches internal/phpini/settings_list.go /json:"global"/
matches internal/phpini/apply.go /type TurnExtension struct/
```

### [x] Task 3: Las dos listas y su alcance

- **Objetivo:** Extensiones y Ajustes listan todo lo que tiene cada PHP, con lo que usa y qué es, para todas las versiones o para una.
- **Entrega:** `internal/screen/config`, en modo de lectura. `.golangci.yml` gana la regla `config-imports`: entre los paquetes de phpv que no son base solo admite `phpini` y `screen/list`.
  - **Los datos** salen de `LoadedExtensions` y `SettingList`, para todas las versiones instaladas, y de `phpmanual.Open` con el idioma de phpv. Se leen al abrir la pantalla, al volver a la pestaña después de un fallo y después de un cambio que toca una versión. Un fallo se enseña en su lugar, con su arreglo, como en la parte 35.
  - **El alcance** es la línea `Alcance   ● Todas las versiones   ○ 8.4   ○ 8.5`, sobre la búsqueda, con las versiones instaladas de la más antigua a la más nueva. Empieza en todas. `→` y `←` van a la siguiente y a la anterior, sin dar la vuelta, y las dos pestañas comparten el alcance. Si la versión elegida se desinstala, vuelve a todas. Cuando la línea no cabe, enseña las versiones que caben alrededor de la elegida y `…` en el lado que sigue; la elegida se ve siempre entera.
  - **La segunda columna** dice, en una versión, lo que da su PHP, bajo `en PHP 8.5`. En todas, bajo `en todas`, dice lo que usa una versión sin ajuste propio:
    - Un ajuste: el valor que da el PHP de la versión más nueva que conoce la directiva y donde el usuario no la fijó solo para ella. Si no hay ninguna, lo que fijó para todas, como lo escribió; y si tampoco, la celda queda vacía. El valor vacío se escribe `""`, tenue.
    - Una extensión: `integrada` cuando lo está en todas las versiones que la tienen, es decir, donde su estado no es `no existe`. Si no, su estado en la versión más nueva que la tiene, no la trae integrada y donde el usuario no la fijó solo para ella; y si no hay ninguna, `activa` o `apagada`, según lo que fijó para todas, o `apagada` si no fijó nada.
  - **La tercera columna** es `nota` en todas las versiones, y dice cuáles dan otra cosa, agrupadas por lo que dan y de la más nueva a la más antigua: `512M en PHP 8.5`, `no existe en PHP 8.4`, `integrada en PHP 8.5`. En una versión es `lo fija`: `tú, todas las versiones`, `tú, solo PHP 8.5` o `PHP`, tenue.
  - **Las marcas y los tonos** son los de los dibujos y la tabla de estados de [Extensions](../specs/core-and-config.md#extensions): `●` integrada, en verde; `■` activa, en acento; `□` apagada o que no existe, tenue; `!` en rojo cuando no carga y en amarillo cuando falta. En Ajustes, `■` en acento marca lo que fijó el usuario: en todas las versiones, lo que fijó para todas; en una, lo que fijó para todas o solo para ella.
  - **Las filas** de Extensiones van por nombre. Las de Ajustes, en las secciones de `phpmanual`, con `screen.config_section_other` para las que no tienen ninguna. El texto de la fila es `nombre: línea del manual`; sin línea, no hay texto.
  - **Las columnas** tienen los mínimos 14, 12 y 43 en Extensiones; 33, 8 y 28 en Ajustes para todas las versiones, y 33, 10 y 26 para una. `screen/list` gana una columna que cede: cuando las columnas no caben, esa se recorta con `…` hasta el ancho de su encabezado antes que cualquier otra pierda lo que piden sus celdas. En Ajustes es la del valor.
  - **La cuenta** de la búsqueda es `65 extensiones` o `251 directivas`. Buscar en una pestaña no cambia la otra.
  - **Sin versiones instaladas** no hay alcance, búsqueda ni filas: un renglón tenue, `screen.config_no_versions`, dice que se instala una en la pestaña Versiones.
  - Un valor con caracteres de control se enseña como en `phpv ini list`.
- **Pruebas:** los datos de las pantallas `screen-extensions` y `screen-settings`, comparados con las líneas de esos dibujos que son de este paquete, desde `Alcance` hasta el texto de la fila; una, dos y trece versiones en ventanas de 20 a 200 columnas; cada una de las reglas de la segunda y de la tercera columna, con una extensión integrada en una versión y apagada en otra, una directiva que solo conoce una versión, y una que el usuario fijó en todas las versiones, una por una; un valor de 300 caracteres junto a un nombre de 38, que se ve entero en 80 columnas; una versión que se desinstala con su alcance elegido; una lectura que falla y se repite al volver; un valor con secuencias de terminal; español e inglés.
- **No hacer:** marcar, editar ni quitar (tarea 4); guardar o conectarla a la pantalla (tarea 5).
- **Cierre:** los controles de `./internal/screen/...`, y el lint de `./...`.

```check
file internal/screen/config/model.go
file internal/screen/config/scope.go
file internal/screen/config/extensions.go
file internal/screen/config/settings.go
file internal/screen/config/note.go
tested internal/screen/config/scope.go
tested internal/screen/config/extensions.go
tested internal/screen/config/settings.go
tested internal/screen/config/note.go
contains .golangci.yml "config-imports:"
contains internal/i18n/locales/es/screen.toml "config_section_other"
contains internal/i18n/locales/en/screen.toml "config_no_versions"
```

### [x] Task 4: Marcar, editar y quitar

- **Objetivo:** el usuario cambia lo que quiera en las dos pestañas y ve cada cambio antes de guardarlo.
- **Entrega:** los cambios sin guardar de `screen/config`. Son uno por alcance y fila, viven al cambiar de pestaña, de alcance o de búsqueda, y no escriben nada.
  - **`espacio`**, en Extensiones, pide lo contrario de lo que dice la fila en ese alcance: `se activa` para una apagada, y `se apaga` para una activa, una que no carga o una que falta. Otra vez, deshace el cambio. En una `integrada`, y en una versión donde `no existe`, no marca nada, y un AVISO dice por qué: `screen.extension_built_in` y `screen.extension_absent`.
  - **`enter`**, en Ajustes, abre el valor de la fila en su celda, con el cursor de texto `_` al final. Mientras se edita, el valor ocupa también la tercera columna, y lo que no cabe se recorta con `…` alrededor del cursor. `enter` conserva el valor y `esc` lo descarta. Conservar el valor que ya estaba guardado en ese alcance no deja ningún cambio. Se rechazan los mismos valores que hoy, con las mismas claves `screen.edit_line_break`, `screen.edit_double_quote` y `screen.edit_extension_dir`, y el editor sigue abierto.
  - **`delete`**, en Ajustes, quita lo que el usuario fijó en ese alcance: `se quita`. Sobre un valor editado y sin guardar, primero descarta esa edición. Si el usuario no fijó nada en ese alcance, no hace nada.
  - **Una fila cambiada** enseña su estado o su valor nuevo en verde, y la tercera columna dice `sin guardar`, en amarillo; en todas las versiones siguen, tras una coma, las que darán otra cosa. En una versión sin cambio propio, un cambio de todas las versiones también se ve, porque le llega al guardar. La marca es la que tendrá la fila después de guardar.
  - **`esc`** cierra, por orden, el editor, la búsqueda y, si no hay nada abierto, descarta los cambios de las dos pestañas.
  - **La cuenta** de los cambios sin guardar es de las dos pestañas y de todos los alcances. Sale en el pie, `ctrl+s guarda 2`, y en la pregunta al salir.
  - Al desinstalar una versión se van sus cambios, y al terminar una lectura se van los que ya están guardados.
  - El pie es el de los dibujos. Mientras se edita: `enter conserva  esc descarta`.
- **Pruebas:** los datos de `screen-extensions-changed`, `screen-settings-changed` y `screen-settings-edit`, comparados como en la tarea 3; cada tecla en cada estado de una extensión, en todas las versiones y en una; el mismo cambio pedido en los dos alcances, y contrario en cada uno; una edición con acentos, con un pegado de dos líneas, con comillas dobles, vacía y más larga que la ventana; editar `extension_dir`; `delete` sobre lo que fijó el usuario, lo que dice PHP y una edición; `esc` en cada orden; cambios en las dos pestañas con la cuenta que les toca; una lectura que llega con un editor abierto, que no pierde lo escrito.
- **No hacer:** guardar (tarea 5); una tecla que quite una extensión de los ajustes: `espacio` ya la devuelve a lo que dan todas las versiones.
- **Cierre:** los controles de `./internal/screen/...`.

```check
file internal/screen/config/pending.go
file internal/screen/config/edit.go
tested internal/screen/config/pending.go
tested internal/screen/config/edit.go
contains internal/i18n/locales/es/screen.toml "extension_built_in"
contains internal/i18n/locales/es/screen.toml "config_unsaved"
```

### [ ] Task 5: Guardar, y fuera la matriz

- **Objetivo:** la pantalla usa las pestañas nuevas, `ctrl+s` guarda todo en un paso y no queda nada de la matriz.
- **Entrega:**
  - **`ctrl+s`** manda los cambios de las dos pestañas en una sola llamada a `ApplyChanges`: primero los de todas las versiones y después los de cada una; las extensiones, con `TurnExtension`. Sin cambios, pone al día cada `php.ini` atrasado y, si no hay ninguno, lo dice. Mientras corre no se aceptan otros cambios.
  - **El resultado** sale en la franja como lo fija la parte 30: LISTO, AVISO y ERROR juntos. Cuando algo se escribió, las dos pestañas se leen otra vez y los cambios guardados se van. Cuando nada se escribió, siguen sin guardar. Si PHP no arranca con el cambio, el ERROR trae la línea exacta de PHP.
  - **Un `php.ini` editado a mano** abre la pregunta de la parte 34, y sí guarda los mismos cambios con su copia.
  - **Un `php.ini` atrasado** que aparece en `Notices` al leer sale en un AVISO, `screen.config_stale_one|many`, que nombra sus versiones y dice que `ctrl+s` lo pone al día. Sale una vez por lectura.
  - Las cinco pantallas aprobadas se imprimen literales.
  - Sale `internal/screen/matrix` entero, con su regla `matrix-imports`. En `phpini` salen `SettingMatrix`, `SettingMatrixRequest`, `setting_order.go` y lo que solo la pantalla usaba de `matrix.go`; `ExtensionMatrix` se queda, porque `phpv sync` lee ahí qué versión tiene cada extensión. Se van también `phpini.cell_inherit` y `phpini.header_global`. `git grep` no encuentra `screen/matrix` en el código.
- **Pruebas:** `consoletest.Screen` con las cinco pantallas; guardar cambios de los dos alcances y las dos pestañas en una llamada; un `php.ini` retenido por otro programa, uno de solo lectura y uno editado a mano; un valor que PHP rechaza al arrancar; otro phpv que tiene el candado; una versión desinstalada desde otra terminal entre marcar y guardar; `ctrl+s` sin cambios, con y sin atrasados; `q` con cambios; las e2e de `internal/app` que abren la pantalla, con las pestañas nuevas y sin perder ningún caso.
- **No hacer:** cambiar los textos que hablan de capas (tarea 6); tocar la ventana de `phpv sync`.
- **Cierre:** los controles de `./internal/screen/...`, `./internal/phpini/...` y `./internal/app/...`, el lint de `./...` y `go vet -tags e2e ./internal/app/...`.

```check
file internal/screen/config/save.go
tested internal/screen/config/save.go
no-file internal/screen/matrix/model.go
no-file internal/phpini/setting_order.go
no-match internal/phpini /SettingMatrix/
absent .golangci.yml "matrix-imports:"
absent internal/i18n/locales/es/phpini.toml "cell_inherit"
matches internal/screen /"screen-settings-edit"/
matches internal/screen /"screen-settings-changed"/
```

### [ ] Task 6: La pantalla no habla de capas

- **Objetivo:** nada de lo que phpv imprime en la terminal pide saber qué es una capa.
- **Entrega:**
  - Los textos de `screen.toml` que hablan de capas, de heredar o de la columna global hablan de versiones: `screen.key_space`, `screen.key_delete`, `screen.key_apply`, `screen.key_esc`, `screen.nothing_changed`, `screen.edit_extension_dir` y las pistas `screen.hint_*` que quedan. Una pista nombra lo que se hace en la pantalla nueva: el alcance, `espacio`, `delete` y `ctrl+s`.
  - `screen.key_columns` describe `←→`, que cambian el alcance. La lista de teclas de `?` describe todas las de las dos pestañas.
  - Salen `screen.applied_to_layers`, las notas `screen.note_*` de la matriz, con `screen.note_memory_limit`, y toda clave que ya nadie usa, en los dos idiomas.
  - La prueba `internal/conventions/words_test.go`, de la parte 34, pierde la excepción de `screen`.
- **Pruebas:** la prueba de palabras, sin excepciones y en los dos idiomas; cada error que puede dar `ctrl+s`, con su pista; `?` en las dos pestañas, en ventanas de 50, 80 y 160 columnas.
- **No hacer:** cambiar un nombre del código, de un archivo TOML o de `--json`: las capas siguen siendo cómo guarda phpv los ajustes.
- **Cierre:** los controles de `./internal/screen/...`, `./internal/conventions/...` y `./internal/i18n/...`.

```check
absent internal/i18n/locales/es/screen.toml "applied_to_layers"
absent internal/i18n/locales/es/screen.toml "note_memory_limit"
no-match internal/i18n/locales/es/screen.toml /^[a-z_]+ = .*(capa|hered)/
no-match internal/i18n/locales/en/screen.toml /^[a-z_]+ = .*(layer|inherit)/
no-match internal/conventions/words_test.go /"screen"|screen\.toml/
```

## Debts
