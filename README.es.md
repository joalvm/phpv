# phpv

Instala versiones de PHP en Windows, cambia la activa y maneja el `php.ini` y Composer de cada versión desde una sola CLI.

> **Estado:** en diseño. Todavía no hay nada que instalar. El diseño está en [docs/specs/core-and-config.md](docs/specs/core-and-config.md), en inglés.

[Read in English](README.md)

## Qué hará

- Instalar, actualizar y cambiar versiones de PHP, una carpeta por versión menor, como `8.5`.
- Manejar `php.ini` en capas: una capa global para todas las versiones y una capa por versión.
- Activar y desactivar extensiones y cambiar ajustes con comandos, o con `phpv config`, una pantalla de terminal que muestra todas las versiones lado a lado.
- Correr Composer siempre con el PHP correcto y mantenerlo al día.
- Activar las extensiones que pide el `composer.json` de tu proyecto, con `phpv ext sync`.

## Licencia

[Apache-2.0](LICENSE). Ver [NOTICE](NOTICE). La licencia no da derechos sobre el nombre «phpv».
