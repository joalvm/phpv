# Parte 35: La pantalla, para PHP en cualquier carpeta

**Objetivo:** que `phpv` abra la misma pantalla en cualquier carpeta, con sus cinco pestañas definitivas, todas las versiones de PHP con sus fechas de soporte, Composer en su propia pestaña y listas que se recorren con la rueda del mouse. Hoy la primera pestaña depende de la carpeta, las versiones sin soporte se esconden detrás de una tecla y la rueda depende de la terminal.

**Qué queda fuera:** el dibujo nuevo de Extensiones y Ajustes, con su alcance y el manual de PHP (parte 36), que hasta entonces siguen con la matriz de hoy dentro del marco nuevo; agregar, actualizar y quitar paquetes globales, y quitar Composer desde la pantalla (parte 37); la ventana de `phpv sync` (parte 38); los clics del mouse.

**Arquitectura:**

- La pantalla deja de leer la carpeta: sale la pestaña Proyecto con todo lo que solo ella usaba, y `phpv` siempre abre en Versiones.
- Una lista común, en un paquete propio, `internal/screen/list`, con una sola regla para el cursor, el desplazamiento, las secciones, la búsqueda y el texto de la fila. En esta parte la usan Versiones y Composer; en las siguientes, las demás listas.
- Composer pasa de ser una fila de Versiones a tener su pestaña, que lee del disco los paquetes globales.
- `phpbuild` entrega también la fecha en que termina el soporte de seguridad.
- La rueda del mouse hace lo que tres veces la flecha, en un solo lugar para toda la pantalla.
- Un paquete nuevo, `internal/screen/list`, y un borde de importación nuevo, `screen` → `screen/list`.

**Tecnologías:** Go 1.27.5 y los módulos de `go.mod`, sin módulos nuevos.

**Especificación:**

