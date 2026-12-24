# Parte 31: Quitar Composer sin perder credenciales, y promesas que se cumplen

**Objetivo:** que `phpv uninstall composer` no borre las credenciales del usuario, que ninguna orden responda texto a quien pidió `--json`, y que `phpv doctor` diga si la terminal encuentra los comandos globales de Composer y qué PHP los corre. Hoy la desinstalación borra `auth.json` sin decirlo, `phpv ext --json` imprime la ayuda y sale con 0, con otro PHP antes en el `PATH` el comando `laravel` no usa la versión activa, y quien actualiza desde v0.2.0 no tiene ese comando en el `PATH`; nadie lo dice.

**Qué queda fuera:** la pestaña Composer de la pantalla (parte 37); las promesas de los README, que cambia el orquestador al cerrar la parte.

**Arquitectura:**

- `home` aparta la carpeta de Composer por partes y nunca toca los dos archivos que se conservan.
- `composer` tiene una sola definición de «instalado», y las demás órdenes la usan.
- `app` rechaza `--json` en un solo lugar, para toda orden que no da datos.
- Ningún paquete nuevo y ningún borde de importación nuevo.

**Tecnologías:** Go 1.27.5 y los módulos de `go.mod`, sin módulos nuevos.

**Especificación:**

- [D23](../specs/core-and-config.md#d23---json-nunca-acaba-en-texto), [D24](../specs/core-and-config.md#d24-quitar-composer-conserva-las-credenciales), [D6](../specs/core-and-config.md#d6-phpv-manages-composer-and-starts-it-with-a-native-launcher) y [Global packages](../specs/core-and-config.md#global-packages). D24 manda sobre D6 donde difieran.
- Pantallas de `docs/specs/screens`: `uninstall-composer`, que no cambia, y `uninstall-composer-kept`. El orquestador deja la segunda ahí, aprobada, antes de que empiece la parte.
- Los skills `go-architecture`, `go-code-style`, `go-testing`, `terminal-design`, `plan-execution` y `git-workflow`.

**Restricciones globales:**

- Rama `fix/composer-credentials`: la crea el orquestador desde `origin/main`, con las pantallas aprobadas en su primer commit. Un commit por tarea. Sin push: el orquestador sube y abre el pull request.
- Roja conocida, por la pantalla del primer commit: la prueba que busca una pantalla sin su prueba, hasta la tarea 2. Ninguna otra puede estar roja al cerrar una tarea.
- Las pruebas en esta máquina corren con `-p 2` y `GOMAXPROCS=6`, un `go test` a la vez, en carpetas de phpv temporales. Ninguna usa una credencial real: el `auth.json` de una prueba lleva un texto inventado.

## Bibliotecas

| Pieza | Candidato | Decisión | Razón |
|---|---|---|---|
| Apartar con reintento | `(home.Home).Rename` y `setAsidePart` | Se usan | Ya reintentan lo que Windows retiene y nombran la ruta. |
| Encontrar las órdenes en una prueba | `(*cobra.Command).Commands`, de cobra v1.10.2 | Se usa | Recorre el árbol real, así que una orden nueva entra sola en la prueba. |
| Dependencia nueva | ninguna | Ninguna | Nada aquí pide código que phpv no tenga. |

## Piezas

| Pieza | Paquete | Archivo | Qué hace |
|---|---|---|---|
| `SetAsideComposer` | `home` | `aside_composer.go` | Aparta Composer sin tocar las credenciales. |
| `UninstallResult.Kept` | `composer` | `uninstall.go` | Dice qué archivos se conservaron. |
| Rechazo de `--json` | `app` | `no_json.go` (nuevo) | Responde el documento de error donde no hay datos. |
| Condición de los comandos globales | `doctor` | `path.go` | Dice si la terminal los encuentra y qué PHP los corre. |

## Hechos

- `SetAsideComposer` (`internal/home/aside_composer.go`) renombra la carpeta `composer` entera, y `phpv uninstall composer` la borra después, con `auth.json` y `config.json` dentro. El lanzador pone `COMPOSER_HOME` en esa carpeta (`launchEnviron`, `internal/composer/launcher.go`), así que ahí guarda Composer sus credenciales: [Authentication for privately hosted packages](https://getcomposer.org/doc/articles/authentication-for-private-packages.md), leído el 2026-12-22.
- `Present` (`internal/composer/composer.go`) mira `composer.phar`; `isInstalled` (`internal/composer/uninstall.go`) mira la carpeta o el lanzador. Con las credenciales conservadas, la segunda diría siempre que Composer está instalado.
- Con `phpv` compilado de `0bbe842`, el 2026-12-22: `phpv --json`, `phpv ext --json`, `phpv ini --json`, `phpv help install --json`, `phpv install --help --json` y `phpv completion powershell --json` imprimen texto y salen con 0. `phpv config --json` sale con `no_terminal` y 1. `phpv --version --json` ya da su documento.
- El comando de un paquete global es un `.bat` de `composer\vendor\bin` que llama a `php` por el `PATH`: comprobado con `laravel/pint` y Composer 2.11.4 el 2026-12-22.
- `composer\vendor\bin` entra en el `PATH` del usuario con `phpv setup` desde `0bbe842`, que no está en v0.2.0. `phpv self-update` no corre `phpv setup`, y `composer_in_path` (`internal/doctor/path.go`) solo mira el lanzador.

## Tareas

### [x] Task 1: `home` aparta Composer sin tocar las credenciales

- **Objetivo:** quitar Composer deja `auth.json` y `config.json` en su sitio, sin que se muevan ni un momento.
- **Entrega:**
  - `SetAsideComposer` aparta `bin\composer.exe` como hoy, y de la carpeta `composer` aparta cada entrada salvo los archivos `auth.json` y `config.json`, a una carpeta `.old-composer-<random>` de la carpeta de phpv. Los nombres se comparan sin distinguir mayúsculas. Sin ninguno de los dos, la carpeta `composer` también desaparece.
  - Cuando Windows rechaza un cambio de nombre, todo lo apartado vuelve a su sitio, con el lanzador, y el error es el de ese cambio, como hoy.
  - `ComposerAside.Kept() []string`: los nombres de los archivos que se conservaron, en orden alfabético, o una lista vacía.
- **Pruebas:** la carpeta con los dos archivos, con uno y con ninguno; `AUTH.JSON` en mayúsculas; una carpeta llamada `auth.json`, que se aparta; un archivo de `vendor` abierto por otro programa, que deja todo como estaba; el lanzador en uso; el contenido y la fecha de `auth.json` iguales antes y después; `Clean` después de una orden cortada a la mitad, que borra lo apartado y no toca las credenciales.
- **No hacer:** apartar la carpeta entera y devolver los dos archivos: un corte entre los dos pasos los perdería.
- **Cierre:** los controles de `./internal/home/...` y `./internal/composer/...`.

```check
matches internal/home/aside_composer.go /^func \(a ComposerAside\) Kept\(\)/
contains internal/home/aside_composer.go "auth.json"
```

### [x] Task 2: `phpv uninstall composer` dice qué conservó

- **Objetivo:** el usuario sabe que sus credenciales siguen ahí, y toda orden entiende lo mismo por «Composer instalado».
- **Entrega:**
  - `UninstallResult` gana `kept`, siempre una lista. En texto, cuando no está vacía, una línea tenue `versions.composer_kept` antes de `versions.composer_removed_detail`, como la pantalla `uninstall-composer-kept`. Sin archivos conservados, la pantalla `uninstall-composer` sigue igual.
  - Composer está instalado cuando existe `composer.phar`, para todas las órdenes: `isInstalled` desaparece. `Uninstall` quita también lo que haya quedado sin `composer.phar` (el lanzador, `vendor`, `composer.json`, `composer.lock`), y responde `composer_not_installed` cuando no hay lanzador ni nada en la carpeta fuera de los dos archivos.
  - `phpv install composer` después de quitarlo usa las credenciales conservadas, sin tocarlas.
- **Pruebas:** `consoletest.Screen` con las dos pantallas; con un solo archivo conservado; `--json` con `kept` vacío y con los dos; quitar dos veces seguidas, donde la segunda da `composer_not_installed` y no toca `auth.json`; solo el lanzador; solo `vendor`; `setup`, `doctor`, `install`, `update` y la pantalla con solo `auth.json` en la carpeta, que dicen que Composer no está instalado; quitar e instalar de nuevo, con el mismo `auth.json`.
- **No hacer:** una opción que borre las credenciales, ni leer su contenido.
- **Cierre:** los controles de `./internal/composer/...`, `./internal/versions/...`, `./internal/setup/...`, `./internal/doctor/...` y `./internal/app/...`.

```check
matches internal/composer/uninstall.go /json:"kept"/
no-match internal/composer /func \(s \*Service\) isInstalled/
contains internal/i18n/locales/es/versions.toml "composer_kept"
```

### [ ] Task 3: `--json` nunca acaba en texto

- **Objetivo:** un programa que pide `--json` recibe siempre un documento, o un error que puede leer.
- **Entrega:**
  - Con `--json`, responden `usage` con salida 2, clave `app.no_json` (nombra la orden y dice que no da datos en JSON) y `app.no_json_hint` (que quite `--json`): `phpv` a solas, con terminal o sin ella, y sin abrir la pantalla; `phpv config`; `phpv ext` y `phpv ini` a solas; `phpv help` y `phpv help <orden>`; `--help` y `-h` de cualquier orden; `phpv completion <shell>`.
  - `phpv --version --json` y `phpv completion --json` sin shell siguen como hoy.
- **Pruebas:** una prueba recorre todas las órdenes del árbol y comprueba que cada una con `--help --json` da un documento de error `usage` y nada en stderr; cada caso de la lista, con `--json` antes y después de la orden; que un grupo nuevo sin datos falla la prueba si imprime texto; `phpv --json` en una terminal no abre la pantalla.
- **No hacer:** un documento con la ayuda.
- **Cierre:** los controles de `./internal/app/...` y `./internal/i18n/...`.

```check
file internal/app/no_json.go
tested internal/app/no_json.go
contains internal/i18n/locales/es/app.toml "no_json_hint"
contains internal/i18n/locales/en/app.toml "no_json_hint"
```

### [ ] Task 4: `phpv doctor` dice si los comandos globales corren, y con qué PHP

- **Objetivo:** quien usa `laravel` o `pint` sabe, antes de sorprenderse, que otro PHP los está corriendo, o por qué la terminal no los encuentra.
- **Entrega:**
  - Cuando `php_in_path` encuentra otro PHP antes que el de phpv y `composer\vendor\bin` tiene al menos un comando (`*.bat`), lo encontrado añade una frase, `doctor.php_in_path_other_global`: que ese PHP también corre los comandos globales de Composer, con el nombre del primero en orden alfabético, sin `.bat`. El mensaje de `--json` la lleva igual.
  - Cuando `composer_in_path` está bien, `composer\vendor\bin` tiene al menos un comando y ninguna entrada del `PATH` de la terminal es esa carpeta, el control da un problema con las claves `doctor.composer_in_path_global…`, las mismas que tiene `_none`: título, encontrado, dato y los dos pasos. Dice que la terminal no encuentra los comandos globales de Composer, y nombra la carpeta y el primer comando. El paso es abrir una terminal nueva cuando el `PATH` del usuario ya la tiene, y si no, `phpv setup` y una terminal nueva. `items` lleva la carpeta.
  - Las entradas del `PATH` se comparan como lo hace hoy `userPathHolds`: sin distinguir mayúsculas ni la barra final.
  - Sin comandos globales, el texto es el de hoy, letra por letra.
- **Pruebas:** sin carpeta, con la carpeta vacía, con uno y con tres comandos, con un archivo que no es `.bat`; la versión fijada en el `PATH` (`php_in_path_pinned`), que no cambia; la carpeta en el `PATH` con otras mayúsculas y con barra final, que está bien; la carpeta solo en el `PATH` del usuario, y en ninguno; otro Composer antes que el de phpv, que sigue siendo el problema que se dice; `consoletest.Screen` con `doctor`, que no cambia.
- **No hacer:** envolver los comandos globales ni cambiar el `PATH`.
- **Cierre:** los controles de `./internal/doctor/...` y `./internal/app/...`.

```check
contains internal/i18n/locales/es/doctor.toml "php_in_path_other_global"
contains internal/i18n/locales/es/doctor.toml "composer_in_path_global"
matches internal/doctor/path.go /_other_global/
```

## Debts
