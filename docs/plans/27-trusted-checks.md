# Parte 27: Controles que dicen la verdad

**Objetivo:** que un control en verde signifique que phpv funciona. Hoy la prueba real contra downloads.php.net lleva en rojo en `main` desde `2f8998f`, dos de los once objetivos de fuzz nunca corren en CI, la puerta de cobertura no mira `internal/project` y un release puede salir con la prueba real en rojo.

**Qué queda fuera:** cualquier cambio de lo que phpv imprime, lee o escribe. Eso empieza en la parte 29.

**Arquitectura:**

- Ningún paquete nuevo y ningún borde de importación nuevo.
- CI deja de guardar listas a mano: descubre los objetivos de fuzz y los paquetes con puerta de cobertura a partir del código.
- Lo que CI decide con más de unas líneas de bash vive en un script de `.github/scripts` con su prueba en Go, como ya hace `check-tag.sh`.

**Tecnologías:** Go 1.27.5 y los módulos de `go.mod`, sin módulos nuevos; bash y awk, que ya traen los runners.

**Especificación:**

- [core-and-config.md](../specs/core-and-config.md): [Testing](../specs/core-and-config.md#testing) y [Workflows](../specs/core-and-config.md#workflows), que ya dicen lo que esta parte construye.
- Los skills `go-testing`, `go-code-style`, `go-architecture`, `plan-execution` y `git-workflow`.

**Restricciones globales:**

- Rama `build/trusted-checks`, desde `origin/main`. Un commit por tarea. Sin push: el orquestador sube y abre el pull request.
- Las pruebas en esta máquina corren con `-p 2` y `GOMAXPROCS=6`, un `go test` a la vez.
- Las acciones siguen fijadas por SHA, y ningún trabajo gana permisos.
- `go tool actionlint` corre en el cierre de cada tarea que cambia un workflow.

## Bibliotecas

| Pieza | Candidato | Decisión | Razón |
|---|---|---|---|
| Descubrir los objetivos de fuzz | `go test -list '^Fuzz'` | Se usa | Viene con Go y lista justo lo que `-fuzz` puede correr en ese sistema. |
| Leer la cobertura | el awk que ya tiene `ci.yml` | Se mueve a un script | Hace el trabajo; le faltan una prueba y la lista de paquetes. |
| Correr un script desde una prueba | `exec.LookPath("sh")` y `exec.CommandContext`, como `internal/buildinfo/tag_script_test.go` | Se sigue ese patrón | Ya resuelve la falta de `sh` y el código de salida. |
| Dependencia nueva | ninguna | Ninguna | Nada aquí pide código que phpv no tenga. |

## Piezas

| Pieza | Paquete | Archivo | Qué hace |
|---|---|---|---|
| Pruebas reales al día | `app` | `internal/app/e2e_real_test.go` | Espera lo que phpv hace hoy con una extensión que PHP trae dentro. |
| Trabajo `fuzz` | — | `.github/workflows/ci.yml` | Corre todos los objetivos que el código tiene. |
| Regla de los objetivos de fuzz | `conventions` | `fuzz_test.go` (nuevo) | Falla si un objetivo de fuzz no puede correr en Linux. |
| `parseReleases`, `parseSum` | `composer` | `releases.go` | Leen la lista de Composer y su suma sin red. |
| Puerta de cobertura | — | `.github/scripts/coverage-gate.sh` (nuevo) | Falla con menos de 85 % en un paquete que la lleva. |
| Prueba de la puerta | `conventions` | `coverage_gate_test.go` (nuevo) | Ataca el script con salidas falsas. |
| Prueba real en cada pull request y antes de publicar | — | `.github/workflows/e2e-real.yml`, `.github/workflows/release.yml` | Un pull request o un release en rojo se ve antes de llegar a los usuarios. |

## Hechos

- **La prueba real falla por una espera vieja, no por phpv.** Las ejecuciones 50535894332, 50541173560, 50609173878 y 50787806122 fallan en 7 pruebas `TestRealPHP_*` por `zip` en PHP 7.4, que esa versión trae dentro de `php.exe`. Desde `2f8998f` phpv reconoce una extensión incluida en PHP: `phpv install 7.4 --json` da `"notices": []` y la escritura da `"skipped": ["gd"]` (reproducido el 2026-12-22). Última ejecución verde: `edf227f`.
- **Los dos objetivos que CI no corre** son `FuzzRequiredPackages` (`internal/composer/global_test.go`) y `FuzzReadArchitecture` (`internal/platform/pe_architecture_test.go`). Los once compilan en Linux.
- **`internal/project` cubre 91,7 %** en la ejecución 50162488642 de `main`, así que entrar en la puerta no la pone en rojo.
- **`e2e-real.yml` tarda entre 2 y 3,5 minutos**, y sus zips quedan en caché bajo `e2e-zips-*`. Un pull request restaura la caché que guardó `main`.
- **En un workflow reutilizable, `github.workflow` es el nombre del que llama** ([documentación de GitHub Actions, «Reusing workflow configurations»](https://docs.github.com/en/actions/reference/workflows-and-actions/reusing-workflow-configurations)), así que el grupo de `concurrency` de `e2e-real.yml` no choca con `release.yml`, que no tiene ninguno.

## Tareas

### [x] Task 1: La prueba real vuelve a verde

- **Objetivo:** `go test -tags e2e -run '^TestRealPHP_' ./internal/app` pasa con lo que phpv hace hoy.
- **Entrega:** en `internal/app/e2e_real_test.go`:
  - `realBuild` pierde el campo `builtIn`, que solo servía a la espera vieja.
  - `installReal` espera `"notices": []` en todas las versiones.
  - `writingOf` espera en `skipped` solo `gd`, y solo donde el build no trae su DLL (`noGD`) y el estado pedido es `on`.
- **Pruebas:** las `TestRealPHP_*` son la prueba. Ninguna se borra ni se salta.
- **No hacer:** cambiar código que no sea de pruebas. Si una prueba sigue en rojo por otra razón, el ejecutor lo anota en `## Debts` con la salida y se detiene.
- **Cierre:** los controles de `./internal/app/...` y `go test -tags e2e -count=1 -run '^TestRealPHP_' -v -timeout 25m ./internal/app`, que descarga unos 100 MB la primera vez.

```check
absent internal/app/e2e_real_test.go "builtIn"
absent internal/app/e2e_real_test.go "missing_dll"
```

### [x] Task 2: CI corre todos los objetivos de fuzz

- **Objetivo:** un objetivo de fuzz nuevo corre en CI sin tocar ningún workflow.
- **Entrega:**
  - El trabajo `fuzz` de `.github/workflows/ci.yml` recorre los paquetes de `./internal/...`, obtiene sus objetivos con `go test -list '^Fuzz'` y corre cada uno 20 segundos con `-run '^$'`, como hoy. El recorrido queda en el paso del workflow, sin script aparte. Todos corren aunque uno falle; el trabajo falla si falló alguno o si no encontró ninguno. La lista escrita a mano desaparece, y el comentario del trabajo dice cómo los encuentra.
  - `internal/conventions/fuzz_test.go`: falla, con el archivo y el nombre, si una función `Fuzz…(f *testing.F)` vive en un archivo cuyo nombre termina en `_windows_test.go`, o que empieza con una línea `//go:build`. Ese objetivo no existiría en Linux, que es donde CI los corre. La regla entra en el comentario del paquete, en `internal/conventions/doc.go`.
- **Pruebas:** la regla, sobre carpetas temporales hechas con `writeFiles`: un objetivo en `x_test.go` pasa; el mismo en `x_windows_test.go` falla; el mismo bajo `//go:build windows` falla; una función `FuzzyMatch(t *testing.T)` no cuenta; y el repositorio pasa.
- **No hacer:** cambiar los 20 segundos, el sistema del trabajo ni ningún objetivo.
- **Cierre:** los controles de `./internal/conventions/...`, `go tool actionlint`, y el bucle del paso corrido a mano con `-fuzztime 1s`: tiene que nombrar los once objetivos de hoy.

```check
absent .github/workflows/ci.yml "phpbuild:FuzzParse"
contains .github/workflows/ci.yml "go test -list"
file internal/conventions/fuzz_test.go
matches internal/conventions/doc.go /[Ff]uzz/
```

### [x] Task 3: La lista de Composer tiene su fuzz

- **Objetivo:** ninguna respuesta de getcomposer.org, por rara que sea, hace caer a phpv.
- **Entrega:** en `internal/composer/releases.go`:
  - `parseReleases`: recibe el texto de `/versions` y devuelve las versiones válidas en su orden, o la razón por la que la lista no sirve. Las dos razones son las de hoy: que no es un objeto JSON con un arreglo `stable`, y que ese arreglo no trae ninguna versión con su ruta.
  - `parseSum`: recibe el texto de un `.sha256sum` y devuelve su primera suma en minúsculas, o que no hay.
  - `releases` y `checksum` descargan y llaman a esas funciones. Sus errores `*downloadError` y `*releasesError`, con su URL y su razón, no cambian.
- **Pruebas**, en `internal/composer/releases_test.go`:
  - `FuzzParseReleases`: para cualquier entrada, sin pánico; cada versión devuelta no tiene sufijo y su ruta empieza con `/`; una entrada aceptada devuelve al menos una versión. Sus semillas son las listas de las pruebas `TestLatest_*`.
  - `FuzzParseSum`: para cualquier entrada, sin pánico; lo devuelto son 64 dígitos hexadecimales en minúsculas. Sus semillas son los textos de las pruebas `TestChecksum_*`.
  - Las pruebas `TestLatest_*` y `TestChecksum_*` pasan sin cambiar sus esperas.
- **No hacer:** cambiar qué versión elige `latest`, ni la descarga.
- **Cierre:** los controles de `./internal/composer/...` y cada objetivo nuevo con `-fuzztime 20s`.

```check
matches internal/composer/releases.go /^func parseReleases\(/
matches internal/composer/releases.go /^func parseSum\(/
matches internal/composer/releases_test.go /^func FuzzParseReleases\(/
matches internal/composer/releases_test.go /^func FuzzParseSum\(/
```

### [x] Task 4: La puerta de cobertura mira cada función

- **Objetivo:** un paquete de función nuevo entra en la puerta el día que tiene un comando, y un paquete que desaparece de la salida no pasa en silencio.
- **Entrega:**
  - `.github/scripts/coverage-gate.sh <archivo>`, en `sh` de POSIX, recibe la salida de `go test -cover ./...` y corre desde la raíz del repositorio. Los paquetes con puerta son `composer`, `phpbuild` y `platform`, más cada `internal/<paquete>` con algún archivo `commands*.go` que no sea de pruebas. Hoy eso suma `doctor`, `phpini`, `project`, `selfupdate`, `setup` y `versions`.
  - Imprime una línea por paquete con su cobertura. Sale con 1, y con una línea `::error::` que nombra el paquete, cuando un paquete con puerta cubre menos de 85 %, y cuando un paquete con puerta no trae cobertura en el archivo. Sin argumento o con un archivo que no existe sale con 2.
  - El paso «Coverage gate» de `.github/workflows/ci.yml` llama al script, y su comentario deja de decir que un paquete ausente se salta.
- **Pruebas**, en `internal/conventions/coverage_gate_test.go`, con el patrón de `runTagScript`: todos por encima de 85 pasa; `project` con 84.9 % falla y lo nombra; 85.0 % pasa; un paquete con puerta sin línea de cobertura falla y lo nombra; un paquete sin puerta con 10 % pasa; `[no test files]` de un paquete sin puerta pasa; el archivo ausente sale con 2.
- **No hacer:** cambiar el umbral, ni medir en otro sistema que Windows.
- **Cierre:** los controles de `./internal/conventions/...` y `go tool actionlint`.

```check
file .github/scripts/coverage-gate.sh
file internal/conventions/coverage_gate_test.go
contains .github/workflows/ci.yml "coverage-gate.sh"
absent .github/workflows/ci.yml "not there yet"
```

### [x] Task 5: La prueba real corre antes de fusionar y antes de publicar

- **Objetivo:** un cambio que rompe PHP de verdad se ve en su pull request, y ningún release sale sin la prueba real en verde.
- **Entrega:**
  - `.github/workflows/e2e-real.yml` corre con `pull_request` cuando cambian las mismas rutas que hoy (`**.go`, `go.mod`, `go.sum` y el propio archivo), cada noche, a mano y con `workflow_call`. Deja de correr con `push` a `main`: la rama tiene que estar al día con `main` antes de fusionar, así que el pull request ya probó ese árbol. Su comentario de cabecera dice esto en lugar de «never in ci.yml».
  - `.github/workflows/release.yml` gana un trabajo `e2e` con `uses: ./.github/workflows/e2e-real.yml`, y el trabajo `release` lleva `needs: e2e`. Su comentario dice que un fallo de downloads.php.net detiene la publicación hasta que se repite el trabajo.
  - La prueba real no entra en el trabajo `ci` ni en el ruleset: con filtro de rutas, un control obligatorio dejaría esperando para siempre a un pull request que solo cambia documentación.
- **Pruebas:** `go tool actionlint`. El primer pull request de la parte muestra el control `e2e (windows, real PHP)`; el orquestador lo comprueba en la revisión.
- **No hacer:** cambiar qué pruebas corre, su caché, su límite de tiempo o los permisos del trabajo `release`.
- **Cierre:** `go tool actionlint`.

```check
contains .github/workflows/e2e-real.yml "workflow_call"
contains .github/workflows/e2e-real.yml "pull_request:"
absent .github/workflows/e2e-real.yml "branches: [main]"
contains .github/workflows/release.yml "needs: e2e"
```

## Debts

- La regla de `conventions` solo mira `_windows_test.go` y `//go:build`: un objetivo de fuzz en un `_darwin_test.go` o un `_arm64_test.go` tampoco correría en CI, y pasa la regla.
- El trabajo `fuzz` recorre `./internal/...` y la regla todo el repositorio: un objetivo de fuzz en `cmd` pasa la regla y no corre en CI.
