<div align="center">

<img src="docs/assets/logo.svg" width="96" height="96" alt="">

# phpv

**El gestor de versiones de PHP para Windows.**
Instala las compilaciones oficiales de PHP, cambia de versión con un comando y olvídate de editar `php.ini` a mano.

[![Release](https://img.shields.io/github/v/release/joalvm/phpv?sort=semver)](https://github.com/joalvm/phpv/releases/latest)
[![CI](https://github.com/joalvm/phpv/actions/workflows/ci.yml/badge.svg)](https://github.com/joalvm/phpv/actions/workflows/ci.yml)
[![Licencia](https://img.shields.io/github/license/joalvm/phpv)](LICENSE)
![Windows 10 y 11](https://img.shields.io/badge/Windows-10%20%7C%2011-0078D4)
[![Patrocina](https://img.shields.io/badge/Patrocina-phpv-db61a2?logo=githubsponsors&logoColor=white)](https://github.com/sponsors/joalvm)

[Instalación](#instalación) · [Uso](#uso) · [Cómo funciona la configuración](#cómo-funciona-la-configuración) · [Patrocina](#patrocina-phpv) · [Read in English](README.md)

</div>

```text
$ phpv install 8.5

  INFO  Instalando PHP 8.5.13 para Windows x64.

  Descargar el zip ..................................... 32,7 MB en 2,4 s LISTO
  Comprobar su suma SHA-256 ............................................. LISTO
  Comprobar el Visual C++ Redistributable ......................... 14.50 LISTO
  Escribir y probar php.ini ...................................... 104 ms LISTO

  LISTO  PHP 8.5.13 instalada.

  LISTO  PHP 8.5.13 es la versión activa en todas las terminales.

$ phpv ext enable gd

  INFO  Activando en todas las versiones.

  gd ................................................................. ACTIVADA
  php.ini de 8.5 .................................................. 95 ms LISTO

$ composer install
# corre con PHP 8.5, tengas lo que tengas en el PATH
```

phpv es un solo binario chico que le da a Windows lo que `nvm` y `pyenv` dan a otros lenguajes: todas las versiones de PHP que necesitas, una al lado de otra, y un comando para pasar de una a otra. Además se encarga de la parte que más duele en Windows, `php.ini`: dices una vez qué extensiones y ajustes quieres, y phpv escribe un `php.ini` que funciona para cada versión.

## Empieza en un minuto

```powershell
scoop install https://github.com/joalvm/phpv/releases/latest/download/phpv.json
phpv setup
phpv install 8.5
```

Abre una terminal nueva, y `php -v` y `composer -V` corren PHP 8.5. ¿Sin Scoop? En [Instalación](#instalación) está el script de una línea.

## Por qué phpv

| Hoy en Windows | Con phpv |
|---|---|
| Composer dice `ext-gd * -> it is missing from your system`, y sales a buscar la línea correcta de `php.ini`. | `phpv sync` lee tu proyecto, cambia al PHP que pide y activa las extensiones que necesita. |
| Subes `memory_limit` en 8.4, cambias a 8.5 y vuelve a 128M. | Los ajustes viven en capas: lo pones una vez y todas las versiones lo tienen. |
| Otro `php.exe` está antes en tu `PATH`, y Composer lo usa sin avisar. | El comando `composer` siempre corre el PHP activo, y `phpv doctor` señala el PHP que estorba. |
| Un stack completo como XAMPP, o un instalador con servicios, solo para tener un `php.exe`. | Un binario. Sin servicios, sin servidor web, sin permisos de administrador. |
| Cada parche nuevo es bajar un zip y copiar tu `php.ini` encima. | `phpv update` lleva cada versión a su último parche y rehace `php.ini` desde tus capas. |

### phpv y las otras opciones

| | Qué es | `php.ini` |
|---|---|---|
| **phpv** | El PHP de tu línea de comandos, tu IDE y Composer. Sin servidor web ni base de datos. | Se arma desde capas: un ajuste que pones una vez llega a todas las versiones. |
| [Laravel Herd](https://herd.laravel.com/docs/windows) | Una app de escritorio con PHP y nginx, que sirve tus sitios en dominios `.test`. Su instalación pide permisos de administrador. | [Un archivo por versión](https://herd.laravel.com/docs/windows/technology/php-settings), que editas tú. |
| [Laragon](https://laragon.org/docs/) | Un stack completo: servidores web, bases de datos y varios lenguajes. [Gratis para uso no comercial](https://laragon.org/docs/faq.html). | Un archivo por versión. Su menú activa extensiones y abre el archivo. |
| [pvm](https://github.com/hjbdev/pvm) | Un comando que instala y cambia versiones de PHP, como phpv. | Un archivo por versión. Sus comandos activan una extensión que el archivo ya nombra. |
| Un zip de [php.net](https://www.php.net/downloads.php) | La misma compilación oficial que instala phpv. | Lo escribes tú, y lo copias en cada parche. |

Elige Herd o Laragon cuando quieras algo que también sirva tus sitios. Pueden convivir con phpv: `phpv doctor` te dice qué `php.exe` corre tu terminal.

## Qué hace

**Tus proyectos**

- **`phpv sync`, y el proyecto corre.** Lee `composer.json` y `composer.lock`, dice si tu PHP los cumple y muestra cada extensión que piden y quién la pide. En una ventana eliges el PHP, las extensiones y los ajustes, y phpv lo guarda todo junto.
- **Leído como lo lee Composer.** Las restricciones de versión, `config.platform.php` y lo que exigen tus paquetes cuentan igual que en `composer install`.

**Todo en una pantalla**

- **Corre `phpv`.** Tu proyecto, tus versiones, las extensiones y los ajustes de cada una lado a lado, y el diagnóstico, en cinco pestañas que se manejan con las flechas. Lo que haces cada día con comandos, aquí lo haces con una tecla.

**Versiones**

- **Solo compilaciones oficiales.** Las NTS x64 que el proyecto PHP publica en [downloads.php.net](https://downloads.php.net/~windows/releases/), comprobadas contra su SHA-256 antes de tocar tu disco. Si ese host cae, phpv lee el índice de www.php.net y toma el mismo zip de la siguiente fuente, un espejo incluido, siempre comprobado contra el SHA-256 oficial.
- **Un cambio, en todas partes.** `phpv use 8.4` cambia PHP en cada terminal abierta, en tu IDE y en Composer a la vez, a través de una ruta que no cambia.
- **Actualizaciones sin dolor.** `phpv update` instala el parche más nuevo en la misma carpeta, así que ninguna ruta de tu IDE o tus scripts cambia.
- **El runtime de Visual C++, resuelto.** phpv revisa el runtime que necesita cada compilación y ofrece el instalador de Microsoft, firmado y verificado, cuando falta.

**`php.ini` y extensiones**

- **Capas, no ediciones.** Una capa global para todas las versiones y una por versión para las excepciones, en TOML simple que conserva tus comentarios.
- **Escrituras seguras.** phpv comprueba que PHP arranque con el `php.ini` nuevo antes de guardarlo, y nunca pisa un `php.ini` que editaste a mano salvo que se lo pidas.
- **Extensiones con un comando.** `phpv ext enable gd intl`, `phpv ext disable xdebug --php 8.4`.

**Composer y diagnóstico**

- **Composer, bien hecho.** phpv instala y actualiza Composer, y lo corre con el PHP activo en cmd, PowerShell y Git Bash.
- **`phpv doctor`.** Encuentra otro PHP u otro Composer que compite en tu `PATH`, una entrada del `PATH` que fija una sola versión, el runtime de VC++ que falta, un `php.ini` editado a mano, un lanzador desactualizado o una carpeta de phpv que otras cuentas pueden cambiar, y te dice qué hacer.

**Hecho para confiar**

- **Descargas verificadas.** Las compilaciones de PHP, Composer y el propio phpv se comprueban contra los SHA-256 de quien los publica.
- **Releases firmados.** El `checksums.txt` de cada release va firmado con [Sigstore](https://www.sigstore.dev/), desde el workflow que lo construyó. Mira [Verificar un release](#verificar-un-release).
- **Sin telemetría.** phpv solo contacta downloads.php.net y www.php.net, getcomposer.org, packagist.org cuando buscas un paquete global o sus versiones nuevas, los enlaces de descarga de Microsoft, GitHub y, si el host oficial falla, los espejos de [php-builder-windows](https://github.com/shivammathur/php-builder-windows) en GitHub y Cloudsmith, y solo cuando un comando lo necesita.
- **Tu idioma.** Cada mensaje, en español e inglés, según tu sistema.
- **Para scripts.** Cada comando que da datos acepta `--json`, con códigos de error estables.

## Instalación

Necesitas Windows 10 u 11 de 64 bits.

Con [Scoop](https://scoop.sh) (recomendado):

```powershell
scoop install https://github.com/joalvm/phpv/releases/latest/download/phpv.json
phpv setup
```

Scoop recuerda ese enlace, así que `scoop update phpv` trae cada versión nueva. `phpv setup` pone phpv, el PHP activo y los comandos de los paquetes globales de Composer primero en el `PATH` de tu usuario, y agrega el comando `composer` cuando Composer está instalado. Si lo vuelves a correr, no cambia nada que ya esté en su lugar.

O con el script de instalación, en PowerShell:

```powershell
irm https://github.com/joalvm/phpv/releases/latest/download/install.ps1 | iex
```

Después abre una terminal nueva e instala una versión:

```powershell
phpv install 8.5
```

La primera versión que instalas queda activa; con cualquier otra, phpv pregunta si la usas de ahora en adelante. Si falta el runtime de Visual C++ o Composer, phpv ofrece instalarlos. El instalador del runtime pide permisos de administrador una vez. Si el runtime sigue sin estar, `phpv install` se detiene antes de ejecutar PHP, y `phpv update` conserva el parche anterior de la versión cuya nueva compilación lo necesita.

## Uso

### Un proyecto

Corre `phpv sync` en la carpeta de un proyecto que tiene un `composer.json`:

```text
  SYNC  acme/tienda-api

  PHP que pide ........................................................... ^8.3
  PHP activo .................................................... 8.5.13 CUMPLE
  Composer ............................................................. 2.11.4
  Extensiones que pide ........................................... 24, faltan 3

  1 Extensiones   2 Ajustes
  ═════════════
  / buscar                                                       65 extensiones
      extensión       en PHP 8.5    la pide
    Las pide el proyecto
  › ■ gd              se activa     phpoffice/phpspreadsheet, +1
    ■ intl            se activa     composer.json
    ! redis           falta         composer.json
    ■ mbstring        activa        laravel/framework, +6
    ● ctype           integrada     laravel/framework, +3

  gd: la piden phpoffice/phpspreadsheet e intervention/image.

  ─────────────────────────────────────────────────────────────────────────────
  espacio marca  ctrl+s guarda 2  v cambia PHP  ? ayuda  q salir
```

Se abre una ventana con lo que pide el proyecto, y phpv ya marcó lo que falta. Marca o desmarca extensiones, cambia ajustes en la otra pestaña y guarda todo junto con `ctrl+s`: queda en el PHP activo y en ninguna otra versión. `v` muestra todas las versiones de PHP, instaladas o no, y dice cuáles cumplen con el proyecto; la que eliges se instala, si hace falta, y se activa. Cuando tu PHP no cumple, esa lista se abre sola.

Una extensión que los ajustes de ese PHP apagan sigue apagada hasta que la marcas.

```text
phpv sync                 abre la ventana
phpv sync --yes           activa lo que falta y cambia el PHP si no cumple, sin preguntar
phpv sync --check         dice si el proyecto puede correr: código 1 cuando no
```

En un script o una tubería, sync no pregunta: activa lo que falta, y cambia el PHP solo con `--yes`. Cuando tu PHP no cumple con el proyecto y falta `--yes`, no cambia nada y termina con el código 1. Le pregunta a Composer qué versiones ve, así que acepta lo que acepta `composer install`, y dice de dónde sale una extensión que falta: de PECL, o de ningún lado, porque Windows no la tiene. Cuando PHP no puede cargar el DLL de una, sync activa las demás, imprime lo que dice PHP y termina con el código 1.

### Versiones

```text
phpv install 8.4          instala el último parche de 8.4
phpv use 8.4              cambia a 8.4 cada terminal, el IDE y Composer
phpv list                 las versiones instaladas, cuántas extensiones carga cada una y cuál está activa
phpv list --remote        las versiones que puedes instalar, cuáles tienen un parche nuevo y hasta cuándo las soporta PHP
phpv current              el parche activo, como 8.4.16
phpv update               actualiza cada versión instalada, y Composer
phpv update 8.4           actualiza solo 8.4
phpv uninstall 8.4        borra una versión que no está activa
```

Las versiones son versiones menores, como `8.4`. phpv instala siempre el último parche de cada una, y `update` lo cambia en la misma carpeta, así que las rutas nunca cambian. Cuando una versión no se puede actualizar, `phpv update` sigue con las demás y la nombra al final.

`phpv list --remote` muestra todas las versiones publicadas y dice cuáles reciben correcciones, cuáles solo parches de seguridad, hasta qué día, y cuáles ya nada, según las [fechas de soporte](https://www.php.net/supported-versions.php) que publica php.net. Una descarga que tarda muestra su avance en la terminal.

### Extensiones

```text
phpv ext list                      cada extensión de cada versión, como la carga su PHP
phpv ext list pdo                  solo las que tienen pdo en su nombre
phpv ext enable gd intl            activa, en todas las versiones
phpv ext disable xdebug --php 8.4  apaga, solo en 8.4
```

La capa de una versión guarda solo lo que difiere de la capa global: cuando la capa global activa xdebug, `phpv ext enable xdebug --php 8.4` hace que 8.4 vuelva a seguirla. Una extensión que un PHP trae integrada, como `json`, siempre está activa.

### Ajustes

```text
phpv ini get memory_limit                       el valor que usa PHP, y quién lo fijó
phpv ini set memory_limit 512M                  en todas las versiones
phpv ini set max_execution_time 120 --php 8.5   solo en 8.5
phpv ini unset max_execution_time --php 8.5     8.5 vuelve a seguir a las demás
phpv ini list                                   cada ajuste, con el valor que usa cada PHP
phpv ini list memory                            los ajustes cuyo nombre contiene "memory"
phpv ini edit                                   abre tus ajustes en $EDITOR, o en el Bloc de notas
phpv ini import                                 pasa a tus ajustes lo editado a mano en php.ini
phpv ini path                                   dónde están tus ajustes y el php.ini
```

En `phpv ini list`, un `■` marca lo que fijaste tú. Lo demás es lo que PHP trae de fábrica.

### La pantalla completa

Corre `phpv`, sin nada más, en cualquier carpeta:

```text
   PHPV                                                       PHP activo 8.5.13

  1 Versiones   2 Extensiones   3 Ajustes   4 Composer   5 Diagnóstico
  ═══════════
      versión    parche      soporte                          estado
    ○ 8.6        8.6.0       completo hasta 2028-12-31        se puede instalar
    ● 8.5        8.5.13      completo hasta 2027-12-31        ACTIVA
  › ● 8.4        8.4.28      completo hasta 2026-12-31        instalada
    ○ 8.3        8.3.37      solo seguridad hasta 2027-12-31  se puede instalar
    ○ 8.2        8.2.36      solo seguridad hasta 2026-12-31  se puede instalar

  8.4: soporte completo hasta el 2026-12-31 y de seguridad hasta el 2028-12-31.

  ─────────────────────────────────────────────────────────────────────────────
  enter usa  u actualiza  x elimina  ? ayuda  q salir
```

`tab` pasa a la pestaña siguiente, los números van a una, y `?` muestra todas las teclas. Las listas se recorren con las flechas y con la rueda del mouse. Para seleccionar texto con el mouse, mantén presionada la tecla Mayús.

Extensiones y Ajustes muestran todo lo que tiene cada PHP, con lo que usa y lo que dice de eso el manual de PHP. Con `→` y `←` eliges si un cambio es para todas las versiones o para una, y nada se escribe hasta que presionas `ctrl+s`. Si PHP no arrancaría con tus cambios, phpv te muestra por qué y no escribe nada. Si alguien editó un `php.ini` a mano, te pregunta antes de reemplazarlo, y deja una copia.

### Composer

```text
phpv install composer     instala Composer si no lo tienes
phpv update               actualiza también Composer, a la versión más nueva de su línea
phpv uninstall composer   elimina Composer, con sus paquetes globales, y conserva tus credenciales
```

El comando `composer` que instala phpv corre siempre con el PHP activo de phpv, aunque otro `php.exe` esté antes en tu `PATH`. Sus paquetes globales viven en la carpeta de phpv: después de `composer global require laravel/installer`, el comando `laravel` corre con el PHP activo en cada terminal que abras después de `phpv setup`, mientras ningún otro `php.exe` vaya antes en el `PATH`; si uno va antes, `phpv doctor` te lo dice.

La pestaña Composer de la pantalla los muestra con sus versiones nuevas, y ahí los agregas, los actualizas y los quitas.

Al eliminar Composer se conservan `auth.json` y `config.json`, con tus credenciales y ajustes, y Composer los vuelve a usar si lo instalas de nuevo.

Si vienes de phpv 0.2.0, corre `phpv setup` una vez: pone en tu `PATH` los comandos de los paquetes globales.

### Doctor

```text
phpv doctor
```

Córrelo cuando algo no cuadre. Te dice qué está mal y qué hacer. Solo lee, así que puedes correrlo cuando quieras, y termina con el código 1 cuando encuentra un problema.

### Actualizar phpv

```text
phpv self-update
```

Instala la versión más nueva de phpv, comprobada contra su SHA-256, y actualiza el comando `composer`. Si instalaste phpv con Scoop, corre `scoop update phpv`; `phpv self-update` te lo recuerda.

Lo que cambió en cada versión está en las [notas de cada release](https://github.com/joalvm/phpv/releases), en inglés.

### Autocompletado

`phpv completion` imprime un script que completa los comandos y las opciones de phpv. En PowerShell, agrega esta línea a tu perfil, que se abre con `notepad $PROFILE`:

```powershell
phpv completion powershell | Out-String | Invoke-Expression
```

`phpv completion --help` tiene la línea para bash, zsh y fish.

## Verificar un release

Scoop y `phpv self-update` comprueban el SHA-256 de lo que bajan. Para comprobar un archivo a mano hay dos formas.

**Con cosign.** Cada release publica `checksums.txt`, con el SHA-256 de sus archivos, y `checksums.txt.sigstore.json`, su firma [cosign](https://docs.sigstore.dev/cosign/) sin llaves. La firma prueba que el workflow de releases de este repositorio escribió `checksums.txt` para ese tag. En la carpeta con los dos archivos y el zip:

```powershell
cosign verify-blob checksums.txt --bundle checksums.txt.sigstore.json `
  --certificate-identity "https://github.com/joalvm/phpv/.github/workflows/release.yml@refs/tags/v0.1.0" `
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
(Get-FileHash phpv_0.1.0_windows_amd64.zip -Algorithm SHA256).Hash
```

El primer comando imprime `Verified OK`; el hash debe coincidir con la línea de ese zip en `checksums.txt`. Usa el tag y los nombres de archivo del release que bajaste.

**Con la CLI de GitHub.** Los releases posteriores a v0.2.0 traen además una atestación de cada archivo, y nombran `install.ps1` en `checksums.txt`. Un solo comando comprueba un zip o el script de instalación:

```powershell
gh attestation verify install.ps1 --repo joalvm/phpv
```

## Cómo funciona la configuración

phpv arma el `php.ini` de cada versión desde tres capas. Para cada clave, gana la capa más fuerte:

1. **Base:** el `php.ini-development` que trae la compilación de PHP.
2. **Capa global:** `%PHPV_HOME%\config\global.toml`, para todas las versiones.
3. **Capa de la versión:** `%PHPV_HOME%\config\8.5.toml`, para una versión.

```toml
[extensions]
gd = true
pdo_mysql = false

[settings]
memory_limit = "-1"
```

Los comandos cambian la capa global, salvo que agregues `--php <versión>`. También puedes editar las capas a mano, y phpv conserva tus comentarios. `phpv ini edit` te abre tus ajustes, o los de una versión con `--php`, y los revisa antes de guardarlos.

¿Editaste `php.ini` directamente? phpv lo nota y no pisa tus cambios. Corre `phpv ini import` para pasarlos a tus ajustes, o agrega `--force` a un comando para reemplazar el archivo: phpv deja una copia y te dice dónde.

## Configura tu IDE

Apunta tu IDE a `current\php.exe` dentro de la carpeta de phpv, con la ruta completa, como `C:\Users\tu-usuario\AppData\Local\phpv\current\php.exe`. Esa ruta lleva siempre a la versión activa, así que no cambia con `use` ni con `update`.

- **VS Code:** `php.validate.executablePath`, y el ajuste de la ruta de PHP de tu extensión de PHP.
- **PhpStorm:** Settings › PHP › CLI Interpreter.

## Variables de entorno

| Variable | Qué hace |
|---|---|
| `PHPV_HOME` | Dónde guarda phpv todo. Por defecto: `%LOCALAPPDATA%\phpv`. |
| `PHPV_LANG` | `en` o `es`. Por defecto: el idioma de tu sistema. |
| `EDITOR` | El editor de texto de `phpv ini edit`, con sus argumentos. Por defecto: el Bloc de notas. |
| `NO_COLOR` | Apaga los colores, como `--no-color`. |
| `HTTPS_PROXY`, `NO_PROXY` | Proxy para las descargas. |

Todo comando que da datos acepta `--json`, para scripts: uno que lee imprime sus datos, uno que escribe imprime lo que cambió, y un error imprime un `code` estable. Los que no dan datos, como `phpv ext` a solas o `--help`, responden a `--json` con un error, nunca con texto.

## Dónde vive cada cosa

```text
%PHPV_HOME%
├── bin\           composer.exe, y phpv.exe si usaste el script de instalación
├── versions\8.5\  PHP 8.5 y su php.ini generado
├── current        enlace a la versión activa
├── config\        tus capas: global.toml, 8.5.toml, …
└── composer\      composer.phar, y los paquetes globales de Composer
```

## Problemas comunes

- **`phpv` o `php` no se reconoce.** Abre una terminal nueva después de `phpv setup`. Las terminales abiertas antes no ven el `PATH` nuevo.
- **Gana otro PHP.** Windows pone el `PATH` del sistema antes que el tuyo. Corre `phpv doctor`: te dice qué carpeta quitar.
- **`php.exe` no arranca, o falta `VCRUNTIME140.dll`.** Instala el runtime de Visual C++ desde <https://aka.ms/vc14/vc_redist.x64.exe>, o corre otra vez `phpv install <versión>` para que phpv lo ofrezca.
- **A una versión le falta `php.exe`.** Pasa cuando algo corta una actualización o borra archivos. `phpv list` la muestra con PROBLEMA, y `phpv install <versión>` la repara: conserva las DLL que agregaste y guarda una copia de tu `php.ini` si lo editaste.
- **Una extensión dice `falta`.** Esa compilación de PHP no la trae. Extensiones como xdebug vienen de PECL, y phpv las soportará pronto.
- **SmartScreen avisa sobre phpv.exe.** phpv todavía no tiene firma de código. Instalarlo con Scoop evita el aviso.

## Desinstalar

```powershell
scoop uninstall phpv      # si lo instalaste con Scoop
```

Después borra la carpeta de phpv (`%LOCALAPPDATA%\phpv` por defecto), quita sus carpetas `bin`, `current` y `composer\vendor\bin` del `PATH` de tu usuario, y borra la variable de usuario `PHPV_HOME` que guardó `phpv setup`.

## Lo que viene

- Extensiones de PECL: `phpv ext install xdebug`.
- Una versión de PHP por proyecto, con un archivo `.php-version`.
- Linux y macOS.
- Composer 2.2 LTS para versiones viejas de PHP.

## Patrocina phpv

phpv es gratis y lo seguirá siendo. Lo construye y mantiene una sola persona en su tiempo libre. Si phpv te ahorra tiempo a ti o a tu equipo, [patrocinarlo en GitHub](https://github.com/sponsors/joalvm) lo mantiene en marcha. El patrocinio paga:

- **Un certificado de firma de código para `phpv.exe`.** Windows SmartScreen y los antivirus desconfían de los programas sin firma, y un release firmado se gana su confianza.
- **Cada nueva versión de PHP, probada el día que sale**, en x64 y arm64.
- **Tiempo para lo que viene**, empezando por las extensiones de PECL.

Un patrocinio único ayuda tanto como uno mensual, y una empresa puede patrocinar desde su organización de GitHub, con su logo en este README. ¿No puedes patrocinar? Una estrella, un reporte de error o recomendarlo a un colega también ayuda.

## Contribuir

Los issues y los pull requests son bienvenidos. Tu primer pull request te pide firmar el [CLA](CLA.md), una sola vez: conservas el copyright de tu trabajo, y el proyecto puede cambiar su licencia más adelante. Quien participa sigue el [Código de conducta](CODE_OF_CONDUCT.md). [CONTRIBUTING.md](CONTRIBUTING.md) dice qué necesita una contribución, y quien contribuye, persona o agente, empieza por [AGENTS.md](AGENTS.md); todos en inglés.

## Licencia

[Apache-2.0](LICENSE). Copyright 2026 Alejandro Vilchez. Ver [NOTICE](NOTICE).

La licencia no cubre el nombre «phpv»: ver [TRADEMARKS.md](TRADEMARKS.md), en inglés.
