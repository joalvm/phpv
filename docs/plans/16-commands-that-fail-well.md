# 16. Commands that fail well

**Goal:** five failures that phpv meets on real machines end in seconds, with an error that names the cause and the fix, and with nothing lost. Today a PHP that a debugger holds keeps the lock of the phpv folder without end; a read-only `php.ini` reads as a busy file; a `PHPV_HOME` on exFAT or on a network drive ends in `unexpected`; one version that fails in `phpv update` hides the versions already updated and skips the later ones; and a download or a zip has no size bound.

**What stays out:** the VC++ installer and the access rights of the phpv folder (part 19), the doctor's own results and `phpv ext sync` (part 20), download progress (part 21), and the tests that still start a text file as `php.exe` or wait the long defaults (part 22).

## Architecture

- Each failure gets an error type in the base package that detects it, and one row in an error table that turns it into a code, a message key and a hint key. No feature prints.
- The rows of `php_timeout` and `file_read_only` sit in the shared table of `internal/app`, in `errorTable` of `internal/app/app.go`, before the rows of the features: both errors come out of several features, wrapped in errors of their own, like `*phpini.PHPError` and `*phpini.RenameError`, and the first row that matches wins.
- Every bound is a field that production leaves at zero, which means its default, and that a test sets small: no test waits seconds or writes megabytes.
- No new package and no new import edge. `internal/versions` already imports `internal/platform` and `internal/download`; `internal/app` already imports `internal/phpexec` and `internal/home`.

## Technologies

- Go 1.27.5, as `go.mod` says.
- `golang.org/x/sys` v0.51.0, already in `go.mod`, for the volume calls of task 3.

## Specification

The executor reads these before the first task:

- `docs/specs/core-and-config.md`: [Running PHP](../specs/core-and-config.md#running-php), [Junction](../specs/core-and-config.md#junction), [Writing safely](../specs/core-and-config.md#writing-safely), [Errors](../specs/core-and-config.md#errors), and the steps of `phpv update` in [Versions on disk](../specs/core-and-config.md#versions-on-disk). They hold every contract of this plan.
- The skills `plan-execution`, `go-architecture`, `go-code-style`, `go-testing` and `git-workflow`.

## Global constraints

- One commit per task, on one branch, in the order of the tasks.
- Tests run with `GOMAXPROCS=6 go test -p 2`, never two suites at once.
- Every new text has its key in `internal/i18n/locales/en` and `internal/i18n/locales/es`, with the same arguments.
- Parts 17 and 18 may be built at the same time. Part 17 also changes `internal/app/app.go`, where it adds fields to the `home.Options` of each service, and `internal/home`, in `clean.go` and `home.go`. This plan touches `errorTable` and `Deps` in `internal/app/app.go`, and `atomic.go`, `rename.go` and `errors.go` in `internal/home`. Keep each change inside those places, so the two branches merge without a conflict of meaning.
- This plan changes no workflow, no script of `internal/installscript` and nothing of `internal/selfupdate`.

## Libraries before code

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| The bound of a PHP run | `context.WithTimeout` of the standard library | Standard library | `exec.CommandContext` already stops the process when its context ends. |
| Read-only detection | `fs.FileMode` of `os.Stat` | Standard library | Go reads the read-only attribute of Windows as a mode without the `0o200` bit: "On Windows, only the 0o200 bit (owner writable) of mode is used; it controls whether the file's read-only attribute is set or cleared" ([`os.Chmod`](https://pkg.go.dev/os#Chmod), Go 1.27). |
| The volume of a folder | `golang.org/x/sys/windows` v0.51.0, already a dependency: `GetVolumePathName`, `GetVolumeInformation`, `GetDriveType`, `FILE_SUPPORTS_REPARSE_POINTS`, `DRIVE_REMOTE` | Use it | The calls exist there; no new module. |
| The size bounds | `io.LimitedReader` and a counting writer of the standard library | Standard library | A counter needs no library. |

No task adds a module.

## Pieces

| Piece | Package and file | What it does |
|---|---|---|
| `phpexec.TimeoutError` | `internal/phpexec/errors.go` | A PHP that phpv stopped because it ran past its wait: the path of `php.exe` and the wait. |
| `phpexec.DefaultWait` and the wait of a `PHP` | `internal/phpexec/timeout.go` | The 30 seconds of the spec, and how a `PHP` takes another wait. |
| `Deps.PHPWait` | `internal/app/app.go` | The wait that a test gives every PHP a command starts for itself. |
| `home.ReadOnlyError` | `internal/home/errors.go` | A file that phpv would replace and that is read-only: its path. |
| The read-only check | `internal/home/readonly.go` | Says whether the file at a path is read-only. |
| `platform.JunctionUnsupportedError` | `internal/platform/junction.go` | A folder on a volume that holds no junction: the folder. |
| `platform.CheckJunctionVolume` | `internal/platform/junction_volume.go`, `junction_volume_windows.go`, `junction_volume_other.go` | Says whether the volume of a folder holds a junction. |
| `statusFailed` and the `error` of a version | `internal/versions/update.go` | A version of `phpv update` whose update failed, with the code, message and hint of its error. |
| `download.SizeError` and `Options.MaxFileSize` | `internal/download/errors.go`, `internal/download/client.go` | A file download that passed its bound. |
| `buildTooLargeError` and `Options.MaxBuildSize` | `internal/versions/errors.go`, `internal/versions/versions.go` | An extraction that passed its bound. |

## Tasks

### [x] Task 1: a PHP that hangs ends with `php_timeout`

**Goal:** no command waits on a PHP that never ends. After the wait, phpv stops that PHP, releases the lock and says which `php.exe` hung.

**Delivery:**

- `phpexec.DefaultWait`, 30 seconds, in `internal/phpexec/timeout.go`, and a way for a `phpexec.PHP` to take another wait, where zero means `DefaultWait`. The shape of that way, a method or a constructor, is the executor's choice; it must keep `phpexec.New` and `phpexec.NewWithEnviron` working for their callers of today.
- Every run that goes through `capture` in `internal/phpexec/run.go` is bound by the wait: `Modules`, `Settings`, `Script`, `CheckStartup`, `LoadedIni` and `LoadedModules`. `Attach` in `internal/phpexec/attach.go`, which runs the PHP of the Composer launcher, has no bound.
- When the wait ends first, the process is stopped and the run returns a `*phpexec.TimeoutError`, in `internal/phpexec/errors.go`, with the path of `php.exe` and the wait. When the context of the caller ends first, the run returns that context's error, as today, and never a `TimeoutError`.
- `Deps.PHPWait` in `internal/app/app.go`, a `time.Duration` that `cmd/phpv` leaves at zero. Every service that starts PHP for itself takes it: the ones of `internal/phpini`, `internal/versions`, `internal/composer` and `internal/doctor`. How each service carries it is the executor's choice.
- A row for `*phpexec.TimeoutError` in the shared table of `errorTable` in `internal/app/app.go`: code `php_timeout`, exit code 1, message key `app.php_timeout`, hint key `app.php_timeout_hint`. The message names the `php.exe` and the wait in seconds. The hint says to turn off what holds PHP, like a debugger that starts with every request, and to run the command again.
- `internal/composer/update.go`: `installed` returns the `*phpexec.TimeoutError` of its run. Every other failure of that run still means an unknown version, as today.
- `phpv doctor`: the check that started the PHP reports it as a check that could not run, through `failed` in `internal/doctor`, so its message and hint are the ones of `php_timeout`. The other checks still run.
- If the fake PHP of `internal/phpexec/phpexectest` has no way to keep running until it is stopped, it gets one.

**Tests:**

- A PHP that never ends, with a wait of milliseconds: each of the six runs returns a `*phpexec.TimeoutError` with the path and the wait, the process is gone when the run returns, and the test takes far less than a second.
- A caller that cancels its context before the wait: the error is the context's, not a `TimeoutError`.
- `Attach` with a PHP that outlives a wait of milliseconds: it ends when the PHP ends, with its exit code.
- Through `internal/app`, with `Deps.PHPWait` in milliseconds and a PHP that hangs: `phpv ext enable` of an extension ends with exit code 1 and code `php_timeout` in text and in `--json`; the layer and the `php.ini` keep their content; the lock is free when the command returns.
- Through `internal/app`: `phpv doctor` with that PHP reports `php_ini_read` as a check that could not run, with the `php_timeout` message, and still reports `php_in_path`.
- The row wins over `php_failed`: a `*phpexec.TimeoutError` inside a `*phpini.PHPError` reports `php_timeout`.

**Do not:** bound `Attach`. Change what the doctor reports for a PHP that starts with warnings. Start PHP fewer times in the doctor: part 20 does.

**Close:** the touched checks of `./internal/phpexec/...`, `./internal/app/...`, `./internal/doctor/...`, `./internal/composer/...`, `./internal/phpini/...`, `./internal/versions/...` and `./internal/i18n/...`.

**Check:**

```check
file internal/phpexec/timeout.go
tested internal/phpexec/timeout.go
matches internal/phpexec/timeout.go /DefaultWait\s+=\s+30 \* time\.Second/
matches internal/phpexec/errors.go /^type TimeoutError struct/
matches internal/app/app.go /PHPWait\s+time\.Duration/
contains internal/app/app.go "php_timeout"
contains internal/i18n/locales/en/app.toml "php_timeout_hint"
contains internal/i18n/locales/es/app.toml "php_timeout_hint"
matches internal/composer/update.go /TimeoutError/
```

### [x] Task 2: a read-only layer or `php.ini` says `file_read_only`

**Goal:** a file that the user or a tool marked read-only stops the command at once, before it writes anything, with an error that names the file. Today `platform.IsBusy` in `internal/platform/rename_windows.go` reads the `ERROR_ACCESS_DENIED` of that rename as a busy file, so phpv waits the busy wait and reports `php_ini_not_renamed` or `unexpected`.

**Delivery:**

- A read-only file is one whose `fs.FileMode` has no `0o200` bit, on every system. A path with no file is not read-only.
- `home.ReadOnlyError`, in `internal/home/errors.go`, with the path of the file.
- `internal/home/readonly.go`: a function that reports whether the file at a path is read-only. Its name is the executor's choice.
- `home.WriteFile`, in `internal/home/atomic.go`, and `Home.Rename`, in `internal/home/rename.go`, return a `*home.ReadOnlyError` for a target that exists and is read-only, without the busy wait and without leaving a temporary file.
- `internal/phpini`: a change stops at step 3 of [Writing safely](../specs/core-and-config.md#writing-safely), beside the check of hand edits and before any write, when the layer file it would write or the `php.ini` of an affected version is read-only. `--force` does not pass it. The error is the `*home.ReadOnlyError` of the first such file, layer first, then versions in their order.
- A row for `*home.ReadOnlyError` in the shared table of `errorTable` in `internal/app/app.go`: code `file_read_only`, exit code 1, message key `app.file_read_only`, hint key `app.file_read_only_hint`. The message names the file. The hint says to clear its read-only attribute and to run the command again.

**Tests:**

- `home.WriteFile` over a read-only file, and `Home.Rename` onto one, with a busy wait of seconds: each returns a `*home.ReadOnlyError` with the path in far less than that wait, the file keeps its content, and its folder holds no `.tmp-` entry.
- Both onto a path with no file, and onto a file that can be written: they work as today.
- Through `internal/app`: `phpv ext enable` with a read-only global layer, and with a read-only `php.ini` of one of two versions, ends with exit code 1 and code `file_read_only` in text and in `--json`, names the file, and changes no layer and no `php.ini`, the one of the other version included.
- The same command with `--force`: the same error.
- A read-only `php.ini` that also has a hand edit: the command names the hand edit, as today, since that check comes first.
- The row wins over `php_ini_not_renamed`: a `*home.ReadOnlyError` inside a `*phpini.RenameError` reports `file_read_only`.
- A test makes a file read-only with `os.Chmod(path, 0o444)` and gives it back its write bit before the test ends, so the temporary folder can be removed.

**Do not:** clear the read-only attribute for the user. Change what a busy file does. Apply the rule to `composer.phar`, `composer.exe` or `phpv.exe`: the spec limits it to a layer file and a `php.ini`.

**Close:** the touched checks of `./internal/home/...`, `./internal/phpini/...`, `./internal/app/...` and `./internal/i18n/...`.

**Check:**

```check
file internal/home/readonly.go
tested internal/home/readonly.go
matches internal/home/errors.go /^type ReadOnlyError struct/
matches internal/home/atomic.go /ReadOnlyError/
matches internal/home/rename.go /ReadOnlyError/
contains internal/app/app.go "file_read_only"
contains internal/i18n/locales/en/app.toml "file_read_only_hint"
contains internal/i18n/locales/es/app.toml "file_read_only_hint"
matches internal/phpini /ReadOnlyError/
```

### [x] Task 3: a volume without junctions says `junction_unsupported`

**Goal:** a `PHPV_HOME` on exFAT, FAT32 or a network drive stops `phpv install` before it downloads and `phpv use` before it changes anything, with an error that names the folder and the fix. Today both end in `unexpected`, and `install` only after its download.

**Delivery:**

- `platform.JunctionUnsupportedError`, in `internal/platform/junction.go`, with the folder that was checked.
- `platform.CheckJunctionVolume(dir string) error`. On Windows, in `internal/platform/junction_volume_windows.go`, it returns a `*platform.JunctionUnsupportedError` when the volume of `dir` lacks the flag `FILE_SUPPORTS_REPARSE_POINTS` or is a drive of type `DRIVE_REMOTE`, and nil otherwise. `dir` may not exist yet, as before the first install: the check reads the volume of its nearest folder that exists. On other systems, in `internal/platform/junction_volume_other.go`, it returns nil: the switch there is a symbolic link.
- The decision over the flags and the drive type is a function of its own in `internal/platform/junction_volume.go`, which compiles on every system, so a test covers every case without such a volume.
- Sources of the Windows facts: the flag, in [GetVolumeInformationW](https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-getvolumeinformationw); the drive type, in [GetDriveTypeW](https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-getdrivetypew); a junction links folders of local volumes only, in [Hard links and junctions](https://learn.microsoft.com/en-us/windows/win32/fileio/hard-links-and-junctions). Nobody has run phpv on a network drive: the rule for `DRIVE_REMOTE` comes from that page alone, and the executor leaves a debt in `## Debts` if what it finds on a mapped drive says otherwise.
- `phpv install` checks the phpv folder before it asks any source for the build, and `phpv use` before it writes the junction, in `internal/versions/install.go` and `internal/versions/use.go`. An `install` that only adds a version to a folder whose `current` already works is checked too: the rule is the volume, not the state.
- A row in `ErrorTable` of `internal/versions/commands.go`: code `junction_unsupported`, exit code 1, message key `versions.junction_unsupported`, hint key `versions.junction_unsupported_hint`. The message names the phpv folder. The hint says to set `PHPV_HOME` to a folder on a local NTFS drive and to run `phpv setup` again.
- `SetJunction`, in `internal/platform/junction_windows.go`, already removes the folder it made when the junction cannot be written. This task proves it with a test and changes that code only if the test fails.

**Tests:**

- The decision, as a table: flags with and without `FILE_SUPPORTS_REPARSE_POINTS`, each with a local and a remote drive type. Only a local volume with the flag is supported.
- On Windows: `CheckJunctionVolume` of a folder of the test's temporary folder is nil, and so is one of a folder below it that does not exist yet.
- On Windows: a junction whose write fails leaves no folder at the link, and the error says why. How the test makes the write fail is the executor's choice: it must run on the Windows runner of CI, without administrator rights and without a second volume, and it adds no package-level variable.
- Through `internal/versions`, with a volume check that refuses: `phpv install 8.5` ends with exit code 1 and code `junction_unsupported`, the fake download server saw no request, and the phpv folder holds no `versions` entry and no `current`. `phpv use 8.4` ends the same way and `current` still points at the version it pointed at. How the service takes a volume check that a test replaces is the executor's choice, as `versions.Options` already takes `CheckVCRuntime`.

**Do not:** check the volume in `phpv setup`, `phpv update` or the doctor. Move a phpv folder. Offer copies or symbolic links in place of the junction.

**Close:** the touched checks of `./internal/platform/...`, `./internal/versions/...`, `./internal/app/...` and `./internal/i18n/...`. `go vet` and the lint also with `GOOS=linux`, since the task adds files behind build tags.

**Check:**

```check
file internal/platform/junction_volume.go
tested internal/platform/junction_volume.go
file internal/platform/junction_volume_windows.go
file internal/platform/junction_volume_other.go
matches internal/platform/junction.go /^type JunctionUnsupportedError struct/
matches internal/platform/junction_volume_windows.go /FILE_SUPPORTS_REPARSE_POINTS/
matches internal/platform/junction_volume_windows.go /DRIVE_REMOTE/
contains internal/versions/commands.go "junction_unsupported"
matches internal/versions/install_test.go /junction_unsupported|JunctionUnsupportedError/
matches internal/versions/use_test.go /junction_unsupported|JunctionUnsupportedError/
contains internal/i18n/locales/en/versions.toml "junction_unsupported_hint"
contains internal/i18n/locales/es/versions.toml "junction_unsupported_hint"
```

### [x] Task 4: `phpv update` goes on past a version that fails

**Goal:** `phpv update`, with no argument, reports every version: the ones it updated, the ones that kept their patch, and the ones whose update failed, each failure with its own message and hint. Today `applyUpdates`, in `internal/versions/update.go`, returns an empty result at the first error of `updateVersion`: the versions already updated are not reported, and the later ones are not tried.

**Delivery:**

- `statusFailed`, with the value `failed`, beside `statusKept` in `internal/versions/update.go`.
- A failure of `updateVersion` for one version, when `phpv update` has no argument and the context has not ended, becomes a `versionUpdate` with the status `failed`, its `from` patch, and the error. The loop goes on with the next version, and the Composer step of `internal/versions/commands_update.go` runs after it, as it runs today.
- `--json`: a failed version has `"status": "failed"`, a `reason` that is the code of its error, and an `error` object with `code`, `message` and `hint`. Every other version has `"error": null`. No other field changes.
- Text: a failed version prints one line in the result, where a kept version prints its line, through the new key `versions.update_failed`: it names the minor version and the patch it keeps, and carries the message and the hint of the error.
- The code, the message and the hint of a failed version are the ones that `phpv update <minor>` reports for the same failure, for an error of any package: one of `internal/versions`, like `download_failed`; one of `internal/phpini`, like `php_startup_failed`; and one of the shared table of `internal/app`. How the `update` command reaches the table of the run is the executor's choice: it adds no import edge, and a piece it adds to `internal/console` returns the code with the message and the hint, where `Console.Describe` returns the last two.
- The command ends with exit code 1 when any version kept its patch or failed, through `console.ErrIncomplete`, as it does today for a kept one.
- These stay as they are: with a minor version, a failure is the error of the command. A context that ends stops the command at once with that error, whatever the argument. A failure before the first version starts, like the release index that no source gives or a `php.ini` edited by hand without `--force`, is the error of the command.

**Tests:**

- Three installed versions, where the build of the second fails from every source: the first and the third are `updated` on disk and in the result; the second is `failed` with the reason `download_failed`, keeps its patch and its folder, and leaves no staging entry in `versions`; the Composer step ran; the exit code is 1.
- The `--json` document of that run, compared whole: the `error` of the failed version has the three fields, and the two others have `"error": null`.
- The text of that run: three lines in the order of the versions, and the line of the failed one holds the message and the hint that `phpv update <minor>` prints for it.
- A second version whose new build does not start with its `php.ini`: `failed`, with the reason `php_startup_failed`.
- A run where one version is kept, with `version_in_use`, and another fails: both are reported, and the exit code is 1.
- A context cancelled while the second version downloads: the command ends with the context's error and reports no result.
- `phpv update 8.4` with the same failing download: the command's error is `download_failed`, as today.
- A run where every version updates: the document has `"error": null` for each, and the exit code is 0.

**Do not:** try a failed version again in the same run. Change the check of hand edits, which stops before any download. Change the line or the fields of a kept version.

**Close:** the touched checks of `./internal/versions/...`, `./internal/console/...`, `./internal/app/...` and `./internal/i18n/...`.

**Check:**

```check
matches internal/versions/update.go /statusFailed\s+=\s+"failed"/
matches internal/versions/update.go /json:"error"/
matches internal/versions/commands_update.go /update_failed/
contains internal/i18n/locales/en/versions.toml "update_failed"
contains internal/i18n/locales/es/versions.toml "update_failed"
matches internal/versions/update_test.go /statusFailed|"failed"/
```

### [x] Task 5: a download and an extraction stop past a bound

**Goal:** a source that serves a file without end, or a zip that unpacks to far more than a build, cannot fill the disk. Today `Client.File`, in `internal/download/client.go`, and `unzip`, in `internal/versions/unzip.go`, write whatever they are given; only `Client.Text` has a bound, `maxTextSize`.

**Delivery:**

- `Options.MaxFileSize`, an `int64` in `internal/download/client.go`, where zero means 512 MiB. `Client.File` stops a download whose `Content-Length` is larger before it reads the body, and one whose body passes the bound as soon as it does. The error is a `*download.SizeError`, in `internal/download/errors.go`, with the URL and the bound. Nothing stays on disk: no destination and no `.tmp-` file. A `SizeError` is not tried again from the same URL.
- `Client.FileFrom`, in `internal/download/sources.go`, counts a `SizeError` as the failure of that source and goes on to the next one, as it does for any other failure. No user code is new here: a build that fails from every source stays `download_failed`, and every other caller of `File`, in `internal/composer`, `internal/selfupdate` and the VC++ installer of `internal/versions`, reports it through the `download_failed` it has today.
- `Options.MaxBuildSize`, an `int64` in `internal/versions/versions.go`, where zero means 2 GiB. `unzip` counts the bytes it writes, whatever the sizes that the zip declares, and stops as soon as they pass the bound, with a `*buildTooLargeError`, in `internal/versions/errors.go`, with the zip and the bound.
- A row in `ErrorTable` of `internal/versions/commands.go`: code `build_too_large`, exit code 1, message key `versions.build_too_large`, hint key `versions.build_too_large_hint`. The message names the zip and the bound. The hint says that no real build is that large, and to report it in the issues of phpv.
- The staging folder and the zip of a stopped install or update are removed, as after any other failed install.

**Tests:**

- A bound of 1 KiB and a server that declares 2 KiB: `File` returns a `*download.SizeError` and the server's body was not read. The same body with no `Content-Length`: the same error. In both, the folder of the destination is empty, and the server saw one request.
- A file of exactly the bound downloads.
- `FileFrom` with two sources, where the first is too large: the file comes from the second, and the failure of the first is reported to the caller as the other failures are.
- `unzip` with a bound of 1 KiB and a zip whose entries add up to more, one of them with a declared size smaller than its content: it returns a `*buildTooLargeError`, and wrote no more than the bound.
- Through the `install` command of `internal/versions`, with `MaxBuildSize` small: exit code 1 and code `build_too_large` in text and in `--json`; `versions` holds no entry, staged or final.
- A zip of exactly the bound installs.

**Do not:** bound `Client.Text`, which has its own. Add a flag or a variable that changes a bound. Check the zip of `phpv self-update`, which holds one file that part 17 checks.

**Close:** the touched checks of `./internal/download/...`, `./internal/versions/...` and `./internal/i18n/...`.

**Check:**

```check
matches internal/download/errors.go /^type SizeError struct/
matches internal/download/client.go /MaxFileSize\s+int64/
matches internal/download/sources_test.go /SizeError/
matches internal/versions/errors.go /^type buildTooLargeError struct/
matches internal/versions/versions.go /MaxBuildSize\s+int64/
matches internal/versions/unzip.go /buildTooLargeError/
contains internal/versions/commands.go "build_too_large"
contains internal/i18n/locales/en/versions.toml "build_too_large_hint"
contains internal/i18n/locales/es/versions.toml "build_too_large_hint"
```

## Debts

- `phpv setup` migrates the php.ini of installed versions through `phpini.New(s.home).Migrate` in `internal/setup/migrate.go`, which keeps the default wait: `Deps.PHPWait` does not reach it.
- `updateVersion`, in `internal/versions/update.go`, returns the error of removing the set-aside folder after the new patch is in place, so `phpv update` reports that version as failed, keeping its old patch, when it is already updated.
- `build_too_large` names the staging zip, `.tmp-<minor>.zip`, which phpv removes right after: the message would help more by naming the version that was being installed.
