# phpv

**Versiones de PHP en Windows, sin dolores de cabeza con `php.ini`.**

phpv instala las compilaciones oficiales de PHP y cambia la versión activa en todas las terminales y en tu IDE a la vez. Además maneja `php.ini` por ti: activas una extensión una vez y todas las versiones la tienen. Composer corre siempre con el PHP correcto.

[Read in English](README.md)

> [!NOTE]
> phpv está en desarrollo: espera cambios antes de la 1.0. El diseño está en [docs/specs/core-and-config.md](docs/specs/core-and-config.md), en inglés.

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

## Por qué phpv

Si programas PHP en Windows, conoces estos:

- **`ext-gd * -> it is missing from your system`.** Composer pide una extensión, y buscas el `php.ini` correcto y la línea que hay que descomentar.
- **Las versiones se separan.** Ajustas `memory_limit` en 8.4, cambias a 8.5 y vuelve a 128M.
- **El PHP equivocado.** Otro `php.exe` está antes en tu `PATH`, y Composer lo usa sin avisar.
- **Stacks pesados.** XAMPP, Laragon o Herd traen un servidor web, servicios o un instalador que no pediste.

phpv resuelve cada uno. Es un solo binario chico, sin servicios y sin permisos de administrador.

## Qué hace

- **Compilaciones oficiales.** Instala el último parche de cualquier versión menor de PHP desde [downloads.php.net](https://downloads.php.net/~windows/releases/), comprobado contra su SHA-256.
- **Un cambio, en todas partes.** `phpv use 8.4` cambia PHP en cada terminal abierta, en tu IDE y en Composer, al instante.
- **`php.ini` en capas.** Una capa global para todas las versiones, y una capa por versión para las excepciones. phpv escribe `php.ini` por ti, y comprueba que PHP arranque antes de guardar.
- **Extensiones con un comando.** `phpv ext enable gd`, o `phpv ext disable xdebug --php 8.4`.
- **Tu proyecto le dice a phpv qué necesita.** `phpv ext sync` lee `composer.json` y `composer.lock`, y activa cada extensión que falta.
- **Una pantalla de configuración.** `phpv config` muestra cada extensión y cada ajuste de todas las versiones, lado a lado, y los cambia con una tecla.
- **Composer, bien hecho.** phpv instala y actualiza Composer, y lo arranca con el PHP correcto en cmd, PowerShell y Git Bash.
- **`phpv doctor`.** Encuentra otro PHP u otro Composer que compite en tu `PATH`, el runtime de Visual C++ que falta, un `php.ini` editado a mano o una extensión que tu proyecto necesita.
- **Español e inglés.** phpv habla el idioma de tu sistema.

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
phpv list --remote        las versiones que puedes instalar, y cuáles tienen un parche nuevo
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

`phpv ext sync` también nombra las extensiones que ninguna build de PHP trae: esas vienen de PECL.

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

## Contribuir

Los issues y los pull requests son bienvenidos. Tu primer pull request te pide firmar el [CLA](CLA.md), una sola vez: conservas el copyright de tu trabajo, y el proyecto puede cambiar su licencia más adelante. Quien participa sigue el [Código de conducta](CODE_OF_CONDUCT.md). [CONTRIBUTING.md](CONTRIBUTING.md) dice qué necesita una contribución, y quien contribuye, persona o agente, empieza por [AGENTS.md](AGENTS.md); todos en inglés.

## Licencia

[Apache-2.0](LICENSE). Copyright 2026 Alejandro Vilchez. Ver [NOTICE](NOTICE).

La licencia no cubre el nombre «phpv»: ver [TRADEMARKS.md](TRADEMARKS.md), en inglés.
