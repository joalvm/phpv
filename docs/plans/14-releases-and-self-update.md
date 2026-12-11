# 14. Releases and self-update

**Goal.** A tag `vX.Y.Z` publishes phpv: two Windows zips, their checksums and the cosign bundle that signs them, the install script, and the Scoop manifest. `irm …/install.ps1 | iex` installs phpv on a new machine. `phpv self-update` brings a script-installed phpv to the newest release, and tells a Scoop user to run `scoop update phpv`.

**Pain today.** phpv exists only as a build from source. Nobody can install it without Go, and an installed phpv cannot learn that a newer one exists.

**Limit.**
- This part writes the files that publish a release. The secret `SCOOP_BUCKET_TOKEN`, the repository `joalvm/scoop-bucket`, the ruleset on `v*` tags and the tag `v0.1.0` belong to the owner and the orchestrator, after the merge.
- Linux and macOS builds stay unpublished until sub-project 4.
- winget, MSI and Authenticode signing stay out (spec D10, Q4).

## Architecture

- **`buildinfo`, a new base package.** It owns phpv's own version, as the build stamped it, and the rule of a release.
  - Its consumers in this part are `app` (`phpv --version`), `composer` (the launcher refresh) and `selfupdate` (which release is newer).
  - Today the release rule lives inside `composer`, and `selfupdate` would need a second copy of it.
- **`selfupdate`, a new feature package.** It holds `phpv self-update`. It imports `composer`, to copy the launcher, and base packages (go-architecture).
- **`installscript`, a new folder.** It holds `install.ps1` and the Go tests that run it. It has no Go code that phpv builds.
- **`app`.** The `self-update` command, its dependencies, and the clean-up of `phpv.exe.old`.
- **Release files at the root.** `.goreleaser.yaml`, `.github/workflows/release.yml`, and one more job in `ci.yml`.
- **Debts of parts 10 and 11,** in `download`, `platform`, `composer`, `home`, `setup` and `app`.

## Technologies

- Go 1.27.5, from `go.mod`. No Go module enters.
- GoReleaser v2.20.6 and cosign v3.1.6 run only in GitHub Actions, through their actions. Neither is a tool in `go.mod`.

## Specification

Read before the first task:

- `AGENTS.md`, and the skills `go-architecture`, `go-code-style`, `go-testing`, `plan-execution` and `git-workflow`.
- `docs/specs/core-and-config.md`, these sections:
  - D10, D12 and D14;
  - Distribution: Releases, Install, Self-update;
  - The launcher;
  - Messages and languages;
  - Errors;
  - Testing;
  - CI and repository protection: Workflows.
- The code that the part builds on:
  - `internal/app`: `root.go` (`version`), `app.go` (`Deps`, `Version`, `Executable`), and the launcher refresh before every command;
  - `internal/composer/launcher_copy.go` (`CopyLauncher`, `RefreshLauncher`, the release rule);
  - `internal/download` (`Client.Text`, `Client.File`, `ReplaceError`);
  - `internal/platform`: the rename that waits for a busy file, and `CreateFile`;
  - `internal/home`: `paths.go` and `Clean`;
  - `.github/workflows/ci.yml`, for the pinned actions, the caches and the final `ci` job;
  - `.golangci.yml`, for the depguard rules.

## Global constraints

- **Branch.**
  - Work in the worktree and on the branch that the orchestrator names.
  - Make one commit per task (`git-workflow` skill), and push the branch after each one.
  - Open no pull request.
  - Create no tag, no release, and no repository setting or secret.
- **Docs.** Change no skill, spec, `AGENTS.md`, README or index: they belong to the orchestrator.
- **CI on the branch.** No pull request exists while you build, so to see a job of `ci.yml` run on your branch, start it with `gh workflow run ci.yml --ref <branch>`, then read it with `gh run watch`.
- **Workflows.**
  - Every action is pinned by commit SHA, with its version in a comment, as in `ci.yml`.
  - A job gets only the permissions it needs.
  - `go tool actionlint` reports nothing.
- **The real environment.** No test writes to the real `HKCU\Environment`, broadcasts `WM_SETTINGCHANGE`, or runs the real `phpv setup` on this machine.
- **Names.** Some names are yours, under the skills: unexported helpers, how a piece splits into functions, test helpers and golden file names. The names, files, ids, keys and behaviors below are fixed.

