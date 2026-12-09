# phpv

Install PHP versions on Windows, switch the active one, and manage each version's `php.ini` and Composer from one CLI.

> **Status:** in design. Nothing to install yet. Read the design in [docs/specs/core-and-config.md](docs/specs/core-and-config.md).

[Leer en español](README.es.md)

## What it will do

- Install, update and switch PHP versions, one folder per minor version, like `8.5`.
- Manage `php.ini` in layers: one global layer for every version, and one layer per version.
- Turn extensions on and off and change settings with commands, or with `phpv config`, a terminal screen that shows every version side by side.
- Run Composer always with the right PHP, and keep it up to date.
- Turn on the extensions your project's `composer.json` asks for, with `phpv ext sync`.

## License

[Apache-2.0](LICENSE). See [NOTICE](NOTICE). The license gives no rights to the name "phpv".
