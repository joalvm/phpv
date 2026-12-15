# 18. Install script and release provenance

**Goal:** every file of a release, the install script included, can be checked against the workflow that built it, and the script itself fails safely and clearly. Today `checksums.txt` does not name `install.ps1`, so nothing signed covers the script that most users pipe into their shell; the script follows a redirect wherever the shell follows it; a `phpv.exe.old` that a running phpv holds ends in a raw `Move-Item` error after a second and a half of retries; and a release run may publish another tag of the same commit than the one that was pushed.

**What stays out:** Authenticode signing ([Q4 of the spec](../specs/core-and-config.md#open-questions)). An SBOM: a Go binary already carries the list of its modules, which `go version -m phpv.exe` prints, so a second list adds a file to keep right and nothing a user can check that they cannot today. Checking the cosign bundle inside `phpv self-update` (out of part 17, for the reason given there). The documentation of how to verify a release: the orchestrator writes it when this part ships, as the index says.

## Architecture

- The script stays one file, `internal/installscript/install.ps1`, that runs in Windows PowerShell 5.1 and PowerShell 7, never calls `exit`, and prints English only. Its tests, in `internal/installscript`, run it in each shell against a fake release.
- The release stays one GoReleaser run in `.github/workflows/release.yml`. This part adds lines to `.goreleaser.yaml` and steps and permissions to that job; the snapshot build of `release-check`, in `.github/workflows/ci.yml`, proves what can be proved before a tag.
- No Go package changes outside the tests of `internal/installscript`.

## Technologies

- Windows PowerShell 5.1 and PowerShell 7, the two shells of `shells` in `internal/installscript/scenario_windows_test.go`.
- GoReleaser v2.20.6 and cosign v3.1.6, as `.github/workflows/release.yml` pins them.
- `actions/attest` v4.2.2, new in this part: see "Libraries before code".

## Specification

The executor reads these before the first task:

- `docs/specs/core-and-config.md`: [Releases](../specs/core-and-config.md#releases), the script bullets of [Install](../specs/core-and-config.md#install), and "Workflow security" in [Workflows](../specs/core-and-config.md#workflows). They hold every contract of this plan.
- The skills `plan-execution`, `go-code-style`, `go-testing` and `git-workflow`.

## Global constraints

- One commit per task, on one branch, in the order of the tasks.
- Tests run with `GOMAXPROCS=6 go test -p 2`, never two suites at once. The tests of the script run on Windows only.
- A task that changes a file of `.github/workflows` runs `go tool actionlint`.
- Parts 16 and 17 may be built at the same time. Part 17 builds on `internal/selfupdate/selfupdatetest` as it is: this plan does not change that package, and what its tests need beyond it, like a TLS front or a redirect, is test code of `internal/installscript`.
- This plan changes no Go file outside `_test.go` files.
- The owner's tag publishes a release, never the executor: no task creates or pushes a tag.

## Libraries before code

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| The provenance of the release files | `actions/attest` v4.2.2, commit `1e69f48acb82d1966a394da916b4c1698aa569d6`, MIT, published 2026-08-04 (GitHub API of `actions/attest`, read on 2026-12-14) | Use it | It takes a checksums file as its subjects, through `subject-checksums`, and names GoReleaser as that case in its README. Its default predicate is SLSA build provenance. |
| The same | `actions/attest-build-provenance` v4.2.2 | Not used | Its README at that version says it is a wrapper on `actions/attest` and that new uses take `actions/attest`. |
| `install.ps1` in `checksums.txt` | `checksum.extra_files` of GoReleaser, with `glob` and `name_template` (the `Checksum` and `ExtraFile` definitions of `https://goreleaser.com/static/schema.json`, read on 2026-12-14) | Use it | The field exists for this, and the open-source GoReleaser has it. |
| The tag of a release | `GORELEASER_CURRENT_TAG`, which `internal/pipe/git/git.go` of GoReleaser v2.20.6 reads, and its cookbook `set-a-custom-git-tag` describes | Use it | One line of the job. |
| An SBOM | Syft through the `sboms` section of GoReleaser | Not added | Out of this part, as "What stays out" says. |
| A TLS server for the tests | `net/http/httptest` of the standard library, `NewTLSServer` | Standard library | Test code only. |

No task adds a Go module.

## Pieces

| Piece | File | What it does |
|---|---|---|
| The `https` rule of a download | `internal/installscript/install.ps1` | Stops before it asks an address that is not `https`, for a download that started on `https`. |
| The held `phpv.exe.old` message and `PHPV_INSTALL_RETRY_MS` | `internal/installscript/install.ps1` | Names the file a running phpv holds; makes the retry wait a value a test sets. |
| `install.ps1` in `checksums.txt` | `.goreleaser.yaml`, checked in `.github/workflows/ci.yml` | The signature of `checksums.txt` covers the script. |
| The attestation step | `.github/workflows/release.yml` | Attests the build provenance of every file that `checksums.txt` names. |
| The tag of the push | `.github/workflows/release.yml` | Gives GoReleaser the tag that started the run. |

## Tasks

### [x] Task 1: the script refuses a download that leaves `https`

**Goal:** a release address or a mirror that redirects down to plain `http` cannot make the script fetch a file over a connection anyone can change. `Save-Download` in `internal/installscript/install.ps1` calls `Invoke-WebRequest` with no rule for redirects.

**Delivery:**

- For each of the two downloads of the script, `checksums.txt` and the zip: when the address the script asks for starts with `https`, every address that a redirect names must start with `https` too. Otherwise the script stops before it asks that address for anything. The error names the address it refused and the one it came from.
- A download whose first address is `http`, as a test or a mirror sets through `PHPV_RELEASES_URL`, follows redirects as it does today.
- The script fails as it fails for any other download: it throws, never calls `exit`, writes nothing under the phpv folder, removes its work folder, and gives the shell back its TLS protocols.
- The rule holds in both shells. How the script keeps it is the executor's choice, shell by shell: following each redirect itself, or relying on a refusal that the shell already has.
- Two facts nobody has checked here, which the executor checks first, with a test that is red before the change:
  - Windows PowerShell 5.1 follows a redirect from `https` to `http` by itself.
  - PowerShell 7.4 and later refuse it by default, and take `-AllowInsecureRedirect` to follow it ([`Invoke-WebRequest`](https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.utility/invoke-webrequest)).
- The tests serve `https` from a `httptest.NewTLSServer` in the test files of `internal/installscript`. The shell of a test must trust its certificate, through what the test runs before the script, as `tlsProtocols` in `internal/installscript/tls_windows_test.go` already sets up a shell; `install.ps1` gets no way to skip a certificate check. Two ways the executor tries first, each unchecked here: in Windows PowerShell 5.1, a `ServerCertificateValidationCallback` of `Net.ServicePointManager` set from code that `Add-Type` compiles; in PowerShell 7, the `-SkipCertificateCheck` parameter of `Invoke-WebRequest`, added by the function that wraps it.

**Tests:** each in both shells, through `eachShell`.

- An `https` release whose `checksums.txt` redirects to a plain `http` server: the script fails and names the `http` address; that server saw no request; the phpv folder is as it was, and `assertShellIntact` holds.
- The same for the zip: `checksums.txt` comes over `https`, the zip redirects to `http`. The script fails the same way, and the `http` server saw no request.
- An `https` release whose files redirect to another `https` address: the script installs phpv.
- A plain `http` release whose files redirect to another `http` address: the script installs phpv, as today.
- The TLS cases of `tlsCases` in `internal/installscript/tls_windows_test.go` still pass.

**Do not:** change how many redirects a download may follow. Add a parameter or a variable that turns the rule off. Change `internal/selfupdate/selfupdatetest`. Pin certificates.

**Close:** the touched checks of `./internal/installscript/...`.

**Check:**

```check
file internal/installscript/redirect_windows_test.go
matches internal/installscript/redirect_windows_test.go /NewTLSServer/
```

### [ ] Task 2: a held `phpv.exe.old` is named, and the retry wait is a value

**Goal:** a user whose earlier phpv still runs learns what to close, and the tests of the script stop waiting the real retry time. Today the script tries to delete `phpv.exe.old` with errors silenced, then `Move-Retried` moves `phpv.exe` onto that name ten times, 150 milliseconds apart, and throws the raw error of `Move-Item`.

**Delivery:**

- When `phpv.exe.old` is still there after the script tried to delete it, the script stops before it moves anything. The error names that file with its full path, and says that a phpv that still runs holds it, to close that phpv and to run the script again. `phpv.exe` keeps its bytes, and `bin` holds no `.tmp-phpv.exe-` file when the script ends.
- `PHPV_INSTALL_RETRY_MS`: the milliseconds that `Move-Retried` waits between two tries. Not set, or empty, means 150. The number of tries stays 10.
- A value that is not a whole number from 0 up, like `abc`, `-1` or `1.5`, stops the script before it downloads anything. The error names the variable and the value.
- `newScenario`, in `internal/installscript/scenario_windows_test.go`, sets the variable to a few milliseconds for every test, so no test of the script waits the real retry time.

**Tests:** each in both shells.

- A `phpv.exe.old` that a running stand-in holds, with an older `phpv.exe` in place: the script fails, its output names the full path of `phpv.exe.old` and says to close the phpv that runs; `phpv.exe` and `phpv.exe.old` keep their bytes; `bin` holds no other file; the fake release saw the downloads, since the check comes after them.
- A `phpv.exe.old` that no program holds: the script removes it and installs, as today.
- `PHPV_INSTALL_RETRY_MS` set to `abc`, to `-1` and to `1.5`: the script fails and names the variable, and the fake release saw no request.
- `PHPV_INSTALL_RETRY_MS` set to `0`: the script installs.
- The cases of `internal/installscript/held_windows_test.go` still pass, and `TestInstall_ANewFileHeldLongerThanTheRetriesLeavesTheOldPhpvAsItWas` takes far less than a second per shell.

**Do not:** stop the phpv that runs. Change the number of tries. Change what `phpv self-update` does with `phpv.exe.old`: part 17 owns it.

**Close:** the touched checks of `./internal/installscript/...`.

**Check:**

```check
contains internal/installscript/install.ps1 "PHPV_INSTALL_RETRY_MS"
matches internal/installscript/scenario_windows_test.go /PHPV_INSTALL_RETRY_MS/
no-match internal/installscript/install.ps1 /Start-Sleep -Milliseconds 150/
file internal/installscript/retry_windows_test.go
matches internal/installscript/retry_windows_test.go /PHPV_INSTALL_RETRY_MS/
```

### [ ] Task 3: `checksums.txt` names `install.ps1`

**Goal:** the cosign signature of `checksums.txt` covers the install script, so a user can check the script they downloaded as they check a zip. Today `release.extra_files` of `.goreleaser.yaml` publishes `install.ps1` beside a `checksums.txt` that names only the two zips.

**Delivery:**

- `.goreleaser.yaml`: the `checksum` section takes `internal/installscript/install.ps1` through `extra_files`, under the name `install.ps1`, so `checksums.txt` has one more line, `<sha256>  install.ps1`, with the SHA-256 of the file that the release publishes.
- `.github/workflows/ci.yml`, step "Check the snapshot" of `release-check`: it fails unless `dist/checksums.txt` has exactly one line for `install.ps1`, whose SHA-256 is the one of `internal/installscript/install.ps1` in the checkout. It still checks each zip against `checksums.txt` and the hashes of the Scoop manifest. Nobody has run GoReleaser with this section: whether `sha256sum --check` of that step finds `install.ps1` in `dist` is for the executor to see in the first run of `release-check` on the pull request, and the step is right when that run is green and the three checks above are in it.
- What already reads `checksums.txt` keeps working for a phpv that is already installed: `findZip`, in `internal/selfupdate/release.go`, passes over a line that names no release zip, which a case of `internal/selfupdate/release_test.go` with a line for `install.ps1` already shows. The pattern of `install.ps1` takes only the zip of the machine, and this task adds the test that shows it.

**Tests:**

- `internal/installscript`, in `install_windows_test.go` and in both shells: a fake release whose `checksums.txt` also names `install.ps1`, in a line before the zips and in one after them, installs phpv as a release without that line does.
- The pull request's own run of `release-check` is green.

**Do not:** sign `install.ps1` with a signature of its own. Add other files to `checksums.txt`. Change the Scoop manifest. Change `internal/selfupdate`.

**Close:** the touched checks of `./internal/installscript/...`, and `go tool actionlint`.

**Check:**

```check
matches .github/workflows/ci.yml /install\.ps1/
matches internal/installscript/install_windows_test.go /install\.ps1/
```

### [ ] Task 4: each release attests the provenance of its files

**Goal:** `gh attestation verify <file> --repo joalvm/phpv` proves that a zip or the install script came out of this repository's release workflow, with no identity to type.

**Delivery:**

- `.github/workflows/release.yml`: one step after the GoReleaser step, `actions/attest` pinned as `actions/attest@1e69f48acb82d1966a394da916b4c1698aa569d6 # v4.2.2`, with `subject-checksums: dist/checksums.txt`. The step has no other input.
- The job's permissions gain `attestations: write` and `artifact-metadata: write`, beside `contents: write` and `id-token: write`. The README of `actions/attest` v4.2.2 gives the three it needs: `id-token` for the signing certificate, `attestations` to store the attestation, `artifact-metadata` for the storage record.
- The comment at the top of the job says what the step adds and that it runs after the release is published, so a failed attestation leaves a published release and a red run, as the spec says.
- If `go tool actionlint` refuses the permission `artifact-metadata`, the job leaves it out, the step sets `create-storage-record: false`, and the executor notes it in `## Debts`.
- The proof of the step itself is the next release, which only the owner's tag starts. The executor does not tag.

**Tests:** `go tool actionlint` reports nothing. No test can run the step before a release.

**Do not:** attest in `ci.yml`. Add an SBOM predicate. Change the cosign signing of `.goreleaser.yaml`. Give any other job a new permission.

**Close:** `go tool actionlint`.

**Check:**

```check
contains .github/workflows/release.yml "actions/attest@1e69f48acb82d1966a394da916b4c1698aa569d6 # v4.2.2"
contains .github/workflows/release.yml "subject-checksums: dist/checksums.txt"
contains .github/workflows/release.yml "attestations: write"
```

### [ ] Task 5: a release publishes the tag that was pushed

**Goal:** when the commit of a release also carries another tag, the run that the push of `vX.Y.Z` started publishes `vX.Y.Z`. Today GoReleaser picks the tag from git, and the `before` hook of `.goreleaser.yaml`, `.github/scripts/check-tag.sh`, judges whichever tag that is.

**Delivery:**

- `.github/workflows/release.yml`: the GoReleaser step gets `GORELEASER_CURRENT_TAG` in its `env`, with the value `${{ github.ref_name }}`, beside `GITHUB_TOKEN`. The value goes through `env` and never into a `run` line.
- The comment of the step says why: the tag of the push, not the tag git picks.
- `.github/scripts/check-tag.sh` and `.github/scripts/check-version.sh` stay as they are: they get the tag from GoReleaser, which now is the pushed one.

**Tests:** `go tool actionlint` reports nothing. `TestCheckTagScript`, in `internal/buildinfo/tag_script_test.go`, still passes.

**Do not:** set `GORELEASER_PREVIOUS_TAG`. Set the variable in `ci.yml`, whose snapshot has no tag. Change the ruleset of the `v*` tags.

**Close:** `go tool actionlint`, and the touched checks of `./internal/buildinfo/...`.

**Check:**

```check
matches .github/workflows/release.yml /GORELEASER_CURRENT_TAG: \$\{\{ github\.ref_name \}\}/
```

## Debts