## Libraries

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| Building and publishing a release | GoReleaser v2.20.6, MIT, published 2026-12-10, through `goreleaser/goreleaser-action` v7.3.0 (`a4f02ab5355a589de60d917a659ce617ed19b3de`), MIT, 2026-10-12 | In | Spec: it builds the zips, `checksums.txt`, the cosign signature, the GitHub release, the changelog and the Scoop manifest from one file. |
| Signing `checksums.txt` | cosign v3.1.6, Apache-2.0, 2026-11-25, through `sigstore/cosign-installer` v4.1.4 (`881c63bd87e38389154debd8331404ce7ca8a3ab`), Apache-2.0, 2026-11-24 | In | Spec: a keyless bundle signed with the workflow's OIDC identity, so no key is kept. |
| Reading the zip of a release | `archive/zip` | In, standard library | One entry, `phpv.exe`, is read. |
| Comparing two releases | `golang.org/x/mod/semver` | Out | It accepts pre-releases and builds, which the release rule refuses. Comparing three numbers is a few lines in `buildinfo`. |
| The install script | Windows PowerShell 5.1: `Invoke-WebRequest`, `Get-FileHash`, `Expand-Archive` | In | `irm … \| iex` most often runs in Windows PowerShell 5.1, which ships with every Windows 10 and 11. |
| Testing the install script | Pester | Out | A Go test that runs `powershell.exe` keeps the suite in one tool, and needs no module install on the runner. |

## Pieces

| File | Responsibility |
|---|---|
| `internal/buildinfo/buildinfo.go` | `Version`, phpv's own version as the build stamped it; `IsRelease`, the release rule; `Newer`, which of two releases is later. |
| `internal/selfupdate/selfupdate.go` | `selfupdate.New`, the `Service`, `Service.Run`, which runs an update and returns its result, and `Clean`, which deletes `phpv.exe.old`. |
| `internal/selfupdate/scoop.go` | Whether Scoop installed phpv, from the executable's path. |
| `internal/selfupdate/release.go` | Reading `checksums.txt` of the latest release: the version, and the name and SHA-256 of the zip of one architecture. |
| `internal/selfupdate/replace.go` | Taking `phpv.exe` out of the zip, and putting it in place of the running executable. |
| `internal/selfupdate/errors.go` | The errors of the update. |
| `internal/selfupdate/commands.go` | `selfupdate.Commands`: the command, its text and its document. |
| `internal/installscript/install.ps1` | The install script of every release. |
| `internal/installscript/install_windows_test.go` | The tests that run the script against a fake release. |
| `.goreleaser.yaml` | What a release builds, signs and publishes. |
| `.github/workflows/release.yml` | The workflow of a `v*` tag. |

## Tasks

### [x] Task 1: one owner of phpv's version

**Goal.** One package knows phpv's own version and the rule of a release, so `composer` and `selfupdate` apply the same rule.

**Delivery.**

- **`internal/buildinfo/buildinfo.go`**, a base package.
  - `Version()` returns what `phpv --version` prints: the main module's version from the build info, or `(devel)` when the build has none. It never returns an empty string.
  - `IsRelease(v)` is true only for exactly `vMAJOR.MINOR.PATCH`, three numbers written as SemVer writes them, with no leading zero. So `v0.1.0` and `v1.20.3` are releases. `0.1.0`, `v0.1`, `v0.1.0-rc.1`, `v0.1.0+dirty`, `v01.2.3`, a pseudo-version and `(devel)` are not.
  - `Newer(a, b)` is true when release `a` is later than release `b`, number by number: `v0.10.0` is later than `v0.9.0`. It is false when either one is not a release.
- **`internal/app`.**
  - `version()` gives way to `buildinfo.Version()`.
  - `Deps.Version`, when set, still replaces it.
- **`internal/composer`.** The release rule of `launcher_copy.go` gives way to `buildinfo.IsRelease`. The behavior of the refresh does not change.
- **`.golangci.yml`.** `buildinfo` is a base package in the depguard rules: it imports no feature and no `app`.

**Tests.**

- The table of `IsRelease` above, each case both ways.
- `Newer`:
  - by numbers, not by text;
  - equal releases are not newer;
  - a non-release on either side gives false.
- `Version` of a test binary is not empty.
- The existing tests of `phpv --version` and of the launcher refresh pass unchanged.

**Do not.** Change what `phpv --version` prints, or when the launcher is refreshed.

**Close.** Touched checks of `buildinfo`, `composer` and `app`; lint over `./...`, because of the depguard change.

```check
file internal/buildinfo/buildinfo.go
tested internal/buildinfo/buildinfo.go
no-match internal/composer /releaseVersion/
matches internal/app /buildinfo\.Version\(\)/
matches .golangci.yml /internal\/buildinfo/
```

### [x] Task 2: phpv self-update

**Goal.** `phpv self-update` replaces a script-installed phpv with the newest release, and tells a Scoop user what to run.

**Delivery.**

