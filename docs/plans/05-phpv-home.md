# Plan 05: PHPV_HOME

## Goal

`internal/home` owns the folder where phpv keeps everything, `%LOCALAPPDATA%\phpv` or `PHPV_HOME`: its paths, the lock that lets one writer in at a time, writes that never leave half a file, the installed and the active versions, the staging and set-aside folders of install, update and uninstall, and the cleanup of what an interrupted run left. A folder made by the PowerShell phpv is read where it is.

Today nothing knows where phpv's files live. Rendering `php.ini` (part 07) needs the layer paths, the lock and atomic writes; versions (part 08) needs the version folders, the active version, staging and set-aside folders.

Out of scope: downloading or unzipping a build (parts 06 and 08); rendering `php.ini` and reading layers (part 07); switching `current`, which `phpv use` does through `platform.SetJunction` (part 08); the migration (part 11); any command or user-facing text.

## Architecture

- `internal/home` is a base package (`go-architecture`): it imports `platform` and the standard library, never a feature.
- `Home` is a value built once by `app` from the environment and handed down. It holds the root folder and the lock wait, and every method derives a path from the root, so a test points it at `t.TempDir()`.
- The lock is `platform.LockFile` on `<root>\.lock`, waited for 10 seconds in production and a few milliseconds in tests.
- Code that differs by system stays in `platform`: `home` has no `_windows.go` file. Tests of Windows behavior, like a folder in use, sit in `_windows_test.go` files.

## Technologies

- Go go1.27.5, from `go.mod`.
- `internal/platform` of part 04: `LockFile`, `(*FileLock).Unlock`, `*LockBusyError`, `ReadJunction`, `SetJunction` (tests) and `*NotJunctionError`.
- Standard library: `os`, `path/filepath`, `context`, `crypto/rand`.
- No new module.

## Specification

- Spec `docs/specs/core-and-config.md`: Architecture (PHPV_HOME), Versions on disk (Installed versions, phpv install steps 2 and 4, phpv update step 6, phpv uninstall step 3, Set-aside folders), Errors (No partial state, Lock), Writing safely (step 6).
- Skills: `go-architecture`, `go-code-style` (its `LayerPath` example), `go-testing` (Attacks by piece: Paths; Fast tests), `plan-execution`, `git-workflow`.

## Global constraints

- Work in the folder and on the branch the orchestrator gives you, `feat/phpv-home`. A draft pull request is open on it.
- One commit per task, as `git-workflow` says, with the scope `home`, then `git push`. CI runs on every push: before reporting, read `gh pr checks` of the pull request, and fix any red job, the Linux lint and the macOS tests included.
- No test reads the real `%LOCALAPPDATA%`, sets the process environment, or waits in real seconds.
- No skill, spec, `AGENTS.md` or README change.

## Libraries before code

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| Atomic write | Own code: a temporary file in the same folder, synced, then `os.Rename` | Take | A few lines; `os.Rename` replaces the file in one step on Windows and on POSIX. |
| Atomic write | `github.com/google/renameio/v2` | Discard | Its Windows support is limited, and it is a dependency for a few lines. |
| Random names | `crypto/rand` text | Take | Standard library, for `.old-<minor>-<random>` and temporary names. |
| Lock, junction | `internal/platform` | Take | Part 04 built them for this. |

## Pieces

| Piece | Package, file | Responsibility |
|---|---|---|
| The home | `internal/home/home.go` | `Home`, its root from the environment, and its options. |
| Paths | `internal/home/paths.go` | Every path phpv uses below the root, and the check of a minor version. |
| Lock | `internal/home/lock.go` | One writer at a time, on `<root>\.lock`. |
| Atomic writes | `internal/home/atomic.go` | A file written to a temporary name and renamed over its target. |
| Installed versions | `internal/home/installed.go` | The installed minor versions and the active one. |
| Staging | `internal/home/staging.go` | The staging folder and zip of a version, ready to fill, then renamed into place. |
| Set-aside folders | `internal/home/aside.go` | A version folder renamed aside, and its removal when no process uses it. |
| Cleanup | `internal/home/clean.go` | Removes what earlier runs left in `versions`. |
| Errors | `internal/home/errors.go` | The sentinels and error types of the package. |

## Tasks

### [x] Task 1: the home and its paths

**Goal:** phpv knows its root folder from the environment, and the path of every file it keeps there, with every minor version checked.

**Delivery:**

- `internal/home/home.go`: `Resolve(getenv func(string) string) (string, error)` returns `PHPV_HOME` when it is not empty, made absolute, or `LOCALAPPDATA\phpv`; with neither, an error that names both variables. `New(root string, opts Options) Home`; `Options` holds the lock wait, and its zero value means 10 seconds. `(Home) Root() string`.
- `internal/home/paths.go`: the folders and files of the spec's PHPV_HOME tree: `versions`, `current`, `config`, `config\global.toml`, `bin`, `composer`, `composer\composer.phar` and `.lock`. A method that takes a minor version, like `(Home) VersionPath(minor string) (string, error)` and `(Home) LayerPath(minor string) (string, error)`, checks it first, as the `go-code-style` example does: empty is `ErrEmptyVersion`; anything but `<number>.<number>`, without leading zeros or other characters, is a `*VersionError` with the value. `CompareMinor(a, b string) int` orders minor versions as numbers.
- `internal/home/errors.go` holds those errors.

