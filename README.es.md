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
PHP 8.5.13 instalada en C:\Users\tu\AppData\Local\phpv\versions\8.5.
PHP 8.5 es ahora la versión activa.

$ phpv ext enable gd
gd: activada en la capa global
php.ini regenerado: 8.5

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
| Composer dice `ext-gd * -> it is missing from your system`, y sales a buscar la línea correcta de `php.ini`. | `phpv ext sync` lee `composer.json` y `composer.lock` y activa lo que tu proyecto necesita. |
| Subes `memory_limit` en 8.4, cambias a 8.5 y vuelve a 128M. | Los ajustes viven en capas: lo pones una vez y todas las versiones lo tienen. |
| Otro `php.exe` está antes en tu `PATH`, y Composer lo usa sin avisar. | El comando `composer` siempre corre el PHP activo, y `phpv doctor` señala el PHP que estorba. |
| Un stack completo como XAMPP, o un instalador con servicios, solo para tener un `php.exe`. | Un binario. Sin servicios, sin servidor web, sin permisos de administrador. |
| Cada parche nuevo es bajar un zip y copiar tu `php.ini` encima. | `phpv update` lleva cada versión a su último parche y rehace `php.ini` desde tus capas. |

## Qué hace

**Versiones**

- **Solo compilaciones oficiales.** Las NTS x64 que el proyecto PHP publica en [downloads.php.net](https://downloads.php.net/~windows/releases/), comprobadas contra su SHA-256 antes de tocar tu disco. Si ese host cae, phpv lee el índice de www.php.net y toma el mismo zip de la siguiente fuente, un espejo incluido, siempre comprobado contra el SHA-256 oficial.
- **Un cambio, en todas partes.** `phpv use 8.4` cambia PHP en cada terminal abierta, en tu IDE y en Composer a la vez, a través de una ruta que no cambia.
- **Actualizaciones sin dolor.** `phpv update` instala el parche más nuevo en la misma carpeta, así que ninguna ruta de tu IDE o tus scripts cambia.
- **El runtime de Visual C++, resuelto.** phpv revisa el runtime que necesita cada compilación y ofrece el instalador de Microsoft, firmado y verificado, cuando falta.

**`php.ini` y extensiones**

- **Capas, no ediciones.** Una capa global para todas las versiones y una por versión para las excepciones, en TOML simple que conserva tus comentarios.
- **Escrituras seguras.** phpv comprueba que PHP arranque con el `php.ini` nuevo antes de guardarlo, y nunca pisa un `php.ini` que editaste a mano salvo que se lo pidas.
- **Extensiones con un comando.** `phpv ext enable gd intl`, `phpv ext disable xdebug --php 8.4`.
- **Una pantalla de configuración.** `phpv config` muestra cada extensión y cada ajuste de todas las versiones, lado a lado, y los cambia con una tecla.

**Composer y diagnóstico**

- **Composer, bien hecho.** phpv instala y actualiza Composer, y lo corre con el PHP activo en cmd, PowerShell y Git Bash.
- **`phpv doctor`.** Encuentra otro PHP u otro Composer que compite en tu `PATH`, el runtime de VC++ que falta, un `php.ini` editado a mano, un lanzador desactualizado o una extensión que tu proyecto necesita, y te dice qué hacer.

**Hecho para confiar**

- **Descargas verificadas.** Las compilaciones de PHP, Composer y el propio phpv se comprueban contra los SHA-256 de quien los publica.
- **Releases firmados.** El `checksums.txt` de cada release va firmado con [Sigstore](https://www.sigstore.dev/), desde el workflow que lo construyó. Mira [Verificar un release](#verificar-un-release).
- **Sin telemetría.** phpv solo contacta downloads.php.net y www.php.net, getcomposer.org, los enlaces de descarga de Microsoft, GitHub y, si el host oficial falla, los espejos de [php-builder-windows](https://github.com/shivammathur/php-builder-windows) en GitHub y Cloudsmith, y solo cuando un comando lo necesita.
- **Tu idioma.** Cada mensaje, en español e inglés, según tu sistema.
- **Para scripts.** Cada comando acepta `--json`, con códigos de error estables.

## Instalación

Necesitas Windows 10 u 11 de 64 bits.

Con [Scoop](https://scoop.sh) (recomendado):

```powershell
scoop install https://github.com/joalvm/phpv/releases/latest/download/phpv.json
phpv setup
```

Scoop recuerda ese enlace, así que `scoop update phpv` trae cada versión nueva. `phpv setup` pone phpv y el PHP activo primero en el `PATH` de tu usuario, y agrega el comando `composer`. Si lo vuelves a correr, no cambia nada que ya esté en su lugar.

O con el script de instalación, en PowerShell:

```powershell
irm https://github.com/joalvm/phpv/releases/latest/download/install.ps1 | iex
```

Después abre una terminal nueva e instala una versión:

```powershell
phpv install 8.5
```

La primera versión que instalas queda activa. Si falta el runtime de Visual C++ o Composer, phpv ofrece instalarlos. El instalador del runtime pide permisos de administrador una vez. Si el runtime sigue sin estar, `phpv install` se detiene antes de ejecutar PHP, y `phpv update` conserva el parche anterior de la versión cuya nueva compilación lo necesita.

## Uso

### Versiones

```text
phpv install 8.4          instala el último parche de 8.4
phpv use 8.4              cambia a 8.4 cada terminal, el IDE y Composer
phpv list                 las versiones instaladas; * marca la activa
phpv list --remote        las versiones que puedes instalar, cuáles tienen un parche nuevo y cuáles soporta PHP
phpv current              el parche activo, como 8.4.16
phpv update               actualiza cada versión instalada, y Composer
phpv update 8.4           actualiza solo 8.4
phpv uninstall 8.4        borra una versión que no está activa
```

Las versiones son versiones menores, como `8.4`. phpv instala siempre el último parche de cada una, y `update` lo cambia en la misma carpeta, así que las rutas nunca cambian.

### Extensiones

```text
phpv ext list                      cada extensión de cada versión: activa, apagada o falta
phpv ext enable gd intl            activa, en todas las versiones
phpv ext disable xdebug --php 8.4  apaga, solo en 8.4
phpv ext reset xdebug --php 8.4    8.4 vuelve a seguir a la capa global
phpv ext sync                      activa lo que piden el composer.json y el composer.lock de este proyecto
phpv ext sync --dry-run            muestra lo que sync activaría, sin cambiar nada
```

`phpv ext sync` también nombra las extensiones que ninguna build de PHP trae: esas vienen de PECL. Cuando un PHP imprime que no puede cargar una extensión que tiene DLL, sync la deja fuera, activa el resto, imprime la línea de PHP y sale con 1.

### Ajustes

```text
phpv ini get memory_limit                       el valor efectivo, y qué capa lo fija
phpv ini set memory_limit 512M                  en todas las versiones
phpv ini set max_execution_time 120 --php 8.5   solo en 8.5
phpv ini unset max_execution_time --php 8.5     8.5 vuelve a seguir a la capa global
phpv ini list --changed                         cada ajuste que cambia una capa
phpv ini list memory                            los ajustes cuyo nombre contiene "memory"
phpv ini edit                                   abre la capa global en $EDITOR, o en el Bloc de notas
phpv ini import                                 pasa a una capa lo editado a mano en php.ini
phpv ini path                                   dónde están las capas y el php.ini
```

### La pantalla de configuración

Corre `phpv config`, o solo `phpv`:

```text
 [Extensiones]  Ajustes                           / buscar

 extensión     global      8.4           8.5
 curl          activada    ·             ·
 gd            activada    desactivada   ·
 pcov          ·           falta         activada
 xdebug        ·           falta         falta

 space: activar / desactivar / heredar   tab: ajustes   ?: ayuda   q: salir
```

`·` quiere decir que la celda sigue a la capa de abajo. Nada se escribe hasta que presionas `ctrl+s`. Si PHP no arrancaría con tus cambios, phpv te muestra por qué y no escribe nada. Para sobrescribir un `php.ini` que alguien editó a mano, abre la pantalla con `phpv config --force`.

### Composer

```text
phpv composer install     instala Composer si no lo tienes
phpv composer update      actualiza Composer a la versión más nueva de su línea
```

El comando `composer` que instala phpv corre siempre con el PHP activo de phpv, aunque otro `php.exe` esté antes en tu `PATH`.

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

## Verificar un release

Cada release publica `checksums.txt`, con el SHA-256 de los dos zips, y `checksums.txt.sigstore.json`, su firma [cosign](https://docs.sigstore.dev/cosign/) sin llaves, hecha por el workflow del release. Para comprobar una descarga a mano, en la carpeta con los tres archivos:

```powershell
cosign verify-blob checksums.txt --bundle checksums.txt.sigstore.json `
  --certificate-identity "https://github.com/joalvm/phpv/.github/workflows/release.yml@refs/tags/v0.1.0" `
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
(Get-FileHash phpv_0.1.0_windows_amd64.zip -Algorithm SHA256).Hash
```

El primer comando imprime `Verified OK`; el hash debe coincidir con la línea de ese zip en `checksums.txt`. Usa el tag y los nombres de archivo del release que bajaste. Scoop y `phpv self-update` comprueban el SHA-256 por ti.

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

Los comandos cambian la capa global, salvo que agregues `--php <versión>`. También puedes editar las capas a mano, y phpv conserva tus comentarios. `phpv ini edit` te abre una, y la revisa antes de guardarla.

¿Editaste `php.ini` directamente? phpv lo nota y no pisa tus cambios. Corre `phpv ini import` para pasarlos a una capa, o agrega `--force` a un comando para pisarlos.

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

Todos los comandos aceptan `--json`, para scripts: uno que lee imprime sus datos, uno que escribe imprime lo que cambió, y un error imprime un `code` estable.

## Dónde vive cada cosa

```text
%PHPV_HOME%
├── bin\           composer.exe, y phpv.exe si usaste el script de instalación
├── versions\8.5\  PHP 8.5 y su php.ini generado
├── current        enlace a la versión activa
├── config\        tus capas: global.toml, 8.5.toml, …
└── composer\      composer.phar
```

## Problemas comunes

- **`phpv` o `php` no se reconoce.** Abre una terminal nueva después de `phpv setup`. Las terminales abiertas antes no ven el `PATH` nuevo.
- **Gana otro PHP.** Windows pone el `PATH` del sistema antes que el tuyo. Corre `phpv doctor`: te dice qué carpeta quitar.
- **`php.exe` no arranca, o falta `VCRUNTIME140.dll`.** Instala el runtime de Visual C++ desde <https://aka.ms/vc14/vc_redist.x64.exe>, o corre otra vez `phpv install <versión>` para que phpv lo ofrezca.
- **Una extensión dice `falta`.** Esa compilación de PHP no la trae. Extensiones como xdebug vienen de PECL, y phpv las soportará pronto.
- **SmartScreen avisa sobre phpv.exe.** phpv todavía no tiene firma de código. Instalarlo con Scoop evita el aviso.

## Desinstalar

```powershell
scoop uninstall phpv      # si lo instalaste con Scoop
```

Después borra la carpeta de phpv (`%LOCALAPPDATA%\phpv` por defecto), quita sus carpetas `bin` y `current` del `PATH` de tu usuario, y borra la variable de usuario `PHPV_HOME` que guardó `phpv setup`.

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
