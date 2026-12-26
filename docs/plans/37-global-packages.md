# Parte 37: Los paquetes globales de Composer, desde la pantalla

**Objetivo:** que la pestaña Composer diga qué paquetes globales tienen una versión nueva, y que desde ella se agreguen, se actualicen y se quiten, y se quite también Composer. Después de la parte 35 la pestaña solo los enseña. Además, un PHP activo más viejo que el que piden detiene sus comandos con el código 104, y hoy nadie lo dice antes de que pase.

**Qué queda fuera:** órdenes nuevas de terminal, porque quien prefiere escribir tiene `composer global`; los paquetes de un proyecto; elegir una versión al agregar; actualizar todos los paquetes globales a la vez; contestar preguntas de Composer o de un complemento suyo; decir qué paquete abandonó su autor.

**Arquitectura:**

- El trabajo lo hace Composer: phpv corre `composer global …` por el mismo camino que el lanzador, con el PHP activo, y nunca escribe en `composer.json`, `composer.lock` ni `vendor`.
- `composer` tiene los casos de uso: qué versión nueva hay, qué PHP piden los paquetes, agregar, actualizar, quitar y buscar en packagist.org. `screen` los pide, enseña su avance y dice cómo terminaron.
- Un cambio de Composer no se corta a la mitad. Salir de la pantalla espera a que termine.
- El cuadro que agrega un paquete es una lista de `screen/list` dentro de `picker.Frame`.
- Ningún paquete nuevo y ningún borde de importación nuevo.

**Tecnologías:** Go 1.27.5 y los módulos de `go.mod`, sin módulos nuevos. Composer 2.11.4 en los hechos y en las pruebas reales.

**Especificación:**