**Tests:** `PHPV_HOME` relative, absolute, with spaces and non-ASCII letters; `LOCALAPPDATA` only; neither. Minor versions `8.5`, `8.0`, `10.0` and `7.4` pass; `8`, `8.5.1`, `08.5`, `8.05`, `8.x`, ` 8.5`, `8.5\..\x` and `../8.5` fail with `*VersionError`. `CompareMinor` puts 8.10 after 8.9. Every path stays below the root.

**Do not:** create any folder (tasks 2 to 5); read the registry.

**Close:** touched checks on `./internal/home/...`, then the full checks of `AGENTS.md` once, with the task marked.

```check
file internal/home/home.go
tested internal/home/home.go
file internal/home/paths.go
tested internal/home/paths.go
file internal/home/errors.go
matches internal/home/paths.go /^func \(\w+ Home\) LayerPath\(minor string\) \(string, error\)/
```

### [x] Task 2: the lock and atomic writes

**Goal:** two phpv commands never write at the same time, and no write ever leaves half a file.

**Delivery:**

- `internal/home/lock.go`: `(Home) Lock(ctx context.Context) (*Lock, error)` creates the root folder when it is missing, then takes `platform.LockFile` on `.lock`, waiting up to the lock wait of `Options`. When the wait runs out, it returns a `*LockedError` with the path of the lock. `(*Lock) Release() error`.
- `internal/home/atomic.go`: `WriteFile(path string, data []byte) error` writes `data` to a temporary file in the folder of `path`, syncs it, and renames it over `path` in one step. On any failure it removes the temporary file and leaves `path` as it was, and the error names `path`.

**Tests:** a second `Lock` waits while the first is held and gets it after `Release`; with a wait of a few milliseconds it returns `*LockedError` naming the lock; a root that does not exist yet is created. `WriteFile` replaces an existing file; leaves no temporary file behind, after success or failure; fails without touching `path` when its folder is missing; and keeps the old content when the target is held open without delete sharing, on Windows (`atomic_windows_test.go`).

**Do not:** take the lock inside any other method of `home`: the caller decides what the lock covers.

**Close:** touched checks on `./internal/home/...`, then the full checks once, with the task marked.

```check
file internal/home/lock.go
tested internal/home/lock.go
file internal/home/atomic.go
tested internal/home/atomic.go
matches internal/home/lock.go /^func \(\w+ Home\) Lock\(ctx context\.Context\) \(\*Lock, error\)/
```

### [x] Task 3: installed and active versions

**Goal:** phpv can list the installed versions and tell the active one, in its own folder or in one made by the PowerShell phpv.

**Delivery:** `internal/home/installed.go`:

- `(Home) Installed() ([]string, error)`: the folders of `versions` whose names are minor versions, sorted as numbers. A missing `versions` folder is no version and no error. `.tmp-*` and `.old-*` folders, files, and folders with other names are ignored.
- `(Home) Active() (string, error)`: the minor version `current` points to, by its target's folder name. No `current` is `""` and no error. A `current` that is not a junction returns the `*platform.NotJunctionError`. A junction whose target is not `versions\<minor>` of this root, with a valid minor version, is a `*TargetError` with the link and its target.

**Tests:** a tree like the PowerShell phpv's: `versions\8.4`, `versions\8.5`, `current` pointing at `versions\8.5`, and `composer\composer.phar` with its old launchers; `Installed` gives `8.4, 8.5` and `Active` gives `8.5`. Also: `8.10` sorts after `8.9`; `.tmp-8.5`, `.old-8.4-abc`, a file named `8.3` and a folder `latest` are ignored; `current` as a real folder; `current` pointing outside `versions`, and at `versions\latest`. On Windows (`installed_windows_test.go`), a junction whose target spells the root in another case is still the active version. Junction cases use `platform.SetJunction`, and run on every system, since part 04 gives other systems a symbolic link with the same contract.

**Do not:** read the patch of a version (part 08, with `platform.ReadProductVersion`); switch `current` (part 08).

**Close:** touched checks on `./internal/home/...`, then the full checks once, with the task marked.

```check
file internal/home/installed.go
tested internal/home/installed.go
matches internal/home/installed.go /^func \(\w+ Home\) Installed\(\) \(\[\]string, error\)/
matches internal/home/installed.go /^func \(\w+ Home\) Active\(\) \(string, error\)/
```

### [x] Task 4: staging a version

**Goal:** install and update can fill a version in a folder of its own and put it in place in one step, and a failure leaves nothing behind.

