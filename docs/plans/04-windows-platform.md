# Plan 04: Windows platform

## Goal

`internal/platform` gives phpv the Windows pieces the next parts stand on: a junction created or switched in one step, the user `PATH` changed without expanding its `%VARIABLES%`, a file lock between two phpv processes, the linker version and the export table of a PE file, the product version of an executable, and the VC++ runtime check.

Today `internal/platform` holds only the user's UI language. `PHPV_HOME` (part 05) needs the lock and the junction, php.ini rendering (part 07) needs the export table, versions (part 08) needs the junction, the product version and the VC++ check, and setup (part 11) needs the user `PATH`.

Out of scope: downloading and running the VC++ installer, with its signature check and the UAC prompt (part 08); the paths of `PHPV_HOME` (part 05); the user's editor (part 09); any command or user-facing text: `platform` returns errors, and features map them.

## Architecture

- Every piece lives in `internal/platform`, a base package. Windows code sits in `_windows.go` files, with the other systems in `_other.go` files under `//go:build !windows`, so phpv compiles everywhere (`go-architecture`).
- Reading PE files is portable, with `debug/pe`: the same code runs on every system, and its tests run in every CI job.
- The registry key of the user environment is a parameter, so tests write under a throwaway key below `HKCU\Software` and never touch `HKCU\Environment` (spec, Testing).
- `internal/platform/platformtest` holds the PE builder that tests use to write the PE files they read, so no binary enters the repository. The fake PHP builds of later parts use it too.

## Technologies

- Go go1.27.5, from `go.mod`.
- `golang.org/x/sys` v0.51.0, already required: `windows` and `windows/registry`.
- Standard library: `debug/pe`, `context`, `syscall` (the lock on other systems).

## Specification

- Spec `docs/specs/core-and-config.md`: Windows platform (Junction, The user PATH, The VC++ runtime), Errors (Lock), Versions on disk (Installed versions), Rendering php.ini (`extension` or `zend_extension`), Testing.
- Skills: `go-architecture` (Capabilities with one home, Inside a base package), `go-code-style`, `go-testing` (Windows-only tests, Fast tests), `plan-execution`, `git-workflow`.

## Global constraints

- Work in the folder and on the branch the orchestrator gives you, `feat/windows-platform`. A draft pull request is open on it.
- One commit per task, as `git-workflow` says, with the scope `platform`, then `git push`. CI runs on every push: before reporting, read `gh pr checks` of the pull request, and fix any red job, the Linux lint and the macOS tests included.
- Tests never write under `HKCU\Environment`, never change the process environment, and never wait in real seconds (`go-testing`, Fast tests).
- No skill, spec, `AGENTS.md` or README change.

## Libraries before code

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| Junction | Own code over `windows.DeviceIoControl` with `FSCTL_SET_REPARSE_POINT` | Take | The spec's Tools table: about 60 lines, and setting the reparse data of an existing junction switches its target in one step. |
| Junction | A junction library, like `github.com/nyaosorg/go-windows-junction` | Discard | A dependency for 60 lines, and it deletes and recreates the link. |
| Junction | `os.Symlink` on Windows | Discard | A symbolic link needs Developer Mode or administrator rights; a junction needs neither. It stays the choice on other systems. |
| Registry | `golang.org/x/sys/windows/registry` | Take | Official; reads a value raw with its type, and `ExpandString` expands a copy for the comparison. |
| Environment broadcast | `SendMessageTimeoutW` of `user32.dll`, loaded with `windows.NewLazySystemDLL` | Take | `x/sys/windows` v0.51.0 has no wrapper for it, nor `HWND_BROADCAST` or `WM_SETTINGCHANGE`: declare them in the file that uses them. |
| File lock | `windows.LockFileEx`; `syscall.Flock` on other systems | Take | The system releases both when the process ends, as the spec's Lock bullet needs. |
| File lock | A lock library, like `github.com/gofrs/flock` | Discard | A dependency for two system calls. |
| PE headers | `debug/pe` | Take | Standard library; reads the optional header and the sections of PE32 and PE32+. |
| Export table | Own code over `debug/pe` sections | Take | `debug/pe` reads imports, not exports. The export directory is a small fixed layout. |
| Export table | `github.com/saferwall/pe` | Discard | A full PE parser for one table. |
| Product version | `windows.GetFileVersionInfoSize`, `GetFileVersionInfo`, `VerQueryValue` | Take | The same resource the PowerShell phpv read, without parsing resources by hand. |

## Pieces

| Piece | Package, file | Responsibility |
|---|---|---|
| Junction | `internal/platform/junction_windows.go`, `junction_other.go` | Creates a junction, or points an existing one at another folder in one step, and reads its target. |
| User environment | `internal/platform/user_env_windows.go`, `user_env_other.go` | Adds folders to the user `PATH` or removes them, saves a user variable, and broadcasts the change. |
| File lock | `internal/platform/lock_windows.go`, `lock_other.go` | An exclusive lock on a file between processes, waited for until a context ends. |
| PE reading | `internal/platform/pe.go` | The linker version and the exported names of a PE file. |
| PE builder | `internal/platform/platformtest/pe.go` | Writes small PE files, with a chosen linker version and exports, for tests. |
| Product version | `internal/platform/product_version_windows.go`, `product_version_other.go` | The product version of an executable's version resource. |
| VC++ runtime | `internal/platform/vcruntime.go`, `system_dir_windows.go`, `system_dir_other.go` | The runtime a `php.exe` needs, the one installed, and whether it is enough. |

