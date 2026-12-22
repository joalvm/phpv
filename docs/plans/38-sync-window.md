# Parte 38: La ventana de `phpv sync`

**Objetivo:** que `phpv sync`, en una terminal, abra una ventana donde el usuario ve lo que pide el proyecto, elige cualquier PHP, marca extensiones, cambia ajustes y guarda, todo para el PHP activo. Hoy son preguntas sueltas, una detrás de otra: solo ofrecen las versiones que cumplen, no enseñan ningún ajuste y escriben en los ajustes de todas las versiones.

**Qué queda fuera:** un PHP o unos ajustes por proyecto, que son el subproyecto 3; instalar DLL de PECL, que es el 2; instalar Composer o correr `composer install` desde la ventana; recordar entre dos corridas qué desmarcó el usuario.

**Arquitectura:**

- `internal/screen/window`, un paquete nuevo, tiene lo que comparten las dos ventanas de phpv: el cambio que corre en segundo plano, la franja con resultados y preguntas, la lista de teclas, el pie, la rueda y el desplazamiento. Lo consumen `screen`, `screen/config` y `screen/syncwindow`.
- `internal/screen/syncwindow`, un paquete nuevo, es la ventana de `phpv sync`. No se llama `sync` porque ese nombre es de la biblioteca estándar.
- Las dos listas de la ventana son las pestañas de `internal/screen/config`, con el alcance fijo en el PHP activo y las extensiones del proyecto delante.
- `project` sigue sin importar `screen`: `internal/app` le da a `project.Commands` la función que abre la ventana.
- `internal/picker` desaparece: `NewLayout` pasa a `screen/list` y `Frame` a `screen/window`. Bubble Tea queda solo en `screen` y sus subpaquetes.
- Bordes de importación nuevos: `screen`, `screen/config` y `screen/syncwindow` → `screen/window`; `screen/syncwindow` → `project`, `versions`, `phpini`, `composer`, `screen/config` y `screen/list`; `app` → `screen/syncwindow`. `screen/window` solo importa paquetes base.

**Tecnologías:** Go 1.27.5 y los módulos de `go.mod`, sin módulos nuevos.

**Especificación:**