- **`internal/selfupdate`**, under the spec's Self-update section, with the pieces of the table.
  - **Scoop.** Scoop installed phpv when the executable sits below a folder `apps\phpv` whose parent also holds a folder `shims`. The comparison ignores case. That is true of every Scoop root: the default one, a custom `SCOOP` folder, and the global one.
  - **The latest release.** It is read from `<releases URL>/latest/download/checksums.txt`. Each line is `<sha256>  phpv_<version>_windows_<arch>.zip`, where `<version>` is the tag without its `v` and `<arch>` is `runtime.GOARCH`. The zip is at `<releases URL>/download/v<version>/<name>`.
  - **Downloads** go through `download.Client`: `Text` for `checksums.txt`, and `File` with the SHA-256 for the zip.
  - **Writes.** The zip and the new `phpv.exe` are written beside the running executable, under names that start with `.tmp-`, so the final renames stay on one volume. A failed run leaves no temporary file.
  - **The launcher.** After the new `phpv.exe` is in place, the update refreshes the launcher with `composer.Service.RefreshLauncher`, from the new `phpv.exe` and its version. A missing `bin\composer.exe` stays missing, as the refresh before every command leaves it.
- **`internal/app`.**
  - The `self-update` command in the root. The help goldens change by that line alone.
  - `Deps.ReleasesURL`, which `cmd/phpv` sets to `https://github.com/joalvm/phpv/releases`.
  - Before every command except the launcher, `selfupdate.Clean` deletes `phpv.exe.old` beside the executable. A file it cannot delete is left in place, a line goes to `--verbose`, and the command goes on.
  - Its error rows join the error table.
- **The contract.**
  - **Exit codes:**
    - 0 when phpv was updated, is already the newest, or Scoop installed it;
    - 1 for every error below and every download error;
    - 2 for a bad usage, such as an argument.
  - **Text,** one line on stdout:
    - `phpv updated from v0.1.0 to v0.1.1`;
    - `phpv v0.1.1 is the newest release`;
    - `phpv was installed with Scoop. Update it with: scoop update phpv`.
    - After an update whose launcher copy failed because Composer keeps it in use, a second line says that the next phpv command copies the launcher.
  - **`--json`:** `{"scoop": false, "current": "v0.1.0", "latest": "v0.1.1", "updated": true, "launcher_copied": true}`.
    - `latest` is `null` when Scoop installed phpv.
    - `launcher_copied` is false whenever no launcher copy succeeded in this run.
  - **Errors:**
    - `not_a_release`: the running phpv is not a release, so it cannot tell which release is newer. Its hint says to install phpv with the install script or with Scoop. Nothing is downloaded.
    - `no_release_build`: the latest release has no zip for this architecture, or its zip holds no `phpv.exe`.
    - `phpv_in_use`: a `phpv.exe.old` from an earlier update remains, because a phpv started before that update still runs from it. It names the file, and its hint says to close that phpv and run the command again. Nothing is downloaded.
  - **Keys** in `selfupdate.toml`, besides the help: `updated`, `newest`, `scoop`, `launcher_later`, and the message and hint of each error above.

**Tests.**

The cases run through an `httptest` server, with a stand-in `phpv.exe` file in a temporary folder as the executable:
- **Scoop:**
  - the default root, a custom root and the global root are recognized;
  - a folder named `apps\phpv` without a `shims` beside its parent is not;
  - a Scoop run makes no request to the server.
- **Not a release:** `(devel)` and a pseudo-version stop with `not_a_release`, and make no request.
- **Nothing newer:** the same version, and an older latest release, write nothing.
- **An update:**
  - the new bytes are in place;
  - `phpv.exe.old` holds the old bytes;
  - `bin\composer.exe` holds the new bytes;
  - `bin\.launcher-version` names the new version;
  - without a `bin\composer.exe` before the update, there is none after it.
- **On Windows,** the running executable is held the way Windows holds a running program: it can be renamed, but not overwritten. The update succeeds.
- **A remaining `phpv.exe.old`:**
  - held by a running phpv, it stops the update with `phpv_in_use`, and nothing changes;
  - when it can be deleted, the update deletes it first.
- **Failures:**
  - a checksum mismatch leaves the executable and the folder as they were;
  - so does a zip without `phpv.exe`;
  - no zip for the architecture stops with `no_release_build`.
- **The launcher in use:** the update succeeds with `launcher_copied: false` and the second line.
- **`Clean`:**
  - it deletes `phpv.exe.old`;
  - a held one stays without failing the command;
  - the launcher run never calls it.
- **Through `internal/app`,** compared with golden files:
  - text and `--json`, in English and Spanish;
  - exit codes 0, 1 and 2.

**Do not.**
- Verify the cosign bundle; the spec asks for the checksum only.
- Update Composer or PHP.
- Take the lock of `PHPV_HOME`.