## Tasks

### [x] Task 1: the junction

**Goal:** phpv can point a junction at a version folder, and switch it to another, without the link ever missing.

**Delivery:**

- `SetJunction(link, target string) error`: when `link` is missing, creates a junction to `target`; when `link` is a junction, rewrites its target in place, in one step. `target` must be an absolute path to an existing folder. When `link` is a real folder, a file or a symbolic link, it returns a `*NotJunctionError` with the path and touches nothing.
- `ReadJunction(link string) (string, error)`: the target of the junction. A missing `link` is an error that matches `fs.ErrNotExist`; anything but a junction is a `*NotJunctionError`.
- On other systems, the same contract with a symbolic link, switched by creating a new link beside it and renaming it over the old one.

**Tests:** create, then switch three times, and read the target each time. While one goroutine switches the junction many times, another stats the link in a loop and never sees it missing. A target with spaces and non-ASCII letters. A relative target, a missing target and a target that is a file are errors that create nothing. A real folder, with a file inside, at `link` stays untouched and returns `*NotJunctionError`. Windows cases sit in `junction_windows_test.go`, and the symbolic link cases in `junction_other_test.go`.

**Do not:** decide where the junction lives or which version it points to (parts 05 and 08); remove junctions.

**Close:** touched checks on `./internal/platform/...`, then the full checks of `AGENTS.md` once, with the task marked.

```check
file internal/platform/junction_windows.go
file internal/platform/junction_other.go
tested internal/platform/junction_windows.go
tested internal/platform/junction_other.go
matches internal/platform/junction_windows.go /^func SetJunction\(link, target string\) error/
matches internal/platform/junction_windows.go /^func ReadJunction\(link string\) \(string, error\)/
```

### [x] Task 2: the user PATH

**Goal:** phpv can put folders at the front of the user `PATH`, or take them out, as the spec's steps say, without expanding the variables of the other entries.

**Delivery:**

- `UserEnv`, built by `NewUserEnv(subkey string)` for a key below `HKEY_CURRENT_USER`. The constant `UserEnvironmentKey`, `Environment`, is the key of production.
- `(UserEnv) PrependPath(dirs ...string) (bool, error)` follows The user PATH, steps 1 to 4: it reports whether it wrote. `(UserEnv) RemoveFromPath(dirs ...string) (bool, error)` takes out every entry that names one of the folders, with the same comparison, and keeps the rest raw and in order.
- `(UserEnv) SetVariable(name, value string) error` saves a user variable, for `PHPV_HOME`.
- `BroadcastEnvironmentChange() error` sends `WM_SETTINGCHANGE` with `Environment` to every top-level window, with a timeout, so no hung window blocks phpv.
- On other systems, every method and `BroadcastEnvironmentChange` return an error that matches `errors.ErrUnsupported`.