- [D17](../specs/core-and-config.md#d17-phpv-sync-is-the-only-command-that-reads-a-project), [D19](../specs/core-and-config.md#d19-every-list-is-whole-and-can-be-searched), [D22](../specs/core-and-config.md#d22-cada-versión-cuenta-su-resultado), [D25](../specs/core-and-config.md#d25-phpv-sync-le-pregunta-a-composer-qué-ve) y [D26](../specs/core-and-config.md#d26-la-pantalla-pregunta-antes-de-pisar-un-phpini-editado-a-mano), que mandan sobre lo que difiera.
- [phpv sync](../specs/terminal.md#phpv-sync), que el orquestador reescribe antes de que empiece esta parte.
- Pantallas de `docs/specs/screens`, que el orquestador deja ahí, aprobadas: `sync`, `sync-settings`, `sync-not-met`, `sync-choose-php`, `sync-choose-php-refused`, `sync-installing`, `sync-saved`, `sync-closed`, `sync-plain`, `sync-does-not-load` y `sync-ready`. En el mismo commit salen `sync-applied`, `sync-left`, `sync-php-chosen` y `sync-unmarked`.
- Los skills `go-architecture`, `go-code-style`, `go-testing`, `terminal-design`, `plan-execution` y `git-workflow`.

**Restricciones globales:**

- Rama `feat/sync-window`: la crea el orquestador desde `origin/main`, con la parte 37 ya fusionada y las pantallas aprobadas en su primer commit. Un commit por tarea. Sin push: el orquestador sube y abre el pull request.
- Rojas conocidas, por las pantallas del primer commit: la prueba que busca una pantalla sin su prueba, hasta la tarea 5; en `internal/project`, las que comparan una pantalla `sync*`, hasta la tarea 2, que quita las de las cajas. Ninguna otra puede estar roja al cerrar una tarea.
- Hasta la tarea 5 `phpv sync` sigue con sus cajas, que ya guardan en el PHP activo desde la tarea 2.
- Las pruebas en esta máquina corren con `-p 2` y `GOMAXPROCS=6`, un `go test` a la vez, en carpetas de phpv temporales.
- Lo que una tarea deja sin uso sale en esa misma tarea, con sus textos en los dos idiomas y sus pruebas: `go tool deadcode -test ./...` no encuentra nada al cerrar la parte.

## Bibliotecas

| Pieza | Candidato | Decisión | Razón |
|---|---|---|---|
| La ventana | `charm.land/bubbletea/v2` v2.3.0, ya en `go.mod` | Se usa | Es la de la pantalla completa. |
| La caja de versiones | `screen/list` dentro de un marco | Se usa | Ya se desplaza, cabe en cualquier ancho y es la del cuadro de la parte 37. |
| La caja de versiones | `internal/picker`, como hoy | No | Es otro programa de Bubble Tea con sus propias teclas, su cursor y su dibujo: dos listas que hay que mantener iguales. |
| Dependencia nueva | ninguna | Ninguna | Nada de esta parte la pide. |

## Piezas

| Pieza | Paquete | Archivo | Qué hace |
|---|---|---|---|
| El cambio en curso | `screen/window` | `work.go` (nuevo) | Corre un cambio en segundo plano, da su avance y sus preguntas, y lo cancela o lo espera. |
| La franja | `screen/window` | `strip.go` (nuevo) | LISTO, AVISO y ERROR, y la pregunta de sí o no. |
| Las teclas | `screen/window` | `keys.go` (nuevo) | `Hint`, una tecla con su palabra, y la lista de `?`. |
| El marco | `screen/window` | `frame.go` (nuevo) | La línea del título, el pie que se parte, y qué cede en una ventana baja. |
| El recuadro | `screen/window` | `box.go` (nuevo) | El `Frame` de `internal/picker`. |
| La rueda y el desplazamiento | `screen/window` | `wheel.go`, `scroll.go` (nuevos) | Los de la parte 35. |
| El reparto de columnas | `screen/list` | `layout.go` (nuevo) | El `NewLayout` de `internal/picker`. |
| Los grupos y el alcance fijo | `screen/config` | `asked.go` (nuevo), `model.go`, `scope.go` | Las filas que pide un proyecto, delante de las demás. |
| Guardar sin lo que PHP no carga | `phpini` | `apply.go`, `sync_not_loaded.go` | `ApplyOptions` y `ApplyResult` ganan lo que hoy solo sabe hacer `SyncExtensions`. |
| Las versiones que se ofrecen | `project` | `php.go` | Todas, con su veredicto, su nota y dónde empieza el cursor. |
| El encabezado y el final | `project` | `commands_header.go`, `commands_end.go` | Los comparten la orden y la ventana. |
| `OpenWindow` | `project` | `commands.go` | La función que abre la ventana y que `internal/app` entrega. |
| La ventana | `screen/syncwindow` | `model.go`, `update.go`, `view.go`, `header.go` (nuevos) | Lee, recibe teclas y dibuja. |
| Elegir PHP | `screen/syncwindow` | `php.go`, `php_change.go` (nuevos) | La caja de versiones, y el cambio que hace. |
| Guardar y salir | `screen/syncwindow` | `save.go`, `leave.go` (nuevos) | De los cambios a los ajustes del PHP activo, y qué queda al cerrar. |
| Quien la abre | `app` | `open_sync.go` (nuevo) | Arma las opciones de la ventana, como `open_screen.go`. |

## Hechos

Leídos en el código de `main` y en los dibujos, el 2026-12-22:

- `Report.SyncRequest` manda `Version` vacía sin `--php`, y `SyncExtensions` escribe entonces en la capa global y regenera todas las versiones. Por eso un `php.ini` editado a mano de una versión que el proyecto no usa detiene hoy `phpv sync`.
- `SyncExtensions` deja fuera de la capa una extensión que el PHP no puede cargar, y guarda las demás. `ApplyChanges` no guarda nada cuando PHP no arranca limpio.
- La pantalla completa abre con una terminal en la entrada y en la salida (`screenAvailable`, en `internal/app`). Una caja abre con una en la entrada y en la salida de errores (`console.Interactive`).
- Con los mínimos 14, 12 y 43 de Extensiones, `picker.NewLayout` da en 79 columnas las de `sync` y `sync-saved`, y con la celda «no existe en Windows», las de `sync-not-met`: 14, 20 y 35.
- `picker` lo usan `project`, para sus dos cajas, y `screen`, para las columnas y los recuadros. `console.Box` solo lo usan esas cajas.
- `versions.Changer` instala, actualiza y activa como las órdenes, sin ofrecer Composer, y entrega las versiones publicadas con `Releases`.

## Tareas

### [ ] Task 1: Un marco para las dos ventanas

- **Objetivo:** lo que la ventana de `phpv sync` necesita del marco de la pantalla completa existe una sola vez.
- **Entrega:** el paquete `internal/screen/window`, con las piezas de la tabla, menos `box.go`, que llega en la tarea 6. Sale de lo que hoy vive en `work.go`, `notice.go`, `keys.go`, `header.go` y `view.go` de `internal/screen`, y de `wheel.go` y `scroll.go`, de la parte 35.
  - No sabe de pestañas, de versiones ni de Composer: recibe filas de teclas, textos ya hechos y una función que cambia algo.
  - Un cambio dice al empezar si se puede cancelar. Uno que no, como los de Composer de la parte 37, hace esperar a quien sale.
  - `Hint` y el mensaje con que una pestaña manda algo a la franja dejan `screen/config` y pasan a este paquete.
  - `.golangci.yml` gana la regla `window-imports`, que solo admite paquetes base, y `config-imports` admite `screen/window`.
  - Nada cambia para el usuario: las pantallas aprobadas y las pruebas de `internal/screen` pasan con las mismas expectativas.
- **Pruebas:** las de cada pieza, que se mudan con ella sin perder un caso; un cambio que termina después de cerrar la ventana, que no deja una rutina colgada; una pregunta abierta cuando se cancela su cambio; una franja más alta que la ventana, que se recorta desde el primer mensaje, como fijó la parte 30; el pie en ventanas de 20 a 200 columnas.
- **No hacer:** cambiar un texto, una tecla o un dibujo; crear la ventana de `phpv sync`.
- **Cierre:** los controles de `./internal/screen/...`, y el lint de `./...`.

```check
file internal/screen/window/work.go
file internal/screen/window/strip.go
file internal/screen/window/keys.go
file internal/screen/window/frame.go
tested internal/screen/window/work.go
tested internal/screen/window/strip.go
tested internal/screen/window/keys.go
tested internal/screen/window/frame.go
tested internal/screen/window/wheel.go
tested internal/screen/window/scroll.go
no-file internal/screen/work.go
no-file internal/screen/notice.go
contains .golangci.yml "window-imports:"
```

### [ ] Task 2: `phpv sync` guarda en el PHP activo

- **Objetivo:** lo que `phpv sync` escribe llega solo al PHP que corre el proyecto, y ninguna otra versión lo estorba.
- **Entrega:**
  - Toda corrida escribe en los ajustes del PHP activo. `SyncRequest.Version` es obligatoria, y sale el código que escribía para todas las versiones. En `--json`, `layer` trae la versión, como `8.5`.
  - Una extensión que los ajustes de esa versión apagan es `off_in_version`, digan lo que digan los de todas las versiones: `phpv sync` no la activa por su cuenta, cuenta como faltante, y su línea `→` sigue siendo `phpv ext enable <nombre> --php <versión>`. Una que solo apagan los ajustes de todas las versiones se activa en esta.
  - El encabezado impreso es siempre el de cuatro filas de la parte 33, con Composer. `Extensiones que pide` dice `24, faltan 3` cuando falta alguna, y las formas de hoy cuando no.
  - Los textos que decían «en la configuración global» dicen «en PHP 8.5». El AVISO de una extensión de PECL gana una línea tenue con su dirección, `project.needs_pecl_url`.
  - `--dry-run` y `--php` salen, y son opciones desconocidas: código `usage`, salida 2. Con ellas se van `commands_table.go`, `SyncRequest.DryRun`, `wouldEnable`, el campo `dry_run` del documento, `Request.Version` y `project.header_php_named`. `phpv sync --check` compara siempre con el PHP activo.
  - Las cajas siguen hasta la tarea 6, y su columna «global» pasa a «en PHP 8.5». Salen las pruebas que las comparaban con las cuatro pantallas que se fueron y con `sync`, `sync-choose-php` y `sync-choose-php-refused`; lo que comprobaban de las teclas y de los datos queda en pruebas sin dibujo.
- **Pruebas:** `consoletest.Screen` con `sync-plain`, `sync-does-not-load` y `sync-ready`. Con 8.4 y 8.5 instaladas y 8.5 activa, los ajustes y el `php.ini` de 8.4 iguales byte por byte antes y después. Cada combinación de lo que dicen de una extensión los ajustes de todas las versiones y los de esta: nada, activa o apagada. Un `php.ini` editado a mano en 8.4, que ya no detiene nada, y otro en 8.5, que sí. `--yes` que instala otro PHP y escribe en ese. `--dry-run`, `--php 8.4` y las dos con `--check`, con salida 2 en texto y en `--json`. Las pruebas que usaban esas opciones pasan a `--check` o al PHP activo, sin perder ningún caso.
- **No hacer:** abrir la ventana; cambiar qué PHP elige `--yes`.
- **Cierre:** los controles de `./internal/project/...`, `./internal/phpini/...` y `./internal/app/...`, y `go vet -tags e2e ./internal/app/...`.

```check
no-file internal/project/commands_table.go
no-match internal/phpini/sync.go /DryRun/
no-match internal/phpini/sync.go /json:"dry_run"/
absent internal/i18n/locales/es/project.toml "header_php_named"
absent internal/i18n/locales/es/project.toml "nothing_changed_turns_on"
contains internal/i18n/locales/es/project.toml "needs_pecl_url"
no-match internal/i18n/locales/es/project.toml /^[a-z_]+ = .*configuración global/
```

### [ ] Task 3: La ventana, con sus dos listas

- **Objetivo:** el usuario ve en un lugar qué pide el proyecto, qué falta y todo lo que tiene su PHP, y marca lo que quiere cambiar.
- **Entrega:** `internal/screen/syncwindow`, con la regla `syncwindow-imports` en `.golangci.yml`. Ninguna orden la abre hasta la tarea 5.
  - **De arriba abajo:** la etiqueta `SYNC` con el nombre del proyecto; las cuatro filas del encabezado, que hace `project` y son las mismas que imprime la orden; las pestañas `1 Extensiones` y `2 Ajustes`; la lista de la pestaña; la franja; la línea y el pie.
  - **`screen/config` gana dos opciones.** Una fija el alcance en una versión: no hay línea de alcance y `←→` no hacen nada. La otra da las extensiones que pide el proyecto, en orden, cada una con su nombre, su segunda y su tercera celda, su texto, si empieza marcada, y por qué no se puede marcar.
  - **Extensiones** tiene dos secciones, `screen.sync_section_asked` y `screen.sync_section_others`. Todas las extensiones del PHP activo están en una de las dos, y ninguna en ambas. Las que pide el proyecto van en este orden, y por nombre dentro de cada grupo:

    | Grupo | Segunda columna | Marca |
    |---|---|---|
    | Se pueden activar | `se activa`, en verde | `■` |
    | No se cumplen | Las celdas de `phpv sync --check`, de la parte 33 | `!`, roja si no carga y amarilla en los demás casos; `□` la que apagan los ajustes de esa versión |
    | Activas | `activa` | `■` |
    | Integradas | `integrada` | `●` |

    La tercera columna, `la pide`, dice quién, con el primero y cuántos más; en «Las demás» queda vacía, o dice `sin guardar` en la que el usuario cambió. El texto de la fila es el de hoy, `project.detail_one|many`, que nombra a todos; el de una fila de «Las demás» es la línea del manual. El orden no cambia mientras se marca: se calcula en cada lectura.
  - **Al abrir** ya están marcadas las que se pueden activar, y el cursor está en la primera fila. Esas marcas son una propuesta: cuentan en `ctrl+s guarda 2`, y `esc`, que descarta los cambios, vuelve a ellas.
  - **`espacio`** hace lo de la parte 36, y en una fila que no se puede arreglar con un ajuste deja un AVISO con la razón que ya imprime `phpv sync`: no viene en las builds, no existe en Windows, phpv no la conoce, u otra versión de la que pide el proyecto. Una que apagan los ajustes de esa versión se activa con `espacio`.
  - **Ajustes** es la pestaña de la parte 36, para el PHP activo.
  - **Los avisos del informe** que no son una fila, como una plataforma simulada, un `lib-*` o lo que quedó sin comprobar, salen en la franja al abrir y después de cada lectura. Sale el primero y, si hay más, una línea tenue, `screen.sync_more_notices_one|many`, dice cuántos y que `phpv sync --check` los da todos.
  - **Las teclas** son las del pie de los dibujos, `1`, `2`, `tab`, `shift+tab`, las de moverse y buscar, y `?`, que las lista. La rueda hace lo que en la pantalla completa.
  - **En una ventana baja** ceden, por orden, el texto de la fila, las filas del encabezado de abajo hacia arriba y las pestañas. Siempre se ven el título, la fila del cursor y el pie.
- **Pruebas:** `consoletest.Screen` con `sync`, `sync-settings` y `sync-not-met`. Un proyecto sin extensiones, con todas integradas y con todas activas; uno que pide `Zend-OPcache` y `redis` en mayúsculas; una extensión en cada fila de la tabla, con `espacio` en cada una; `esc` después de desmarcar una propuesta y de editar un ajuste; una búsqueda que solo encuentra filas de «Las demás»; cinco avisos a la vez; un nombre de proyecto o de paquete con secuencias de terminal, que no llega a la pantalla; ventanas de 50, 80 y 160 columnas y de 5 a 60 renglones, en los dos idiomas.
- **No hacer:** elegir PHP (tarea 4); guardar (tarea 5); cambiar algo de las pestañas de la pantalla completa.
- **Cierre:** los controles de `./internal/screen/...` y `./internal/project/...`, y el lint de `./...`.

```check
file internal/screen/syncwindow/model.go
file internal/screen/syncwindow/update.go
file internal/screen/syncwindow/view.go
tested internal/screen/syncwindow/model.go
tested internal/screen/syncwindow/header.go
file internal/screen/config/asked.go
tested internal/screen/config/asked.go
contains .golangci.yml "syncwindow-imports:"
contains internal/i18n/locales/es/screen.toml "sync_section_asked"
contains internal/i18n/locales/en/screen.toml "sync_more_notices_many"
matches internal/screen/syncwindow /"sync-not-met"/
matches internal/screen/syncwindow /"sync-settings"/
```

### [ ] Task 4: Elegir PHP

- **Objetivo:** el usuario ve todas las versiones de PHP, sabe cuáles sirven para el proyecto, y usa la que quiera sin salir de la ventana.
- **Entrega:**
  - **`v`** abre la caja en el lugar de las pestañas y la lista. Se abre sola, con el motivo de hoy en un AVISO sobre ella, cuando el PHP activo no cumple o no hay ninguno.
  - **Las filas** son todas las versiones, publicadas o instaladas, de la más nueva a la más antigua, y se desplazan cuando no caben. Cada una dice su parche, su nota y su estado:
    - El parche es el que quedaría en uso: el instalado o, si `enter` la instala o la actualiza, el último publicado. Con él se decide si cumple.
    - La nota, en rojo, de una que no cumple es `project.php_note_refused`, con la restricción del proyecto, o `project.php_note_refused_package` cuando el proyecto la admite y un paquete no. La de las demás es la de hoy: la que fija `composer.json`, la mínima, o su soporte cuando no es completo.
    - El estado es `ACTIVA`, `instalada`, `se actualiza` cuando su parche no cumple y el último sí, o `se instala`. Una versión dañada no está instalada: `se instala`, y eso la repara.
  - **El borde de abajo** dice `4 de 5 cumplen ^8.3`, `project.php_count_meet`, o `project.php_count_meet_packages` cuando solo los paquetes piden algo. Si nadie pide un PHP, no dice nada.
  - **Bajo la caja,** cuando la fila del cursor no cumple, `project.php_refused_line` o `project.php_refused_package_line`, que nombra el paquete y su restricción; y siempre la línea de que el cambio es para todas las terminales. La caja nunca impide elegir.
  - **El cursor empieza** donde hoy, contando solo las filas que cumplen; si ninguna cumple, en la activa o, sin activa, en la primera.
  - **`enter`** hace lo que dice el pie: `project.php_enter_use|install|update|stay`. En la activa solo cierra la caja. Si el usuario cambió algo que no guardó, antes pregunta `screen.sync_change_php_question`: con sí, esos cambios se descartan.
  - **`esc`** vuelve o, si la caja se abrió sola, sigue con el PHP activo. Sin PHP activo, cierra la ventana.
  - **El cambio** corre con `versions.Changer`, como `phpv install`, `phpv update` y `phpv use`: la barra o el spinner ocupan el estado de su fila, sus preguntas salen en la franja y no ofrece Composer. Al terminar, la caja se cierra, el informe y las listas se leen otra vez con las propuestas del PHP nuevo, y la franja dice `project.php_installed_active`, `php_updated_active` o `php_active`. Si falla, la caja sigue abierta y el ERROR sale en la franja, con lo que sí se hizo, como fijó la parte 30.
  - **Sin red,** la caja tiene las instaladas y el AVISO de hoy dice por qué no hay otras. Sin ninguna instalada, la ventana no abre: es el error `no_versions`.
- **Pruebas:** `consoletest.Screen` con `sync-choose-php`, `sync-choose-php-refused` y `sync-installing`. Un proyecto que rechaza la activa por nueva, por vieja y por un paquete; uno cuya restricción nadie cumple; uno sin restricción; una versión instalada cuyo parche no cumple y el último sí; una dañada; `config.platform.php`; ninguna activa, con `esc`; treinta versiones en 24 renglones; una instalación que falla por la red, por la suma y al activar; salir a la mitad de una descarga, que cancela y deja la activa como estaba; una pregunta del runtime de VC++; cambios sin guardar, con sí y con no; una restricción de 200 caracteres.
- **No hacer:** cambiar la restricción del proyecto; elegir un parche; tocar la caja de `--yes`, que elige sin preguntar.
- **Cierre:** los controles de `./internal/screen/...`, `./internal/project/...` y `./internal/versions/...`.

```check
file internal/screen/syncwindow/php.go
tested internal/screen/syncwindow/php.go
file internal/screen/syncwindow/php_change.go
tested internal/screen/syncwindow/php_change.go
contains internal/i18n/locales/es/project.toml "php_note_refused_package"
contains internal/i18n/locales/es/project.toml "php_count_meet"
contains internal/i18n/locales/es/screen.toml "sync_change_php_question"
matches internal/screen/syncwindow /"sync-installing"/
matches internal/screen/syncwindow /"sync-choose-php-refused"/
```

### [ ] Task 5: Guardar, salir, y `phpv sync` abre la ventana

- **Objetivo:** `phpv sync` deja el proyecto listo desde una sola ventana, y la terminal conserva cómo quedó.
- **Entrega:**
  - **`ctrl+s`** guarda las dos pestañas en una sola llamada a `ApplyChanges`, para el PHP activo. `ApplyOptions` gana una opción que deja fuera las extensiones que PHP no puede cargar y guarda lo demás, y `ApplyResult`, `NotLoaded`. Son las reglas y el código de `SyncExtensions`, que pasa a usarlos.
  - **Al terminar** se lee el informe otra vez. La franja dice `screen.sync_saved`, con la versión, y después lo que falta o que el proyecto tiene todo, con las frases de `project`. Un ERROR por cada extensión que PHP no pudo cargar, con lo que dijo PHP. Lo que el usuario desmarcó sigue desmarcado. Sin nada marcado, `ctrl+s` pone al día un `php.ini` atrasado o dice que no hay nada que guardar, como en la pantalla completa.
  - **Un `php.ini` editado a mano** abre la pregunta de la parte 34. Con `--force` no pregunta, y guarda la copia igual.
  - **`q` y `ctrl+c`** salen. Preguntan solo cuando hay un cambio en curso o el usuario cambió algo respecto de las propuestas: dejar una propuesta sin guardar no pregunta.
  - **Al cerrar,** la orden imprime el encabezado como quedó y un bloque final: LISTO cuando el proyecto tiene todo; INFO con lo que falta, con las frases de `phpv sync --check`; o el ERROR del último cambio, si falló. La salida es 1 cuando el último cambio falló o no hay PHP activo, y 0 en los demás casos: para CI está `--check`.
  - **Cuándo abre:** con una terminal en la entrada y en la salida, y sin `--yes`, `--json` ni `--check`. En cualquier otro caso `phpv sync` imprime y no pregunta, como hoy. Los errores del proyecto, del PHP activo y de los ajustes salen en la terminal, antes de abrir.
  - `project.Commands` recibe `OpenWindow`, y `internal/app/open_sync.go` la arma. La ayuda larga de `phpv sync` cuenta la ventana, `--check` y `--yes`.
- **Pruebas:** `consoletest.Screen` con `sync-saved` y `sync-closed`. Guardar extensiones y ajustes a la vez, una que PHP no carga junto a otras que sí, y un ajuste que PHP rechaza, que no guarda nada; desmarcar una propuesta, guardar y leer otra vez; un `php.ini` retenido por otro programa, de solo lectura y editado a mano, con y sin `--force`; otro phpv con el candado; el PHP activo cambiado desde otra terminal mientras la ventana está abierta: guarda en la versión que la ventana enseña y lo dice; salir en cada estado, con su bloque final y su código; `phpv sync` con la salida, la entrada o las dos por un pipe; `--yes`, `--json` y `--check`, que nunca abren la ventana; un proyecto ilegible y una carpeta sin proyecto.
- **No hacer:** imprimir en la terminal cada resultado de la sesión: queda el último.
- **Cierre:** los controles de `./internal/screen/...`, `./internal/project/...`, `./internal/phpini/...` y `./internal/app/...`.

```check
file internal/screen/syncwindow/save.go
tested internal/screen/syncwindow/save.go
file internal/screen/syncwindow/leave.go
tested internal/screen/syncwindow/leave.go
file internal/app/open_sync.go
matches internal/project/commands.go /OpenWindow/
matches internal/phpini/apply.go /NotLoaded/
contains internal/i18n/locales/es/screen.toml "sync_saved"
matches internal/screen/syncwindow /"sync-saved"/
matches internal /"sync-closed"/
```

### [ ] Task 6: Fuera las cajas, y la prueba con un proyecto real

- **Objetivo:** phpv tiene una sola forma de elegir en una lista, y está probado que la ventana deja listo un proyecto de Laravel.
- **Entrega:**
  - Salen `commands_box.go`, `commands_php_box.go` y lo que `internal/project` tenía solo para las cajas; `console.Box` con lo suyo, y todos los textos `project.box_*`, `php_box_bottom_*` y `apply_*` que nadie usa.
  - Sale `internal/picker` entero. `layout.go` pasa a `screen/list` y `frame.go` a `screen/window/box.go`, con sus pruebas. `.golangci.yml` deja de nombrarlo: sale la regla `picker-draws-with-console` y su excepción en la de Bubble Tea, y `git grep` no encuentra `internal/picker` en el código.
  - `TestRealPHP_SyncWindowLeavesALaravelProjectReady`, en `internal/app/e2e_real_sync_window_test.go`: con el proyecto de `TestRealPHP_SyncInALaravelProjectTurnsOnEveryExtensionThatNeedsADLL` y un PHP real recién instalado, abre la ventana como lo hace `internal/app`, guarda con `ctrl+s`, sale, y `composer install --dry-run` acepta la plataforma. Los ajustes de la otra versión instalada no cambian.
- **Pruebas:** la real de arriba; las de `picker`, mudadas sin perder un caso de columnas ni de recuadro; `go tool deadcode -test ./...`, sin resultados.
- **No hacer:** cambiar un ancho, un dibujo o una tecla.
- **Cierre:** los controles de `./internal/project/...`, `./internal/console/...`, `./internal/screen/...`, `./internal/i18n/...` y `./internal/app/...`; el lint de `./...`; `go tool deadcode -test ./...`; y la prueba real con su etiqueta.

```check
no-file internal/picker/picker.go
no-file internal/picker/layout.go
no-file internal/project/commands_box.go
no-file internal/project/commands_php_box.go
no-file internal/console/box.go
file internal/screen/list/layout.go
tested internal/screen/list/layout.go
file internal/screen/window/box.go
tested internal/screen/window/box.go
absent .golangci.yml "internal/picker"
matches internal/app /^func TestRealPHP_SyncWindowLeavesALaravelProjectReady/
no-match internal/i18n/locales/es/project.toml /^box_question/
```

## Debts
