# Parte 30: Un resultado por versión, en texto, en `--json` y en la pantalla

**Objetivo:** que una orden que escribe en varias versiones cuente qué pasó en cada una, igual en texto, en `--json` y en la pantalla, y que phpv diga cuándo un `php.ini` no tiene tus ajustes. Hoy, con el `php.ini` de PHP 8.5 retenido por otro programa, el texto cuenta el éxito de 8.3 y el fallo de 8.5, `--json` calla el éxito, la pantalla enseña solo el error, y después `phpv sync`, `phpv ext list` y `phpv doctor` dan tres explicaciones distintas.

**Qué queda fuera:** las versiones sin `php.exe` (parte 29); los textos de `ini list`, `ini path`, `ini edit` e `ini import` (parte 32); qué pide el proyecto y qué lo cumple (parte 33).

**Arquitectura:**

- `console` tiene un solo tipo para un error dicho como dato, y sabe qué imprimió después de sus pasos. La pantalla deja de leer texto para adivinarlo.
- `phpini` es el único que decide si un `php.ini` está atrasado. `project` y `doctor` le preguntan.
- Ningún paquete nuevo y ningún borde de importación nuevo.

**Tecnologías:** Go 1.27.5 y los módulos de `go.mod`, sin módulos nuevos.

**Especificación:**