**Close.** Touched checks of `selfupdate` and `app`; the full checks.

```check
file internal/selfupdate/selfupdate.go
tested internal/selfupdate/selfupdate.go
file internal/selfupdate/scoop.go
tested internal/selfupdate/scoop.go
file internal/selfupdate/release.go
tested internal/selfupdate/release.go
file internal/selfupdate/replace.go
file internal/selfupdate/commands.go
file internal/i18n/locales/en/selfupdate.toml
file internal/i18n/locales/es/selfupdate.toml
matches internal/app /selfupdate\.Commands\(/
matches cmd/phpv/main.go /ReleasesURL/
```

### [x] Task 3: the install script

**Goal.** `irm https://github.com/joalvm/phpv/releases/latest/download/install.ps1 | iex` installs the newest phpv and sets up the machine.

**Delivery.**

- **`internal/installscript/install.ps1`**, under the spec's Install section.
  - **Shell.** It runs in Windows PowerShell 5.1 and in PowerShell 7. It turns on TLS 1.2 for its requests, and stops at the first error.
  - **Architecture.** It reads `PROCESSOR_ARCHITEW6432` when set, else `PROCESSOR_ARCHITECTURE`. `AMD64` maps to `amd64` and `ARM64` to `arm64`. Any other value stops it with a line that says phpv needs 64-bit Windows.
  - **The release.** The URL of the releases is `PHPV_RELEASES_URL` when set, else `https://github.com/joalvm/phpv/releases`. It reads `checksums.txt` of the latest release, and takes the zip of its architecture and that zip's SHA-256.
  - **Download and check.** It downloads the zip into a new temporary folder and checks its SHA-256. A mismatch, a missing zip or a failed download stops it before it writes anything under `PHPV_HOME`, and removes the temporary folder.
  - **Install.**
    - It puts `phpv.exe` in `%PHPV_HOME%\bin`, or in `%LOCALAPPDATA%\phpv\bin` when `PHPV_HOME` is not set, replacing an older one.
    - It then runs `phpv.exe setup`.
    - It never calls `exit`, which would close the shell that runs `irm | iex`. A failure throws an error instead, and a `phpv setup` that exits non-zero is such a failure.
  - **Output.** Its own lines are in English, which the spec allows for the script only.
- **`internal/installscript/install_windows_test.go`.**
  - The tests serve a fake release from `httptest`: `checksums.txt`, and zips that hold a stand-in `phpv.exe`.
  - The stand-in is a small Go program, built once per run, that records its arguments.
  - Each test runs `powershell.exe -NoProfile -Command`, which passes the script's text to `Invoke-Expression`, as `irm | iex` does. It never uses `-File`.
  - `PHPV_HOME`, `LOCALAPPDATA` and `PHPV_RELEASES_URL` point at temporary folders and the server.

**Tests.**

- **The architecture's zip.** The zip of the machine's architecture lands as `%PHPV_HOME%\bin\phpv.exe`, and the stand-in ran once, with `setup`.
- **Exit codes.**
  - A stand-in that exits 1 makes the script fail.
  - After a good install, a command that follows the script in the same shell still runs, so the script never closed the shell.
- **Without `PHPV_HOME`,** `%LOCALAPPDATA%\phpv\bin` is used.
- **An older `phpv.exe`** is replaced.
- **Failures:** a checksum mismatch, a release without the machine's zip, and a server error each stop the script with a non-zero exit code. Each leaves `PHPV_HOME` as it was, and leaves no temporary folder.
- **Architecture variables.**
  - `PROCESSOR_ARCHITEW6432` wins over `PROCESSOR_ARCHITECTURE`.
  - An `x86` machine stops with the 64-bit line.

**Do not.**
- Install the VC++ runtime or PHP. `phpv setup` and `phpv install` do that.
- Edit the user `PATH`, which `phpv setup` does.

**Close.** Touched checks of `installscript`; the full checks.

```check
file internal/installscript/install.ps1
file internal/installscript/install_windows_test.go
contains internal/installscript/install.ps1 "PHPV_RELEASES_URL"
contains internal/installscript/install.ps1 "PROCESSOR_ARCHITEW6432"
contains internal/installscript/install.ps1 "checksums.txt"
```

### [x] Task 4: the release

**Goal.** Pushing a tag `vX.Y.Z` publishes the release, and every pull request proves that the release still builds.

**Delivery.**