- [La pantalla completa](../specs/terminal.md#the-full-screen), que el orquestador reescribe antes de que empiece esta parte y manda sobre lo que difiera; [D5](../specs/core-and-config.md#d5-one-full-screen-manages-php-in-any-folder), [D17](../specs/core-and-config.md#d17-phpv-sync-is-the-only-command-that-reads-a-project), [D19](../specs/core-and-config.md#d19-every-list-is-whole-and-can-be-searched), [D21](../specs/core-and-config.md#d21-una-versión-está-instalada-cuando-tiene-su-phpexe) y [Global packages](../specs/core-and-config.md#global-packages).
- Pantallas de `docs/specs/screens`, que el orquestador deja ahí, aprobadas: `screen-versions`, `screen-versions-installing`, `screen-versions-remove`, `screen-versions-behind`, `screen-composer-missing` y `screen-diagnosis`. En el mismo commit salen las cuatro `screen-project*`, las dos `screen-extensions*` y `screen-settings`, que llevan el marco viejo.
- Los skills `go-architecture`, `go-code-style`, `go-testing`, `terminal-design`, `plan-execution` y `git-workflow`.

**Restricciones globales:**

- Rama `feat/screen-for-any-folder`: la crea el orquestador desde `origin/main`, con la parte 34 ya fusionada y las pantallas aprobadas en su primer commit. Un commit por tarea. Sin push: el orquestador sube y abre el pull request.
- Rojas conocidas, por las pantallas del primer commit: la prueba que busca una pantalla sin su prueba, hasta la tarea 4; en `internal/screen`, la de `screen-diagnosis` hasta la tarea 3 y las de `screen-versions*` hasta la tarea 4. Ninguna otra puede estar roja al cerrar una tarea.
- Las pruebas en esta máquina corren con `-p 2` y `GOMAXPROCS=6`, un `go test` a la vez, en carpetas de phpv temporales.
- Lo que una tarea deja sin uso sale en esa misma tarea, con sus textos en los dos idiomas y sus pruebas: `go tool deadcode -test ./...` no encuentra nada al cerrar la parte.

## Bibliotecas

| Pieza | Candidato | Decisión | Razón |
|---|---|---|---|
| Lista | `charm.land/bubbles/v2/list` v2.2.2 | No | Pasa de página en vez de desplazarse, dibuja su propio título y su propio pie, y no tiene secciones ni columnas. |
| Lista | `charm.land/bubbles/v2/table` v2.2.2 | No | Cada columna tiene un ancho fijo, y no hay secciones, búsqueda ni una fila que se reconozca cuando la lista cambia. |
| Lista | código propio sobre `picker.NewLayout` | Se usa | Ya reparte las columnas de phpv al ancho real y da los dibujos aprobados. |
| Texto de la búsqueda | `charm.land/bubbles/v2/textinput` v2.2.2 | Se usa | Ya lo usa la matriz. |
| Desplazar un texto | `charm.land/bubbles/v2/viewport` v2.2.2 | No | Trae sus teclas y su propia rueda; phpv ya desplaza Diagnóstico con las suyas. |
| Rueda del mouse | `tea.MouseWheelMsg`, de `charm.land/bubbletea/v2` | Se usa | Llega igual en toda terminal y se prueba sin una. |
| Rueda del mouse | dejar que la terminal la convierta en flechas (`CSI ? 1007 h`) | No | La consola de Windows 10 no lo hace, y donde existe mueve una fila por paso. |
| Dependencia nueva | ninguna | Ninguna | Nada aquí pide código que phpv no tenga. |

## Piezas

| Pieza | Paquete | Archivo | Qué hace |
|---|---|---|---|
| `List`, `Options`, `Row` | `screen/list` | `list.go` (nuevo) | Las filas, el cursor y el desplazamiento. |
| La búsqueda | `screen/list` | `search.go` (nuevo) | Qué filas quedan y qué dice su línea. |
| Los renglones | `screen/list` | `view.go` (nuevo) | Encabezado, secciones, filas y el texto de la fila del cursor. |
| `GlobalPackage`, `(*Service).GlobalInstalled` | `composer` | `global_installed.go` (nuevo) | Los paquetes globales con su versión, su descripción y sus comandos, leídos del disco. |
| La pestaña Composer | `screen` | `composer.go`, `composer_rows.go`, `composer_keys.go` (nuevos) | Lee, dibuja, instala y actualiza Composer. |
| `SupportPeriod.SecurityUntil` | `phpbuild` | `support.go` | El día en que termina el soporte de seguridad. |
| Las filas y el texto de Versiones | `screen` | `versions_rows.go`, `versions_line.go` (nuevo) | Todas las versiones, con sus fechas y su estado. |
| La rueda | `screen` | `wheel.go` (nuevo) | Un paso de la rueda son tres flechas. |
| El desplazamiento de un texto | `screen` | `scroll.go` (nuevo) | Diagnóstico y la lista de teclas, cuando no caben. |

## Hechos

Leídos en el código de `main` y en las bibliotecas, el 2026-12-22:

- `internal/project/panel.go` y `panel_choice.go` solo los usa la pestaña Proyecto. `composer.HasProject` solo lo usa `internal/app`, para elegir la pestaña con que abre.
- La pantalla que abre en Extensiones o Ajustes termina si no puede leer los ajustes (`fromMatrix`, en `internal/screen/update.go`). Abierta en otra pestaña, muestra el error en esas dos y sigue.
- `picker.NewLayout`, con los mínimos 8, 9, 20 y 17, da las columnas de los cuatro dibujos de Versiones en 79 columnas; con el mínimo de estado de hoy, 26, corta el soporte. Con 26, 9 y 34 da las de `screen-composer-missing`.
- El cursor de Versiones empieza en la primera fila, la versión más nueva.
- `https://www.php.net/releases/branches.php` da las dos fechas de cada versión. Las de 8.4: `active_support_end` 2026-12-31 y `security_support_end` 2028-12-31. Las de 8.1, sin soporte: 2023-11-25 y 2025-12-31.
- `composer\vendor\composer\installed.json`, escrito por Composer 2.11.4, es un objeto con `packages`. Cada paquete trae `name`, `version`, que puede empezar con `v` (`v7.3.0`), `description` y, cuando tiene comandos, `bin`, con sus rutas.
- Bubble Tea v2.3.0 pide la rueda con `View.MouseMode = tea.MouseModeCellMotion` y la entrega como `tea.MouseWheelMsg`. Mientras un programa lee el mouse, Windows Terminal y la consola de Windows seleccionan texto con Mayús (`ControlInteractivity.cpp` y `windowio.cpp`, de `microsoft/terminal`).

## Tareas

### [x] Task 1: La pantalla deja de mirar la carpeta

- **Objetivo:** `phpv` muestra lo mismo en un proyecto, en el escritorio o en una carpeta que ya no existe.
- **Entrega:**
  - Sale la pestaña Proyecto: `project.go`, `project_change.go`, `project_keys.go` y `project_view.go` de `internal/screen`, con sus pruebas. Quedan Versiones, Extensiones, Ajustes y Diagnóstico, con los números 1 a 4 hasta que la tarea 3 agregue Composer.
  - `phpv` abre siempre en Versiones. `Options` pierde `Project`, `Dir` y `Open`. En `internal/app/open_screen.go` salen `startingTab` y `workingFolder`.
  - El encabezado tiene `PHPV` a la izquierda y `PHP activo 8.5.13` a la derecha, sin nombre de proyecto. Sin versión activa dice `screen.active_none`. Con la activa dañada muestra su versión menor.
  - El pie pierde «tab siguiente» y la clave `screen.word_next`. `tab`, `shift+tab` y los números siguen funcionando y siguen en la lista de teclas.
  - La caja de Extensiones deja de decir quién pide la extensión: salen `Know`, `Project` y `askedNote` de `internal/screen/matrix`, y sus textos.
  - Cuando no se pueden leer los ajustes, Extensiones y Ajustes muestran el error con su arreglo en su lugar, las demás pestañas funcionan, y se vuelve a leer cada vez que el usuario regresa. La pantalla ya no termina por eso: sale `Model.err`, y `Run` devuelve solo los errores del programa de Bubble Tea.
  - Salen `internal/project/panel.go`, `internal/project/panel_choice.go`, `composer.HasProject` y todo lo que solo ellos usaban. `project.AskerNames` queda: lo usa `phpv sync`.
- **Pruebas:** la pantalla abierta en una carpeta con `composer.json`, en una sin él y en una borrada, con el mismo contenido en las tres; un `composer.json` con texto que una terminal tomaría por una orden, que no aparece en ningún lado; los ajustes que no se pueden leer, con las otras pestañas vivas y la lectura repetida al volver; el encabezado en ventanas de 20, 50, 80 y 160 columnas, sin versión activa y con la activa dañada. `matrix_look_test.go` deja de comparar los tres dibujos que salieron, y lo que comprobaban de los datos pasa a pruebas sin dibujo. `internal/app/e2e_real_config_test.go` compila con las opciones nuevas.
- **No hacer:** dibujar de nuevo la matriz, ni tocar `phpv sync`.
- **Cierre:** los controles de `./internal/screen/...`, `./internal/project/...`, `./internal/composer/...` y `./internal/app/...`, y `go vet -tags e2e ./internal/app/...`.

```check
no-file internal/screen/project.go
no-file internal/screen/project_view.go
no-file internal/project/panel.go
no-file internal/project/panel_choice.go
no-match internal/composer /func HasProject/
no-match internal/screen/matrix /askedNote/
absent internal/i18n/locales/es/screen.toml "tab_project"
absent internal/i18n/locales/es/screen.toml "word_next"
```

### [x] Task 2: Una lista para toda la pantalla

- **Objetivo:** las pestañas comparten una lista que se recorre, se busca y se ajusta igual en todas.
- **Entrega:** el paquete `internal/screen/list`, que importa `console`, `i18n` y `picker`, y ninguna feature ni `screen`. `.golangci.yml` gana la regla `list-imports`, que lo comprueba. Su contrato:
  - **Una fila** (`Row`) tiene `ID`, que es único en la lista; `Section`, el título de su sección, o vacío; `Name`, lo que compara la búsqueda; su marca y sus celdas, cada una con su tono. Las filas salen en el orden en que llegan, y las de una sección llegan juntas.
  - **El cursor** está siempre en una fila, nunca en un título. `↑` y `↓` lo mueven una fila; `re pág` y `av pág`, una ventana menos una fila; `inicio` y `fin`, a los extremos. No da la vuelta.
  - **Cuando las filas cambian,** el cursor sigue en la fila con el mismo `ID`. Si esa fila ya no está, queda en la que ocupa su lugar, o en la última.
  - **Las columnas** se calculan con todas las filas, también las que la búsqueda esconde y las que no caben: buscar y desplazarse no mueve ninguna. Las reparte `picker.NewLayout` con los mínimos que da la pestaña.
  - **Lo que se ve,** de arriba abajo: la línea de búsqueda, cuando la lista la tiene; el encabezado de columnas, tenue; las secciones con sus filas; un renglón vacío, y el texto de la fila del cursor, tenue. El título de una sección va en la columna 4; una fila, con dos espacios, el cursor `›`, la marca y sus celdas desde la columna 6, y el nombre de la fila del cursor en el tono fuerte. Una sección sin filas muestra bajo su título, tenue, el texto que la pestaña le da.
  - **El texto de la fila** ocupa hasta dos renglones, y el segundo termina en `…` cuando no cabe. Si las filas caben todas, se reserva lo que el texto usa; si no, se reservan siempre dos, para que la lista no salte al mover el cursor. Un resultado o un aviso de la franja ocupa ese lugar mientras está, y el texto no se dibuja; una pregunta va debajo del texto, sin renglón vacío en medio.
  - **En una ventana baja** cede primero el texto, con su renglón vacío, y después se desplazan las filas y los títulos entre el encabezado y el pie, lo justo para que el cursor quede a la vista. Al subir a la primera fila de una sección, su título también queda a la vista. Siempre se ve al menos la fila del cursor.
  - **La búsqueda** es opcional. Su línea dice `/ buscar`, tenue, con el total a la derecha, que es un texto de la pestaña. `/` empieza a escribir. Mientras se escribe, toda tecla es texto, salvo las que mueven el cursor, `enter`, que conserva la búsqueda, y `esc`, que la borra. Una tecla o un pegado que cambia el texto lleva el cursor a la primera fila que queda. Compara sin distinguir mayúsculas ni acentos, en cualquier parte de `Name`. Con texto, la derecha dice `6 de 251  esc limpia`, y `esc` también lo borra cuando ya no se escribe. Los títulos sin filas se esconden. Sin ninguna fila, un renglón tenue dice `screen.list_no_match` con el texto buscado, y no hay texto de fila.
  - Las claves nuevas son `screen.list_search`, `list_found`, `list_clear` y `list_no_match`.
- **Pruebas:** listas de 0, 1, 11 y 300 filas en ventanas de 20 a 200 columnas y de 1 a 60 renglones: nunca hay más renglones que los dados, ninguno es más ancho y el cursor está a la vista. Recorrer 300 filas en varias secciones hacia abajo y hacia arriba; cambiar las filas con el cursor en una que se va, en la última y con la búsqueda puesta; una búsqueda con mayúsculas, con acentos, sin resultado y pegada con saltos de línea; un nombre más largo que su columna; un texto de fila de uno, dos y cinco renglones. Con y sin color, el texto es el mismo.
- **No hacer:** marcar filas, editar valores ni el alcance (parte 36); leer la rueda (tarea 5); usarla desde la matriz.
- **Cierre:** los controles de `./internal/screen/...`.

```check
file internal/screen/list/list.go
tested internal/screen/list/list.go
tested internal/screen/list/search.go
tested internal/screen/list/view.go
contains .golangci.yml "list-imports"
contains internal/i18n/locales/es/screen.toml "list_no_match"
```

### [x] Task 3: La pestaña Composer

- **Objetivo:** el usuario ve en un lugar si tiene Composer, en qué versión, y qué paquetes globales hay, y lo instala o lo actualiza ahí.
- **Entrega:**
  - `(*composer.Service).GlobalInstalled` devuelve un `GlobalPackage` por cada nombre de `GlobalPackages`, en el mismo orden. Trae `Name`; `Version`, sin la `v` que va antes de un dígito; `Description`; y `Commands`, el nombre de cada archivo de `bin`, sin carpeta ni extensión y sin repetir. Un paquete que falta en `installed.json`, o un `installed.json` que no existe, deja la versión, la descripción y los comandos vacíos. Uno que no es JSON, o que no tiene la forma de Composer 2, es un error que nombra el archivo; junto con él devuelve los nombres. Nada de eso es de confianza. Una versión o un comando con algo que no sea ASCII imprimible queda fuera, y la versión, vacía. En la descripción, que conserva sus acentos, los saltos de línea, los tabuladores y los espacios seguidos son un espacio, y los caracteres que `unicode.IsPrint` rechaza desaparecen.
  - La pestaña Composer es la cuarta, y Diagnóstico pasa a ser la quinta: la franja es la de los dibujos aprobados. Lee al abrirse por primera vez, tras un spinner con `screen.loading_composer`, y otra vez después de un cambio que toque a Composer o al PHP activo.
  - Es una lista con búsqueda y dos secciones: Composer, con la fila `composer/composer`, y Paquetes globales, con uno por fila, o `screen.composer_none`. Los mínimos de sus columnas son 26, 9 y 34. A la derecha de la búsqueda va `screen.composer_packages_one|many`.
  - El estado de Composer dice `screen.composer_state_current`, en verde; `screen.composer_state_out`, con la versión, en amarillo; o `screen.composer_state_available`, tenue. Cuando la última versión no se puede leer, el estado queda vacío; si Composer no está instalado, también su versión. La marca es `●` verde cuando está instalado y `○` tenue cuando no. Un paquete global no tiene estado en esta parte.
  - El texto de la fila de Composer es `screen.composer_line_installed`, con su versión y la del PHP activo; `screen.composer_line_no_php`, cuando no hay PHP activo; o las dos líneas de `screen-composer-missing`. El de un paquete es su nombre, su descripción, con un punto final si no lo trae, y sus comandos: `screen.composer_line_package` y `screen.composer_line_commands_one|many`.
  - `enter` instala Composer cuando falta. `u`, con el cursor en su fila, lo actualiza cuando hay una versión nueva; si no la hay, la franja dice que ya está al día. Los dos cambios son los de hoy, con su barra en la columna de estado. Mientras falta, el pie tiene `enter instala`; instalado, `u actualiza`.
  - Versiones pierde la fila de Composer. `versions.Overview` deja de traer `Composer`, y `u` en Versiones sigue siendo `phpv update`, que también actualiza Composer. `screen.loading_versions` deja de nombrarlo.
  - Un error al leer Composer o sus paquetes sale en un mensaje sobre el pie, y la pestaña muestra lo que sí pudo leer.
- **Pruebas:** `consoletest.Screen` con `screen-composer-missing` y con `screen-diagnosis`; Composer al día, atrasado, sin red y sin PHP activo; `installed.json` ausente, cortado a la mitad, con una lista en vez de un objeto, con un paquete sin `version` y con una descripción que trae secuencias de escape; un fuzz de su lector; tres paquetes con el cursor en cada uno; instalar con barra, con error y con la salida de la pantalla en medio; el cambio de PHP activo desde Versiones, que vuelve a leer la pestaña.
- **No hacer:** preguntar a la red por la última versión de un paquete, ni agregar, actualizar o quitar nada salvo Composer (parte 37).
- **Cierre:** los controles de `./internal/composer/...`, `./internal/versions/...`, `./internal/screen/...` y `./internal/app/...`.

```check
file internal/composer/global_installed.go
tested internal/composer/global_installed.go
file internal/screen/composer.go
tested internal/screen/composer.go
contains internal/i18n/locales/es/screen.toml "tab_composer"
matches internal/screen /"screen-composer-missing"/
no-match internal/versions/overview.go /composer\.Status/
absent internal/i18n/locales/es/screen.toml "versions_composer_missing"
```

### [x] Task 4: Todas las versiones, con sus fechas

- **Objetivo:** quien elige una versión ve todas las que existen y hasta cuándo tiene cada una arreglos de PHP.
- **Entrega:**
  - `SupportPeriod` gana `SecurityUntil string`: el día, `AAAA-MM-DD`, de `security_support_end`, en cualquier estado. Vacío cuando falta, es `null` o no es RFC 3339. `versions.Version` lleva el período completo en lugar de solo el estado.
  - Versiones usa la lista común, sin búsqueda, con los mínimos 8, 9, 20 y 17, y muestra siempre todas: las publicadas y las instaladas, de la más nueva a la más antigua. Salen la tecla `o` y la línea que contaba las escondidas.
  - El soporte dice `screen.versions_support_full` o `screen.versions_support_security`, con la fecha, el segundo en amarillo; `screen.versions_support_full_undated` o `versions_support_security_undated`, sin fecha; y `screen.versions_support_none`, tenue. Sin dato, la celda queda vacía. El encabezado pasa a «soporte».
  - El estado de cada fila, con su marca:

    | Estado | Tono | Marca | Cuándo |
    |---|---|---|---|
    | ACTIVA | verde | `●` | es la activa |
    | ACTIVA, `screen.versions_out` | verde, y amarillo tras la coma | `●` | es la activa y hay un parche más nuevo |
    | `screen.versions_state_installed` | acento | `●` | está instalada y al día |
    | `screen.versions_out` | amarillo | `●` | está instalada y hay un parche más nuevo |
    | PROBLEMA | rojo | `!` roja | está dañada; su parche es el que pondría la reparación |
    | `screen.versions_state_available` | tenue | `○` | se puede instalar |

  - Bajo la lista, en lugar de la caja, el texto de la fila: `screen.versions_line_full`, con las dos fechas; `versions_line_security`, con la de seguridad; `versions_line_none`, con el día en que terminó; o `versions_line_damaged`. Sin una fecha que el texto necesita, no hay texto. Salen las claves `versions_box_*` y `versions_state_damaged`.
  - El pie dice `enter usa`, `enter instala` o `enter repara` según la fila, y nada de `enter` en la activa. El `↑↓` sale de los pies de las listas.
  - `u` con un `php.ini` editado a mano abre la pregunta de la parte 34, `screen.edited_question_one|many`, en vez del error de `phpv update`, que pide repetir un comando. Sí actualiza con `--force`, que guarda la copia, y la franja dice dónde quedó; no y `esc` no cambian nada.
  - Lo demás no cambia: `enter`, `u` y `x`, la barra o el spinner en la columna de estado, la pregunta antes de eliminar, la oferta del runtime de VC++, la lista de instaladas cuando no hay red y los cambios pendientes que se van con su versión.
- **Pruebas:** `consoletest.Screen` con `screen-versions`, `screen-versions-installing`, `screen-versions-remove` y `screen-versions-behind`; una versión sin fechas, con una sola y con una mal escrita; sin red; solo versiones sin soporte; treinta versiones en una ventana de 24 renglones; el cursor sobre la misma versión después de instalar, reparar, eliminar y actualizar; `u` con uno y con dos `php.ini` editados a mano, con sí, no y `esc`; ventanas de 50, 80 y 160 columnas, y desde 80 ninguna celda cortada en ninguno de los dos idiomas.
- **No hacer:** cambiar lo que `phpv list --remote` imprime (parte 34), ni ofrecer parches viejos.
- **Cierre:** los controles de `./internal/phpbuild/...`, `./internal/versions/...`, `./internal/project/...` y `./internal/screen/...`.

```check
matches internal/phpbuild/support.go /SecurityUntil +string/
matches internal/versions/overview.go /phpbuild\.SupportPeriod/
file internal/screen/versions_line.go
tested internal/screen/versions_line.go
matches internal/screen /"screen-versions-behind"/
contains internal/i18n/locales/es/screen.toml "versions_line_full"
absent internal/i18n/locales/es/screen.toml "versions_ended_many"
absent internal/i18n/locales/es/screen.toml "versions_box_download"
absent internal/i18n/locales/es/screen.toml "key_versions_ended"
```

### [x] Task 5: La rueda del mouse y las ventanas bajas

- **Objetivo:** toda lista se recorre con la rueda, en cualquier terminal, y nada queda escondido en una ventana baja.
- **Entrega:**
  - La pantalla lee el mouse. Un paso de la rueda hace lo mismo que pulsar tres veces `↑` o `↓` en la pestaña abierta, también mientras se escribe una búsqueda. No hace nada con una pregunta abierta ni mientras se edita un valor. Los clics, los arrastres y la rueda horizontal no hacen nada. Al salir, la terminal recupera su mouse.
  - Diagnóstico y la lista de teclas de `?` se desplazan con las mismas teclas y la rueda cuando no caben, y entonces su pie empieza con `↑↓ mueve`. Los dos usan el mismo desplazamiento. Hoy la lista de teclas se corta por abajo.
  - La lista de teclas gana dos filas, después de las que mueven: la rueda, `screen.key_wheel`, y Mayús con el mouse, `screen.key_select`, que selecciona texto como en la terminal.
- **Pruebas:** la rueda arriba y abajo en las cinco pestañas, en los extremos, durante una búsqueda, con una pregunta abierta, durante una edición, con la lista de teclas abierta y con un cambio en curso; un clic, que no cambia nada; la secuencia que devuelve el mouse, en la salida del programa al terminar; las cinco pestañas y la lista de teclas en ventanas de 20 a 200 columnas y de 5 a 60 renglones: el pie queda en la última fila y ninguna línea es más ancha que la ventana.
- **No hacer:** que un clic mueva el cursor o abra una pestaña.
- **Cierre:** los controles de `./internal/screen/...`.

```check
file internal/screen/wheel.go
tested internal/screen/wheel.go
file internal/screen/scroll.go
tested internal/screen/scroll.go
matches internal/screen/view.go /MouseModeCellMotion/
contains internal/i18n/locales/es/screen.toml "key_wheel"
```

## Debts