**Delivery:** `internal/home/staging.go`: `(Home) NewStaging(minor string) (Staging, error)` follows the spec's phpv install, step 4.1: it removes a staging folder and zip that an interrupted run left for that minor version, then creates `versions\.tmp-<minor>`. A `Staging` gives the path of its folder and of its zip, `versions\.tmp-<minor>.zip`. `(Staging) Commit() error` deletes the zip and renames the folder to `versions\<minor>`; when that folder exists, it fails with an error that names it and changes nothing. `(Staging) Discard() error` removes the folder and the zip.

**Tests:** a fresh staging; one that replaces the leftovers of an interrupted run; commit into a free name; commit when the version folder exists; discard after a failure; a root with spaces and non-ASCII letters; an invalid minor version.

**Do not:** download, unzip or render anything (parts 06, 07 and 08); set the old folder aside (task 5).

**Close:** touched checks on `./internal/home/...`, then the full checks once, with the task marked.

```check
file internal/home/staging.go
tested internal/home/staging.go
matches internal/home/staging.go /^func \(\w+ Home\) NewStaging\(minor string\) \(Staging, error\)/
```

### [x] Task 5: set-aside folders and cleanup

**Goal:** update and uninstall can take a version folder out of the way while a `php.exe` still runs from it, and every command removes what earlier runs left once no process uses it.

**Delivery:**

- `internal/home/aside.go`: `(Home) SetAside(minor string) (Aside, error)` renames `versions\<minor>` to `versions\.old-<minor>-<random>`. When Windows refuses the rename, as when a process has its current folder inside it, it returns an `*InUseError` with the path. `(Aside) Remove() (bool, error)` follows Set-aside folders, steps 2 and 3: it deletes the `.exe` files first, and stops at the first one Windows refuses, leaving the rest intact and returning `false`; otherwise it deletes the rest and returns `true`.
- `internal/home/clean.go`: `(Home) Clean() ([]string, error)` removes, the same way, every `.old-*` folder of `versions`, and every entry of `versions` whose name starts with `.tmp-`: staging folders, their zips, and the temporary files of `download.File`, named `.tmp-<file>-<random>`. It returns the set-aside folders still in use, and is no error when `versions` is missing.

**Tests:** set aside and remove a free folder; set aside a missing version is an error matching `fs.ErrNotExist`. On Windows (`aside_windows_test.go`, `clean_windows_test.go`): a helper process, started with its current folder inside the version folder, makes `SetAside` return `*InUseError`; a helper program running from a set-aside folder makes `Remove` return `false` and keeps its files; once the helper is killed, `Clean` removes the folder. Everywhere: `Clean` removes leftovers of several minor versions at once, and keeps version folders, `current` and `config`.

**Do not:** take the lock (the caller does); decide what an update or uninstall prints (part 08).

**Close:** touched checks on `./internal/home/...`, then the full checks once, with the task marked.

```check
file internal/home/aside.go
tested internal/home/aside.go
file internal/home/clean.go
tested internal/home/clean.go
matches internal/home/aside.go /^func \(\w+ Aside\) Remove\(\) \(bool, error\)/
matches internal/home/clean.go /^func \(\w+ Home\) Clean\(\) \(\[\]string, error\)/
```

### [ ] Task 6: every leftover, and a cancelled wait

**Goal:** the next run removes every `.tmp-*` file that an interrupted write left anywhere phpv writes, and a caller that cancels its wait for the lock gets its own cancellation, not a busy lock.

**Delivery:**

- `(Home) Clean` also removes every entry whose name starts with `.tmp-` in `config`, `composer` and `bin`, and in each version folder of `versions`, as the spec's Errors (No partial state) asks. A missing folder is no error.
- `(Home) Lock` returns a `*LockedError` only when its own wait runs out. When the caller's context ends first, it returns an error that names the lock and wraps the context's error, and that is not a `*LockedError`.

**Tests:** `.tmp-global.toml-x` in `config`, `.tmp-php.ini-x` in `versions\8.5`, `.tmp-composer.phar-x` in `composer` and `.tmp-phpv.exe-x` in `bin` are removed, while `global.toml`, `php.ini` and `composer.phar` beside them stay; missing `config`, `composer` and `bin` folders are no error; a caller that cancels during the wait gets an error that matches `context.Canceled` and is no `*LockedError`; a wait that runs out is still a `*LockedError`.

**Do not:** remove an entry whose name does not start with `.tmp-`; touch `current`.

**Close:** touched checks on `./internal/home/...`, then the full checks once, with the task marked.

```check
matches internal/home/clean.go /ConfigDir\(\)/
matches internal/home/clean.go /ComposerDir\(\)/
matches internal/home/clean.go /BinDir\(\)/
```

## Debts

- `Clean` looks only at `versions`, as task 5 asks, but the spec's Errors (No partial state) wants every `.tmp-*` that an interrupted run left removed on the next run: a `.tmp-<file>-<random>` that `WriteFile` leaves when its process is killed between the write and the rename, in `config`, beside `php.ini` in a version folder, or in `composer`, stays. Parts 07 and 10, which write there, or a wider `Clean`, decide who removes it.
