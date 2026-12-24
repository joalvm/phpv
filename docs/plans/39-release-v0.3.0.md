# Parte 39: Publicar v0.3.0

**Objetivo:** que v0.3.0 salga con las partes 27 a 38, probada como la va a recibir un usuario. Hoy ningún control compara los README con phpv, y varias de sus promesas no se cumplían en v0.2.0; nadie instala un release después de publicarlo; y ningún control dice si el antivirus de Windows va a detener `phpv.exe`.

**Qué queda fuera:** la firma Authenticode ([Q4](../specs/core-and-config.md#open-questions)), el bucket Extras de Scoop, el sitio web, y publicar para Linux y macOS (subproyecto 4).

**Arquitectura:**

- phpv no cambia para el usuario. Esta parte agrega pruebas, trabajos de CI y archivos del repositorio.
- La prueba de los README vive en `internal/app`, que es donde se arma el árbol de órdenes.
- Las imágenes de los README las hacen las pruebas de las dos ventanas, con el emulador de terminal de `consoletest`: nunca enseñan algo que phpv no imprime.
- Verificar un release publicado es un workflow propio, que `release.yml` llama al terminar y que también se corre a mano.
- Ningún paquete nuevo y ningún borde de importación nuevo.

**Tecnologías:** Go 1.27.5 y los módulos de `go.mod`, sin módulos nuevos. GoReleaser v2.20.6, el que ya usa la CI.

**Especificación:**

- [D10](../specs/core-and-config.md#d10-scoop-and-an-install-script-first-winget-next), [D12](../specs/core-and-config.md#d12-always-the-latest-go-and-dependencies), [Distribution](../specs/core-and-config.md#distribution), [Workflows](../specs/core-and-config.md#workflows) y [Acceptance tests](../specs/core-and-config.md#acceptance-tests), que mandan sobre lo que difiera.
- Las pantallas `screen-versions` y `sync` de `docs/specs/screens`.
- Los skills `go-architecture`, `go-code-style`, `go-testing`, `plan-execution` y `git-workflow`.

**Restricciones globales:**

- Rama `build/release-v0.3.0`: la crea el orquestador desde `origin/main`, con la parte 38 ya fusionada y los README al día en su primer commit. Un commit por tarea. Sin push: el orquestador sube y abre el pull request.
- Cada acción de un workflow va fijada por el SHA de su última versión estable, leída ese día, con la versión en un comentario, como en los workflows de hoy.
- Ningún workflow nuevo usa un secreto, salvo la tarea 5. `permissions` es `contents: read`.
- El executor no crea etiquetas, no publica releases y no corre un workflow a mano.
- Las pruebas en esta máquina corren con `-p 2` y `GOMAXPROCS=6`, un `go test` a la vez, en carpetas de phpv temporales.

## Bibliotecas

| Pieza | Candidato | Decisión | Razón |
|---|---|---|---|
| Imágenes de los README | SVG hecho por las pruebas | Se usa | Sale de lo que phpv imprime, en los dos idiomas; pesa pocos kilobytes, y una prueba falla cuando queda viejo. |
| Imágenes de los README | una grabación en GIF o en video | No | Pesa megabytes, se rehace a mano en cada cambio y nada avisa cuando ya no es verdad. |
| Leer las órdenes de un README | código propio en la prueba | Se usa | Son las líneas que empiezan con `phpv `. Un lector de Markdown es una dependencia para dos archivos. |
| Revisar el binario | `MpCmdRun.exe`, de Microsoft Defender | Se usa | Es el antivirus que tiene casi todo usuario de phpv, y no sube el archivo a nadie. |
| Revisar el binario | un servicio que lo analiza en la red | No | Pide una cuenta y una clave en la CI, y publica el archivo antes que el release. |
| Instalar el release | `install.ps1` y Scoop, los de verdad | Se usan | Son lo que corre el usuario. |
| Enviar a WinGet | el bloque `winget` de GoReleaser v2.20.6 | Se usa | Ya está en la CI, y arma el manifiesto con los mismos archivos del release. |
| Enviar a WinGet | `wingetcreate`, de Microsoft | No | Otro programa que bajar y fijar, con el mismo token. |

## Piezas

| Pieza | Paquete | Archivo | Qué hace |
|---|---|---|---|
| La prueba de los README | `app` | `readme_test.go` (nuevo) | Cada orden que un README nombra existe, y ninguna falta. |
| `Picture` | `console/consoletest` | `picture.go` (nuevo) | Compara una imagen con lo que phpv imprime, o la escribe. |
| Las imágenes | — | `docs/assets/screen.en.svg`, `screen.es.svg`, `sync.en.svg`, `sync.es.svg` (nuevos) | La pantalla completa y la ventana de `phpv sync`, en cada idioma. |
| `release-windows` | — | `.github/workflows/ci.yml` | Corre y revisa en Windows el binario que se publicaría. |
| La verificación | — | `.github/workflows/release-verify.yml` (nuevo) | Instala un release publicado en un Windows limpio. |
| WinGet | — | `.goreleaser.yaml`, `.github/workflows/release.yml` | Envía cada release a `microsoft/winget-pkgs`. |

## Hechos

Comprobados el 2026-12-22, salvo donde se dice otra fecha:

- `MpCmdRun.exe -Scan -ScanType 3 -File <ruta> -DisableRemediation` revisa un archivo sin permisos de administrador y sin tocarlo. Sobre un `phpv.exe` compilado de `main` dijo «found no threats», con salida 0 y firmas de ese día. En la misma máquina, Defender había puesto en cuarentena, el 2026-12-19, el `go.exe` de Go 1.27.5 y ejecutables de prueba: son falsos positivos, y a un binario de Go sin firma le pueden tocar.
- `install.ps1` de cualquier release instala el último, porque lee `releases/latest/download`. Para instalar uno viejo hay que tomar su zip.
- La CI ya arma el release como snapshot en cada pull request (`release-check`), sin firmar ni publicar.
- Las imágenes de `windows-latest` traen su propio PHP en el `PATH` del sistema, que gana al del usuario: la prueba real `TestRealPHP_ComposerRunsWithTheActivePHPEvenWithAnotherPHPFirstInThePath` cubre ese caso con otro PHP.
- El pull request [microsoft/winget-pkgs#505711](https://github.com/microsoft/winget-pkgs/pull/505711) está abierto, con `Azure-Pipeline-Passed` y `Validation-Completed`. Su manifiesto tiene `PackageIdentifier: joalvm.phpv`, `Publisher: joalvm`, `InstallerType: zip`, `NestedInstallerType: portable`, `RelativeFilePath: phpv.exe`, `PortableCommandAlias: phpv`, `MinimumOSVersion: 10.0.0.0`, y los zip de `x64` y `arm64`.
- El bloque `winget` de GoReleaser pide `publisher`, `short_description` y `license`; acepta `package_identifier`, `release_notes_url`, `tags` y un `repository` con `token` y `pull_request.base`. Un error al abrir el pull request sale en su registro y no detiene el release (<https://goreleaser.com/customization/winget/>). La página no dice qué pasa cuando falla el envío a la copia.
- El mismo sitio marca `release.header` desde un archivo como función de pago (<https://goreleaser.com/customization/release/>): las notas las pone el orquestador después de publicar.

## Tareas

### [ ] Task 1: Los README solo nombran lo que existe

- **Objetivo:** una orden o una opción que cambia de nombre detiene la CI hasta que los dos README lo dicen.
- **Entrega:** `internal/app/readme_test.go`, sobre `README.md` y `README.es.md`:
  - Toma cada línea de un bloque de código y cada texto entre acentos graves que empieza con `phpv` y un espacio, con `$ ` delante o sin él. La orden termina en dos espacios seguidos, en ` | `, en ` #` o al final. Un texto entre `<` y `>` vale como un argumento.
  - Cada una existe en el árbol de órdenes de phpv: la orden no está escondida, sus opciones son suyas y la cantidad de argumentos es una que acepta. No corre ninguna.
  - Las secciones `## Roadmap` y `## Lo que viene` no se miran: nombran órdenes que todavía no existen.
  - Toda orden que la ayuda de phpv enseña, salvo `help`, está en los dos README al menos una vez.
  - Los dos README nombran las mismas órdenes en el mismo orden, y tienen los mismos niveles de título en el mismo orden.
  - Un fallo dice el archivo, la línea, la orden y qué tiene de malo.
- **Pruebas:** la regla sobre textos de prueba: una orden que no existe, una opción que no existe, un argumento de más, una orden escondida, `phpv completion powershell | Out-String | Invoke-Expression`, una línea con su explicación a la derecha, `phpv update <versión>`, un bloque de la sección de lo que viene, y dos README con una orden de diferencia.
- **No hacer:** cambiar un README. Lo que no cuadre va a `## Debts`, y el orquestador lo corrige en la misma rama.
- **Cierre:** los controles de `./internal/app/...`.

```check
file internal/app/readme_test.go
matches internal/app/readme_test.go /README\.es\.md/
matches internal/app/readme_test.go /Lo que viene/
```

### [ ] Task 2: Las imágenes de los README

- **Objetivo:** quien llega al repositorio ve la pantalla completa y la ventana de `phpv sync` como son, en su idioma.
- **Entrega:**
  - `consoletest.Picture(tb testing.TB, name, output string)` compara `docs/assets/<name>.svg` con el dibujo de lo que `output` deja en la terminal. Con `-update` lo reescribe, como `Golden`.
  - El dibujo es una ventana de terminal de fondo oscuro. Cada carácter cae en su columna con cualquier letra de ancho fijo, también las líneas de los recuadros y las marcas. Cada tono de phpv tiene su color, con un contraste de al menos 4,5 a 1 sobre el fondo. No lleva scripts ni nada de fuera, y su `<title>` dice qué enseña. Los bytes son los mismos en Windows, Linux y macOS.
  - Las pruebas de `internal/screen` y de `internal/screen/syncwindow` hacen las cuatro imágenes, con los datos de `screen-versions` y de `sync`, en inglés y en español.
- **Pruebas:** cada tono y cada etiqueta; `&`, `<`, `>` y comillas; acentos, `●`, `■`, `□`, `│` y `›`; una salida vacía y una de 200 columnas; el resultado se lee con `encoding/xml`; dos corridas dan los mismos bytes; una imagen cambiada a mano, que falla.
- **No hacer:** poner las imágenes en los README, que es del orquestador; dibujar las demás pantallas.
- **Cierre:** los controles de `./internal/console/...` y `./internal/screen/...`.

```check
file internal/console/consoletest/picture.go
tested internal/console/consoletest/picture.go
file docs/assets/screen.en.svg
file docs/assets/screen.es.svg
file docs/assets/sync.en.svg
file docs/assets/sync.es.svg
```

### [x] Task 3: El binario del release corre y pasa el antivirus

- **Objetivo:** un pull request que deja un `phpv.exe` que no arranca, o que Defender detiene, sale rojo antes de que exista una etiqueta.
- **Primero, dos preguntas que contesta el executor,** con una corrida de la CI que pide al orquestador, y anota en `## Debts` con el enlace a esa corrida:
  - ¿Revisa `MpCmdRun.exe` un archivo en `windows-latest` y en `windows-11-arm`, después de `-SignatureUpdate`? Donde no, el trabajo no lo revisa y su comentario lo dice; la revisión de «Publicar» sigue cubriendo los dos binarios.
  - ¿Están los dos corredores disponibles para el repositorio? Sin `windows-11-arm`, solo se corre el de `amd64`, y el comentario del trabajo dice por qué.
- **Entrega:** en `ci.yml`, `release-check` guarda los dos zip como artefacto por un día. El trabajo nuevo `release-windows`, en `windows-latest` y `windows-11-arm`, toma el de su arquitectura y:
  - corre `phpv --version`, que dice la versión del snapshot, `phpv --help` en los dos idiomas y `phpv list --json` en una carpeta de phpv vacía;
  - revisa los dos `phpv.exe` con Defender, sin que Defender los cambie. Una amenaza hace fallar el trabajo con su nombre.
  - El trabajo `ci`, que exige el ruleset de `main`, lo espera.
- **Pruebas:** la corrida de la CI de este pull request; un paso de prueba, que no se guarda, con un `phpv.exe` cortado a la mitad, que hace fallar el trabajo.
- **No hacer:** excluir una carpeta o un archivo de Defender; subir el binario a un servicio.
- **Cierre:** `go tool actionlint`, y la corrida en verde.

```check
contains .github/workflows/ci.yml "release-windows:"
contains .github/workflows/ci.yml "windows-11-arm"
matches .github/workflows/ci.yml /needs: .*release-windows/
```

### [x] Task 4: Un release publicado se instala en un Windows limpio

- **Objetivo:** minutos después de publicar se sabe si un usuario puede instalar phpv, actualizarlo y usar PHP.
- **Entrega:** `.github/workflows/release-verify.yml`, en `windows-latest`. Lo llama `release.yml` cuando el release ya está publicado; se corre a mano con una etiqueta, o con la del último release; y corre en un pull request que lo cambia, contra el último release. Tres trabajos, y ninguno detiene a otro:
  - **`script`,** en Windows PowerShell 5.1 y en PowerShell 7: instala con la línea de los README. Después, en un proceso nuevo con el `PATH` que quedó en el registro, `phpv --version` dice la etiqueta, `phpv install 8.5 --yes` termina bien, `current\php.exe -v` es 8.5, y `composer --version` corre con ese PHP.
  - **`scoop`:** instala Scoop, y phpv desde el `phpv.json` del release. `phpv --version` dice la etiqueta, y `phpv self-update` nombra `scoop update phpv` y sale con 0.
  - **`update`:** pone el `phpv.exe` del release anterior en `bin` de la carpeta de phpv, y con él corre `phpv setup`, `phpv install 8.5 --yes`, `phpv ini set memory_limit 1G` y `phpv ext enable gd`. Después de `phpv self-update`, `phpv --version` dice la etiqueta, 8.5 sigue activa, su PHP da `1G` y carga `gd`, y `composer --version` corre. Un segundo `phpv setup` sale con 0. Solo corre contra el último release.
  - Cada paso que falla dice qué esperaba y qué obtuvo. Con una etiqueta que no es el último release, `script` instala su zip en vez de usar la línea de los README.
- **Pruebas:** la corrida de este pull request contra v0.2.0, entera en verde; la misma con una etiqueta que no existe, que falla en el primer paso y la nombra.
- **No hacer:** borrar o retirar un release que no pasa; probar otra versión de Windows.
- **Cierre:** `go tool actionlint`, y la corrida en verde.

```check
file .github/workflows/release-verify.yml
contains .github/workflows/release-verify.yml "workflow_dispatch:"
contains .github/workflows/release-verify.yml "workflow_call:"
contains .github/workflows/release.yml "release-verify.yml"
```

### [ ] Task 5: Cada release llega a WinGet

- **Condición:** `microsoft/winget-pkgs#505711` está fusionado, y el dueño guardó el secreto `WINGET_TOKEN`: un token clásico suyo con el permiso `public_repo` y ningún otro. Si falta alguna de las dos cosas cuando empieza la parte, el orquestador saca esta tarea del plan y la deja en «Sin plan» del índice.
- **Objetivo:** quien instaló phpv con WinGet recibe v0.3.0 y las siguientes sin que nadie escriba un manifiesto.
- **Entrega:**
  - El bloque `winget` de `.goreleaser.yaml`, con los valores del manifiesto aceptado, una rama por versión en `joalvm/winget-pkgs` y el pull request hacia `master` de `microsoft/winget-pkgs`.
  - `release.yml` entrega el secreto solo al paso de GoReleaser. El paso que atestigua los archivos corre también cuando WinGet falla después de publicar.
  - `release-check` comprueba el manifiesto del snapshot, sin el secreto: el mismo identificador, el mismo editor, el alias `phpv`, las dos arquitecturas y los SHA-256 de `checksums.txt`.
- **Pruebas:** el snapshot de la CI, que arma el manifiesto; el mismo con un SHA-256 cambiado a mano en `dist`, que hace fallar el control; `goreleaser check`.
- **No hacer:** enviar una versión de prueba a `microsoft/winget-pkgs`; dar el secreto a otro paso o a un pull request.
- **Cierre:** `go tool actionlint`, y la corrida en verde.

```check
matches .goreleaser.yaml /^winget:/
contains .goreleaser.yaml "joalvm.phpv"
contains .github/workflows/release.yml "WINGET_TOKEN"
contains .github/workflows/ci.yml "dist/winget"
```

## Publicar

Lo hacen el orquestador y el dueño, en este orden, con las tareas cerradas y fusionadas. Un paso que falla detiene los siguientes.

1. **Al día.** Go y cada módulo, en su última versión estable ([D12](../specs/core-and-config.md#d12-always-the-latest-go-and-dependencies)), y ningún pull request de Dependabot pendiente.
2. **En verde.** CI, CodeQL y `e2e-real` sobre el commit que se va a publicar, con `e2e-real` corrido a mano ese día.
3. **En terminales de verdad,** el dueño, en Windows Terminal y en la consola de Windows, en claro y en oscuro:
   - las cinco pestañas y la ventana de `phpv sync`, con flechas, con la rueda y con una búsqueda;
   - cambiar el tamaño de la ventana de 160 a 50 columnas, y a 12 renglones, con cada una abierta;
   - seleccionar texto con Mayús, pegar un valor en un ajuste, y salir a la mitad de una descarga;
   - al salir, la terminal conserva su texto, su cursor y su mouse.
4. **El antivirus.** Los dos `phpv.exe` del snapshot, con `MpCmdRun.exe -Scan -ScanType 3 -File <ruta> -DisableRemediation` y las firmas del día. Una detección no se publica: el dueño la reporta a Microsoft como falso positivo, y se espera la respuesta.
5. **Aceptación.** Cada línea de [Acceptance tests](../specs/core-and-config.md#acceptance-tests) queda marcada con lo que la prueba: el nombre de una prueba real, un trabajo de la CI o quién la miró.
6. **Las notas.** En inglés, como las anteriores, y aprobadas antes en español. Empiezan con lo que cambia para quien ya usa phpv, que es la tabla de abajo.
7. **La etiqueta** `v0.3.0` la crea y la sube el dueño.
8. **`release-verify`** en verde. Si sale rojo, el release no se reescribe: se corrige y sale v0.3.1.
9. **El orquestador** pone las notas en el release, con el sí del dueño.
10. **WinGet,** cuando `microsoft/winget-pkgs` acepta v0.3.0: `winget upgrade --id joalvm.phpv` en la máquina del dueño, y la línea en los README si la tarea 5 entró.

| En v0.2.0 | En v0.3.0 |
|---|---|
| `phpv config` | `phpv`, con cinco pestañas |
| `phpv ext sync`, que escribía en los ajustes de todas las versiones | `phpv sync`, que escribe en los del PHP activo y también ofrece cambiar de PHP |
| `phpv ext sync --dry-run`, que salía con 0 | `phpv sync --check`, que sale con 1 cuando falta algo |
| `phpv ext sync --php 8.4` | `phpv use 8.4` y `phpv sync` |
| `phpv composer install` | `phpv install composer` |
| `phpv composer update` | `phpv update` |
| `phpv install`, al agregar Composer, no ponía la orden `composer`: hacía falta otro `phpv setup` | `composer` queda listo al terminar |
| `phpv ini list --changed` | `phpv ini list`, que marca lo que fijaste |
| `phpv ini list --json` y `phpv ext list --json` con `global`, `layers` y `effective` | `values` o `states` por versión, y `set_by` |
| `phpv doctor` revisaba las extensiones del proyecto de la carpeta | `phpv sync --check` |
| Con `--json`, la ayuda y `phpv completion powershell` imprimían texto y salían con 0 | Un documento de error, con salida 2 |
| El Composer de phpv guardaba en `%APPDATA%\Composer` los paquetes globales y las credenciales | Los guarda en `%PHPV_HOME%\composer`, y no lee los de antes: se agregan otra vez |
| Los comandos de los paquetes globales no estaban en el `PATH` | `phpv setup`, una vez después de actualizar, los pone |
| Una carpeta de `versions` sin `php.exe` contaba como instalada | Está dañada, y `phpv install` la repara |

La izquierda sale del código de la etiqueta `v0.2.0`, leído el 2026-12-22. `phpv sync`, con sus `--dry-run` y `--php`, y `phpv list --remote --all` nunca se publicaron, así que las notas no los nombran. El orquestador compara la tabla con `git log v0.2.0..` antes de escribir las notas.

## Debts

Ninguna. Las dos preguntas de la tarea 3, contestadas el 2026-12-24:

- **`MpCmdRun.exe` revisa un archivo en los dos corredores.** `-SignatureUpdate` falla con `0x80070652` mientras Windows instala otra cosa, como le pasó a `windows-11-arm` [al arrancar](https://github.com/joalvm/phpv/actions/runs/51669170898/job/159717151348), así que el trabajo insiste cinco minutos.
- **Los dos corredores están disponibles** para el repositorio, y [corrieron su binario](https://github.com/joalvm/phpv/actions/runs/51669496641).
- **Las pruebas en rojo:** con [un `phpv.exe` cortado a la mitad](https://github.com/joalvm/phpv/actions/runs/51670024229) fallan los dos trabajos, y con [la etiqueta `v9.9.9`](https://github.com/joalvm/phpv/actions/runs/51670024210) falla el primer paso, que la nombra.
