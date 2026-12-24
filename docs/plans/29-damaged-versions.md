# Parte 29: Recuperar antes de decidir, y versiones dañadas

**Objetivo:** que una actualización cortada o una carpeta de versión sin su `php.exe` no bloquee a las demás versiones, no se pierda y se repare con `phpv install <versión>`. Hoy una carpeta `versions\8.4` vacía hace que `phpv ini set` falle para todas las versiones, `phpv use 8.4` responde LISTO, y una orden decide qué versiones cambia antes de recuperar la que quedó a medias.

**Qué queda fuera:** el resultado por versión de una escritura parcial y el `php.ini` atrasado (parte 30); el dibujo nuevo de la pestaña Versiones (parte 35).

**Arquitectura:**

- `home` es la única que decide si una versión está instalada o dañada, y la única que recupera carpetas. Los demás paquetes le preguntan.
- El orden de toda orden que escribe es uno: bloqueo, limpieza, decisión, escritura.
- Ningún paquete nuevo y ningún borde de importación nuevo.

**Tecnologías:** Go 1.27.5 y los módulos de `go.mod`, sin módulos nuevos.

**Especificación:**

- [D21](../specs/core-and-config.md#d21-una-versión-está-instalada-cuando-tiene-su-phpexe), que manda sobre los pasos de [Versions on disk](../specs/core-and-config.md#versions-on-disk) donde difieran, y [Set-aside folders](../specs/core-and-config.md#set-aside-folders).
- Pantallas de `docs/specs/screens`: `list-damaged`, `doctor` y `screen-diagnosis`, las dos últimas con la fila «Versiones de PHP». El orquestador las deja ahí, aprobadas, antes de que empiece la parte.
- Los skills `go-architecture`, `go-code-style`, `go-testing`, `terminal-design`, `plan-execution` y `git-workflow`.

**Restricciones globales:**

- Rama `fix/damaged-versions`: la crea el orquestador desde `origin/main`, con las pantallas aprobadas en su primer commit. Un commit por tarea. Sin push: el orquestador sube y abre el pull request.
- Rojas conocidas, por las pantallas del primer commit: la prueba que busca una pantalla sin su prueba, y las de `doctor` y `screen-diagnosis`, hasta la tarea 5. Ninguna otra puede estar roja al cerrar una tarea.
- Las pruebas en esta máquina corren con `-p 2` y `GOMAXPROCS=6`, un `go test` a la vez.
- Toda prueba usa una carpeta de phpv temporal. Ninguna mira la instalación real.
- Una prueba que hoy arma una versión instalada con solo su carpeta le pone también un `php.exe`; no se relaja ninguna regla para que pase.

## Bibliotecas

| Pieza | Candidato | Decisión | Razón |
|---|---|---|---|
| Saber si `php.exe` es un archivo | `os.Stat` | Se usa | Sigue enlaces, que cuentan como instalados. |
| Renombrar con espera | `(home.Home).Rename` | Se usa | Ya reintenta lo que Windows retiene. |
| Conservar DLL y copias | `copyMissingFiles`, de `internal/versions/copy_missing.go` | Se usa | Es la regla que ya aplica `phpv update`. |
| Guardar el `php.ini` anterior | `keepIni`, de `internal/phpini/backup.go` | Se usa | Ya elige un nombre libre y no repite una copia igual. |
| Dependencia nueva | ninguna | Ninguna | Nada aquí pide código que phpv no tenga. |

## Piezas

| Pieza | Paquete | Archivo | Qué hace |
|---|---|---|---|
| `Damaged`, `DamagedVersion`, `DamagedError` | `home` | `damaged.go` (nuevo) | Dice qué versiones están dañadas y dónde quedó lo que tenían. |
| `Installed` | `home` | `installed.go` | Lista solo las versiones con su `php.exe`. |
| `Clean` y la recuperación | `home` | `clean.go`, `restore.go` | Devuelve lo recuperable y no borra una copia que puede ser la única. |
| Orden de una escritura | `phpini` | `apply.go` | Limpia al tomar el bloqueo, antes de elegir versiones. |
| Fila `version_damaged` | `app` | `app.go` | Da el código, el mensaje y el arreglo, compartidos por todos los paquetes. |
| Aviso `version_damaged` | `phpini` | `writing.go` | Dice qué versión tomará los ajustes al repararse. |
| `KeepIni` | `phpini` | `backup.go` | Guarda en otra carpeta el `php.ini` que el usuario tocó. |
| Reparación | `versions` | `repair.go` (nuevo) | Pone una compilación nueva en lugar de la dañada. |
| Control `versions` | `doctor` | `versions.go` (nuevo) | Nombra las versiones dañadas y cómo repararlas. |
| `CheckReadOnly` | `phpini` | `apply.go` | Detiene a quien va a reemplazar un `php.ini` de solo lectura. |

## Hechos

Reproducidos el 2026-12-22 con `phpv` compilado de `0bbe842`, en carpetas de phpv temporales con PHP 8.3 y 8.5 reales:

- Con `versions\8.4` vacía: `phpv ini set` y `phpv ini list` salen con `php_failed` para todas las versiones, `phpv ext enable gd` sale con `unexpected`, `phpv use 8.4` sale con 0, `phpv doctor` dice «unexpected», `phpv install 8.4` sale con `unexpected`, y `phpv update 8.4` la repara.
- Con PHP 8.5 solo en `versions\.prev-8.5-x`: `phpv ini set memory_limit 512M` escribe en 8.3 y sale con 0; la limpieza de esa misma orden devuelve 8.5, que se queda con el valor viejo. `phpv ini set … --php 8.5` y `phpv uninstall 8.5` responden `version_not_installed` y no la recuperan.
- Con `versions\8.5` sin `php.exe` y una `.prev-8.5-x` buena, la limpieza de cualquier orden borra la buena: `previousFolders` (`internal/home/restore.go`) da por presente toda carpeta con ese nombre.
- `phpv update 8.5` reemplaza un `php.ini` con el atributo de solo lectura y sale con 0; las demás órdenes que escriben responden `file_read_only`.
- `pendingUpdate` (`internal/versions/update.go`) trata como atrasada una versión cuyo parche no se puede leer, y por eso `phpv update` ya repara una dañada.

## Tareas

### [x] Task 1: `home` distingue una versión sana de una dañada

- **Objetivo:** cualquier paquete puede preguntar qué versiones sirven y cuáles están dañadas, y la limpieza deja de borrar la única copia buena.
- **Entrega:**
  - `Installed()` devuelve solo las versiones cuya carpeta tiene un `php.exe` que es un archivo, también a través de un enlace. Un fallo al mirarlo que no sea «no existe» cuenta como instalada. Una carpeta que es un enlace o una junction sigue sin ser una versión.
  - `Damaged() ([]DamagedVersion, error)`, en el orden de `Installed()`. `DamagedVersion` tiene `Minor` y `Path`: la carpeta de la versión que no tiene `php.exe`, o, cuando la carpeta falta, la `.prev-<minor>-*` con `php.exe` que elegiría la recuperación.
  - `DamagedError{Minor string}`, el error de quien pide una versión dañada.
  - `Clean()` devuelve una `.prev-<minor>-*` con `php.exe` cuando `versions\<minor>` falta o es una carpeta vacía, que quita antes. No borra ninguna `.prev-<minor>-*` con `php.exe` mientras `versions\<minor>` siga sin el suyo. Un cambio de nombre que Windows no permite se cuenta por `Left`, no detiene la limpieza de lo demás y no es un error de `Clean`.
- **Pruebas**, por cada caso con `versions\8.4` y `versions\8.5` sana al lado: carpeta vacía; carpeta con `ext` y sin `php.exe`; `php.exe` que es una carpeta; `php.exe` que es un enlace a un archivo; sin carpeta y con una `.prev-8.4-x` buena, que vuelve; carpeta vacía y `.prev-` buena, que vuelve; carpeta con archivos, sin `php.exe` y `.prev-` buena, que no vuelve ni se borra y donde `Damaged` da la carpeta; `.prev-` buena retenida por otro programa, que sigue dañada con `Path` en la `.prev-` mientras un `.tmp-` de otra versión sí se borra; `.prev-` sin `php.exe`, que se borra; dos `.prev-` buenas, donde vuelve la de parche más alto y se borra la otra.
- **No hacer:** cambiar qué responde cada orden: eso es de las tareas 3 a 5.
- **Cierre:** los controles de `./internal/home/...`, `./internal/versions/...`, `./internal/phpini/...`, `./internal/project/...`, `./internal/doctor/...`, `./internal/setup/...`, `./internal/screen/...` y `./internal/app/...`, porque sus pruebas arman versiones.

```check
file internal/home/damaged.go
tested internal/home/damaged.go
matches internal/home/damaged.go /^type DamagedError struct/
matches internal/home/damaged.go /^func \(h Home\) Damaged\(\)/
```

### [x] Task 2: Limpiar antes de elegir versiones

- **Objetivo:** `phpv ini set memory_limit 512M` después de una actualización cortada escribe también en la versión recuperada, y `phpv uninstall` de esa versión funciona.
- **Entrega:**
  - `withLock`, en `internal/phpini/apply.go`, limpia apenas tiene el bloqueo y antes de llamar al trabajo. Las llamadas a `Clean` de `apply_changes.go`, `import.go` y `migrate.go` desaparecen.
  - `uninstall`, en `internal/versions/remove.go`, limpia antes de `CheckRemovable`. `CheckRemovable` acepta una versión dañada y responde `version_not_installed` solo cuando no está ni instalada ni dañada. Quitar una dañada sin carpeta retira su `.prev-<minor>-*`; cuando otro programa la retiene, la orden responde `version_in_use`.
  - Las órdenes que simulan (`phpv sync --dry-run`) y las que leen siguen sin limpiar.
- **Pruebas:** con 8.3 sana y 8.5 solo en `.prev-8.5-x`: `ini set`, `ini unset`, `ext enable`, `ext disable`, `ini import`, `ini edit` y `sync` alcanzan a 8.5; `--php 8.5` la encuentra; `uninstall 8.5` la quita; `sync --dry-run` no mueve nada. Con 8.5 retenida, `ini set` escribe en 8.3 y sale con 0. `uninstall 8.4` de una carpeta vacía la quita.
- **No hacer:** tocar el orden de `install`, `update` y `use`, que ya limpian primero.
- **Cierre:** los controles de `./internal/phpini/...`, `./internal/versions/...`, `./internal/project/...` y `./internal/app/...`.

```check
absent internal/phpini/apply_changes.go ".Clean()"
absent internal/phpini/import.go ".Clean()"
absent internal/phpini/migrate.go ".Clean()"
contains internal/phpini/apply.go ".Clean()"
```

### [x] Task 3: Quien pide una versión dañada lo sabe

- **Objetivo:** ninguna orden responde LISTO, «no hay versión activa» ni «unexpected» por una versión sin `php.exe`, y ninguna versión sana paga por ella.
- **Entrega:**
  - Una fila compartida en `errorTable` (`internal/app/app.go`) para `*home.DamagedError`: código `version_damaged`, salida 1, claves `app.version_damaged` (que a esa versión le falta `php.exe`) y `app.version_damaged_hint` (que se repara con `phpv install <minor>`).
  - Responden con ese error, sin escribir nada: `phpv use <minor>`; `phpv current`; `--php <minor>` de `phpv ext` y `phpv ini`; `phpv ini get` y `phpv sync` cuando la versión activa es la dañada; y el lanzador de Composer (`Launch`, `internal/composer/launcher.go`) cuando `current` apunta a una versión dañada. Sin junction, el lanzador sigue con `no_active_version`.
  - La constante `NoticeVersionDamaged = "version_damaged"` en `internal/phpini/writing.go`. Un `Writing` que cambia los ajustes de todas las versiones (`phpv ext enable|disable`, `phpv ini set|unset|edit` sin `--php`) y el resultado de `phpv sync` llevan un `Notice` con ese `code`, `name` vacío y su `version`, por cada versión dañada, haya cambiado algo o no.
  - En texto, cada aviso es un bloque AVISO con `phpini.notice_version_damaged` (que a esa versión le falta `php.exe` y toma los ajustes al repararse) y su siguiente paso `phpini.notice_version_damaged_next`.
- **Pruebas:** con 8.4 vacía y 8.5 activa, cada orden de la lista con `--php 8.4` o `8.4` da `version_damaged` en texto y en `--json`, con salida 1; `ini set`, `ext enable gd`, `ini list` y `ext list` sin `--php` salen con 0 y cambian 8.5; `ini set … --json` trae el aviso en `notices` y también cuando el valor ya estaba. Con 8.4 activa y dañada: `current`, `ini get`, `sync` y `composer --version` a través del lanzador. Con todas dañadas, las órdenes responden lo que hoy responden sin versiones.
- **No hacer:** avisar en las órdenes que solo leen: lo dicen `phpv list` y `phpv doctor` (tarea 5).
- **Cierre:** los controles de los paquetes cambiados y de `./internal/i18n/...`.

```check
contains internal/app/app.go "version_damaged"
matches internal/phpini/writing.go /NoticeVersionDamaged/
contains internal/i18n/locales/es/app.toml "version_damaged_hint"
contains internal/i18n/locales/es/phpini.toml "notice_version_damaged_next"
```

### [x] Task 4: `phpv install` y `phpv update` reparan

- **Objetivo:** `phpv install 8.4` deja PHP 8.4 funcionando sobre una carpeta dañada, con lo que el usuario tenía.
- **Entrega:**
  - `internal/versions/repair.go`: con la compilación ya descargada y comprobada como en una instalación, copia de `DamagedVersion.Path` las DLL de `ext` que la nueva no trae y las copias `php.ini.phpv-bak*`, guarda el `php.ini` que el usuario tocó, genera el nuevo, aparta la carpeta dañada, pone la nueva y borra la apartada. Si poner la nueva falla, la dañada vuelve a su sitio.
  - `KeepIni(from, to string) (string, error)`, un método de `*phpini.Service`: cuando el `php.ini` de la carpeta `from` se editó a mano, no lo generó phpv o es de solo lectura, lo guarda en `to` como `php.ini.phpv-bak` con la regla de nombres de `keepIni` y devuelve el nombre de la copia; en otro caso devuelve `""`.
  - `installResult` y `versionUpdate` ganan `repaired` (booleano) y `backup` (ruta final de la copia, o `null`). Una reparación por `install` lleva `already_installed: false`; por `update`, `from: ""` y `status: "updated"`.
  - En texto, `install` imprime lo mismo que una instalación, y `update` la fila de esa versión con el parche nuevo y el estado INSTALADA. Con copia, un `Detail` con `versions.repaired_backup` dice su ruta. Una reparación no pregunta si usar esa versión desde ahora; sin versión activa, pasa a serlo; si `current` ya la apunta, sigue activa.
  - `phpv update` sin versión incluye las dañadas. Sin compilación publicada, `install` responde `build_not_found` y `update` la cuenta como `failed` con ese mismo código. Con la carpeta retenida por otro programa, `install` responde `version_in_use` y `update` la cuenta como `kept` con esa razón. En todos esos casos la carpeta dañada queda como estaba.
- **Pruebas:** reparar una carpeta vacía, una con una DLL agregada y dos copias, una con `php.ini` editado, una con `php.ini` de solo lectura, una con `php.ini` generado por phpv (sin copia) y una sin carpeta con la `.prev-` retenida; cortar el cambio de nombre final deja la dañada en su sitio; `config\8.4.toml` se respeta; el runtime de VC++ que falta detiene antes de tocar la carpeta; `install 8.4` de una versión sana sigue respondiendo que ya estaba; `--json` de `install` y de `update`.
- **No hacer:** una orden `phpv repair`, ni una pregunta antes de reparar: nada del usuario se pierde.
- **Cierre:** los controles de `./internal/versions/...`, `./internal/phpini/...` y `./internal/app/...`.

```check
file internal/versions/repair.go
tested internal/versions/repair.go
matches internal/phpini/backup.go /^func \(s \*Service\) KeepIni\(/
matches internal/versions/install.go /json:"repaired"/
matches internal/versions/update.go /json:"repaired"/
contains internal/i18n/locales/es/versions.toml "repaired_backup"
```

### [x] Task 5: `phpv list`, la pantalla y `phpv doctor` la muestran

- **Objetivo:** quien mira sus versiones ve cuál está dañada y qué orden la repara.
- **Entrega:**
  - `phpv list` imprime la pantalla `list-damaged`: la fila de la versión dañada con `versions.list_damaged` y el estado PROBLEMA, y una línea `versions.list_repair` por cada una. El encabezado cuenta solo las sanas, `list_switch` nunca propone una dañada, y `list_none` sale solo cuando no hay ni sanas ni dañadas. Una activa dañada lleva PROBLEMA, no ACTIVA.
  - `installedVersion` y `publishedVersion` ganan `damaged`. En `phpv list --json` una dañada sale con `patch: ""` y `damaged: true`, y `active` dice si `current` la apunta. En `phpv list --remote --json`, con `installed_patch: ""` y `damaged: true`; en texto, su fila lleva `versions.list_damaged` y PROBLEMA.
  - El conteo de extensiones de `phpv list` es por versión: la que no responde sale sin conteo, y las demás con el suyo.
  - `Version` (`internal/versions/overview.go`) gana `Damaged`. En la pestaña Versiones su estado es PROBLEMA y `screen.versions_state_damaged`, Enter la repara con la palabra `screen.word_repair`, y `x` la quita.
  - `phpv doctor` gana el control `versions`, primero de la sección «Esta máquina», con la fila de la pantalla `doctor`: bien, cuántas están completas; problema, cuáles no tienen `php.exe`, con un paso `phpv install <minor>` por cada una; omitido, cuando no hay ninguna. `php_ini_read` con la versión activa dañada es un problema con ese mismo paso, y ningún control responde «unexpected» por una versión dañada.
- **Pruebas:** `consoletest.Screen` con `list-damaged` y con `doctor`; `list` con solo dañadas, con la activa dañada y con una versión cuyo PHP no arranca junto a otra sana; ventanas de 50, 80 y 160 columnas; los dos `--json`; en la pestaña, Enter y `x` sobre una dañada; `doctor` con dos dañadas.
- **No hacer:** el control de `php.ini` atrasado (parte 30) ni otro dibujo de la pestaña (parte 35).
- **Cierre:** los controles de `./internal/versions/...`, `./internal/screen/...`, `./internal/doctor/...` y `./internal/app/...`.

```check
file internal/doctor/versions.go
tested internal/doctor/versions.go
matches internal/doctor/screen.go /"versions", "vc_runtime"/
matches internal/versions/list.go /json:"damaged"/
contains internal/i18n/locales/es/versions.toml "list_repair"
contains internal/i18n/locales/es/screen.toml "versions_state_damaged"
```

### [ ] Task 6: `phpv update` respeta un `php.ini` de solo lectura

- **Objetivo:** un `php.ini` que el usuario protegió no se reemplaza al actualizar PHP.
- **Entrega:**
  - `CheckReadOnly(minors []string) error`, un método de `*phpini.Service` junto a `CheckHandEdits`: devuelve el `*home.ReadOnlyError` del primer `php.ini` de esas versiones que es de solo lectura.
  - `phpv update` lo llama para las versiones atrasadas antes de la primera descarga, y la orden se detiene con `file_read_only`. Lo repite justo antes de apartar la carpeta vieja: ahí esa versión sale `failed` con ese código, o detiene la orden cuando se pidió una sola. `--force` no lo salta. Las versiones dañadas no se miran: su `php.ini` pasa a ser una copia.
- **Pruebas:** `update` y `update 8.5` con el atributo puesto: nada se descarga y nada cambia; con `--force`, igual; puesto durante la descarga, falla esa versión y las demás se actualizan; un `php.ini` de solo lectura de una versión al día no detiene; una dañada con `php.ini` de solo lectura se repara.
- **No hacer:** cambiar qué hace `--force` con un `php.ini` editado a mano.
- **Cierre:** los controles de `./internal/phpini/...` y `./internal/versions/...`.

```check
matches internal/phpini/apply.go /^func \(s \*Service\) CheckReadOnly\(/
contains internal/versions/update.go "CheckReadOnly"
```

## Debts