- **`.goreleaser.yaml`**, under the spec's Releases section.
  - **Build.** `cmd/phpv` for `windows` on `amd64` and `arm64`, with `CGO_ENABLED=0` and `-trimpath`, and with the time of the commit as the files' time.
  - **Archives.** Zips named `phpv_<version>_windows_<arch>.zip`, each holding `phpv.exe`, `LICENSE` and `NOTICE`.
  - **Checksums.** `checksums.txt`, with SHA-256.
  - **Signature.** A keyless cosign signature of `checksums.txt`, as the bundle `checksums.txt.sigstore.json`.
  - **Release assets.** `internal/installscript/install.ps1`, published as `install.ps1`.
  - **Changelog.** From the commits: `feat` under Features, `fix` under Fixes, the rest under Other.
  - **Scoop manifest.** Written to the `bucket` folder of `joalvm/scoop-bucket`, with the token from the environment variable `SCOOP_BUCKET_TOKEN`. Its license is Apache-2.0, and its notes say to run `phpv setup`.
  - **Version check.** A release whose `phpv.exe` does not carry the tag as its module version, as `go version -m` prints it, fails before anything is published.
  - **`goreleaser check`** passes with no deprecation notice.
- **`.github/workflows/release.yml`.**
  - It runs on a push of a tag `v*`, in one job on `ubuntu-latest`, with `contents: write` and `id-token: write` only.
  - Steps:
    1. checkout with the whole history;
    2. setup-go from `go.mod`;
    3. cosign-installer with cosign v3.1.6;
    4. goreleaser-action with GoReleaser v2.20.6, running `release --clean`.
  - It passes `GITHUB_TOKEN` and the secret `SCOOP_BUCKET_TOKEN`.
- **`.github/workflows/ci.yml`.**
  - A job `release-check` runs `goreleaser check`, then a snapshot build that signs and publishes nothing, with no secret.
  - It fails when a snapshot `phpv.exe` carries no module version, which shows as `(devel)`.
  - The final `ci` job needs it.
  - Its Go cache follows the pattern of the other jobs.

**Tests.**
- `go tool actionlint` reports nothing.
- On the branch, `ci.yml` started by `workflow_dispatch` passes, `release-check` included. Its snapshot holds both zips, each with `phpv.exe`, `LICENSE` and `NOTICE`, and `checksums.txt` names both.
- A mutant that builds with `-buildvcs=false`, so that `phpv.exe` carries `(devel)`, turns `release-check` red. Show it in one run, then revert it.

**Do not.**
- Create a tag or a release.
- Touch the scoop-bucket repository or the secrets.
- Publish Linux or macOS builds.

**Close.** `go tool actionlint`; the `workflow_dispatch` run of `ci.yml` on the branch.

```check
file .goreleaser.yaml
contains .goreleaser.yaml "scoop-bucket"
contains .goreleaser.yaml "SCOOP_BUCKET_TOKEN"
contains .goreleaser.yaml "sigstore.json"
contains .goreleaser.yaml "install.ps1"
file .github/workflows/release.yml
contains .github/workflows/release.yml "id-token: write"
matches .github/workflows/ci.yml /release-check/
```

### [x] Task 5: debts of parts 10 and 11

**Goal.** The waits, the launcher copy, the setup document and the flaky test that parts 10 and 11 left behind behave as the spec and the skills say.

**Delivery.**

- **The wait for a busy file is a parameter.**
  - The wait that a rename gives a busy file, 2 seconds in production, is a parameter that tests set in milliseconds. That covers `download`, the launcher copy, `composer.phar`, and the `php.ini` renames of `phpini`.
  - `app.Deps.BusyWait` carries it, as `LockWait` carries the wait for the lock, and `cmd/phpv` leaves it at zero for the production value.
  - No test of a held file waits the production time.
- **`download`** gets the test that part 10 left out. A destination that a test holds busy for less than the wait is replaced on a retry. One held for longer gives a `ReplaceError`, and leaves the destination as it was.
- **The launcher refresh.**
  - It no longer runs before `phpv setup`, which copies the launcher itself, nor before the text of a double click.
  - So `phpv setup` reports `copied: true` whenever its run brought the launcher up to date, and waits for a busy launcher only once.
- **The launcher copy and `home.Clean`.**
  - A launcher copy in one phpv never makes the command of another fail. Today `home.Clean` cannot delete the temporary file of a copy in progress.
  - A temporary file that vanished before its rename is not reported as `launcher_in_use`.
- **The setup document.** When the old script shares the folder of phpv, `phpv setup --json` lists the two old files that the text names, in a field `old_files`, and keeps `old_script` null.
- **The flaky test.** `TestText_TimeoutsCutAnAttemptAndAreRetried/headers_never_sent` of `download` failed once on a loaded machine. Find why, and make it pass for a reason that does not depend on the machine's load.

**Tests.**

