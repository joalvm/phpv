---
name: go-architecture
description: Feature-first layout of phpv's Go code, with the package map, which package may import which, and how a package splits into small files by use case and concern. Use when creating a package or a file, moving code, adding an import between phpv packages, or when a file or package outgrows its limits.
---

# Go architecture

phpv is organized **feature-first**: each user-facing capability owns one package with everything it needs, its use cases, its commands and its messages. One more feature, `screen`, shows them all in the terminal. Shared mechanics live in **base packages** below the features. `internal/app` sits on top and `cmd/phpv/main.go` wires everything.

A reader finds code by asking "which feature is this?", then "which use case?". The package answers the first question, the file name the second.

## Package map

Every package lives under `internal/`, so nothing outside phpv can import it.

| Package | Kind | Owns |
|---|---|---|
| `cmd/phpv` | entry | `main`: builds the concrete dependencies and runs `app`. Nothing else. |
| `app` | top | Root command, global flags, the dependency struct, opening the screen when there are no arguments. |
| `versions` | feature | install, update, use, uninstall, list, current. |
| `phpini` | feature | Layers, merge, render, hash, import, the apply path, `ext` and `ini` commands. |
| `composer` | feature | `composer.phar`, the launcher, `composer install` and `update`, reading what a project asks for and Composer's version constraints. |
| `project` | feature | `phpv sync`: the PHP and the extensions that a project asks for against the ones it has, and the choice of both. |
| `setup` | feature | `phpv setup`: user `PATH`, `PHPV_HOME`, launcher copy, migration from the PowerShell phpv. |
| `doctor` | feature | `phpv doctor` checks. |
| `selfupdate` | feature | `phpv self-update`. |
| `screen` | feature UI | The full screen of `phpv`: its frame, what its tabs share, and the tabs Versions, Composer and Diagnosis. |
| `screen/config` | feature UI | The tabs Extensions and Settings: what each PHP uses, the scope, and the changes that wait to be saved. |
| `screen/list` | feature UI | The list that the tabs share: rows in sections, the cursor, the scrolling, the search and the text of the row. |
| `screen/window` | feature UI | What the two windows of phpv share: the change under way, the messages and questions, the keys, the footer, the box and the scrolling. |
| `screen/syncwindow` | feature UI | The window of `phpv sync`. |
| `home` | base | `PHPV_HOME` paths, the lock, atomic writes, staging and set-aside folders. |
| `phpbuild` | base | The downloads.php.net index, the build of each patch, its checksum. |
| `download` | base | Every HTTP download: timeout, retries with backoff, proxy, SHA-256 check, write to a temporary file. |
| `phpexec` | base | Running a version's `php.exe`: `-m`, `ini_get_all()`, the startup check, and PHP with the console passed through, for the Composer launcher. |
| `platform` | base | Junctions, the user `PATH` in the registry, the VC++ runtime and its installer, PE headers, the user's UI language and editor. |
| `console` | base | Text and `--json` output, questions, the error with its hint, exit codes. |
| `phpmanual` | base | The sections and the one-line descriptions of the PHP manual, in each language. |
| `i18n` | base | Language choice, message lookup, and the translation files of every package, in `locales/<language>/<package>.toml`. |
| `buildinfo` | base | phpv's own version, as the build stamped it, and the rule of a release. |
| `installscript` | script | `install.ps1`, the install script of every release, and the Go tests that run it. phpv does not build it. |
| `conventions` | checks | Tests only: the repository's own rules that no linter covers, run by `go test ./...`. |

The spec's Architecture section explains why each package exists. A new package or a new edge below needs a plan from the orchestrator (`plan-writing` skill).

## Import direction

Imports point down, never sideways at random, never up.

1. **Base packages** import the standard library, third-party modules and other base packages: `home` may import `platform`. A base package never imports a feature or `app`.
2. **Features** import base packages. A feature imports another feature only along these edges, through its exported API:

   | From | May import |
   |---|---|
   | `versions` | `phpini` (regenerate after install and update), `composer` (offer it on install, update it with `phpv update`) |
   | `project` | `versions` (install, update or use the PHP of a project), `phpini` (turn its extensions on), `composer` (read it) |
   | `setup` | `composer`, `phpini` |
   | `doctor` | `versions`, `phpini`, `composer` |
   | `selfupdate` | `composer` (refresh the launcher) |

3. **`screen`** imports the features whose tabs it shows, `versions`, `phpini`, `composer` and `doctor`, `screen/config`, `screen/list`, `screen/window` and base packages. `screen/config` imports `phpini`, `screen/list`, `screen/window` and base packages, `screen/list` only `console` and `i18n`, and `screen/window` only base packages. `screen/syncwindow` imports `project`, `versions`, `phpini`, `composer`, the other subpackages of `screen` and base packages. No feature imports any of them: `app` gives `project` the function that opens its window.
4. **`app`** imports every feature, `screen` and base packages. No package imports `app`.