**Tests**, under a throwaway key created and deleted by each test: a missing `Path` value; empty entries dropped; `%USERPROFILE%\bin` kept raw; the folders go to the front in the order given; an entry that differs only in case, in a trailing `\`, or that is written with a variable, like `%TEMP%\x` for the expanded `x` folder, counts as present, and nothing is written; a `Path` stored as `REG_SZ` is written back as `REG_EXPAND_SZ`; remove of a missing folder writes nothing; folders with spaces and non-ASCII letters. `BroadcastEnvironmentChange` returns without error.

**Do not:** read or write the machine `PATH`; find other `php.exe` in the `PATH` (part 13); decide which folders phpv adds (part 11).

**Close:** touched checks on `./internal/platform/...`, then the full checks once, with the task marked.

```check
file internal/platform/user_env_windows.go
file internal/platform/user_env_other.go
tested internal/platform/user_env_windows.go
matches internal/platform/user_env_windows.go /^func \(\w+ UserEnv\) PrependPath\(dirs \.\.\.string\) \(bool, error\)/
matches internal/platform/user_env_windows.go /^func \(\w+ UserEnv\) RemoveFromPath\(dirs \.\.\.string\) \(bool, error\)/
matches internal/platform/user_env_windows.go /^func BroadcastEnvironmentChange\(\) error/
```

### [x] Task 3: the file lock

**Goal:** two phpv processes never write at the same time: the second one waits for the first, and stops with an error that names the lock when its time runs out.

**Delivery:**

- `LockFile(ctx context.Context, path string) (*FileLock, error)` opens `path`, creating the file when it is missing but never its folder, and takes an exclusive lock on it. While another holder has it, it tries again until `ctx` ends, then returns a `*LockBusyError` with the path, which matches the error of `ctx` through `errors.Is`.
- `(*FileLock) Unlock() error` releases the lock and closes the file.
- Windows: `LockFileEx`. Other systems: `flock`. Both are released by the system when the process ends.

**Tests:** a second lock on the same path, in the same process, waits until the first unlocks; with a deadline of a few milliseconds it returns `*LockBusyError` naming the path, and `errors.Is` matches `context.DeadlineExceeded`. A lock in a missing folder is an error. A path with spaces and non-ASCII letters. A helper process, the test binary started again, takes the lock and is killed: the next `LockFile` succeeds at once. Unlock twice is an error, not a panic.

**Do not:** choose the 10-second wait or the lock's path (part 05).

**Close:** touched checks on `./internal/platform/...`, then the full checks once, with the task marked.

```check
file internal/platform/lock_windows.go
file internal/platform/lock_other.go
tested internal/platform/lock_windows.go
tested internal/platform/lock_other.go
matches internal/platform/lock_windows.go /^func LockFile\(ctx context\.Context, path string\) \(\*FileLock, error\)/
```

### [x] Task 4: reading PE files

**Goal:** phpv can tell a Zend extension from a normal one by its exports, and read the linker version of an executable, on any system.

**Delivery:**

- `LinkerVersion`, with `Major` and `Minor`, printed as `14.44`.
- `ReadLinkerVersion(path string) (LinkerVersion, error)`: from the optional header, for PE32 and PE32+.
- `ReadExports(path string) ([]string, error)`: the names of the export table, sorted. A file with no export table returns no names and no error. A file that is not a PE file, or whose tables point outside it, is an error, never a panic.
- `internal/platform/platformtest`: `WritePE` writes a PE32+ file with a chosen linker version and export names, and an option for a PE32 file; it is the only source of PE fixtures.

**Tests:** linker versions 14.44 and 14.51, in PE32 and PE32+; exports `get_module` and `zend_extension_entry`; no export table; a file cut inside each header; `MZ` with a bad PE signature; an export table whose name pointers, or whose count, run outside the file. On Windows, `kernel32.dll` of the system folder exports `CreateFileW` (`pe_windows_test.go`).

**Do not:** decide `extension=` or `zend_extension=` (part 07); read resources.

**Close:** touched checks on `./internal/platform/...`, then the full checks once, with the task marked.

```check
file internal/platform/pe.go
tested internal/platform/pe.go
file internal/platform/platformtest/pe.go
tested internal/platform/platformtest/pe.go
matches internal/platform/pe.go /^func ReadExports\(path string\) \(\[\]string, error\)/
matches internal/platform/pe.go /^func ReadLinkerVersion\(path string\) \(LinkerVersion, error\)/
```

### [x] Task 5: the product version and the VC++ runtime check

**Goal:** phpv can read the patch of an installed PHP without running it, and tell whether the installed VC++ runtime is enough for it.

**Delivery:**

- `ReadProductVersion(path string) (string, error)`: the `ProductVersion` string of the version resource, like `8.5.13`. A file without a version resource is an error. On other systems, an error that matches `errors.ErrUnsupported`.
- `SystemDir() (string, error)`: the Windows system folder, `System32` for the 64-bit phpv. On other systems, `errors.ErrUnsupported`.
- `CheckVCRuntime(phpExe, systemDir string) (VCRuntime, error)` follows The VC++ runtime, steps 1 to 4: `VCRuntime` holds `Needed`, the runtime `php.exe` needs; `Installed`, the linker version of `vcruntime140.dll` in `systemDir`, zero when the file is missing; and `Enough`. A missing `php.exe`, or a file that is not a PE file, is an error.

**Tests:** with `platformtest.WritePE`: PHP 14.44 with runtime 14.44 is enough; PHP 14.51 with runtime 14.50 is enough; PHP 14.51 with runtime 14.44 is not; runtime 15.0 for PHP 14.44 is not; a missing DLL gives a zero `Installed` and not enough; a broken DLL is an error. On Windows, `ReadProductVersion` of `cmd.exe` in `SystemDir()` returns a dotted version, and the test binary itself, which has no version resource, returns an error (`product_version_windows_test.go`).

**Do not:** download or run the installer, ask the user, or print anything (part 08).

**Close:** touched checks on `./internal/platform/...`, then the full checks once, with the task marked.

```check
file internal/platform/product_version_windows.go
file internal/platform/product_version_other.go
tested internal/platform/product_version_windows.go
file internal/platform/vcruntime.go
tested internal/platform/vcruntime.go
matches internal/platform/vcruntime.go /^func CheckVCRuntime\(phpExe, systemDir string\) \(VCRuntime, error\)/
file internal/platform/system_dir_windows.go
tested internal/platform/system_dir_windows.go
```

## Debts

- On macOS, a stat that follows the symbolic link while `SetJunction` renames a new link over it can fail with EINVAL (seen in CI): the link never goes missing, but a process that starts PHP through it at that moment fails. Sub-project 4 decides whether other systems need another switch.
- `internal/platform` now holds 17 non-test files, past the about 15 at which `go-architecture` asks whether a package splits, and its package comment speaks only of calls to the operating system, while `pe.go` and `vcruntime.go` read files with `debug/pe` on every system: the review decides whether the comment widens or PE reading gets its own package.
