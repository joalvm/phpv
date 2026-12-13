# Scoop distribution: sourced findings

Verified on 2026-12-12. Each claim links to its owner's source; quotes are verbatim. **Not verified** marks what I could not confirm in a primary source. Sections 1 to 6 are facts; section 7 holds proposals, which are my analysis and not sourced.

Findings that touch the decision:

- A bucket is a git repository of JSON files, and nothing more. `scoop install <URL to a .json>` installs without any bucket, and Scoop fetches that URL again on every `scoop status` and `scoop update` (section 2, read from the code). A manifest attached to each GitHub release therefore stays current with no bucket repository, no token and no pull request.
- Neither official bucket takes phpv today: `joalvm/phpv` has 0 stars and 0 forks, and Main asks for 500 stars and/or 150 forks, Extras for 100 and/or 50 (section 3).
- Most well-known CLIs ship to Scoop only through the official buckets, with no `scoops` entry of their own. Projects that do keep their own bucket mostly use a repository named `scoop-bucket` or `scoop-<project>`. A few serve the bucket from the application repository itself (section 4).
- GoReleaser v2.20.6 still has the `scoops` pipe, and it is not deprecated. A bucket inside `joalvm/phpv` clashes with the ruleset on `main` (section 5).
- WinGet takes a portable zip with no Authenticode signature: no signing requirement appears in the repository docs. The real hurdles are an antivirus scan that cannot be argued away, a pull request from a fork, and a classic personal access token (section 6).

## 1. What a bucket is