- **The waits.**
  - The tests that hold `composer.exe`, `composer.phar` or a `php.ini` open finish in well under a second each.
  - A mutant that ignores the parameter brings their wait back to 2 seconds.
- **`download`:** the busy destination is replaced, and the destination that stays busy gives a `ReplaceError`.
- **Setup and the double click.**
  - `phpv setup` over a stale launcher reports `copied: true` and copies once.
  - A double click copies nothing.
- **`home.Clean`.** A command run while another process holds a launcher copy's temporary file succeeds.
- **The setup document.** The `--json` golden of that layout lists `old_files`, in English and Spanish.
- **The flaky test** passes 20 runs in a row with `-count=20`, under `GOFLAGS=-p=2`.

**Do not.** Change the production wait, or the spec's behavior of a busy file.

**Close.** Touched checks of `platform`, `download`, `composer`, `phpini`, `home`, `setup` and `app`; the full checks.

```check
matches internal/app /BusyWait/
matches internal/setup /json:"old_files/
```

## Debts

- Task 2, choice: `internal/selfupdate/selfupdatetest` holds the fake page of releases (checksums.txt, the redirect of `latest`, the zips, failures) and the zip builders; the Pieces table does not name it, and `selfupdate`, `app` and the install script tests share it, so the format of the release files has one owner.
- Task 2, choice: `composer.IsLauncherInUse` is exported, so `selfupdate` tells a launcher in use from any other launcher error without the unexported type.
- Task 2, choice: `selfupdate.download_failed` and its hint are keys beyond the list of the plan, for a `checksums.txt` or a zip that cannot be downloaded; a zip whose sum does not match reads as `versions.checksum_mismatch`, which comes first in `errorTable()`.
- Task 2, choice: `findZip` skips every line whose version is no plain release (a pre-release, a leading zero), since it can never be newer, so a release that lists only such zips reads as `no_release_build`.
- Task 2, choice: `phpv_in_use` covers every error that deletes `phpv.exe.old` except a missing file, since Windows gives no error that tells a running program from another refusal.
- Task 2, choice: a launcher copy that fails after the swap never fails the update; only a launcher in use adds the second line, and any other error goes to `--verbose`.
- Task 2, choice: without a phpv folder (no `PHPV_HOME`) the update runs and refreshes no launcher; the text of a phpv newer than the latest release names its own version.
- Task 2, finding: a write that fails beside the executable, like a phpv under Program Files without rights, has no row in the table and reads as an unexpected error with exit 1.
- Task 2, finding: the test that keeps the permissions of the old phpv.exe runs only on Linux and macOS, so its mutant (a fixed 0600) was not run on this Windows machine; CI runs it.
- Task 2, finding: the tests with a launcher in use wait 2 s on the busy rename of `platform.Rename` until Task 5 turns the wait into a parameter.
- Task 3, choice: `internal/installscript/doc.go` gives the folder a package of its own, so `go test` finds the tests; no Go code imports it, and `.goreleaser.yaml` publishes `install.ps1` from there.
- Task 3, choice: the stand-in `phpv.exe` is the program `internal/installscript/testdata/standin`, which `TestMain` builds once with `go build` and passes by an environment variable; it also has a `hold` mode that stays open, so a test can replace a phpv.exe that runs.
- Task 3, choice: the test files are `install_windows_test.go`, `failures_windows_test.go` and `scenario_windows_test.go` (the shells, the fake release and the checks), plus `install_test.go`, which reads the script on every system: it must be plain ASCII and never call `exit`.
- Task 3, choice: the script runs in a script block (`& { ... }`), so its settings and variables leave no trace in the shell of the caller; a function in it turns a failed download into one line that names the URL; when a `phpv.exe` is there, it renames it to `phpv.exe.old` first, as `phpv self-update` does, and puts the new file in its place; it deletes the `.old` at once when no program runs it, and the next phpv command deletes one that runs.
- Task 3, choice: the tests run the script in Windows PowerShell and in PowerShell 7 (a machine without PowerShell 7 skips it), and in the 32-bit Windows PowerShell for the case of `PROCESSOR_ARCHITEW6432` (a machine without it skips that test), always with `Invoke-Expression` and never with `-File`.
- Task 3, finding: Windows moves `PROCESSOR_ARCHITEW6432` into `PROCESSOR_ARCHITECTURE` when it starts a 64-bit process, so the test cannot set both for a 64-bit shell; the precedence is tested only in the 32-bit Windows PowerShell, where Windows sets both, and the 64-bit shells test `AMD64`, `ARM64` and `x86` through `PROCESSOR_ARCHITECTURE` alone.
- Task 3, finding: Windows PowerShell 5.1 started with the `PSModulePath` of this machine's own session could not find `Get-FileHash`; the tests drop that variable, so each shell builds its own.
- Task 3, choice: the TLS setting is tested without TLS: the test shell shadows `Invoke-WebRequest` with a function that records `[Net.ServicePointManager]::SecurityProtocol` at each download, since the fake server speaks plain HTTP. The script adds TLS 1.2 to the protocols of the shell, leaves a shell on `SystemDefault` as it is, since adding to it would pin the shell to TLS 1.2 alone, and gives the caller's setting back when it ends, also when it fails.
- Task 3, choice: the old `phpv.exe` is neither deleted nor overwritten until the new file is in place. `Move-Item -Force` over a file deletes the destination before it moves, in Windows PowerShell 5.1 and in PowerShell 7, so a move that failed after that left no `phpv.exe`; no move of the script uses it. When a `phpv.exe` is there, the script deletes a leftover `phpv.exe.old`, renames the `phpv.exe` to `phpv.exe.old`, which Windows allows for a program that runs, and moves the new file to `phpv.exe`. When the new file cannot take its place, the old one is renamed back, and the error says where the old file is if even that fails. Each move is tried again for about 1.5 seconds. Once the new file is in place, the script deletes the `.old` when it can. Between the two renames there is a moment with no `phpv.exe`, and a shell that dies there leaves the old one at `phpv.exe.old`. Most tests make `Move-Item` fail by shadowing it with a function in the test shell, which fails the first n moves of each kind; one drives the real `Move-Item` and holds the new file with a handle that shares no delete, longer than the retries, opened by a shadow of `Copy-Item`, since the name of the file is random. All run in Windows PowerShell 5.1 and PowerShell 7; every test folder has a space and non-ASCII letters, like `mi home ñandú`.
- Task 3, finding: `irm ... | iex` runs a script that the server sends as `application/octet-stream`, as GitHub does for a release asset, in both shells; checked against a local server.
- Task 4, choice: the version check is `.github/scripts/check-version.sh`, which a post-build hook of `.goreleaser.yaml` runs on every `phpv.exe`: a release must carry the tag as its module version, a snapshot any version but `(devel)`. A script file keeps the shell out of the YAML, and `.github/scripts/` is not in the Pieces table.
- Task 4, choice: a tag that `buildinfo.IsRelease` refuses, like `v0.1.0-rc.1` or `v01.2.3`, stops the release before it builds anything: `release.yml` still starts on every `v*` tag, since a glob cannot say "no leading zero", and the first hook of GoReleaser, `before.hooks` in `.goreleaser.yaml`, runs `.github/scripts/check-tag.sh`, which passes a snapshot whatever its tag. `TestCheckTagScript_AgreesWithIsReleaseOnEveryTag` holds the script to `IsRelease` on every row of its table, and `TestGoreleaserConfig_RunsTheCheckOfTheTagBeforeItBuildsAnything` holds the hook in its place. Shown with GoReleaser v2.20.6 in a scratch clone: tags `v0.1.0-rc.1` and `v01.2.3` ended at the hook with no `dist` folder, `v0.1.0` and a snapshot passed it, and a clone with the hook removed built both zips and a Scoop manifest `0.1.0-rc.1` from the first tag; `ci.yml` does not repeat it, since the snapshot run already runs the hook with `true`.
- Task 4, choice: `ci.yml` runs `goreleaser release --snapshot --clean --skip=sign`, since GoReleaser v2.20.6 skips announce, publish and validate in a snapshot but still signs, and `release-check` has no cosign; it then checks that each zip holds `LICENSE`, `NOTICE` and `phpv.exe` and that `checksums.txt` names both and matches them.
- Task 4, choice: `release.github` names `joalvm/phpv` in `.goreleaser.yaml`, so the release and the Scoop URL never depend on the remote of the clone that builds; `release.yml` runs setup-go without a cache, so a release never builds from a cache another run saved.
- Task 4, choice: the `scoops` section of GoReleaser v2.20.6 has no field for the notes of a manifest, so the manifest's `post_install` prints the line that says to run `phpv setup`.
- Task 4, finding: the release job fails at the Scoop step until the secret `SCOOP_BUCKET_TOKEN` exists in the repository, which the owner creates; nothing here creates it.
- Task 4, finding: Docker Desktop on this machine started no new container (`docker run` stayed in Created), so GoReleaser v2.20.6 ran from its Windows release, checked against its `checksums.txt`: `goreleaser check` passed with no notice, a snapshot and a tagged build in a scratch clone gave both zips and `v0.1.1` as the module version, and a `-buildvcs=false` mutant made the hook fail in both modes with `(devel)`; the mutant was not shown in a second run of `ci.yml`, since one run was allowed.
- Task 4, finding: the single `workflow_dispatch` run of `ci.yml` on `ed37750` (run 48750813076) passed every job but `test (macos-latest)`: the goldens of `TestSelfUpdate_ReportsEachFailureWithItsCodeAndTexts` named `amd64`, and a macOS runner is arm64. `4a55002` writes `<arch>` in place of the architecture before the comparison; no second run confirmed it on macOS.
- Task 5, choice: the wait for a busy file reaches the code as `platform.RenameWithin(old, new, wait)`, with `platform.BusyWait` (2 s) and `platform.IsBusy` exported; `home.Options.BusyWait` and `download.Options.BusyWait` carry it, `Home.Rename` renames with the wait of that home, and `app.Deps.BusyWait` fills both (zero is 2 s, and `cmd/phpv` leaves it zero).
- Task 5, choice: the launcher copy of `composer`, and `Generate` and the commit of `phpini`, rename through `Home.Rename`; the renames inside `home` (atomic writes of layers, set-aside folders, staging) and the direct ones of `versions` and `selfupdate` keep the production wait.
- Task 5, finding: tests that hold a layer (`home.WriteFile` is a function of no home), a folder set aside or a version that a terminal holds still wait 2 s or more: `TestImport_StopsWhenALayerCannotBeWritten`, `TestImport_StopsWhenTheBackupCannotBeWritten`, `TestMigrate_WritesNothingWhenABackupCannotBeWritten` and `TestApply_WritesNoPHPIniWhenTheLayerCannotBeWritten` of `phpini`, the `TestWriteFile_*` and `TestHome_SetAsideRefusesAFolderInUse` of `home`, and a dozen of `versions` (3 to 6 s each); the task names composer.exe, composer.phar and php.ini only.
- Task 5, finding: `versionsService` gives its home the wait too, but no path of `versions` renames a held file through it (only the php.ini of a staging folder), so a mutant that drops it survives.
- Task 5, choice: no test of the wait for a busy file reads a clock, since a bound on a whole run fails on a loaded or race-built runner. The test holds the file, sets a wait of 50 ms, and wraps the call in `platformtest.TrapLongWait`, `TrapLongWaitOnTemp` or `TrapLongWaitOnRun`, which free the file 1.8 s after the call starts, after it writes its first `.tmp-` file, or after the program it starts between that file and the rename runs, which the fake PHP shows in its run log. A call that gives up with the wait it was given fails as the test expects, and one that waits the 2 s of production finds the file free and succeeds, which turns the test red. The checks of a new php.ini take the last trap: on a slow runner the two PHP checks between the `.tmp-` file and the rename took longer than a delay that runs from the file, and the call renamed after the file was free. The one that checks that a rename does not wait on another error does the same, with a file that appears after 1.5 s.
- Task 5, choice: `home.Clean` keeps a temporary entry that another program holds, with no error: `removeTemporary` skips a deletion that `platform.IsBusy` calls busy, which on Windows includes access denied. A leftover that a program holds no longer stops a command, so the `phpini` test that expected `Apply` to stop on one became `TestApply_GoesThroughWhileAnotherProgramHoldsALeftover`; Windows gives no other failure of `Clean` that a test can make for certain.
- Task 5, choice: a launcher copy whose temporary file vanished before the rename is a plain error that names both paths, never `launcher_in_use`, and it is not retried.
- Task 5, choice: the launcher refresh is the `PersistentPreRun` of the root command, which skips the commands of `setup.Commands`: it runs after the hook of cobra, so a double click ends the run first, and `phpv setup` finds the stale launcher and reports `copied: true`. A help or a flag error refreshes nothing now, and `phpv help` and `phpv --version` still do.
- Task 5, choice: the double click test starts a copy of the test binary named `explorer.exe`, which starts the test binary as phpv; mousetrap sees `explorer.exe` as the parent, so the real hook of cobra runs. The parent kills phpv once its text is out, so the run does not wait the 5 seconds of the text; a second case, with a parent named `terminal.exe`, shows that the same setup does refresh the launcher.
- Task 5, choice: `migration.old_files` is always in the document, an empty list when the old script does not share the phpv folder, as every other list of the document; `old_script` stays null in the layout that fills it.
- Task 5, finding: the flaky `headers_never_sent` case failed when the header timeout (250 ms) fired before the request reached the server, so the test that waited for two requests at the server found none; shown by delaying the connection past the timeout with the proxy hook. The test now counts the attempts at the client, through that hook, and passes 20 runs in a row under `GOFLAGS=-p=2`.
- Task 5, finding: the `fast()` options of the `download` tests carry a 50 ms wait for a busy destination, so the two tests whose destination is a folder, which Windows refuses as access denied, no longer wait 2 s.
