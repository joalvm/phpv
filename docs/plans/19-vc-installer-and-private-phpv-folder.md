# 19. The VC++ installer and a private phpv folder

**Goal:** the one step of phpv that asks for administrator rights runs only Microsoft's installer of the Visual C++ Redistributable, and the user learns when another account of the machine can change what phpv runs. Today phpv checks the signature of the installer and then runs the path, so a program that replaces the file between the two runs elevated; any program that Microsoft signed passes the check; `platform.NewUserEnv("")` opens the root of `HKCU`; and a `PHPV_HOME` that the user created at the root of a drive, where Windows lets every signed-in account write, is used as it is and nothing says so.

**What stays out:** Authenticode signing of phpv ([Q4 of the spec](../specs/core-and-config.md#open-questions)). Changing the access list of a folder that exists: phpv reports it and gives the command, and the user runs it. Reading the access list of what `PHPV_HOME` holds, of its parents, or its owner. A revocation check of the signature.

## Architecture

- **Windows calls stay in `internal/platform`,** each in a `_windows.go` file with its `_other.go` twin, so Linux and macOS compile. `internal/versions` and `internal/doctor` take them as functions of their `Options`, as they take `VerifySignature`, `RunElevated` and `CheckVCRuntime` today, so their tests stand in for Windows.
- **The installer steps stay in `runSigned`** of `internal/versions/vc_runtime.go`: hold the file, check its signature, check that it is the Redistributable, run it, release it. The folder of the installer is deleted after the release, as today.
- **The new doctor check is one more file of `internal/doctor`,** last in `Service.Run`, with its texts in `doctor.toml`.

## Technologies

- Go 1.27.5.
- `golang.org/x/sys` v0.51.0, already a module of phpv: its package `windows`.
- No new module.

## Specification

The executor reads these before the first task:

- `docs/specs/core-and-config.md`: [The VC++ runtime](../specs/core-and-config.md#the-vc-runtime), steps 6 to 8; [The user PATH](../specs/core-and-config.md#the-user-path), its last paragraph; the `home_access` row and the paragraph "The phpv folder" of [Versions](../specs/core-and-config.md#versions); and [PHPV_HOME](../specs/core-and-config.md#phpv_home). They hold every contract of this plan.
- The skills `plan-execution`, `go-architecture`, `go-code-style`, `go-testing` and `git-workflow`.

## Global constraints

- One commit per task, on one branch, in the order of the tasks.
- Tests run with `GOMAXPROCS=6 go test -p 2`, never two suites at once.
- Part 16 is built first. The executor reads `internal/versions` and `internal/platform` as part 16 left them.
- No test runs the real installer of the Redistributable, and no test changes the access list of a folder outside `t.TempDir()`.
- A test that needs an elevated process calls `skipUnlessElevated` of `internal/platform/elevate_windows_test.go`: CI runs elevated, a developer's terminal does not.
- Every new text has its key in `internal/i18n/locales/en` and `internal/i18n/locales/es`, in the same commit.

## Sourced facts

- **`os.Open` does not hold a file.** In Go 1.27.5, `syscall.Open` opens a file shared for reading and writing (`src/syscall/syscall_windows.go`, line 395: `sharemode := uint32(FILE_SHARE_READ | FILE_SHARE_WRITE)`), so another program can still write a file that `os.Open` holds. The hold of this plan is its own call of `windows.CreateFile` with `FILE_SHARE_READ` alone.
- **A held program starts.** On 2026-12-14, on Windows 11 build 26300, with PowerShell 7.6.11: a program held open for reading, shared for reading only, started through `CreateProcess` and through `ShellExecute`; and Windows refused to write it, to delete it, to rename it, and to rename its folder.
- **The version resource of the installer.** On 2026-12-14, `VC_redist.x64.exe` 14.51.36247.0 had `OriginalFilename` `VC_redist.x64.exe`, `InternalName` `setup`, and the signer `Microsoft Corporation`.
- **A system program answers from its language file.** On the same machine, the version resource of `cmd.exe` of the system folder gave `OriginalFilename` `Cmd.Exe.MUI`.
- **The access list of the root of a drive.** On the same machine, `icacls C:\` listed `BUILTIN\Administrators:(OI)(CI)(F)`, `NT AUTHORITY\SYSTEM:(OI)(CI)(F)`, `BUILTIN\Users:(OI)(CI)(RX)`, and `NT AUTHORITY\Authenticated Users` with `(OI)(CI)(IO)(M)` and `(AD)`: a folder created there inherits the right to modify for every signed-in account.
- **The fix.** The `icacls` command of the spec, run on a folder that Everyone and Authenticated Users could modify, ended with exit code 0 and left the access list `D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;<user>)`.
- **`golang.org/x/sys/windows` v0.51.0** has `GetNamedSecurityInfo`, `(*SECURITY_DESCRIPTOR).DACL`, `GetAce`, `ACL.AceCount`, `ACCESS_ALLOWED_ACE`, `(*SID).LookupAccount` and `Token.GetTokenUser` (read in the module cache on 2026-12-14).

## Questions the executor answers first

Nobody checked these two. Each is answered before the first line of its task:

1. **Task 1: does a held program start elevated?** The fact above covers a plain start, not the elevated start of `platform.RunElevated`. The test of task 1 that runs a held copy of `cmd.exe` through `RunElevated` answers it, in an elevated terminal or in CI. If Windows refuses that start, the executor stops and reports to the orchestrator: the spec's rule cannot be built as written.
2. **Task 2: what `OriginalFilename` do the three links serve?** Only 14.51 was read. The executor downloads the installer from each of the three links of step 6 of [The VC++ runtime](../specs/core-and-config.md#the-vc-runtime) into a folder outside the repository, reads its `OriginalFilename` without running it, and deletes it. If any is not `VC_redist.x64.exe`, whatever the case, the executor stops and reports the three values to the orchestrator: the rule would refuse a real installer.

## Libraries before code

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| Holding the installer | `windows.CreateFile` of `golang.org/x/sys/windows` v0.51.0, BSD-3-Clause, published 2026-12-02 (`proxy.golang.org`, read on 2026-12-14) | Use it | Already a module, and the latest. `os.Open` shares writing, as the sourced facts say. |
| `OriginalFilename` | `windows.GetFileVersionInfo` and `windows.VerQueryValue` of the same module, which `internal/platform/product_version_windows.go` already calls | Use it | The reader of `ProductVersion` reads the same resource. |
| The access list of a folder | `windows.GetNamedSecurityInfo`, `GetAce` and `LookupAccount` of the same module | Use it | The module has every call the check needs. |
| The same | Running `icacls` and reading its output | Not used | Its output changes with the language of Windows, and a check of the doctor starts no program for what one call answers. |

No task adds a Go module.

## Pieces

| Piece | Package and file | What it does |
|---|---|---|
| `HoldFile` | `internal/platform/hold_windows.go`, `internal/platform/hold_other.go` | Keeps a file open so that no program writes, deletes or renames it. |
| `ReadOriginalFilename` | `internal/platform/original_filename_windows.go`, `internal/platform/original_filename_other.go` | Reads the `OriginalFilename` of the version resource of a file. |
| `Options.HoldFile`, `Options.OriginalFilename`, the outcome `not_the_runtime` | `internal/versions/versions.go`, `internal/versions/vc_runtime.go` | Hold the installer, and refuse one that is not the Redistributable. |
| `ErrNoUserEnvKey` | `internal/platform/user_env.go` | The error of a user environment with no key. |
| `Account`, `FolderAccess`, `ReadFolderAccess` | `internal/platform/folder_access.go`, `internal/platform/folder_access_windows.go`, `internal/platform/folder_access_other.go` | Read which other accounts can change a folder. |
| The check `home_access` | `internal/doctor/home_access.go` | Reports a phpv folder that other accounts can change, with the command that fixes it. |

## Tasks

### [x] Task 1: the installer that runs is the file that phpv checked

**Goal:** from before its signature check until it ends, no other program can replace the installer of the VC++ runtime.

**Delivery:**

- `internal/platform/hold_windows.go` holds `HoldFile(path string) (io.Closer, error)`. It opens the file for reading, shared for reading only, and returns what releases it. A file that does not exist gives an error that matches `fs.ErrNotExist`. A file that another handle has open for writing cannot be held: an error.
- `internal/platform/hold_other.go` holds the same function, which returns an error that matches `errors.ErrUnsupported`, as `ReadProductVersion` does there.
- `Options` of `internal/versions/versions.go` gains `HoldFile func(path string) (io.Closer, error)`. `Deps` of `internal/app/app.go` gains the same field and hands it over, and `cmd/phpv/main.go` fills it with `platform.HoldFile`.
- **The order in `runSigned`:** hold the installer; check its signature; run it; release it. The release comes after the run returns, or after a check refuses the file, and before the folder of the installer is deleted.
- **An installer that cannot be held** is not checked and not run: the outcome is `failed`.
- **A release that fails** changes no outcome.

**Tests:**

- in `internal/platform/hold_windows_test.go`, on a copy of `cmd.exe` of the system folder in `t.TempDir()`, while it is held: opening it for writing, deleting it, renaming it and renaming its folder each fail; reading it works; starting it with `os/exec` works and returns its exit code. After the release, each of the four works;
- the same held copy through `RunElevated`, with `skipUnlessElevated`: it returns the exit code (question 1);
- a missing file, and a file that the test holds open for writing: the errors above;
- in `internal/platform/hold_other_test.go`: the error matches `errors.ErrUnsupported`;
- in `internal/versions/vc_runtime_test.go`, with a fake hold that records: the hold comes before the signature check; the release comes after the run and before the folder is deleted; an installer whose signature is refused is released and not run; a hold that fails gives `failed` with no signature check and no run; the folder of the installer is gone after every outcome.

**Do not:** change `VerifySignature` or `RunElevated`. Do not move the installer out of the folder that `installVCRuntime` creates. Do not hold any other file of phpv.

**Close:** the touched checks of `./internal/platform/...`, `./internal/versions/...`, `./internal/app/...` and `./cmd/...`, and the full checks.

**Check:**

```check
tested internal/platform/hold_windows.go
tested internal/platform/hold_other.go
matches internal/versions/versions.go /HoldFile +func\(/
contains internal/app/app.go "HoldFile"
contains cmd/phpv/main.go "platform.HoldFile"
```

### [x] Task 2: only the installer of the Redistributable runs

**Goal:** a file that Microsoft signed and that is another program is deleted without running.

**Delivery:**

- `internal/platform/original_filename_windows.go` holds `ReadOriginalFilename(path string) (string, error)`: the `OriginalFilename` string of the version resource of the file, in the language that the resource lists first, as `ReadProductVersion` reads `ProductVersion`. A file without a version resource, or without that string, is an error. A missing file gives an error that matches `fs.ErrNotExist`. How the two readers share their code is the executor's choice; `ReadProductVersion` keeps its results.
- `internal/platform/original_filename_other.go` holds the same function, which returns an error that matches `errors.ErrUnsupported`.
- `Options` of `internal/versions/versions.go` gains `OriginalFilename func(path string) (string, error)`. `Deps` of `internal/app/app.go` gains the same field and hands it over, and `cmd/phpv/main.go` fills it with `platform.ReadOriginalFilename`.
- **The second check of `runSigned`,** after the signature and before the run: the `OriginalFilename` of the installer is `VC_redist.x64.exe`, whatever the case. Any other name, and a name that cannot be read, give the new outcome `not_the_runtime`: the file is not run, and it is deleted with its folder, as for `bad_signature`.
- **The outcome `not_the_runtime`** behaves as `bad_signature` everywhere else: it ends the offer with no other link, its line goes to stderr, and a runtime that still does not serve PHP stops `phpv install` and `phpv update` with `vc_runtime_missing`. With `--json`, the `outcome` of `vc_runtime` is `not_the_runtime`.
- New key `versions.vc_not_the_runtime`: it tells the user that the file is signed by Microsoft but is not the installer of the Visual C++ Redistributable, and that phpv deleted it without running it.

**Tests:**

- in `internal/platform/original_filename_windows_test.go`: `cmd.exe` of the system folder gives a name that starts with `cmd.exe`, whatever the case; a text file is an error; a missing file matches `fs.ErrNotExist`;
- in `internal/platform/original_filename_other_test.go`: the error matches `errors.ErrUnsupported`;
- in `internal/versions`: an installer whose `OriginalFilename` is `Cmd.Exe.MUI` gives `not_the_runtime`, with no run, no request of the next link and no folder left; `vc_redist.X64.EXE` runs; a name that cannot be read gives `not_the_runtime`; an unsigned file gives `bad_signature` and its name is never read; `phpv install` with `--yes` against such an installer prints the new line on stderr, in English and in Spanish, and stops with `vc_runtime_missing`; its `--json` document holds the outcome.

**Do not:** read `ProductName`, `InternalName` or the size of the file. Do not compare the version of the installer with the runtime that PHP needs: the check after the run does.

**Close:** the touched checks of `./internal/platform/...`, `./internal/versions/...`, `./internal/app/...` and `./cmd/...`, and the full checks.

**Check:**

```check
tested internal/platform/original_filename_windows.go
tested internal/platform/original_filename_other.go
matches internal/versions/versions.go /OriginalFilename +func\(/
contains internal/versions/vc_runtime.go "not_the_runtime"
contains cmd/phpv/main.go "platform.ReadOriginalFilename"
matches internal/i18n/locales/en/versions.toml /^vc_not_the_runtime = /
matches internal/i18n/locales/es/versions.toml /^vc_not_the_runtime = /
```

### [x] Task 3: the user environment refuses a key with no name

**Goal:** no code path of phpv can read or write the root of `HKCU` as if it were the user environment.

**Delivery:**

- `internal/platform/user_env.go`, a file for every system, holds the error `ErrNoUserEnvKey`.
- On Windows, each of the six methods of a `UserEnv` made with an empty key, `PrependPath`, `RemoveFromPath`, `PathEntries`, `HasPathFolder`, `SetVariable` and `SetFolderVariable`, returns an error that matches `ErrNoUserEnvKey`, and opens no registry key.
- A key that is only spaces is a name: Windows answers for it.
- `phpv setup` and `phpv doctor` keep what they do today with an empty `UserEnvKey`: neither reaches a `UserEnv` with it.

**Tests:** in `internal/platform/user_env_windows_test.go`, a table of the six methods on `NewUserEnv("")`: each error matches `ErrNoUserEnvKey`. One more proves that nothing was written: a value that the test sets under a throwaway key of `platformtest.NewUserEnvKey` is unchanged, and `HKCU` has no value named `Path` that it lacked before the test.

**Do not:** change the signature of `NewUserEnv`, or what a `UserEnv` does off Windows.

**Close:** the touched checks of `./internal/platform/...`, and the full checks.

**Check:**

```check
file internal/platform/user_env.go
contains internal/platform/user_env_windows.go "ErrNoUserEnvKey"
contains internal/platform/user_env_windows_test.go "ErrNoUserEnvKey"
```

### [x] Task 4: `platform` reads which other accounts can change a folder

**Goal:** a caller gets the accounts, other than the user and Windows itself, that the access list of a folder lets change it.

**Delivery:**

- `internal/platform/folder_access.go`, a file for every system, holds two types:
  - `Account`, with `Name string`, the account as Windows names it, `<domain>\<name>` or the name alone when it has no domain, and empty when Windows has no name for the SID; and `SID string`, like `S-1-1-0`;
  - `FolderAccess`, with `User string`, the SID of the user of this process, and `Others []Account`, sorted by `SID` as text, each account once.
- `internal/platform/folder_access_windows.go` holds `ReadFolderAccess(path string) (FolderAccess, error)`. It reads the access list of the folder itself and applies the rule of the paragraph "The phpv folder" of the spec: which rights count, that inherited and inherit-only entries count, that deny entries and the owner are not read, and the five accounts that never count.
- A folder with no access list gives one account, Everyone, `S-1-1-0`.
- A folder that does not exist gives an error that matches `fs.ErrNotExist`.
- `internal/platform/folder_access_other.go` holds the same function, which returns an empty `FolderAccess` and no error.

**Tests:** in `internal/platform/folder_access_windows_test.go`, on folders of `t.TempDir()` whose access list the test sets. An account "without a name" is a SID that no account of the machine has, so no result depends on the language of Windows:

- a folder of `CreatePrivateFolder`: no other account, and `User` is the SID of the process;
- an allow entry for a SID without a name, one case per right of the spec's list: each counts, with an empty `Name`;
- the same SID with read and execute only: it does not count;
- an inherit-only entry that grants modify: it counts;
- an entry that the folder inherits from its parent: it counts;
- a deny entry for a SID, and no allow entry: it does not count;
- full control for SYSTEM, Administrators, `CREATOR OWNER`, TrustedInstaller and the user: none counts;
- Everyone with modify: it counts, with `S-1-1-0` and a name that is not empty;
- two entries of one SID: one account; two SIDs: sorted;
- a folder with no access list: Everyone;
- a missing folder: the error matches `fs.ErrNotExist`.

In `internal/platform/folder_access_other_test.go`: an empty result and no error.

**Do not:** change an access list outside the tests. Do not read the access list of a file, of what the folder holds, or of its parents.

**Close:** the touched checks of `./internal/platform/...`, and the full checks.

**Check:**

```check
file internal/platform/folder_access.go
tested internal/platform/folder_access_windows.go
tested internal/platform/folder_access_other.go
```

### [x] Task 5: `phpv doctor` reports a phpv folder that others can change

**Goal:** the doctor says which accounts can change what phpv runs, and gives the command that makes the folder private.

**Delivery:**

- `Options` of `internal/doctor/doctor.go` gains `FolderAccess func(folder string) (platform.FolderAccess, error)`. Nil means `platform.ReadFolderAccess`, as a nil `Getwd` means `os.Getwd`. `Deps` of `internal/app/app.go` gains the same field and hands it over.
- `internal/doctor/home_access.go` holds the check `home_access`, the last one of `Service.Run`. It asks for the folder of `home.Home.Root()`:
  - **the folder does not exist:** skipped, with the new reason key `doctor.no_home`;
  - **no other account:** ok, with the new key `doctor.home_access_ok`;
  - **other accounts:** a problem, with the new key `doctor.home_access_open`, whose message names the folder. Its items are the accounts, in the order of `Others`: `<Name> (<SID>)`, or the SID alone for an account without a name. Its hint is the new key `doctor.home_access_open_hint`, which holds the `icacls` command of the spec with the folder, the SID of the user after `/grant:r`, and every SID of the items after `/remove:g`, each as `"*<SID>"`. The command is the same in every language;
  - **any other error of the read:** the problem of a check that cannot run, as every check reports one.
- The `--json` document holds the check as it holds the others.
- The tests of `internal/app` give `Deps.FolderAccess` a function of their own, so that no golden file depends on the access list of the temporary folder of the machine.

**Tests:**

- in `internal/doctor/home_access_test.go`, with a function that stands in for Windows: each of the four results; two accounts, one with a name and one without, give two items in order and both SIDs in the command; a folder with a space in its path stays one argument of the command;
- in a `_windows_test.go` file of `internal/doctor`, with the real `platform.ReadFolderAccess`: a folder that grants modify to a SID without a name is a problem that names the SID; the test then runs `icacls` with the arguments of the hint's command, and the check is ok;
- in `internal/app`: the report and the `--json` document of `phpv doctor` with the new check as ok, and as a problem, in English and in Spanish; a problem ends the command with the exit code of every other problem.

**Do not:** run `icacls` from phpv, or change the access list. Do not warn about the folder from any other command.

**Close:** the touched checks of `./internal/doctor/...` and `./internal/app/...`, and the full checks.

**Check:**

```check
tested internal/doctor/home_access.go
matches internal/doctor/doctor.go /FolderAccess +func\(/
contains internal/app/app.go "FolderAccess"
matches internal/i18n/locales/en/doctor.toml /^no_home = /
matches internal/i18n/locales/es/doctor.toml /^no_home = /
matches internal/i18n/locales/en/doctor.toml /^home_access_ok = /
matches internal/i18n/locales/es/doctor.toml /^home_access_ok = /
matches internal/i18n/locales/en/doctor.toml /^home_access_open = /
matches internal/i18n/locales/es/doctor.toml /^home_access_open = /
matches internal/i18n/locales/en/doctor.toml /^home_access_open_hint = /
matches internal/i18n/locales/es/doctor.toml /^home_access_open_hint = /
```

## Debts

- The `icacls` command of the spec cannot remove an allow entry of a SID that no account holds: on Windows 11 build 26300, `icacls <folder> /remove:g "*S-1-9-4242-9"` and the same with `S-1-5-21-111-222-333-5555` exited with 1332 (`ERROR_NONE_MAPPED`) and changed nothing, and because `icacls` applies none of a command's arguments when one fails, a hint that lists such a SID with any other account leaves the whole folder as it was. The end-to-end test of `home_access` therefore runs the command on a folder that Everyone can change; a SID without a name only shows in the report.
- The text report ends every hint with a period, so the `icacls` command of `home_access_open_hint` ends in `"*<SID>".` there; pasted as it shows, its last argument is not a SID. The `--json` hint has no period.