- [D6](../specs/core-and-config.md#d6-phpv-manages-composer-and-starts-it-with-a-native-launcher), con su precisión del 2026-12-22, [D24](../specs/core-and-config.md#d24-quitar-composer-conserva-las-credenciales), [Global packages](../specs/core-and-config.md#global-packages) y [La pantalla completa](../specs/terminal.md#the-full-screen), que mandan sobre lo que difiera.
- Pantallas de `docs/specs/screens`, que el orquestador deja ahí, aprobadas: `screen-composer`, `screen-composer-platform`, `screen-composer-updating`, `screen-composer-remove`, `screen-composer-add` y `screen-composer-adding`.
- Los skills `go-architecture`, `go-code-style`, `go-testing`, `terminal-design`, `plan-execution` y `git-workflow`.

**Restricciones globales:**

- Rama `feat/global-packages`: la crea el orquestador desde `origin/main`, con la parte 36 ya fusionada y las pantallas aprobadas en su primer commit. Un commit por tarea. Sin push: el orquestador sube y abre el pull request.
- Roja conocida, por las pantallas del primer commit: la prueba que busca una pantalla sin su prueba, hasta la tarea 4. Ninguna otra puede estar roja al cerrar una tarea.
- Las pruebas en esta máquina corren con `-p 2` y `GOMAXPROCS=6`, un `go test` a la vez, en carpetas de phpv temporales. Ninguna prueba sin la etiqueta `e2e` usa la red.
- Lo que una tarea deja sin uso sale en esa misma tarea, con sus textos en los dos idiomas y sus pruebas: `go tool deadcode -test ./...` no encuentra nada al cerrar la parte.

## Bibliotecas

| Pieza | Candidato | Decisión | Razón |
|---|---|---|---|
| Saber si hay una versión nueva | `composer global outdated`, de Composer | Se usa | Aplica lo mismo que Composer al instalar: el PHP activo, la estabilidad y la espera de las versiones recién publicadas. |
| Saber si hay una versión nueva | leer los metadatos de `repo.packagist.org` y comparar | No | phpv repetiría esas reglas, y anunciaría versiones que Composer no instala. |
| Buscar un paquete | `https://packagist.org/search.json` | Se usa | Es pública, anónima y está documentada en `https://packagist.org/apidoc`. |
| Buscar un paquete | `composer search --format=json` | No | Pregunta a la misma dirección, pero arranca PHP y Composer cada vez que el usuario deja de escribir, y cancelar una búsqueda es terminar un proceso. |
| Dependencia nueva | ninguna | Ninguna | `net/http` ya está en `download`, y la lista, en `screen/list`. |

## Piezas

| Pieza | Paquete | Archivo | Qué hace |
|---|---|---|---|
| La corrida de `composer global` | `composer` | `global_run.go` (nuevo) | Corre Composer, entrega cada línea que dice y resume su fallo. |
| `GlobalState`, `(*Service).GlobalStates` | `composer` | `global_states.go` (nuevo) | Qué paquete tiene una versión nueva. |
| `(*Service).GlobalFloor` | `composer` | `global_floor.go` (nuevo) | El PHP más bajo con que corren los comandos globales. |
| `(*Service).UpdateGlobal`, `RemoveGlobal`, `AddGlobal` | `composer` | `global_change.go` (nuevo) | Los tres cambios. |
| `FoundPackage`, `(*Service).SearchPackages` | `composer` | `search.go` (nuevo) | Busca en packagist.org. |
| `Changer.RemoveComposer` | `versions` | `commands_change.go` | `phpv uninstall composer`, para la pantalla. |
| Los estados y el aviso | `screen` | `composer_states.go` (nuevo) | Lee los estados sin detener la pestaña. |
| Los cambios de un paquete | `screen` | `composer_change.go` (nuevo) | Pregunta, corre, enseña el avance y el resultado. |
| El cuadro | `screen` | `composer_add.go` (nuevo) | Busca mientras se escribe y agrega el paquete elegido. |

## Hechos

Comprobados el 2026-12-22 con Composer 2.11.4 y PHP 8.5 en una carpeta propia, con paquetes de prueba y sin red, salvo donde se dice otra cosa:

- `composer global outdated --direct --all --format=json` da en stdout un objeto con `installed`, y en stderr sus mensajes. Cada paquete trae `name`, `version`, `latest` y `latest-status`: `up-to-date`, `semver-safe-update`, `update-possible` o `cooldown`. Con `cooldown`, `latest` es una versión recién publicada que Composer todavía no instala (`Command/ShowCommand.php`). Sin `vendor` da una lista vacía. Con tres paquetes reales y red tardó entre 2,1 y 2,8 s.
- `semver-safe-update` compara con `^` más la versión instalada, y no con lo que pide `composer.json` (`ShowCommand::getUpdateStatus`).
- Con `"prueba/tool": "^1.0"` y las versiones 1.1.0 y 2.0.0 publicadas, `outdated` anuncia la 2.0.0. `composer global update prueba/tool --with-dependencies` llega a la 1.1.0; `composer global require prueba/tool --with-dependencies` llega a la 2.0.0 y cambia lo que pide a `^2.0`. La 1.1.0 pedía una dependencia más nueva, y `--with-dependencies` la subió también.
- Un fallo tiene una de dos formas. Una excepción, con código 1, es una línea `In <archivo> line <n>:`, su texto con dos espacios de sangría y el resumen de las opciones de la orden. Unas dependencias que no se pueden resolver, con código 2, son `Your requirements could not be resolved to an installable set of packages.`, `Problem 1` y una línea por causa que empieza con `- `, seguidas de consejos sin sangría. En los dos casos `composer.json` queda como estaba.
- Composer parte el texto de una excepción al ancho de la terminal, también en medio de una palabra. Con la variable `COLUMNS` en 4096 sale entero.
- Quitar un paquete que no está termina con 0. Quitar el último borra `vendor\bin`.
- `composer\vendor\composer\platform_check.php` es el archivo que detiene los comandos globales. Tiene una línea como `if (!(PHP_VERSION_ID >= 80200)) {`, con el mínimo más alto de `php` que pide un paquete, y `>` cuando ese mínimo no se incluye. No existe cuando ningún paquete pide un mínimo ni cuando `platform-check` está apagado: entonces nada los detiene (`Autoload/AutoloadGenerator.php`).
- `composer require` escribe `composer.json` antes de instalar, y lo devuelve a su contenido cuando falla o cuando recibe Ctrl+C (`Command/RequireCommand.php`). Un proceso que Windows termina no devuelve nada.
- `https://packagist.org/search.json?q=<texto>&per_page=<n>` da `results`, con `name`, `description`, `url`, `repository`, `downloads` y `favers`. La documentación pide un `User-Agent` que diga cómo contactar a quien pregunta, y no más de 10 peticiones a la vez. Un resultado con `virtual` no se puede instalar, y Composer lo salta (`Repository/ComposerRepository.php`).
- phpv no pone hoy ningún `User-Agent`: `download.Options.UserAgent` existe y nadie lo usa.
- Salir mientras corre un cambio pregunta hoy con `screen.quit_working`, y un sí cancela el cambio y espera a que termine de deshacerse.
- El PHP falso de `phpexectest` corre un `composer.phar` de texto, cuyas líneas dicen qué imprimir, qué archivo esperar y con qué código terminar.

## Tareas

### [x] Task 1: Qué paquete tiene una versión nueva

- **Objetivo:** la pestaña dice si cada paquete global está al día, y avisa cuando el PHP activo es más viejo que el que piden.
- **Entrega:**
  - La corrida de `composer global`: con el PHP activo y el entorno del lanzador, más `COLUMNS=4096`; sin entrada; con `--no-interaction` y `--no-ansi`. No toma el candado de phpv, como el lanzador. Entrega cada línea de stdout y de stderr, sin los caracteres que `unicode.IsPrint` rechaza ni las líneas vacías. Un código distinto de 0 es un `*GlobalError` con la orden, el paquete y el motivo: las líneas con sangría que siguen a `In <archivo> line <n>:`; si no hay, las que empiezan con `- ` después de `Problem 1`; y si tampoco, la última línea. Son cuatro líneas como mucho. Sin PHP activo o sin `composer.phar`, los errores de hoy, `no_active_version` y `composer_not_installed`.
  - `ErrorTable` traduce `*GlobalError` con el código `composer_global_failed`: qué no pudo hacer Composer, con qué paquete y por qué, con las líneas unidas con `; `. Su `→` da la orden completa que se escribe en una terminal para verlo todo.
  - `(*Service).GlobalStates(ctx)` corre `global outdated --direct --all --format=json` durante 30 segundos como mucho. Devuelve un `GlobalState` por cada paquete de `GlobalPackages` que Composer nombra: `Name`; `Latest`, sin la `v` que va antes de un dígito; `Behind`, verdadero con `semver-safe-update` y `update-possible`, y falso con `up-to-date` y `cooldown`; y `Allowed`, que dice si `Latest` cumple lo que pide `composer.json`, con `Constraint.AllowsPackage`. Lo que phpv no sabe comparar no está permitido. Un `latest-status` que no es ninguno de los cuatro, o una `latest` con algo que no sea ASCII imprimible, deja fuera al paquete. El objeto empieza en la primera línea que comienza con `{`, porque PHP puede imprimir avisos antes.
  - `(*Service).GlobalFloor()` lee `platform_check.php` y devuelve la versión más baja de PHP que acepta: `80200` es 8.2.0, y con `>` es la siguiente. Sin el archivo, o sin esa línea, no hay mínimo.
  - La pestaña enseña su lista en cuanto la lee del disco y pide los estados después, sin detener nada. Mientras llegan, el estado de cada paquete es el spinner. Después dice `screen.composer_state_current`, en verde, o `screen.composer_state_out`, en amarillo. Sin respuesta queda vacío, y la franja avisa una sola vez en cada apertura de `phpv`, con `screen.composer_states_unknown` y el motivo.
  - Los estados se piden otra vez después de un cambio que toque a Composer, a un paquete global o al PHP activo. Una respuesta que llega después de un cambio más nuevo se descarta. Salir de la pantalla corta esta lectura sin preguntar.
  - Con el PHP activo por debajo del mínimo, el lugar del texto de la fila lo ocupa un `AVISO`, `screen.composer_platform`, con su `→`, `screen.composer_platform_hint`, en todas las filas y mientras dure. Dice las dos versiones menores, `8.5` y `8.4`; si son la misma, las dos completas.
- **Pruebas:** `consoletest.Screen` con `screen-composer` y `screen-composer-platform`; cada `latest-status`, uno desconocido, un documento con avisos de PHP delante, uno cortado, una lista en vez de un objeto, un paquete que no está en `composer.json`, uno que falta; un fuzz de su lector; las dos formas de fallo del documento de hechos, con acentos, y un fallo sin ninguna de las dos; 30 segundos sin respuesta, con un reloj de prueba; `platform_check.php` con `>=`, con `>`, sin PHP, vacío y ausente; 8.4.28 contra 8.4.30; un cambio de PHP activo mientras se leen los estados; un `Latest` con secuencias de terminal.
- **No hacer:** cambiar nada con Composer (tareas 2 y 4); decir en `phpv use` o en `phpv doctor` que el PHP activo es más viejo que el mínimo.
- **Cierre:** los controles de `./internal/composer/...` y `./internal/screen/...`.

```check
tested internal/composer/global_run.go
tested internal/composer/global_states.go
tested internal/composer/global_floor.go
file internal/screen/composer_states.go
contains internal/i18n/locales/es/composer.toml "composer_global_failed_hint"
contains internal/i18n/locales/es/screen.toml "composer_platform_hint"
matches internal/screen /"screen-composer-platform"/
matches internal/screen /"screen-composer"/
```

### [x] Task 2: Actualizar y quitar

- **Objetivo:** el usuario actualiza o quita un paquete global con una tecla, y quita Composer desde la misma pestaña.
- **Entrega:**
  - `(*Service).UpdateGlobal(ctx, state, say)` corre `global update <paquete> --with-dependencies` cuando `Allowed` es verdadero, y `global require <paquete> --with-dependencies` cuando no. Devuelve la versión de antes y la de después, leídas del disco. `(*Service).RemoveGlobal(ctx, name, say)` corre `global remove <paquete>`. Los dos añaden `--no-progress`, y `say` recibe cada línea en cuanto Composer la dice.
  - `u` en un paquete con versión nueva lo actualiza. Si la nueva no cabe en lo que pide `composer.json`, pregunta antes con `screen.composer_update_question`, que da el paquete, las dos versiones y lo que pide hoy. Al día, la franja lo dice con `screen.composer_package_current`. Sin estado conocido, corre `global update`.
  - `x` en un paquete pregunta con `screen.composer_remove_package_question`, que nombra sus comandos cuando tiene, y con un sí lo quita. `x` en la fila de Composer pregunta como `screen-composer-remove`: con paquetes, `screen.composer_remove_question_one|many`; sin ninguno, `screen.composer_remove_question`. Un sí hace lo de `phpv uninstall composer`, con `Changer.RemoveComposer`, y la franja enseña lo mismo que esa orden, con lo que conservó.
  - Mientras Composer trabaja, la fila dice `se actualiza` o `se elimina`, con `screen.composer_state_updating|removing`, y el lugar de su texto lo ocupan `screen.composer_updating|removing`, con el PHP que lo corre, y debajo la última línea que dijo Composer, cortada con `…` a lo ancho de la ventana. Como con cualquier cambio de hoy, la lista se recorre, las demás pestañas funcionan y no empieza otro cambio.
  - Al terminar, la franja dice `screen.composer_updated`, con las dos versiones, o `screen.composer_package_removed`. Si Composer terminó bien y la versión es la misma, un `AVISO` con `screen.composer_update_kept`: Composer no encontró una más nueva que funcione con ese PHP y con los demás paquetes. Un fallo es el `ERROR` de `composer_global_failed`. La pestaña se lee otra vez en todos los casos.
  - Salir mientras Composer cambia un paquete pregunta con `screen.quit_composer`: si sale cuando Composer termine. Un sí espera, con el avance a la vista, y sale; Composer no recibe ninguna señal. Los cambios de phpv conservan la pregunta de hoy.
  - El pie es `a agrega  u actualiza  x elimina  ? ayuda  q salir` cuando Composer está instalado, y las teclas nuevas están en la lista de `?`. `a` no hace nada hasta la tarea 3.
- **Pruebas:** `consoletest.Screen` con `screen-composer-updating` y `screen-composer-remove`; las dos órdenes que corre `u`, con sus argumentos exactos; la pregunta contestada con sí, con no y con `esc`; una actualización que termina en la misma versión; un fallo de cada forma, con `composer.json` igual que antes; quitar el último paquete, uno sin comandos y uno que ya no está; quitar Composer con y sin credenciales, y con Composer corriendo en otra terminal; salir a la mitad, con el PHP falso esperando un archivo: la pantalla sigue hasta que el archivo aparece, y el proceso termina con su propio código; dos teclas de cambio seguidas; sin PHP activo.
- **No hacer:** actualizar todos los paquetes a la vez; enseñar la salida completa de Composer.
- **Cierre:** los controles de `./internal/composer/...`, `./internal/versions/...` y `./internal/screen/...`.

```check
tested internal/composer/global_change.go
file internal/screen/composer_change.go
tested internal/screen/composer_change.go
matches internal/versions/commands_change.go /func \(ch Changer\) RemoveComposer/
contains internal/i18n/locales/es/screen.toml "quit_composer"
contains internal/i18n/locales/es/screen.toml "composer_update_kept"
matches internal/screen /"screen-composer-updating"/
matches internal/screen /"screen-composer-remove"/
```

### [x] Task 3: Buscar en packagist.org

- **Objetivo:** el usuario encuentra un paquete escribiendo parte de su nombre, sin salir de la pantalla.
- **Entrega:**
  - `(*Service).SearchPackages(ctx, text)` pide `search.json` con el texto sin espacios en los extremos, codificado para una dirección, y `per_page=15`. Devuelve un `FoundPackage` por resultado, en el orden de packagist.org: `Name`, `Description` y `Downloads`. Deja fuera los que traen `virtual` y los que tienen un nombre que `packageName` no admite. La descripción se limpia como la de `GlobalInstalled`. Un texto vacío no pregunta nada. Una respuesta que no es ese documento, o que no llega, es un error con el código `packages_search_failed`, que nombra packagist.org y el motivo.
  - `(*Service).WithPackagist(url)` cambia la dirección en las pruebas, y `app.Deps` gana `PackagistURL`, como `ComposerURL`. Vacía es `https://packagist.org`.
  - Toda petición de phpv lleva el `User-Agent` `phpv/<versión> (+https://github.com/joalvm/phpv)`, con la versión de `phpv --version`. Lo pone `internal/app` al crear el cliente de `download`.
  - `a` abre el cuadro de `screen-composer-add` bajo la lista, con un renglón vacío en medio. Sin PHP activo no lo abre: la franja da el error `no_active_version`. Cuando no caben los dos, cede la lista, y después se desplazan los resultados.
  - Todo lo que se escribe es texto, salvo `↑` y `↓`, la rueda, `enter` y `esc`, que lo cierra. Un salto de línea pegado es un espacio. La pregunta sale 300 milisegundos después de la última tecla, y un texto nuevo cancela la anterior: nunca hay dos a la vez. Mientras espera, los resultados de antes siguen; si no hay, un spinner con `screen.packages_searching`.
  - Las columnas tienen los mínimos 20, 9 y 39. Las descargas se escriben `98 M`, `850 k` o `312`: millones, miles o el número, sin redondear hacia arriba. Un paquete que ya es global dice `screen.packages_here`, tenue, en vez de su descripción. Sin resultados, un renglón tenue con `screen.packages_none` y el texto buscado. Un fallo sale dentro del cuadro, con su motivo, y `enter` pregunta otra vez.
  - `screen/list` gana dos opciones para este cuadro: filas sin marca, y una búsqueda que solo entrega su texto, porque quien filtra es packagist.org.
- **Pruebas:** `consoletest.Screen` con `screen-composer-add`; la petición exacta que recibe el servidor falso, con espacios, `&`, `#`, acentos y 300 caracteres, y su `User-Agent`; diez teclas en 300 milisegundos, que hacen una sola petición, con un reloj de prueba; una respuesta que llega después de otro texto o con el cuadro cerrado; un resultado `virtual`, uno que se llama `--version`, uno sin descripción, uno con secuencias de terminal en la descripción y uno sin `downloads`; HTML en vez de JSON, 404, 500 y sin red; un fuzz del lector; el cuadro en ventanas de 50, 80 y 160 columnas y de 12 a 40 renglones.
- **No hacer:** agregar el paquete elegido (tarea 4); guardar búsquedas ni resultados en el disco; enseñar más páginas de resultados.
- **Cierre:** los controles de `./internal/composer/...`, `./internal/download/...`, `./internal/screen/...` y `./internal/app/...`.

```check
tested internal/composer/search.go
file internal/screen/composer_add.go
tested internal/screen/composer_add.go
matches internal/app/app.go /PackagistURL/
matches internal/app/app.go /UserAgent = /
contains internal/i18n/locales/es/composer.toml "packages_search_failed"
contains internal/i18n/locales/es/screen.toml "packages_none"
matches internal/screen /"screen-composer-add"/
```

### [ ] Task 4: Agregar el paquete elegido

- **Objetivo:** el usuario agrega el paquete que encontró, y al terminar sabe con qué orden lo usa.
- **Entrega:**
  - `(*Service).AddGlobal(ctx, name, say)` corre `global require <paquete> --with-dependencies --no-progress` y devuelve la versión instalada y sus comandos, leídos del disco. Un nombre que `packageName` no admite es un error y no corre nada.
  - `enter` en el cuadro lo cierra y empieza el cambio. La lista gana la fila del paquete, la última de su sección, con `○` y `se agrega`, `screen.composer_state_adding`, y el cursor en ella. El texto es `screen.composer_adding` con la última línea de Composer, como en la tarea 2.
  - `enter` en uno que ya es global cierra el cuadro y lleva el cursor a su fila.
  - Al terminar, la fila es la de cualquier paquete, con su versión, y la franja dice `screen.composer_added` y, debajo, sus comandos con `screen.composer_line_commands_one|many`. Un fallo quita la fila, deja el cursor donde estaba antes de abrir el cuadro y enseña el `ERROR` de `composer_global_failed`.
  - Salir a la mitad hace lo mismo que en la tarea 2.
- **Pruebas:** `consoletest.Screen` con `screen-composer-adding`; los argumentos exactos; un paquete con uno, con dos y sin ningún comando; el primer paquete global de una instalación sin `composer.json`; un fallo por el PHP activo, uno por otro paquete global y uno por un complemento que `allow-plugins` no permite, con `composer.json` igual que antes; `enter` en uno que ya está, con la lista filtrada por otra búsqueda; salir a la mitad.
- **No hacer:** preguntar por complementos ni cambiar `allow-plugins`; ofrecer otra versión del paquete.
- **Cierre:** los controles de `./internal/composer/...` y `./internal/screen/...`.

```check
matches internal/composer/global_change.go /func \(s \*Service\) AddGlobal/
contains internal/i18n/locales/es/screen.toml "composer_state_adding"
contains internal/i18n/locales/es/screen.toml "composer_added"
contains internal/i18n/locales/en/screen.toml "composer_added"
matches internal/screen /"screen-composer-adding"/
```

### [ ] Task 5: Con el Composer y el packagist.org de verdad

- **Objetivo:** un cambio de Composer o de packagist.org que rompa la pestaña se ve en la corrida nocturna, y no lo descubre un usuario.
- **Entrega:** `internal/app/e2e_real_global_test.go`, con la etiqueta `e2e` y solo en Windows, en una carpeta temporal con la versión más nueva de PHP y Composer instalados por phpv. Con `nikic/php-parser`, que trae el comando `php-parse`:
  - `composer global require nikic/php-parser:^4.0`, por el lanzador, y después `GlobalStates`: `Behind` verdadero, `Allowed` falso y `Latest` 5 o mayor.
  - `UpdateGlobal` llega a esa versión, y `GlobalInstalled` da el comando `php-parse`.
  - `GlobalFloor` da un mínimo que el PHP instalado cumple.
  - `AddGlobal` con un nombre que packagist.org no tiene falla con un motivo que lo nombra, y no cambia `composer.json`.
  - `RemoveGlobal` lo deja sin paquetes.
  - `SearchPackages` con `nikic/php-parser` lo encuentra, con sus descargas.
- **Pruebas:** la propia entrega. El ejecutor comprueba primero que packagist.org todavía publica una versión 4 de ese paquete que corre con la versión más nueva de PHP; si no, elige otro paquete con un comando, sin dependencias y con dos versiones mayores, y lo anota aquí.
- **No hacer:** añadir otra corrida al flujo de CI: entra en la que ya corre las pruebas `e2e`.
- **Cierre:** `go vet -tags e2e ./internal/app/...` y la prueba nueva, sola, con la red: `go test -tags e2e -run Global ./internal/app/...`.

```check
file internal/app/e2e_real_global_test.go
matches internal/app/e2e_real_global_test.go /nikic\/php-parser/
matches internal/app/e2e_real_global_test.go /GlobalStates/
matches internal/app/e2e_real_global_test.go /SearchPackages/
```

## Debts