### Capabilities with one home

Some standard packages hand out a capability that must stay in one place, so it is easy to audit and to fake in tests:

| Capability | Only in | Why |
|---|---|---|
| `os/exec` | `phpexec` (PHP), `platform` (the VC++ installer, the user's editor) | Running a process is where a command injection would happen. |
| `net/http` | `download` | Timeouts, retries, proxy and checksums apply to every download the same way. |
| `syscall`, `unsafe`, `golang.org/x/sys/windows` | `platform` | Windows calls stay behind one boundary that compiles on every OS. |
| `fmt.Print*`, `os.Stdout`, `os.Stderr` | `console`, and `cmd/phpv`, which hands the streams to `app` | Use cases never print, so every client gets the same output rules. |
| `os.Exit` | `cmd/phpv` | Only `main` decides the exit code, after `console` maps the error. |

Tests are exempt, and so are the test doubles of a `<package>test` subpackage: `phpexec/phpexectest` builds a fake `php.exe` with `os/exec`, and `phpbuild/phpbuildtest` serves downloads with `net/http/httptest`.

Two libraries also stay where their job is: cobra only in `app` and in the `commands*.go` files of a feature, and Bubble Tea, Bubbles and Lip Gloss only in `screen` and its subpackages.

depguard and forbidigo in `.golangci.yml` enforce these rules. A cycle means a piece sits in the wrong package: move it down to a base package, or into the one package that uses it. Adding an interface only to break a cycle hides the real problem.

## Inside a feature

A feature package splits by **use case**, one file each, named for what it does. A use case is one user intent with its close variants: turning an extension on, off or back to inherit is one use case, `phpini/extensions.go`, and `ini set`, `unset` and `get` are another, `phpini/settings.go`.

```text
internal/versions/
├── versions.go        package doc, the Service type, its constructor
├── install.go         Install
├── install_test.go
├── update.go          Update
├── update_test.go
├── use.go             Use
├── remove.go          Uninstall and the set-aside cleanup it needs
├── errors.go          sentinel errors and error types of the package
└── commands.go        cobra commands of the feature
```

- **`<package>.go`** holds the package doc comment, the main type and its constructor. A long package doc moves to `doc.go`.
- **Use-case files** hold the logic and never import cobra, Bubble Tea or Lip Gloss. They take a `context.Context` first and return values and errors, never print.
- **`commands.go`** turns flags into use-case calls and prints through `console`. It is the only file of a feature that imports cobra. When it outgrows the file limit, split it per command group: `commands_ext.go`, `commands_ini.go`.
- **`errors.go`** holds the package's error contract: its sentinels and error types.
- **Texts** live in `internal/i18n/locales/<language>/<package>.toml`, one file per package and language, like `locales/es/versions.toml`. The feature's code holds only their keys, `<package>.<name>`, and `app` builds the translator once and hands it down (spec D14).
- **A screen package** splits by concern: `model.go` (state, `New`, `Init`), `update.go`, `view.go`, `keys.go`, `styles.go`, `msgs.go`, and one file per tab as a child model, like `screen/versions.go`. Every I/O runs as a `tea.Cmd` that calls the feature. What a command prints too, like the report of the doctor, the feature draws for both.

## Inside a base package

Same rules, split by concern instead of use case: `home/lock.go`, `home/atomic.go`, `home/paths.go`. Code for one OS goes in files with the OS suffix, `junction_windows.go`, with the other systems in `junction_other.go` under `//go:build !windows`. Test doubles for a base package live in a `<package>test` subpackage, as `net/http/httptest` does: `phpexec/phpexectest` builds the fake `php.exe`, and `phpbuild/phpbuildtest` serves a fake index.

## Dependencies between pieces

- **Concrete in, concrete out.** A constructor takes its dependencies as parameters and returns a concrete type.
- **Interfaces at the consumer.** When a feature needs a seam, for tests or for two implementations, it declares a small unexported interface with only the methods it calls, in the file that uses it.
- **No package state.** No package-level variables except constants, sentinel errors and expressions compiled with `regexp.MustCompile`, and no `init()`. `app` builds every dependency once and passes it down. `gochecknoglobals` and `gochecknoinits` enforce it.

## Splitting packages

How a file splits is in the `go-code-style` skill. A package:

- splits when its doc comment needs "and" for two unrelated jobs;
- merges with another when every caller imports both;
- gets that test when it passes about 15 files or 2,000 lines of code.

A package is named for what it provides. The category names that `go-code-style` bans for files say nothing about a package either, so no package takes them, and `internal/conventions` fails on them.

## Done

The change is placed when every new file sits in the package the map gives its job, its name states its one use case or concern, every new import follows the direction rules, and `go tool golangci-lint run` reports no depguard, forbidigo, size or complexity finding.