- [D22](../specs/core-and-config.md#d22-cada-versión-cuenta-su-resultado), que manda sobre [Writing safely](../specs/core-and-config.md#writing-safely), Import y Common rules donde difieran.
- Pantallas de `docs/specs/screens`: `doctor` y `screen-diagnosis`, con la fila «Al día con tus ajustes». El orquestador las deja ahí, aprobadas, antes de que empiece la parte.
- Los skills `go-architecture`, `go-code-style`, `go-testing`, `terminal-design`, `plan-execution` y `git-workflow`.

**Restricciones globales:**

- Rama `fix/results-per-version`: la crea el orquestador desde `origin/main`, con la parte 29 ya fusionada y las dos pantallas en su primer commit. Un commit por tarea. Sin push: el orquestador sube y abre el pull request.
- Rojas conocidas, por las pantallas del primer commit: las pruebas de `doctor` y `screen-diagnosis`, hasta la tarea 5. Ninguna otra puede estar roja al cerrar una tarea.
- Las pruebas en esta máquina corren con `-p 2` y `GOMAXPROCS=6`, un `go test` a la vez, en carpetas de phpv temporales.
- Un campo de `--json` que ya existe no cambia de nombre ni de tipo.

## Bibliotecas

| Pieza | Candidato | Decisión | Razón |
|---|---|---|---|
| Comparar dos `php.ini` | `readIni`, de `internal/phpini/ini_file.go` | Se usa | Ya separa directivas y extensiones, sin orden ni comentarios. |
| Retener un `php.ini` en una prueba | `platformtest` y un archivo abierto sin permiso de borrado, como las pruebas de `RenameError` de hoy | Se usa | Es el fallo real de Windows. |
| Dependencia nueva | ninguna | Ninguna | Nada aquí pide código que phpv no tenga. |

## Piezas

| Pieza | Paquete | Archivo | Qué hace |
|---|---|---|---|
| `Failure` | `console` | `report.go` | Un error como dato: `code`, `message` y `hint`. |
| `(*Console).Closing` | `console` | `closing.go` (nuevo) | Devuelve lo impreso después del último paso. |
| Campo `Error` | `phpini` | `writing.go`, `import.go` | Dice por qué una versión no se escribió. |
| `(*Service).Stale` | `phpini` | `stale.go` (nuevo) | Dice qué versiones tienen un `php.ini` atrasado. |
| Aviso `php_ini_stale` | `phpini` | `writing.go` | Lo dice una orden que lee. |
| Control `php_ini_current` | `doctor` | `php_ini_current.go` (nuevo) | Lo dice `phpv doctor`. |

## Hechos

Reproducidos el 2026-12-22 con `phpv` compilado de `0bbe842` y PHP 8.3 y 8.5 reales, con `versions\8.5\php.ini` abierto por otro programa:

- `phpv ini set memory_limit 512M`: en texto, 8.3 LISTO, 8.5 NO ESCRITO y salida 1. Con `--json`, solo el documento de error. `report`, en `internal/phpini/commands_writing.go`, devuelve el error sin imprimir el documento.
- Después de esa escritura a medias: `phpv sync --dry-run --json` dice `active` y `meets: true`; `phpv ext list gd` dice que falta una DLL que sí está; `phpv doctor` da un problema. Repetir `phpv sync` la termina.
- `phpv ext enable gd` cuando los ajustes ya la piden y PHP 8.3 no trae la DLL: con `--php 8.3` sale con 0 y YA ACTIVA; sin `--php`, `notices` sale vacío. `setExtensions`, en `internal/phpini/extensions.go`, vuelve antes de mirar las DLL.
- `phpv sync` avisa dos veces de la misma extensión: que PHP la omite y que no viene en las compilaciones.
- `resultOf` y `afterSteps`, en `internal/screen/work.go`, buscan la última línea con puntos (`console.IsLeader`) en el texto impreso, y con un error enseñan solo el error. La consola de un cambio de la pantalla descarta stderr.
- `phpv ini import` sin `--php` alcanza solo a los `php.ini` editados a mano. Con `--php` ya regenera uno atrasado.

## Tareas

### [x] Task 1: La consola sabe qué dijo después de sus pasos

- **Objetivo:** la pantalla enseña el final de un cambio sin leer el texto impreso, y un error es un solo tipo en todo phpv.
- **Entrega:**
  - `Failure{Code, Message, Hint}`, exportado en `internal/console/report.go`, con los nombres JSON `code`, `message` y `hint`: es el cuerpo del documento de error, y lo devuelve `Diagnose`. `versions.Error` desaparece y su documento no cambia.
  - `Closing() []string` de `*Console`: las líneas de los bloques impresos después de la última fila de un paso, los de stdout y los de stderr, en el orden en que salieron, sin la barra de progreso y sin líneas vacías al comienzo ni al final. Sin filas, todos los bloques. Con `--json`, ninguna.
  - `resultOf` (`internal/screen/work.go`) y `offer` (`internal/screen/project.go`) leen `Closing`. `afterSteps` y `console.IsLeader` desaparecen.
- **Pruebas:** bloques antes y después de una fila; dos grupos de filas con un aviso en medio, que no sale; un `Explain` en stderr después de los pasos, que sí sale; un texto impreso que contiene una tira de puntos y no es una fila; `Rest`, que es parte de su bloque de filas; ventanas de 50 y 160 columnas; los dos usos de la pantalla con las mismas pantallas aprobadas que hoy.
- **No hacer:** eventos, canales ni una interfaz nueva entre los servicios y la pantalla.
- **Cierre:** los controles de `./internal/console/...`, `./internal/screen/...`, `./internal/versions/...` y `./internal/app/...`.

```check
matches internal/console/report.go /^type Failure struct/
file internal/console/closing.go
tested internal/console/closing.go
no-match internal/console /func IsLeader/
no-match internal/screen /afterSteps/
```

### [x] Task 2: El documento sale entero, con el error de cada versión

- **Objetivo:** un programa que lee `--json` sabe qué versiones cambiaron aunque una falle.
- **Entrega:**
  - `RegeneratedVersion` e `ImportedVersion` ganan `error`: `null`, o el `Failure` de esa versión con `written: false`. Un `php.ini` que no se pudo reemplazar lleva el código `php_ini_not_renamed`, con el mensaje y el arreglo que hoy dice el error, para esa sola versión.
  - Con `--json`, `phpv ext enable|disable`, `phpv ini set|unset|edit|import` y `phpv sync` imprimen su documento completo y salen con 1 cuando alguna versión lleva `error`, sin otro documento detrás. `phpv setup` hace lo mismo cuando la migración deja un `php.ini` sin reemplazar: `migration` lleva sus `versions`, y `deleted` sale vacío, porque ese fallo sigue deteniendo los pasos de después.
  - En texto nada cambia: las filas, los avisos y el bloque ERROR con salida 1.
  - Un error anterior a la primera escritura sigue siendo solo el documento de error.
- **Pruebas:** para cada orden de la lista, dos versiones con la segunda retenida: el documento entero, las dos filas, salida 1 y un solo documento en stdout; las dos retenidas; ninguna retenida, con `error: null`; un `CheckError` antes de escribir, que sigue siendo el documento de error; repetir la orden sin el programa que retiene, que termina el trabajo con salida 0.
- **No hacer:** reintentar más, ni deshacer lo escrito en las otras versiones.
- **Cierre:** los controles de `./internal/phpini/...`, `./internal/project/...`, `./internal/setup/...` y `./internal/app/...`.

```check
matches internal/phpini/writing.go /json:"error"/
matches internal/phpini/import.go /json:"error"/
```

### [x] Task 3: La pantalla enseña el resultado y el error juntos

- **Objetivo:** al guardar en la pantalla con un `php.ini` retenido se lee qué versiones quedaron escritas, qué avisos hay y qué falló.
- **Entrega:**
  - La franja de aviso de la pantalla lleva, en este orden, el bloque LISTO de lo que sí se hizo, los bloques AVISO y el bloque ERROR con su arreglo. Vale para guardar en Extensiones y Ajustes (`internal/screen/matrix/apply.go`) y para todo cambio de `internal/screen/work.go`.
  - `Panel.Apply` (`internal/project/panel.go`) imprime lo que se aplicó aunque una versión no se haya escrito, y devuelve ese error después.
  - Un cambio que falla antes de escribir enseña solo el error, y uno que el usuario detuvo no enseña nada, como hoy.
  - Cuando los bloques no caben en la franja, se recortan desde el primero, de modo que el ERROR y su arreglo se ven siempre.
- **Pruebas:** guardar dos versiones con una retenida, en las dos caras de la matriz y en la pestaña Proyecto; las dos retenidas; el fallo antes de escribir; el usuario que detiene; una ventana de 80 por 24 donde los bloques no caben; las celdas pendientes que se borran cuando los ajustes sí se guardaron.
- **No hacer:** un dibujo nuevo de la franja: usa los bloques que ya existen.
- **Cierre:** los controles de `./internal/screen/...` y `./internal/project/...`.

```check
matches internal/project/panel_test.go /RenameError/
```

### [ ] Task 4: phpv dice que un `php.ini` está atrasado

- **Objetivo:** `phpv ext list` e `ini get` no muestran como vigente un ajuste que PHP todavía no lee, y `phpv ini import` lo pone al día.
- **Entrega:**
  - `Stale(minors []string) ([]string, error)` de `*phpini.Service`: las versiones cuyo `php.ini` falta, o que phpv escribió y cuyas directivas y extensiones ya no son las que dan los ajustes. No arranca PHP. Un cambio solo de orden, de comentarios o de la base no cuenta. Uno editado a mano no cuenta.
  - La constante `NoticeIniStale = "php_ini_stale"`, con `name` vacío y su `version`. La llevan en `notices`, campo nuevo donde no exista, los documentos de `phpv ext list`, `phpv ini list` y `phpv ini get`, y el de `phpv sync --dry-run`. En texto es un AVISO `phpini.notice_php_ini_stale` (el `php.ini` de esa versión no tiene todavía tus ajustes) con su siguiente paso `phpini.notice_php_ini_stale_next` (`phpv ini import`). `ini get` avisa solo de la versión que lee.
  - `LoadNotLoaded` pide que el `php.ini` del disco tenga la extensión, y no los ajustes. Cuando solo los ajustes la piden, el estado es `LoadOff`. `LoadMissing` no cambia.
  - `phpv ini import` sin `--php` alcanza también a las versiones atrasadas: salen en `versions` con `written: true`, `imported` y `left_out` vacíos y `backup: null`, y en texto con `phpini.import_refreshed` (quedó al día con tus ajustes).
- **Pruebas:** una escritura a medias seguida de cada orden que lee, en texto y en `--json`; el `php.ini` borrado; un `php.ini` con las mismas directivas en otro orden y otro comentario, que no está atrasado; uno editado a mano, que no está atrasado y sigue tratándose como edición; una extensión que el `php.ini` pide y PHP no carga, que sigue como «no carga»; `ini import` con una versión atrasada, una editada y una al día; `ini import` con un `php.ini` atrasado de solo lectura, que da `file_read_only`; que `Stale` no arranca PHP.
- **No hacer:** regenerar en una orden que lee.
- **Cierre:** los controles de `./internal/phpini/...` y `./internal/app/...`.

```check
file internal/phpini/stale.go
tested internal/phpini/stale.go
matches internal/phpini/writing.go /NoticeIniStale/
contains internal/i18n/locales/es/phpini.toml "notice_php_ini_stale_next"
contains internal/i18n/locales/es/phpini.toml "import_refreshed"
```

### [ ] Task 5: `phpv sync` y `phpv doctor` dicen lo mismo

- **Objetivo:** después de una escritura a medias, `phpv sync`, `phpv ext list` y `phpv doctor` dan una sola explicación.
- **Entrega:**
  - En `internal/project`, una extensión que los ajustes activan y el `php.ini` atrasado de esa versión todavía no pide es `Pending`, no `Active`: `phpv sync` la propone y al guardar la termina de escribir, y `phpv sync --dry-run` no dice que el proyecto se cumple.
  - `phpv doctor` gana el control `php_ini_current`, en la sección de `php.ini`, entre `php_ini_read` y `php_ini_edited`, con la fila de la pantalla `doctor`. Bien: todas las versiones están al día. Problema: nombra las versiones atrasadas, con el paso `phpv ini import`. Omitido: no hay versiones. No arranca PHP.
- **Pruebas:** `consoletest.Screen` con `doctor`; una versión atrasada y otra al día; un `php.ini` borrado; uno editado a mano, que sigue siendo del control `php_ini_edited`; `sync` y `sync --dry-run` en texto y `--json` después de una escritura a medias; una extensión activa en 8.3 y atrasada en 8.5 con `--php` de cada una.
- **No hacer:** quitar el control del proyecto de `doctor` (parte 34).
- **Cierre:** los controles de `./internal/project/...`, `./internal/doctor/...`, `./internal/screen/...` y `./internal/app/...`.

```check
file internal/doctor/php_ini_current.go
tested internal/doctor/php_ini_current.go
matches internal/doctor/screen.go /"php_ini_read", "php_ini_current"/
contains internal/i18n/locales/es/doctor.toml "label_php_ini_current"
```

### [ ] Task 6: Una DLL que falta se dice siempre, y una sola vez

- **Objetivo:** `phpv ext enable gd` no responde YA ACTIVA cuando a PHP 8.3 le falta la DLL, y `phpv sync` no repite el mismo aviso.
- **Entrega:**
  - Con `--php`, `phpv ext enable` revisa la DLL de cada nombre pedido, también de los que los ajustes ya activan, y responde `missing_dll` sin escribir nada.
  - Sin `--php`, `notices` lleva `dll_missing`, con `name` y `version`, por cada nombre pedido y cada versión sin su DLL, haya cambiado algo o no. El texto imprime el AVISO `phpini.notice_skipped` a partir de esos avisos, una vez por nombre y versión. `versions[].skipped` no cambia.
  - `phpv sync` lleva `dll_missing` en `notices` por cada extensión y versión que omite, salvo las que ya están en `needs_pecl`, y en texto cada extensión que falta sale en un solo AVISO.
- **Pruebas:** los dos caminos con el valor nuevo y con el valor ya puesto, en texto y `--json`; varios nombres con uno sin DLL; un nombre que ninguna versión conoce, que sigue como hoy; una extensión integrada; `sync` con `redis` sin DLL en ninguna versión y con `gd` sin DLL en una.
- **No hacer:** los textos de PECL y de las extensiones que no existen en Windows (parte 33).
- **Cierre:** los controles de `./internal/phpini/...`, `./internal/project/...` y `./internal/app/...`.

```check
matches internal/project /NoticeDLLMissing|dll_missing/
```

## Debts
