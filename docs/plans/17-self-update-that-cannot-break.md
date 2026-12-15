# 17. A self-update that cannot break phpv

**Goal:** `phpv self-update` either finishes or leaves the phpv that was there, and says why. Today it would put in place a `phpv.exe` that is no program for this machine; it waits up to the busy wait with no `phpv.exe` in its folder; a folder it cannot write reads as a failed download; and the clean-up of another phpv can remove the files a self-update or a launcher copy still needs.

**What stays out:** the install script and the release workflow (part 18). Checking the cosign bundle inside `phpv self-update`: it would bring the sigstore client libraries into a binary whose download is already checked against the `checksums.txt` of the same release over `https`, and it comes back with code signing ([Q4 of the spec](../specs/core-and-config.md#open-questions)). The size bound of a download (part 16).

## Architecture

- The new checks sit in `internal/selfupdate`, in the order of `Service.Run` in `internal/selfupdate/selfupdate.go`: the folder is checked once a newer release is known and before its zip is asked for; the new file is checked after it is taken out of the zip and before the swap.
- `internal/platform/pe.go` reads the machine of a PE file on every system, as it reads the linker version and the exports, so the check and its tests run on Linux and macOS too.
- `home.Clean`, in `internal/home/clean.go`, learns two things through `home.Options`, in `internal/home/home.go`: how young a temporary entry of `bin` must be to stay, and whom to tell about each entry it leaves. `internal/app` wires the second to `Console.Trace`.
- No new package and no new import edge. `internal/selfupdate` already imports `internal/platform`.

## Technologies

- Go 1.27.5, as `go.mod` says. No module is added or raised.

## Specification

The executor reads these before the first task:

- `docs/specs/core-and-config.md`: [Self-update](../specs/core-and-config.md#self-update), and "No partial state" in [Errors](../specs/core-and-config.md#errors). They hold every contract of this plan.
- The skills `plan-execution`, `go-architecture`, `go-code-style`, `go-testing` and `git-workflow`.

## Global constraints

- One commit per task, on one branch, in the order of the tasks.
- Tests run with `GOMAXPROCS=6 go test -p 2`, never two suites at once.
- Every new text has its key in `internal/i18n/locales/en` and `internal/i18n/locales/es`, with the same arguments. A `--verbose` line is English only, as the lines of `Console.Trace` are today.
- Parts 16 and 18 may be built at the same time. Part 16 also changes `internal/app/app.go`, in `errorTable` and `Deps`, and `internal/home`, in `atomic.go`, `rename.go` and `errors.go`. This plan touches the `home.Options` that `internal/app` builds, and `clean.go` and `home.go` in `internal/home`. Keep each change inside those places.
- This plan changes nothing of `internal/download`, `internal/installscript` or `.github`.

## Libraries before code

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| The machine of a PE file | `debug/pe` of the standard library, which `internal/platform/pe.go` already uses | Standard library | `pe.File.FileHeader.Machine` holds it, with the constants `pe.IMAGE_FILE_MACHINE_AMD64`, `pe.IMAGE_FILE_MACHINE_ARM64` and `pe.IMAGE_FILE_MACHINE_I386` ([`debug/pe`](https://pkg.go.dev/debug/pe), Go 1.27). |
| The check of the cosign bundle | `github.com/sigstore/sigstore-go` | Not added | Out of this part, as "What stays out" says. |
| The age of a temporary entry | `fs.FileInfo.ModTime` | Standard library | One comparison. |

No task adds a module.

## Pieces

| Piece | Package and file | What it does |
|---|---|---|
| `platform.ReadArchitecture` | `internal/platform/pe.go` | The architecture that a PE file is built for, in the names of `GOARCH`. |
| The check of the new file | `internal/selfupdate/replace.go` | Stops an update whose new `phpv.exe` is not for this machine. |
| A swap that never waits without `phpv.exe` | `internal/selfupdate/swap.go` | Puts the old file back before each wait. |
| `folderNotWritableError` and its row | `internal/selfupdate/errors.go`, `internal/selfupdate/commands.go` | A folder where phpv cannot create a file beside its executable. |
| `Options.TempAge` and `Options.Left` | `internal/home/home.go`, used by `internal/home/clean.go` | How young a temporary entry of `bin` stays, and the report of each entry that stays. |

## Tasks

### [x] Task 1: the new `phpv.exe` is a program for this machine

**Goal:** a release zip whose `phpv.exe` is a text file, a program of another system or of another architecture never takes the place of the running phpv.

**Delivery:**

- `platform.ReadArchitecture(path string) (string, error)`, in `internal/platform/pe.go`, on every system. It returns `amd64`, `arm64` or `386` for a PE file of that machine, and for any other machine its number as `0x` and four hexadecimal digits. A file that is no PE file gives an error that says so and names the path.
- If `platformtest.WritePE` cannot write a PE file for a given machine, it gets that option, so the tests build their files and no binary enters the repository.
- `Service.install`, in `internal/selfupdate/replace.go`: after `extractExecutable` and before `swap`, the new file must be a PE file whose architecture is `runtime.GOARCH`. Otherwise the update stops with the `*noReleaseBuildError` that a zip without `phpv.exe` gives today, so its code is `no_release_build` and its exit code 1. The running `phpv.exe` is untouched, no `phpv.exe.old` is made, and the temporary files beside the executable are removed.

**Tests:**

- `ReadArchitecture` of a PE file written for each of the three machines, of one with another machine number, of a text file and of a missing file.
- `phpv self-update`, through the tests of `internal/selfupdate`, with a release whose zip holds as `phpv.exe`: a text file; a PE file of the other architecture. Each ends with `no_release_build`; the executable keeps its bytes; its folder holds only the executable.
- A release whose `phpv.exe` is a PE file of `runtime.GOARCH` updates, as today.

**Do not:** start the new file to try it. Check its signature or its version resource. Change `findZip` in `internal/selfupdate/release.go`.

**Close:** the touched checks of `./internal/platform/...` and `./internal/selfupdate/...`. `go vet` and the lint also with `GOOS=linux`.

**Check:**

```check
matches internal/platform/pe.go /^func ReadArchitecture\(/
matches internal/platform/pe_test.go /ReadArchitecture/
matches internal/selfupdate/replace.go /ReadArchitecture/
```

### [x] Task 2: the swap never waits with no `phpv.exe`

**Goal:** while Windows holds the new file busy, as an antivirus that scans it does, another terminal still finds `phpv.exe`. Today `swap`, in `internal/selfupdate/replace.go`, moves the running file aside and then calls `platform.Rename` for the new one, which tries again for up to `platform.BusyWait`, 2 seconds, with no `phpv.exe` in the folder.

**Delivery:**

- `swap` moves from `internal/selfupdate/replace.go` to a file of its own, `internal/selfupdate/swap.go`, with its tests beside it.
- `swap` keeps its result: the new file at the path of the executable and the old one at `phpv.exe.old`, or, after a failure, the old one back at its path and an error that names both files.
- At every moment that `swap` waits, the path of the executable holds a file. When Windows refuses the new file as busy, by `platform.IsBusy`, the old file goes back to its name before the wait, and both renames are tried again after it.
- The tries end after the busy wait in total. The error then is the one of today: it has no row of its own, and the old file is in place.
- A refusal that is not busy ends the swap at once, with the old file back in place, as today.
- The wait between two tries and the total are values that a test sets in milliseconds. How `swap` takes them is the executor's choice; it adds no package-level variable.

**Tests:**

- A new file that stays busy for the first tries and is then free: the swap ends well, and at each wait the test saw a file at the path of the executable with the old bytes.
- A new file that stays busy past the total: the swap fails, the old bytes are at the path of the executable, there is no `phpv.exe.old`, and the test took milliseconds.
- A new file that is free at once: one rename of each, and no wait.
- How the test holds the new file is the executor's choice: it must run on the Windows runner of CI. A test of the order of the steps that runs on every system is welcome beside it.

**Do not:** change what `removeOld` or `Clean` of `internal/selfupdate/selfupdate.go` do. Change `platform.Rename` or `platform.RenameWithin` for their other callers.

**Close:** the touched checks of `./internal/selfupdate/...`.

**Check:**

```check
file internal/selfupdate/swap.go
tested internal/selfupdate/swap.go
no-match internal/selfupdate/replace.go /^func swap\(/
matches internal/selfupdate/swap.go /IsBusy/
```

### [x] Task 3: a folder that phpv cannot write says `folder_not_writable`

**Goal:** a phpv that someone put in a folder that needs administrator rights says so before it downloads anything. Today `Service.install` asks `Client.File` to write the zip beside the executable, the file cannot be created, and the update ends with `download_failed`, which names a URL that works.

**Delivery:**

- In `Service.Run`, in `internal/selfupdate/selfupdate.go`: once `latest` gave a release newer than the running phpv, and before `install` asks for its zip, phpv creates a file beside the executable, under a `.tmp-` name, and removes it. When the file cannot be created, the update stops with a `*folderNotWritableError`, in `internal/selfupdate/errors.go`, with the folder and the cause.
- A row in `ErrorTable` of `internal/selfupdate/commands.go`: code `folder_not_writable`, exit code 1, message key `selfupdate.folder_not_writable`, hint key `selfupdate.folder_not_writable_hint`. The message names the folder. The hint says to run the command from a terminal that may write there, or to install phpv with the install script, which puts it in the phpv folder.
- The order of the other outcomes stays: Scoop, WinGet, `not_a_release` and `phpv_in_use` come first, and a phpv that is the newest release says so and exits 0 in a folder it cannot write.

**Tests:**

- A folder that refuses a new file, with a newer release: exit code 1 and code `folder_not_writable` in text and in `--json`; the fake release server saw the request for `checksums.txt` and none for a zip; the folder holds what it held.
- The same folder with no newer release: the newest-release line, and exit code 0.
- A folder that can be written: the update works, and no `.tmp-` entry of the check stays.
- How the test makes the folder refuse a new file is the executor's choice: it must run on the Windows runner of CI without administrator rights, and `internal/platform/platformtest/acl_windows.go` already holds helpers for the access list of a folder.

**Do not:** ask for administrator rights. Offer to move phpv. Change `internal/download`.

**Close:** the touched checks of `./internal/selfupdate/...`, `./internal/app/...` and `./internal/i18n/...`.

**Check:**

```check
matches internal/selfupdate/errors.go /^type folderNotWritableError struct/
contains internal/selfupdate/commands.go "folder_not_writable"
contains internal/i18n/locales/en/selfupdate.toml "folder_not_writable_hint"
contains internal/i18n/locales/es/selfupdate.toml "folder_not_writable_hint"
```

### [x] Task 4: a clean-up leaves what another phpv still needs, and says what it leaves

**Goal:** two phpv at once do not undo each other. `phpv self-update` and the launcher copy of `internal/composer/launcher_copy.go` write `.tmp-` files in `bin` without the lock of the phpv folder, and `home.Clean`, which every command that takes the lock runs, removes every `.tmp-` entry of `bin` that no program holds open at that instant: between the write and the rename of the other phpv, its file can go. And today a temporary entry that stays, because it is held, stays without a word.

**Delivery:**

- `Options.TempAge`, a `time.Duration` in `internal/home/home.go`, where zero means one minute. `Clean` leaves a `.tmp-` entry of `Home.BinDir()` whose modification time is younger than that age. The rule is for `bin` only: the temporary entries of `versions`, of each version folder, of `config` and of `composer` are written under the lock, and go as today.
- `Options.Left`, a `func(path string, reason error)` in `internal/home/home.go`, where nil means that nobody is told. `Clean` calls it once for each temporary entry it leaves, in any of its folders: one that another program holds or that Windows denies, which `removeTemporary` in `internal/home/clean.go` passes over today, with the error of the removal as the reason; and one of `bin` that is too young, with a reason that says so.
- `Clean` returns what it returns today, and an entry it leaves is still no error.
- `internal/app`: every `home.Options` it builds, in `internal/app/app.go` and `internal/app/setup.go`, gives `Left` a function, through the field name `Left:` of a struct literal, that prints one line through `Console.Trace`, so the line shows only with `--verbose`, on the stream of the other `--verbose` lines. The line names the path and the reason.
- `swapLauncher`, in `internal/composer/launcher_copy.go`, keeps its branch for a temporary file that is gone: an older phpv on the same machine may still remove it.

**Tests:**

- A `.tmp-` file of `bin` younger than the age stays, and `Left` got its path and a reason; the same file older than the age goes, and `Left` got nothing. The tests set the age of a file with `os.Chtimes`, and none sleeps.
- A young `.tmp-` entry of `config`, of `composer` and of a version folder goes: the age rule is for `bin` only.
- On Windows: a `.tmp-` file of `config` that the test holds open stays, `Left` got its path and the error of the removal, and `Clean` returns no error.
- With a nil `Left`, `Clean` behaves the same and does not fail.
- Through `internal/app`, with a young `.tmp-` file in `bin`: `phpv ext enable` with `--verbose` prints a line that names that file, the same command without `--verbose` prints none, and both end as they end without the file.
- The tests of today that plant a `.tmp-` entry in `bin` and expect it gone make it old first.

**Do not:** give the launcher copy or `phpv self-update` the lock. Change the names of the temporary files. Report the set-aside folders that a program still runs from: `Clean` already returns them.

**Close:** the touched checks of `./internal/home/...`, `./internal/app/...` and `./internal/composer/...`.

**Check:**

```check
matches internal/home/home.go /TempAge\s+time\.Duration/
matches internal/home/home.go /Left\s+func\(path string, reason error\)/
matches internal/home/clean.go /TempAge|tempAge/
matches internal/home/clean_test.go /Chtimes/
matches internal/app /Left:/
```

## Debts

- `phpv config --verbose` can write the line of a kept temporary entry on stderr while the screen draws on the terminal; the screen builds its own console for it, and no test draws the screen with an entry kept.