- **Definition** ([Scoop wiki, Buckets][wiki-buckets]): "a bucket is a Git repository containing JSON app manifests". "Anyone can set up their own bucket with their own set of apps, and other people can add and install from this bucket—they just need to know the location of the bucket's Git repository."
- **Add.** `scoop bucket add <name> [<repo>]` ([usage][sc-bucket-cmd]). The name is the user's choice. `add_bucket` runs `git ls-remote` on the repository (line 150) and then `git clone <repo> <dir> -q` (line 157), into `~\scoop\buckets\<name>` ([`lib/buckets.ps1`][sc-buckets]). It is a full clone, with history.
- **Update.** `scoop update` runs `git pull -q` in each bucket ([`scoop-update.ps1`, lines 198 and 229][sc-update]). A bucket without a `.git` folder is skipped: "'<name>' is not a git repository. Skipped." ([line 183][sc-update]).
- **Where manifests live.** [`Find-BucketDirectory`][sc-buckets-dir] uses `<bucket>\bucket` when that folder exists, and the repository root otherwise. `scoop bucket list` counts manifests only in `<bucket>\bucket` ([line 116][sc-buckets-list]).
- **The application repository can be its own bucket.** It needs a `bucket\` folder, or JSON files at its root. Users then clone the whole application repository, history and source included. Section 4 lists projects that do this.
- **Sharing.** The wiki says: "If you want your bucket listed in the [Scoop Directory](https://github.com/rasa/scoop-directory), add a topic of `scoop-bucket` to its github page." ([Buckets][wiki-buckets]).
- **Template.** [`ScoopInstaller/BucketTemplate`][bucket-template] (162 stars) holds `.github`, `bin`, `bucket`, `deprecated`, `scripts`, `Scoop-Bucket.Tests.ps1` and a `bucket/app-name.json.template`. Per the wiki it adds CI, a workflow that runs `checkver` and `autoupdate` every 4 hours, and issue and pull request handlers.
- **Known buckets** ([`buckets.json`][known-buckets]): main, extras, versions, nirsoft, sysinternals, php, nerd-fonts, nonportable, java, games. A third-party bucket is not in the list; users add it by URL.

[wiki-buckets]: https://github.com/ScoopInstaller/Scoop/wiki/Buckets
[sc-bucket-cmd]: https://github.com/ScoopInstaller/Scoop/blob/v0.6.0/libexec/scoop-bucket.ps1#L10-L16
[sc-buckets]: https://github.com/ScoopInstaller/Scoop/blob/v0.6.0/lib/buckets.ps1#L123-L170
[sc-buckets-dir]: https://github.com/ScoopInstaller/Scoop/blob/v0.6.0/lib/buckets.ps1#L24-L26
[sc-buckets-list]: https://github.com/ScoopInstaller/Scoop/blob/v0.6.0/lib/buckets.ps1#L116
[sc-update]: https://github.com/ScoopInstaller/Scoop/blob/v0.6.0/libexec/scoop-update.ps1#L174-L183
[bucket-template]: https://github.com/ScoopInstaller/BucketTemplate
[known-buckets]: https://github.com/ScoopInstaller/Scoop/blob/master/buckets.json

## 2. Installing from a manifest URL

Scoop v0.6.0 (released 2026-09-30, tag `e6aa3b3`) is the latest release. Every file cited below is identical at tag `v0.6.0` and on master, except `lib/install.ps1`, where master adds only a `test_version_chars` helper.

- **Install.** The usage text of `scoop install` reads: "To install an app from a manifest at a URL: scoop install https://raw.githubusercontent.com/ScoopInstaller/Main/master/bucket/runat.json" ([`scoop-install.ps1`][sc-install-cmd]). The wiki says the same: "If you make your app manifest publicly available on the web, anyone can install it once they know the URL." ([Creating an app manifest][wiki-create]).
- **The app name** comes from the file name: `appname_from_url` is `(Split-Path $url -Leaf) -replace '.json$', ''` ([`lib/core.ps1`][sc-core]). The asset must be called `phpv.json` to install as `phpv`.
- **What Scoop records.** `save_install_info` writes `{architecture, url, bucket}` into `scoop-install.json` (older installs wrote `install.json`, and the reader falls back to it), and `save_installed_manifest` stores the downloaded manifest ([`lib/manifest.ps1`, lines 123 to 154][sc-manifest], [`lib/install.ps1`, lines 72 and 73][sc-install-lib]). For a URL install the `bucket` is empty.
- **Update.** The function `manifest($app, $bucket, $url)` ([lines 115 to 121][sc-manifest]) is:

  ```powershell
  function manifest($app, $bucket, $url) {
      # bucket HEAD wins; url is only the source for URL/pinned installs
      if ($bucket) { return parse_json (manifest_path $app $bucket) }
      $manifest = if ($url -match '^(ht|f)tps?://|\\\\') { url_manifest $url }
  ```

  `url_manifest` downloads the manifest with a fresh `WebClient` request ([lines 14 to 32][sc-manifest]).
- **`scoop status`** reaches the same function through `app_status`, which calls `manifest $app $install_info.bucket $install_info.url` ([`lib/core.ps1`, line 583][sc-core]).
- **`scoop update phpv`** and **`scoop update *`**: `update` reuses the first install's `architecture`, `bucket` and `url` (line 266), and for a URL install sets `$app = $install.url` after the comment "use the url of the install json if the application was installed through url" (lines 383 to 385). It compares versions and reinstalls from that URL ([`scoop-update.ps1`][sc-update-url]).
- **Bucket sync.** `scoop update <app>` pulls the buckets only when Scoop's own last update is at least 3 hours old (`is_scoop_outdated`); bare `scoop update` always pulls (lines 416 to 423). A URL install does not depend on that sync.
- **Consequence.** `https://github.com/joalvm/phpv/releases/latest/download/phpv.json` is fetched afresh each time, so each release's manifest is what users see, and `checkver` and `autoupdate` play no part. GitHub's `latest` skips pre-releases and drafts. The Scoop side is proved from code, not by running Scoop.
- **The redirect.** `url_manifest` calls `(New-Object Net.Webclient).DownloadData($url)` ([lines 14 to 19][sc-manifest-url]). On 2026-12-12, in Windows PowerShell 5.1.26100, `(New-Object Net.WebClient).DownloadData('https://github.com/goreleaser/goreleaser/releases/latest/download/checksums.txt')` followed the redirect of `latest/download` and returned the file, 5271 bytes. GitHub's own documentation of the URL was not part of this research.
- **Real use.** Projects that document a URL install from the application repository: [`Splode/optimus`][optimus] (`scoop install https://raw.githubusercontent.com/Splode/optimus/main/optimus.json`) and `flyingpie/windows-terminal-quake` (a manifest under `scoop/` in the repository; its README notes the package moved to Extras). **Not verified:** I found no project that attaches its manifest to a GitHub release; the search was not exhaustive. oh-my-posh's current docs do not describe that route either.

[sc-install-cmd]: https://github.com/ScoopInstaller/Scoop/blob/v0.6.0/libexec/scoop-install.ps1#L10-L20
[wiki-create]: https://github.com/ScoopInstaller/Scoop/wiki/Creating-an-app-manifest
[sc-core]: https://github.com/ScoopInstaller/Scoop/blob/v0.6.0/lib/core.ps1#L583
[sc-manifest]: https://github.com/ScoopInstaller/Scoop/blob/v0.6.0/lib/manifest.ps1#L115-L121
[sc-install-lib]: https://github.com/ScoopInstaller/Scoop/blob/v0.6.0/lib/install.ps1#L72-L73
[sc-update-url]: https://github.com/ScoopInstaller/Scoop/blob/v0.6.0/libexec/scoop-update.ps1#L383-L385
[sc-manifest-url]: https://github.com/ScoopInstaller/Scoop/blob/v0.6.0/lib/manifest.ps1#L14-L19
[optimus]: https://github.com/Splode/optimus

## 3. The official buckets

**Criteria.** The page [Criteria for including apps in the main bucket][wiki-main] asks for "a reasonably well-known and widely used developer tool (e.g. if it's a GitHub project, it should have at least 500 stars and 150 forks)", "the latest stable version of the program", "a fairly standard install (e.g. uses a version-specific download URL, no elaborate pre/post install scripts)" and "a non-GUI tool". The issue forms restate the numbers: Main asks for "at least 500 stars and/or 150 forks" ([Main form][main-form]); Extras asks for "at least 100 stars and/or 50 forks" ([Extras form][extras-form]). Both ask for an English interface or documentation, a stable release and a standard install.

**How an app is proposed.** Through a `package-request` issue; [CONTRIBUTING][contributing] says: "We are very reluctant to accept random pull requests without a related issue created first."

**Excavator.** Main's [`excavator.yml`][excavator] is a cron job (`20 */4 * * *`) that runs `ScoopInstaller/GithubActions`. It reads `checkver` and `autoupdate` from each manifest. CONTRIBUTING says that "version-bump-only pull requests will not be accepted". So an accepted project needs no per-release work. For a Go project:

- `checkver: github` follows GitHub releases and ignores pre-releases.
- The default hash regex matches the GoReleaser `checksums.txt` line `<sha256>  <file>`. Main's [`goreleaser.json`][main-goreleaser] sets `"hash": {"url": "$baseurl/checksums.txt", "regex": "$sha256  $basename\\n"}`, and [`symfony-cli.json`][main-symfony] uses `$baseurl/checksums.txt` too.

**Is a project with few stars accepted?** Not on the evidence.

- `joalvm/phpv` had 0 stars and 0 forks on 2026-12-12, against 500 and/or 150 (Main) or 100 and/or 50 (Extras).
- The maintainer's standard reply on a request that fails the criteria, in Main issues [8936][main-8936], [8918][main-8918] and [8907][main-8907], is: "Please feel free to reopen this PR once it fully meets the criteria, or consider creating [your own bucket](https://github.com/ScoopInstaller/Scoop/wiki/Buckets#creating-your-own-bucket) instead." The stated reasons there were "No stable release for this package" and "doesn't fully meet the essential criteria", not stars alone.
- Of the last 100 closed `package-request` issues: Main 84 completed, 1 duplicate and 15 `not_planned`; Extras 60 completed, 18 duplicate and 22 `not_planned`.
- **Not verified:** whether a project just under the thresholds was ever accepted; I did not search for one.

**Names.** The package name in an official bucket is the manifest file name, so `scoop install phpv` once accepted. Third parties pick any bucket name when they `scoop bucket add`.

[wiki-main]: https://github.com/ScoopInstaller/Scoop/wiki/Criteria-for-including-apps-in-the-main-bucket
[main-form]: https://github.com/ScoopInstaller/Main/blob/master/.github/ISSUE_TEMPLATE/package-request.yml
[extras-form]: https://github.com/ScoopInstaller/Extras/blob/master/.github/ISSUE_TEMPLATE/package-request.yml
[contributing]: https://github.com/ScoopInstaller/.github/blob/main/.github/CONTRIBUTING.md
[excavator]: https://github.com/ScoopInstaller/Main/blob/master/.github/workflows/excavator.yml
[main-goreleaser]: https://github.com/ScoopInstaller/Main/blob/master/bucket/goreleaser.json
[main-symfony]: https://github.com/ScoopInstaller/Main/blob/master/bucket/symfony-cli.json
[main-8936]: https://github.com/ScoopInstaller/Main/issues/8936
[main-8918]: https://github.com/ScoopInstaller/Main/issues/8918
[main-8907]: https://github.com/ScoopInstaller/Main/issues/8907

## 4. What real projects do

Checked on 2026-12-12 against each project's own repository.

**Official bucket only, no bucket of their own.** These Go (and Rust) CLIs have a manifest in Main, and their `.goreleaser` file has no `scoops` block.

- Main: [gh][gh-json] (`cli/cli`), [ripgrep][rg-json], [fzf][fzf-json], [k9s][k9s-json], [starship][starship-json], [symfony-cli][main-symfony], [composer][composer-json], [glow][glow-json], [gum][gum-json], [task][task-json].
- Extras, not Main: [lazygit][lazygit-json].
- Caveat: `twpayne/chezmoi` documents `scoop install chezmoi` and also has a `twpayne/scoop-bucket`. I did not check whether it is in Main.

**Official bucket and their own bucket.** GoReleaser itself is in Main ([`goreleaser.json`][main-goreleaser]) and also publishes to [`goreleaser/scoop-bucket`][gr-bucket] (6 stars), described as "Scoop bucket for @goreleaser binaries, powered by @goreleaser". Its `scoops` block uses `directory: bucket` and a personal access token.

**One shared bucket for many projects.** Charm keeps [`charmbracelet/scoop-bucket`][charm-bucket] (31 stars) for `charm-gum`, `glow`, `crush`, `vhs` and more. Users run `scoop bucket add charm https://github.com/charmbracelet/scoop-bucket.git`. The shared [`goreleaser-full.yaml`][charm-meta] points `scoops.repository` at `charmbracelet/scoop-bucket` for every project.

**One bucket per project.** The repository is named `scoop-bucket` or `scoop-<project>`: `abhimanyu003/scoop-bucket` (for `sttr`), `kha7iq/scoop-bucket` (`pingme`), `xdagiz/scoop-bucket` (`xytz`), `quarkdown-labs/scoop-quarkdown`, `auth0/scoop-auth0-cli`, `twilio/scoop-twilio-cli`, `ory/scoop`.

**The bucket lives in the application repository.** I verified each of these by reading the repository.

| Project | Layout | What users type |
|---|---|---|
| [`nullstone-io/nullstone`][nullstone] (43 stars, Go) | `nullstone.json` at the root, written by GoReleaser with `repository` set to the same repo | `scoop bucket add nullstone https://github.com/nullstone-io/nullstone.git` |
| [`eklairs/tlock`][tlock] (198 stars) | `tlock.json` at the root | `scoop bucket add tlock https://github.com/eklairs/tlock` |
| [`Kryzern/Heimdall`][heimdall] (160 stars, Rust) | `bucket/heimdall.json` | `scoop bucket add heimdall https://github.com/Kryzern/Heimdall` |
| [`tekikaito/tmop`][tmop] (67 stars, Rust) | `bucket/tmop.json` | `scoop bucket add tmop https://github.com/tekikaito/tmop` |
| [`Yortw/winix`][winix] (15 stars) | `bucket/` with 26 manifests; README also lists winget | `scoop install winix/timeit`, or `winget install Winix.TimeIt` |

Nullstone's release bot pushes commits such as "Scoop update for nullstone version v0.0.214" straight to the default branch, so that repository has no rule against it. phpv's ruleset forbids that (section 5).

**Names.** A third-party bucket is conventionally `scoop-bucket` or `scoop-<name>`; the name users type at `scoop bucket add` is theirs.

[gh-json]: https://github.com/ScoopInstaller/Main/blob/master/bucket/gh.json
[rg-json]: https://github.com/ScoopInstaller/Main/blob/master/bucket/ripgrep.json
[fzf-json]: https://github.com/ScoopInstaller/Main/blob/master/bucket/fzf.json
[k9s-json]: https://github.com/ScoopInstaller/Main/blob/master/bucket/k9s.json
[starship-json]: https://github.com/ScoopInstaller/Main/blob/master/bucket/starship.json
[composer-json]: https://github.com/ScoopInstaller/Main/blob/master/bucket/composer.json
[glow-json]: https://github.com/ScoopInstaller/Main/blob/master/bucket/glow.json
[gum-json]: https://github.com/ScoopInstaller/Main/blob/master/bucket/gum.json
[task-json]: https://github.com/ScoopInstaller/Main/blob/master/bucket/task.json
[lazygit-json]: https://github.com/ScoopInstaller/Extras/blob/master/bucket/lazygit.json
[gr-bucket]: https://github.com/goreleaser/scoop-bucket
[charm-bucket]: https://github.com/charmbracelet/scoop-bucket
[charm-meta]: https://github.com/charmbracelet/meta/blob/main/goreleaser-full.yaml
[nullstone]: https://github.com/nullstone-io/nullstone/blob/main/.goreleaser.yml
[tlock]: https://github.com/eklairs/tlock
[heimdall]: https://github.com/Kryzern/Heimdall
[tmop]: https://github.com/tekikaito/tmop
[winix]: https://github.com/Yortw/winix

## 5. GoReleaser `scoops`

Checked against GoReleaser v2.20.6 ([docs][gr-scoop-doc], [pipe code][gr-scoop-go]).

- **Not deprecated.** The [deprecations page][gr-depr] lists only `scoop`, `scoops.folder` and `scoops.bucket` as removed in v2.0. `scoops` is current.
- **Target repository.** `scoops[].repository` takes `owner`, `name`, `branch`, `token`, `pull_request` and `git`. `directory` is a path inside it. A different repository and the same repository both work. The docs warn that "'scoop bucket list' will show 0 manifests if they are not in the root directory. In short, it's generally better to leave this empty." Scoop's code counts `<bucket>\bucket` as well (section 1), so `directory: bucket` is counted.
- **Pull request.** `pull_request.enabled: true` pushes to a branch and opens a pull request. With `pull_request.base`, `repository` becomes the head fork. The include says "Make sure the 'branch' property is different from base before enabling it. This might require a personal access token." ([`repository.md`][gr-repo]). `pull_request.token` exists since v2.18. A pull request into a forked repository does not work: "Opening pull requests to a forked repository (`go-github` does not have the required fields to do it)." ([`prs.md`][gr-prs]).
- **Over SSH.** `repository.git` takes `url`, `private_key` and `ssh_command`; "IMPORTANT: the key must not be password-protected." This pushes straight to a branch with a deploy key and needs no API token.
- **`skip_upload`.** `true` skips the commit and "leav[es] the responsibility of publishing it to the user". `auto` skips pre-releases. The manifest is still written to `dist/scoop/<directory>/<name>.json` and registered as a `ScoopManifest` artifact ([`scoop.go`, lines 170 to 200][gr-scoop-go]). `Run` does not read `repository`, so a config without one still builds the file.
- **Failure is soft.** The pipe has `ContinueOnError() == true` ([line 65][gr-scoop-go]), so a failed push does not fail the release.
- **Release asset.** The release pipe resolves `release.extra_files` at publish time, after every `Run` ([`release.go`, line 162][gr-release-go]), so `extra_files: [{glob: dist/scoop/phpv.json}]` attaches the manifest to the release. It creates the release first ([line 145][gr-release-create]), so a glob that finds nothing stops it after that. On 2026-12-12, `goreleaser release --snapshot --clean --skip=sign` of v2.20.6, with `skip_upload: "true"` and no `repository`, wrote `dist/scoop/phpv.json`, whose two hashes are the lines of `checksums.txt` for the two zips. A snapshot skips the release pipe, so the attach step itself is **Not verified** by a run.
- **Order.** The pipeline runs archive, checksums, sign, winget, brew and others, then scoop, then publish ([`pipeline.go`][gr-pipeline]).
- **Same-repository bucket under phpv's ruleset.** A push to `main` is refused, since the ruleset forbids direct pushes for everyone. A pull request from `GITHUB_TOKEN` starts no workflow, so `ci` never runs, and the required check would block it. A pull request from a personal access token does run `ci`, but then each release needs a merge by the owner. **Not verified:** whether a ruleset bypass actor for the release job would be allowed; it would also stop the rule from applying to everyone.

[gr-scoop-doc]: https://github.com/goreleaser/goreleaser/blob/v2.20.6/www/content/customization/publish/scoop.md
[gr-scoop-go]: https://github.com/goreleaser/goreleaser/blob/v2.20.6/internal/pipe/scoop/scoop.go#L170-L200
[gr-depr]: https://github.com/goreleaser/goreleaser/blob/v2.20.6/www/content/resources/deprecations.md
[gr-repo]: https://github.com/goreleaser/goreleaser/blob/v2.20.6/www/content/includes/repository.md
[gr-prs]: https://github.com/goreleaser/goreleaser/blob/v2.20.6/www/content/includes/prs.md
[gr-release-go]: https://github.com/goreleaser/goreleaser/blob/v2.20.6/internal/pipe/release/release.go#L162
[gr-release-create]: https://github.com/goreleaser/goreleaser/blob/v2.20.6/internal/pipe/release/release.go#L145
[gr-pipeline]: https://github.com/goreleaser/goreleaser/blob/v2.20.6/internal/pipeline/pipeline.go#L153-L163

## 6. WinGet as a full channel

Sources: the [`microsoft/winget-pkgs`][wgp] docs (master `f925d53`), the [`microsoft/winget-cli`][wgcli] code and specs (master `8605cb3`), the Microsoft Learn pages, and the tools' own repositories.

### 6.1 The manifest phpv needs

A package is three YAML files: a version file, a default-locale file and an installer file. The community repository forbids singleton manifests ([`Policies.md`][wgp-pol], [`Validation.md`][wgp-val]). The pull request template asks for the 1.28 schema.

- **Identifier.** `PackageIdentifier` is "generally in the form of `Publisher.Package`", case sensitive, and "must match the folder structure under the partition directory" ([version schema][wgp-schema]). For phpv that is `joalvm.phpv`, under `manifests/j/joalvm/phpv/<version>/`.
- **Required in the default locale** ([schema][wgp-schema-loc]): `PackageIdentifier`, `PackageVersion`, `PackageLocale`, `Publisher`, `PackageName`, `License`, `ShortDescription`, `ManifestType`, `ManifestVersion`. `Moniker` is optional.
- **Required in the installer file** ([schema][wgp-schema-inst]): `Installers[]` with `Architecture`, `InstallerType`, `InstallerUrl` and `InstallerSha256`. For a zip, `NestedInstallerType` and `NestedInstallerFiles[].RelativeFilePath` are required. Portable support arrived in winget 1.3 and zip in 1.5, and `PortableCommandAlias` is valid only for portable files.
- **Shape GoReleaser emits for phpv's archives** (golden file, [v2.20.6][gr-winget-golden]): `InstallerType: zip`, then per architecture `NestedInstallerType: portable`, `NestedInstallerFiles: [{RelativeFilePath: phpv.exe, PortableCommandAlias: phpv}]`, `InstallerUrl`, `InstallerSha256` and `UpgradeBehavior: uninstallPrevious`. `ManifestVersion` is 1.28.0. phpv builds windows `amd64` and `arm64`, which map to `x64` and `arm64`.
- **A live example** ([`junegunn.fzf` 0.75.0][wgp-fzf], created "with WinGet Releaser using komac v2.17.2"): the same zip plus nested portable shape, one `InstallerUrl` and `InstallerSha256` per architecture, taken from the GitHub release.

### 6.2 What `winget install` does with a portable zip

From the [portable spec][wgcli-spec], [`PortableInstaller.cpp`][wgcli-inst] and the winget-pkgs [FAQ][wgp-faq]:

- **Where.** `%LOCALAPPDATA%\Microsoft\WinGet\Packages\<PackageIdentifier>...` for user scope; the spec's example is `Packages/GitLab.gitlab-runner/`. `Program Files\WinGet\Packages` is for machine scope. The settings `PortablePackageUserRoot` and `PortablePackageMachineRoot` relocate it.
- **The folder name.** The package goes in `<root>\<product code>`, where the product code is `<PackageIdentifier>_<SourceIdentifier>`, made safe for a path (`GetPortableProductCode`, [`PortableFlow.cpp`, lines 57 to 72][wgcli-code]), like `joalvm.phpv_Microsoft.Winget.Source_8wekyb3d8bbwe`. `winget install --location` replaces that folder with any other ([lines 174 to 187][wgcli-location]).
- **On PATH.** A symlink named after `PortableCommandAlias` goes into `%LOCALAPPDATA%\Microsoft\WinGet\Links`, and that folder is appended to PATH "if they do not exist already". If making the symlink fails, winget "resort[s] to adding the package directory to PATH" and records `InstallDirectoryAddedToPath` ([lines 219 to 237][wgcli-inst]). The FAQ states the same: with "Developer Mode Enabled or Administrative Context: A links directory is created and added to the PATH", and "Otherwise: The full path to the installation folder is added to the PATH."
- **Scope.** Portable packages install per user by default; a manifest `Scope` is ignored.
- **What winget records.** An uninstall entry under `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\<ProductCode>`; for machine scope, under `HKLM`, in the 64-bit view for an x64 package and in the 32-bit view for any other ([`PortableARPEntry.cpp`, lines 35 to 60][wgcli-arp]). It can hold `DisplayName`, `DisplayVersion`, `Publisher`, `InstallDate`, `UninstallString`, `InstallLocation`, `TargetFullPath`, `SymlinkFullPath`, `SHA256`, `WinGetPackageIdentifier`, `WinGetSourceIdentifier`, `WinGetInstallerType`, `InstallDirectoryCreated` and `InstallDirectoryAddedToPath`. The product code is the one of the folder name above.
- **A zip records less.** A package extracted from an archive sets `RecordToIndex` ([`PortableFlow.cpp`, lines 201 to 204][wgcli-index]): winget records each file, with its SHA-256, in a portable index inside the install folder, and writes `TargetFullPath`, `SHA256` and `SymlinkFullPath` to the uninstall entry only for a bare portable exe ([`PortableInstaller.cpp`, lines 137 to 140 and 209 to 211][wgcli-record]). `InstallLocation` is written in both cases ([line 414][wgcli-location-value]). So, for phpv's zip, the uninstall entry names the folder and not the program.
- **Upgrade.** "The package is upgraded in the same path as the installed version": winget downloads, copies the new exe over the old one, updates the registry entry and re-points the symlink ([spec][wgcli-spec]). A running exe stops it: "Package in use. Either exit the program or use "--force" to upgrade." winget does not change the PATH of terminals that are already open.
- **A modified exe blocks the upgrade.** `PortableInstallImpl` serves install and upgrade. It compares the exe's SHA-256 with the `SHA256` it recorded. On a mismatch it warns `PortableHashMismatchOverrideRequired` and ends with an error unless `--force` is given ([`PortableFlow.cpp`, lines 309 to 337][wgcli-flow]). Read from code, not run.

### 6.3 Consequences for phpv's code

The spec's current rules: `phpv self-update` detects a Scoop install and otherwise replaces its own exe; `phpv setup` puts `%PHPV_HOME%\bin` and `%PHPV_HOME%\current` first in the user PATH and copies phpv to `bin\composer.exe`.

- **`self-update` must not touch a winget exe.** Replacing it leaves a file whose hash no longer matches winget's record, and the next `winget upgrade` stops without `--force` (6.2). So phpv has to tell the user to run `winget upgrade joalvm.phpv`, as it does for Scoop.
- **Detecting a winget install.** Three signals exist:
  - The resolved path of the running exe sits below a `WinGet\Packages` folder. It breaks when `PortablePackageUserRoot` moves the folder.
  - The registry entry under `HKCU\...\Uninstall\<ProductCode>`, or its `HKLM` twin, has a `WinGetPackageIdentifier` and an `InstallLocation` that holds the running exe; for a zip, `TargetFullPath` is absent (6.2). This survives a relocated folder and `--location`.
  - The path of a symlink in `WinGet\Links`. On Windows, what `os.Executable` returns for a process started through a symlink is **Not verified**; the Go docs say: "If a symlink was used to start the process, depending on the operating system, the result might be the symlink or the path it pointed to. If a stable result is needed, [path/filepath.EvalSymlinks] might help." ([`os/executable.go`][go-exe]). So the check should resolve the path with `EvalSymlinks` first.
- **`phpv setup` does not clash on the `phpv` name.** `bin\` holds `composer.exe`, and `phpv.exe` only when the install script put it there (spec, folder layout). With winget alone, `phpv` resolves through `WinGet\Links` and `composer` through `bin\`. Winget appends to PATH while `phpv setup` prepends, so with both a winget and a script install the script's `bin\phpv.exe` wins and `self-update` replaces that copy, not winget's.
- **The launcher refreshes itself.** After `winget upgrade`, `bin\composer.exe` is stale until the next phpv command copies it again. The spec already has that rule ("Stale copy", `bin\.launcher-version`).
- **A fallback path.** Without Developer Mode or admin, winget may put the package folder on PATH and create no Links folder (6.2), so a check must not look for `Links` alone.

### 6.4 The submission

- **Route.** A pull request to `microsoft/winget-pkgs` from a fork ([Learn: submit your manifest][learn-submit]). One pull request carries one package version, and the author signs the Microsoft CLA once ([`FirstContribution.md`][wgp-first]). Locally: `winget validate --manifest <path>` and `winget install --manifest <path>`.
- **Tools.**
  - [`wingetcreate`][wc] (v1.28.1.0): `wingetcreate new <url>` builds a manifest interactively; `wingetcreate update <id> -u <urls> -v <version> -t <token> --submit` updates one. The number of URLs must match the installer nodes already in the manifest. Architecture comes from a match on the URL, or an override like `'<InstallerUrl>|x64'`.
  - [Komac][komac] (v2.17.2): `komac update <id> --version <v> --urls <url> --submit`; `komac new` for a first manifest.
- **Validation.** A GitHub App runs 10 sequential checks ([`Validation.md`][wgp-val]): pull request, manifest, URLs (HTTPS, SmartScreen), URL domain, policy, catalog, installer scan, installation, installer metadata, completion.
  - **URL domain:** "Whether the domain of the `InstallerUrl` is an approved, official source for the publisher"; no shorteners or redirect services.
  - **Installer scan:** SHA-256 check, "static analysis and multiple antivirus engines", and a PUA check.
  - **Installation:** a silent install as a "standard (non-elevated) user", then a post-install Microsoft Defender scan; a detection gives `Validation-Defender-Error`.
- **An unsigned Go binary.** The docs ask for no signature (6.6). Exposure is the scan: "If a package is flagged by any of the security scans in the validation pipeline, it cannot be accepted into the repository, regardless of the application's legitimacy or intent." ([`Policies.md`][wgp-pol]). A false positive goes to `microsoft.com/wdsi/filesubmission` with the pull request URL, then a moderator re-runs validation with `@wingetbot run`. The Learn page adds that Microsoft first checks the false positive with the antivirus vendor and, if it stays undecided, rejects the pull request with `Binary-Validation-Error`.
- **Moderation.** After `Validation-Completed`, a community moderator reviews and approves; the pull request then merges itself, and "Changes typically appear in the WinGet source within one hour." The moderator labels `Portable-Archive` and `Zip-Binary` add `Blocking-Issue` ([`Moderation.md`][wgp-mod]), and the failure guide calls `Portable-Archive` "a **blocking issue**" ([`ValidationFailureGuide.md`][wgp-vfg]). **Not verified:** what makes a moderator apply them to a zip with a nested portable file; the fzf and goreleaser packages above were accepted in that shape.
- **Timers.** After 5 days without activity the pull request gets `No-Recent-Activity`, and 3 days later it closes ([README][wgp-readme]).
- **Time to merge.** No document states one. I measured the repository's own pull requests on 2026-12-12 (created to merged):
  - `junegunn.fzf` updates: 1.3 h, 1.4 h, 1.3 h, 2.3 h, 14.7 h and 58 h.
  - `goreleaser.mcp` updates: 1.3 h to 5.1 h in four cases, and about 8 and 11 days in two.
  - The 30 merged pull requests that a search for "New package" in the title returned: median about 13 h, minimum 1.0 h, maximum 179.5 h (7.5 days); 21 of the 30 took under 26 h.
  - This counts merged pull requests only, so it leaves out the ones that failed.

### 6.5 Per release

- **GoReleaser's `winget` pipe** ([docs][gr-winget-doc], [code][gr-winget-go]). Required: `publisher`, `short_description` and `license` (the last two default from project metadata), plus a `repository`. It writes the three files and commits them to `repository`, normally a fork of winget-pkgs, and with `pull_request.enabled` and `pull_request.base` opens the pull request into `microsoft/winget-pkgs`. It first tries to sync the fork. `skip_upload` works as in `scoops`; it has `ContinueOnError() == true`. It reads `.github/PULL_REQUEST_TEMPLATE.md` into the pull request body "to prevent extra work for maintainers of things like `winget-pkgs`". GoReleaser's own configuration is the model ([`.goreleaser.yaml`][gr-self]): `repository: {owner: goreleaser, name: winget-pkgs, token: "{{ .Env.GH_PAT }}", branch: "goreleaser-{{.Version}}", pull_request: {enabled: true, base: {owner: microsoft, name: winget-pkgs, branch: master}}}`. Its merged `goreleaser.mcp` pull requests, opened by `goreleaserbot`, show the route works.
- **Token.** [`wingetcreate`][wc-token] needs a classic token with `public_repo` and says "Fine-grained tokens are not supported". [Komac][komac] states: "komac needs a classic GitHub token to submit PRs to `winget-pkgs`", and says a fine-grained token can commit but "fails to create a pull request". [WinGet Releaser][wr] needs a classic token with `public_repo` and, optionally, `workflow`, and a fork of winget-pkgs under the same account (or `fork-user`). **Not verified:** the scopes GoReleaser's pipe needs. It uses the same GitHub API, so I expect the same limit.
- **WinGet Releaser** runs on `release: types: [released]`; it works only for a published, non-draft release, and "At least **one** version of your package should already be present in the Windows Package Manager Community Repository". The first submission is manual (`wingetcreate new` or `komac new`) for that tool. **Not verified:** whether GoReleaser's pipe can submit a package that is not yet in winget-pkgs. It writes the same three files a new-package pull request holds, but the docs say nothing about it.
- **Does a maintainer act per release?** Not when validation passes: the tool opens the pull request, and a Microsoft community moderator merges. The owner acts when validation fails (`Needs-Author-Feedback`, with the 5 plus 3 day timers), or when the key expires.
- **Owner's repositories.** This route pushes to the owner's fork of winget-pkgs, not to `joalvm/phpv`, so the ruleset on `main` is not involved.

### 6.6 Requirements on the release

- **Stable per-version URLs.** The policy prefers "unique URLs per version of a package to avoid the hash-mismatch errors", and warns about "vanity" URLs ([`Policies.md`][wgp-pol]). GitHub release asset URLs (`releases/download/<tag>/<file>`) fit; `latest/download` does not.
- **Official source.** Installer URLs "need to be discoverable on the publishers website" ([`Policies.md`][wgp-pol]); including `PackageUrl` helps moderators confirm it ([`Validation.md`][wgp-val]). Learn adds: "The installer comes directly from the publisher's website".
- **License and publisher.** `License` and `Publisher` are required fields (6.1). The `Publisher` should match the application publisher ([`Authoring.md`][wgp-auth]).
- **Signing.** I found no Authenticode requirement for a portable zip: not in `Policies.md`, `Authoring.md`, `FAQ.md`, `Validation.md` or the Learn policy page (v1.0). The only signing rule is for MSIX: "MSIX installers must be signed to be included in the Microsoft community package repository" ([installer schema][wgp-schema-inst]). Unsigned, phpv relies on the antivirus scans and SmartScreen reputation passing. **Not verified:** how often an unsigned Go binary fails them.

[wgp]: https://github.com/microsoft/winget-pkgs
[wgcli]: https://github.com/microsoft/winget-cli
[wgp-pol]: https://github.com/microsoft/winget-pkgs/blob/master/doc/Policies.md
[wgp-val]: https://github.com/microsoft/winget-pkgs/blob/master/doc/Validation.md
[wgp-schema]: https://github.com/microsoft/winget-pkgs/blob/master/doc/manifest/schema/1.28.0/version.md
[wgp-schema-loc]: https://github.com/microsoft/winget-pkgs/blob/master/doc/manifest/schema/1.28.0/defaultLocale.md
[wgp-schema-inst]: https://github.com/microsoft/winget-pkgs/blob/master/doc/manifest/schema/1.28.0/installer.md
[gr-winget-golden]: https://github.com/goreleaser/goreleaser/blob/v2.20.6/internal/pipe/winget/testdata/TestRunPipe/minimal/minimal.installer.yaml.golden
[wgp-fzf]: https://github.com/microsoft/winget-pkgs/blob/f925d53beea80b1ea74cf26217365b3fa008a0c2/manifests/j/junegunn/fzf/0.75.0/junegunn.fzf.installer.yaml
[wgcli-spec]: https://github.com/microsoft/winget-cli/blob/master/doc/specs/%23182%20-%20Support%20for%20installation%20of%20portable%20standalone%20apps.md
[wgcli-inst]: https://github.com/microsoft/winget-cli/blob/8605cb3b715965f0634659cf73a1ed6da89794e4/src/AppInstallerCLICore/PortableInstaller.cpp#L219-L237
[wgcli-flow]: https://github.com/microsoft/winget-cli/blob/8605cb3b715965f0634659cf73a1ed6da89794e4/src/AppInstallerCLICore/Workflows/PortableFlow.cpp#L309-L337
[wgcli-code]: https://github.com/microsoft/winget-cli/blob/8605cb3b715965f0634659cf73a1ed6da89794e4/src/AppInstallerCLICore/Workflows/PortableFlow.cpp#L57-L72
[wgcli-location]: https://github.com/microsoft/winget-cli/blob/8605cb3b715965f0634659cf73a1ed6da89794e4/src/AppInstallerCLICore/Workflows/PortableFlow.cpp#L174-L187
[wgcli-index]: https://github.com/microsoft/winget-cli/blob/8605cb3b715965f0634659cf73a1ed6da89794e4/src/AppInstallerCLICore/Workflows/PortableFlow.cpp#L201-L204
[wgcli-arp]: https://github.com/microsoft/winget-cli/blob/8605cb3b715965f0634659cf73a1ed6da89794e4/src/AppInstallerCommonCore/PortableARPEntry.cpp#L35-L60
[wgcli-record]: https://github.com/microsoft/winget-cli/blob/8605cb3b715965f0634659cf73a1ed6da89794e4/src/AppInstallerCLICore/PortableInstaller.cpp#L137-L140
[wgcli-location-value]: https://github.com/microsoft/winget-cli/blob/8605cb3b715965f0634659cf73a1ed6da89794e4/src/AppInstallerCLICore/PortableInstaller.cpp#L414
[wgp-faq]: https://github.com/microsoft/winget-pkgs/blob/master/doc/FAQ.md
[go-exe]: https://github.com/golang/go/blob/master/src/os/executable.go
[learn-submit]: https://learn.microsoft.com/windows/package-manager/package/repository
[wgp-first]: https://github.com/microsoft/winget-pkgs/blob/master/doc/FirstContribution.md
[wc]: https://github.com/microsoft/winget-create
[komac]: https://github.com/russellbanks/Komac
[wgp-mod]: https://github.com/microsoft/winget-pkgs/blob/master/doc/Moderation.md
[wgp-vfg]: https://github.com/microsoft/winget-pkgs/blob/master/doc/ValidationFailureGuide.md
[wgp-readme]: https://github.com/microsoft/winget-pkgs/blob/master/README.md
[gr-winget-doc]: https://github.com/goreleaser/goreleaser/blob/v2.20.6/www/content/customization/publish/winget.md
[gr-winget-go]: https://github.com/goreleaser/goreleaser/blob/v2.20.6/internal/pipe/winget/winget.go
[gr-self]: https://github.com/goreleaser/goreleaser/blob/main/.goreleaser.yaml
[wc-token]: https://github.com/microsoft/winget-create/blob/main/doc/token.md
[wr]: https://github.com/vedantmgoyal9/winget-releaser
[wgp-auth]: https://github.com/microsoft/winget-pkgs/blob/master/doc/Authoring.md

## 7. What fits phpv

This section is analysis. The facts it uses are in sections 1 to 6.

### 7.1 The routes

| Route | Users type | One-time setup | Per release | Costs |
|---|---|---|---|---|
| Separate bucket repository (a better name than `joalvm/scoop-bucket`: `scoop-phpv`, or a shared `scoop-bucket` for later tools, as Charm does) | `scoop bucket add <name> https://github.com/joalvm/<repo>`, then `scoop install phpv` | Create the repository, a token or deploy key, a secret | None: GoReleaser pushes | One more repository and a credential to rotate |
| `bucket/` in `joalvm/phpv` | `scoop bucket add phpv https://github.com/joalvm/phpv`, then `scoop install phpv` | A `bucket/` folder | A push or merge into `main` per release | The ruleset blocks the push (section 5); users clone the full repository |
| Manifest as a release asset | `scoop install https://github.com/joalvm/phpv/releases/latest/download/phpv.json` | In `.goreleaser.yaml`: `skip_upload: true` on `scoops`, an `extra_files` glob | None | No `scoop search`, no install by name, a long command to remember; the attach step is unrun |
| Official buckets (Main or Extras) | `scoop install phpv` | A `package-request` issue once the thresholds are met; `checkver` and `autoupdate` in the manifest | None: Excavator bumps it | Not possible now (0 stars); the maintainers' answer is to create one's own bucket |
| WinGet | `winget install joalvm.phpv` | A fork of winget-pkgs, a classic token with `public_repo`, the CLA, a first pull request | None when validation passes; a moderator merges | A broad token; a scan false positive blocks the version; `self-update` needs a winget branch; no new repository besides the fork |

### 7.2 Scoop only, WinGet only, both

- **Scoop only (release-asset manifest).** No new repository and no token. The audience is Scoop users. Per release: nothing.
- **WinGet only.** The widest audience, since winget ships with Windows 11 (**Not verified** here). It has the most setup (fork, classic token, CLA, a first pull request), and a version can wait days or be blocked by a scan with no way for the owner to speed it up. The install script stays as the fallback.
- **Both.** The sum of the two. The extra cost is the `self-update` branch for winget, which is needed once winget users exist. Neither channel touches `joalvm/phpv`'s ruleset.

### 7.3 Recommendation

Ship v0.1.0 on Scoop through a release-asset manifest, keep the install script, and add WinGet right after.

1. **Drop `joalvm/scoop-bucket` and `SCOOP_BUCKET_TOKEN`.** Set `skip_upload: true` on the `scoops` entry, leave out `directory`, and add `release.extra_files` with `dist/scoop/phpv.json`. Users run `scoop install https://github.com/joalvm/phpv/releases/latest/download/phpv.json`, and `scoop update phpv` follows each release (section 2). Confirm with a snapshot build that `dist/scoop/phpv.json` is written and the glob finds it; that step is the one unrun part.
2. **Add WinGet after the first release, not with it.** Submit v0.1.0 with `wingetcreate new` against the real URLs, check it with `winget validate` and `winget install --manifest`, and learn from that first run whether the antivirus scan accepts an unsigned phpv. Then add a `winget` block to `.goreleaser.yaml` (a fork `joalvm/winget-pkgs`, a classic token in a secret) so later releases open the pull request on their own. Add the `self-update` branch for winget (6.3) before the first winget release reaches users.
3. **Revisit the official buckets** when `joalvm/phpv` nears 100 stars and 50 forks (Extras). Excavator then keeps it current for free, and the release-asset manifest can be retired.

The owner chose this route on 2026-12-12, with the `self-update` branch for WinGet in the first release; D10 in the spec records the decision.
