# Download sources for PHP builds and the VC++ runtime: sourced findings

Verified on 2026-12-12. Each claim links to its owner's source; quotes are verbatim. Observed behavior gives the command that showed it, run that day from Windows 11 with a generic user agent. **Not verified** marks what I could not confirm. Sections 1 to 5 are facts; section 6 holds proposals.

Four findings matter most:

- **No second official host exists.** `windows.php.net` only redirects to `downloads.php.net`, and both, like `www.php.net`, are BunnyCDN pull zones in front of one origin machine. No official GitHub repository publishes the Windows zips (section 1 and 2).
- **`archives/` holds every patch, the current ones included, byte for byte.** Builds since mid-2026 also carry an SPDX sidecar with the SHA-256 of the zip, so some archived patches do have an official checksum (section 1).
- **The only working mirror is a third party's**: `shivammathur/php-builder-windows`, on GitHub releases and Cloudsmith, with the same file names, but only the latest patch of each minor version (section 3).
- **`aka.ms/vc14` today redirects to `aka.ms/vs/18`**, the same binary, version 14.52.37025.0. The `vs/17` link serves 14.44.35211.0, which does not cover PHP 8.6 builds (section 4).

## 1. The official host and what sits behind it

**DNS.** All three names are CNAMEs to BunnyCDN, observed with `nslookup -type=CNAME <host> 1.1.1.1`:

| Name | CNAME |
|---|---|
| `downloads.php.net` | `downloads-internal-php-net.b-cdn.net` |
| `windows.php.net` | `windows-internal-php-net.b-cdn.net` |
| `www.php.net` | `www-internal-php-net.b-cdn.net` |

The PHP project's zone file says why: "`${SERVICE}` should be a CNAME to a Bunny or Myra hostname that pulls from that origin." The same file points `downloads.internal`, `windows.internal` and `www.internal` at one machine, `service7-ams.internal.php.net` ([zone][zone]). Each name has its own Bunny pull zone: the `CDN-PullZone` header read 5992782 for `downloads`, 5992896 for `windows` and 5992589 for `www` (`curl -sS -o /dev/null -D - <url>`). So a fallback between these names survives the failure of one pull zone, not of the origin. Whether Bunny keeps serving cached files when the origin is down is **not verified**.

**`windows.php.net` is a redirect, not storage.** Its Apache configuration rewrites `^/downloads/(.*)` to `https://downloads.php.net/~windows/$1` and answers 403 to everything else but `robots.txt` ([vhost][winvhost]). The zone file calls it the "old windows.php.net website, which besides robots.txt now redirects to other locations (only)" ([zone][zone]). Observed: `https://windows.php.net/downloads/releases/sha256sum.txt` answers `302` to `https://downloads.php.net/~windows/releases/sha256sum.txt`, and the same holds for `archives/`.

**No official mirrors.** The zone file says of the old country mirrors, like `at.php.net`: "these all just redirect to www.php.net now" ([zone][zone]).

**The layout of `downloads.php.net/~windows/releases/`**, from the upload code of `php/web-downloads` ([PhpCommand][phpcommand], [GetListing][getlisting]):

- `releases/` keeps the latest patch of each minor version. `getShaSums` writes `sha256sum.txt` and `sha1sum.txt` there, and `releases.json` holds the same SHA-256 per file.
- `copyBuildsToArchive` copies every uploaded zip, and its `.*.json` sidecars, to `archives/`. Then it deletes from `releases/` the zips older than the new patch. So `archives/` holds every patch, the current one included.
- `updateLatestBuilds` copies each current zip to `releases/latest/`, renamed like `php-8.4-nts-Win32-vs17-x64-latest.zip`.
- No code writes a checksum file in `archives/`. Observed: `archives/sha256sum.txt` answers 404.
- A 404 under `~windows` runs `redirect.php`, which only fixes the case of `Win32-vc` and of PECL release candidates ([redirect.php][redirectphp], [vhost][dlvhost]).

**The archived copy is the same file.** I downloaded four builds from `archives/` with `curl -o` and hashed them with `sha256sum`. Each matched its line in `releases/sha256sum.txt`: `php-8.6.0-nts-Win32-vs18-x64.zip`, `php-8.5.13-nts-Win32-vs17-x64.zip`, `php-8.3.37-nts-Win32-vs16-x64.zip` and `php-7.4.33-nts-Win32-vc15-x64.zip`. The `latest/` copy of 8.4 had the same size as the 8.4.28 zip, 35,384,096 bytes.

**SPDX sidecars carry the zip's checksum.** In `php-8.4.27-nts-Win32-vs17-x64.zip.spdx.json`, fetched from `archives/`, the package that the document `DESCRIBES` has `packageFileName` `php-8.4.27-nts-Win32-vs17-x64.zip` and a `SHA256` checksum. That checksum, `93bd8a81…bf5236`, matched the hash of the archived zip that I downloaded. For 8.4.28 it matched the line in `sha256sum.txt`. The listing of `archives/` on 2026-12-12 had 189 NTS x64 zips, and 19 of them had an `.spdx.json` sidecar: from 8.2.33, 8.3.33, 8.4.24, 8.5.10 and 8.6.0 on. Older builds have none; `php-8.0.30-nts-Win32-vs16-x64.zip.spdx.json` answers 404.

**Old patches.** `archives/` keeps one build per minor version for 5.5 to 7.4 (observed in the listing). The infrastructure docs say the PHP 5 builds "are no longer available through https://downloads.php.net/~windows/releases/archives/ due to space constraints. The last minor version of each 5.x version is still available there" ([Services][services]).

**A second copy of the checksums on `www.php.net`.** `https://www.php.net/backend/win-releases.json` was byte-identical to `releases.json` (`cmp`), served by the `www` pull zone. Scoop reads its hashes from it (section 3). How the file reaches `www` is **not verified**: the copy in the `php/web-php` repository says "DO NOT EDIT. This file is here for demonstration purposes only, and gets overwritten by the backend generation code" ([web-php copy][webphp-winrel]), and it is stale.

## 2. GitHub and the other official repositories

- **`php/php-src`.** Its ten latest GitHub releases, 8.2.35 to 8.6.0, have no assets (`GET /repos/php/php-src/releases`, [API][src-rel]).
- **`php/php-windows-builder`.** Its releases are the build tool itself. A release triggers `publish.yml`, which publishes the PowerShell modules `BuildPhp` and `BuildPhpExtension` to the PowerShell Gallery ([publish.yml][pwb-publish]). The ten latest have no assets ([API][pwb-rel]). The PHP build workflow merges the builds into one Actions artifact and asks `php/web-downloads` to fetch it into `downloads.php.net` ([php.yml][pwb-php], [web-downloads php.yml][wd-php]). Those artifacts are not a fallback: the three newest were 350 to 425 MB each, expire after 90 days, and their download URL answered 401 without a token ([API][artifacts]).
- **`php/web-php-distributions`**, "All released PHP distributions", holds source tarballs. Its tree has only two Windows zips, `php-3.0.17-win32.zip` and `php-4.4.9-Win32.zip` ([tree][distributions]).

## 3. What other installers download from

| Tool | PHP zip from | Checksum | Fallback | VC++ runtime |
|---|---|---|---|---|
| php.net script | `releases/`, then `releases/archives/` | none | the second path, same host | not checked |
| setup-php | `shivammathur/php-builder-windows` releases | none seen | `downloads.php.net` `archives/`, then PhpManager | PhpManager installs it |
| Scoop Main | `archives/` | pinned SHA-256 | none | suggests `extras/vcredist2022` |
| Chocolatey | zips embedded in the package | `VERIFICATION.txt` | none | `vcredist140` dependency |
| WinGet | `archives/` | pinned SHA-256 | none | `Microsoft.VCRedist.2015+.x64` dependency |

**php.net's own installer.** The Windows page offers `powershell -c "& ([ScriptBlock]::Create((irm 'https://www.php.net/include/download-instructions/windows.ps1'))) -Version 8.5"` ([page][phpnet-native]). The script maps the minor version to a compiler, `'8.4' = 'vs17'; '8.5' = 'vs17'` and `'8.6' = 'vs18'`. It downloads `https://downloads.php.net/~windows/releases/<zip>`, three tries, then `releases/archives/<zip>`, three tries. Its `Get-File` has a `FallbackUrl` parameter that no call uses. It checks no checksum and no runtime ([windows.ps1][winps1]).

**php.net's other Windows instructions** ([Scoop][phpnet-scoop], [WinGet][phpnet-winget], [Chocolatey][phpnet-choco]): `scoop bucket add versions` then `scoop install versions/php85`; `winget install PHP.PHP.8.5`, a thread-safe build; `choco install php --version=8.5 -y`. The download page tells users of every version that the builds "require the Visual C++ v14 Redistributable", linking `https://aka.ms/vc14/vc_redist.x64.exe` ([windows-downloads.php][wdphp]).

**setup-php** ([win32.ps1][setup-php], commit `5ce7e2e`):

- It reads `https://github.com/shivammathur/php-builder-windows/releases/download/php<version>/manifest.json` for the asset name, then downloads `…/releases/download/php<version>/<asset>`.
- Its `Get-File` retries three times, then tries `-FallbackUrl $php_windows/releases/archives/$asset`, where `$php_windows = 'https://downloads.php.net/~windows'`.
- When both fail, it calls PhpManager's `Install-Php … -InstallVC`.
- Nightly builds fall back to `https://dl.cloudsmith.io/public/shivammathur/php-builder-windows/raw/files/Get-PhpNightly.ps1`.

**PhpManager** lists `https://downloads.php.net/~windows/qa/`, `…/releases/` and `…/releases/archives/`, and snapshots at `https://windows.php.net/downloads/snaps/` ([Constants.ps1][pm-constants]). It installs a missing runtime through the `VcRedist` module and maps `18 { $redistName = '2026' } # PHP 8.6` ([Install-PhpFromUrl.ps1][pm-install]).

**php-builder-windows, the only mirror with its own storage.** It is a personal repository, not the PHP project's.

- A workflow runs on the 1st, 16th and 31st of each month and on demand (`cron: '15 1 */15 * *'`) ([cache.yml][pbw-cache]).
- `fetch.sh` reads `releases.json`, falls back to `archives/` for a minor version no longer in `releases/`, and downloads every matching file with `curl -sLO`, with no checksum check ([fetch.sh][pbw-fetch]).
- It uploads the files to a GitHub release tag per minor version, like `php8.4`, and to Cloudsmith ([cache.yml][pbw-cache]). On 2026-12-12 the tags `php7.4` and `php8.0` to `php8.6` held an official NTS x64 zip ([API][pbw-rels]).
- File names are the official ones. Each tag holds only the latest patch of its minor version: `php8.4` had `php-8.4.28-nts-Win32-vs17-x64.zip` and no 8.4.27 ([API][pbw-rel]).
- GitHub's `digest` for that asset was `sha256:c1f92805…ac1ed`, the official line for 8.4.28. The Cloudsmith copy had the same size, 35,384,096 bytes; I did not hash it.
- The same tags also hold dev builds, like `php-8.4.30-dev-nts-Win32-vs17-x64.zip`, which are not official releases.

**Scoop.**

- Main `php-nts` pins `https://downloads.php.net/~windows/releases/archives/php-8.6.0-nts-Win32-vs18-x64.zip` with its hash. `checkver` reads `releases.json`, and `autoupdate` reads hashes from `https://www.php.net/backend/win-releases.json`. It suggests `extras/vcredist2022` ([php-nts.json][scoop-php-nts]).
- Versions `php85` pins the thread-safe `archives/` zip and reads hashes from `releases/sha256sum.txt` ([php85.json][scoop-php85]). php.net's Scoop page uses this bucket.
- `extras/vcredist2022`, version 14.52.37025.0, downloads `https://aka.ms/vc14/vc_redist.x64.exe` with hash `7aca0477…29835` ([vcredist2022.json][scoop-vc]).
- The `ScoopInstaller/PHP` bucket is stale. Its `php8.4-nts` is at 8.4.16 and uses `https://windows.php.net/downloads/releases/…`, whose redirect now ends in 404 because 8.4.16 left `releases/` ([php8.4-nts.json][scoop-phpbucket]).

**Chocolatey.**

- Its update script downloads from `https://downloads.php.net/~windows/releases/` and embeds the four zips, NTS and TS, x86 and x64, in the package ([update.ps1][choco-update]). `VERIFICATION.txt` lists their SHA-256 values; for 8.6.0 NTS x64 it gives `D4783FFF…6D98`, the official one ([VERIFICATION.txt][choco-verif]).
- It maps each compiler to a minimum `vcredist140`: `vc15` 14.16.27012.6, `vs16` 14.28.29325.2, `vs17` 14.42.34433, `vs18` 14.50.35719 ([update.ps1][choco-update]). For `vs17`, 14.42 passes PHP's own check but is older than the 14.44 linker of current builds (section 4).
- **Not verified:** the content of a package. `https://packages.chocolatey.org/php.8.6.0.nupkg` answered 403 from Cloudflare to `curl`.

**WinGet.**

- `PHP.PHP.NTS.8.5` 8.5.13 points at `https://downloads.php.net/~windows/releases/archives/php-8.5.13-nts-Win32-vs17-x64.zip` with `InstallerSha256` `4AE6C72B…EEA97`, the official value. It depends on `Microsoft.VCRedist.2015+.x64` ([manifest][winget-php-nts]).
- `PHP.PHP.8.5`, the one php.net names, is the thread-safe build ([manifest][winget-php]).
- The repository kept the last two patches per minor version, like 8.4.27 and 8.4.28.

## 4. The VC++ Redistributable

**Microsoft's documented links.** The Learn page lists `https://aka.ms/vc14/vc_redist.x64.exe` as the "Permalink for latest supported x64 version", with matching `x86` and `arm64` links. It says: "The X64 Redistributable package contains both ARM64 and X64 binaries." Older and LTSC versions are on Dev Essentials, which needs a sign-in ([Learn][learn]).

**Where the links lead today** (`curl -sSIL <url>`, then `curl -sSL -o`, `sha256sum`, and PowerShell `(Get-Item f).VersionInfo` and `Get-AuthenticodeSignature f`; nothing was run):

| Link | Redirects to | File version | SHA-256 | Signer |
|---|---|---|---|---|
| `aka.ms/vc14/vc_redist.x64.exe` | `aka.ms/vs/18/release/vc_redist.x64.exe`, then `download.visualstudio.microsoft.com/download/pr/abe25094-…/7ACA0477…/VC_redist.x64.exe` | 14.52.37025.0 | `7aca0477…29835` | Microsoft Corporation, Code Signing PCA 2024, `Valid` |
| `aka.ms/vs/18/release/vc_redist.x64.exe` | the same file | 14.52.37025.0 | the same | the same |
| `aka.ms/vs/17/release/vc_redist.x64.exe` | `…/3d45ef10-…/CC0FF0EB…/VC_redist.x64.exe` | 14.44.35211.0 | `cc0ff0eb…b713b` | Microsoft Corporation, PCA 2011, `Valid` |
| `aka.ms/vs/16/release/vc_redist.x64.exe` | `…/370c8e3b-…/6AFAE68A…/VC_redist.x64.exe` | 14.29.30157.0 | `6afae68a…3f399` | Microsoft Corporation, PCA 2011, `Valid` |
| `aka.ms/vs/15/release/vc_redist.x64.exe` | `…/e00f91a0-…/7CF24EBA…/VC_redist.x64.exe` | not read | not hashed | not checked |

- The 14.52 file names its product "Microsoft Visual C++ v14 Redistributable (x64)". The 14.44 one says "2015-2022", and the 14.29 one "2015-2019".
- In the four files I hashed, the 64-hex segment of the final URL equals the file's SHA-256. Microsoft does not document this, so it is an observation, not a contract.
- `download.visualstudio.microsoft.com` is a CNAME to `sundry-star-net-geo.trafficmanager.net`, a host apart from `aka.ms`.

**Direct URLs as an alternate host.** WinGet's `Microsoft.VCRedist.2015+.x64` manifests list a direct `download.visualstudio.microsoft.com` URL and its SHA-256 for each version ([14.52.37029.0][winget-vc], [14.44.35211.0][winget-vc1444]). Both URLs still answered 200. The 14.52.37029.0 file, released 2026-11-06, read version 14.52.37029.0 with a valid Microsoft signature. So on 2026-12-12 `aka.ms/vc14` served a lower build, 14.52.37025.0, last modified 2026-12-03, than the newest one WinGet knows. Why is **not verified**. The 2015 runtime, 14.0.24215.1, is still on `download.microsoft.com` ([VcRedist module][vcredist-module]), but it is older than every build of PHP 7.2 and later needs.

**What each PHP compiler needs.**

- Microsoft: "a Microsoft Visual C++ Redistributable package at least as recent as the build tools used to build your app must be installed", and "Any apps built by MSVC Build Tools v14.* available in Visual Studio 2017, 2019, 2022, or 2026 can use the latest Visual C++ v14 Redistributable" ([Learn][learn]).
- PHP's own check at startup is looser. It compares the linker version in the PE header of `vcruntime140.dll` with its own, after dividing the minor version by 10: `DWORD core_minor = (DWORD)(PHP_LINKER_MINOR/10);` ([winutil.c][winutil]).
- The builder picks the newest toolset inside a range per compiler ([vs.json][pwb-vs]). I read the linker version of `php.exe` from the zips of section 1 with a script that parses the PE header and runs nothing.

| Compiler | PHP | Toolset range | Linker observed | PHP's check needs at least | Microsoft's rule needs at least | Served by |
|---|---|---|---|---|---|---|
| `vc15` | 7.2–7.4 | 14.10–14.19 | 14.16 (7.4.33) | 14.10 | 14.16 | `vc14`, `vs/17`, `vs/16` |
| `vs16` | 8.0–8.3 | 14.20–14.29 | 14.29 (8.3.37) | 14.20 | 14.29 | `vc14`, `vs/17`, `vs/16` |
| `vs17` | 8.4–8.5 | 14.30–14.49 | 14.44 (8.4.27, 8.5.13) | 14.40 | 14.44 | `vc14`, `vs/17` |
| `vs18` | 8.6 | 14.50 and up | 14.51 (8.6.0) | 14.50 | 14.51 | `vc14` only |

The last column compares file versions of the installers with the needs. PHP compares the linker version of the installed `vcruntime140.dll`, which I did not read from the installers: **not verified**. A future toolset, like 14.53, would also need a newer runtime than today's 14.52.

## 5. Not verified

- How `www.php.net/backend/win-releases.json` is produced, and whether Bunny serves cached files while the origin is down.
- The SHA-256 of the Cloudsmith copy, and the content of a Chocolatey package.
- Why `aka.ms/vc14` serves 14.52.37025.0 when 14.52.37029.0 exists, and whether the SHA-256 in Microsoft's download paths is a lasting convention.
- The linker version of `vcruntime140.dll` inside each installer, and the version served by `aka.ms/vs/15`.

## 6. What phpv could do

The spec today downloads from `downloads.php.net` only, checks `releases/sha256sum.txt`, and says that "a build of `archives/` has no line" ([spec, Checksums][spec-sums]). Section 1 makes two corrections. A current patch in `archives/` is the same file as in `releases/`, so its line applies. And a recent archived patch has an official checksum in its `.spdx.json` sidecar.

**PHP zip, in order:**

1. `https://downloads.php.net/~windows/releases/<zip>`, for the latest patch of a minor version.
2. `https://downloads.php.net/~windows/releases/archives/<zip>`, for every patch. It is the same host, so it helps only when a patch left `releases/` between the index and the download.
3. `https://github.com/shivammathur/php-builder-windows/releases/download/php<major>.<minor>/<zip>`: other storage, the same name, the latest patch only, a third party.
4. `https://dl.cloudsmith.io/public/shivammathur/php-builder-windows/raw/files/<zip>`: the same third party, a third storage.

`windows.php.net` adds nothing: it redirects to step 1. WinGet points at step 2. Chocolatey's packages refuse scripted downloads.

**Checksum, in order**, all on official hosts:

1. `https://downloads.php.net/~windows/releases/sha256sum.txt`.
2. `https://downloads.php.net/~windows/releases/releases.json`, with the same SHA-256 per zip.
3. `https://www.php.net/backend/win-releases.json`, the same bytes through another pull zone.
4. For an archived patch, `https://downloads.php.net/~windows/releases/archives/<zip>.spdx.json`: the SHA-256 of the package that the document describes, when its `packageFileName` equals the zip's name.

GitHub's `digest` of a mirror asset and WinGet's `InstallerSha256` agree today. They are third-party records, so they serve as a cross-check at most, never as the reference.

**What must stay true for PHP zips:**

- A zip from any fallback host is installed only when its SHA-256 matches a value read from an official host, steps 1 to 4 above. The download host and the checksum host are chosen apart.
- When no official checksum is reachable, a zip from a third-party host is never installed. The spec's HTTPS-only exception, for archived patches without a line, stays limited to `downloads.php.net`.
- A checksum file that cannot be parsed stops the install, as the spec already says.

**VC++ installer, in order:**

1. `https://aka.ms/vc14/vc_redist.x64.exe`, Microsoft's documented permalink.
2. `https://aka.ms/vs/18/release/vc_redist.x64.exe`, the same file today. It helps only if the `vc14` alias breaks.
3. For builds up to `vs17` only: `https://aka.ms/vs/17/release/vc_redist.x64.exe`, 14.44.35211.0. It does not serve PHP 8.6.
4. A direct `download.visualstudio.microsoft.com` URL, pinned in phpv, which skips `aka.ms`. It ages and Microsoft does not promise it lasts.

**What must stay true for the runtime:**

- Every installer, from any step, runs only with a valid Authenticode signature from Microsoft Corporation, as the spec says.
- After the install, phpv checks the linker version of `vcruntime140.dll` again, so a link that serves an older runtime than the build needs is caught.

[zone]: https://github.com/php/infrastructure/blob/abee0b73e507fc456f05f22d4662d42da41b8a8f/inventory/php.net.zone
[winvhost]: https://github.com/php/infrastructure/blob/abee0b73e507fc456f05f22d4662d42da41b8a8f/roles/properties/windows/templates/windows.php.net.conf
[services]: https://github.com/php/infrastructure/blob/abee0b73e507fc456f05f22d4662d42da41b8a8f/docs/Services.rst
[dlvhost]: https://github.com/php/systems/blob/25464e08ec335d7ce65bcef0d89c39e275033419/downloads.php.net/apache2/downloads.php.net.conf
[phpcommand]: https://github.com/php/web-downloads/blob/42467e461fbec53a0f1e590dee183915a58e94b5/src/Console/Command/PhpCommand.php
[getlisting]: https://github.com/php/web-downloads/blob/42467e461fbec53a0f1e590dee183915a58e94b5/src/Actions/GetListing.php
[redirectphp]: https://github.com/php/web-downloads/blob/42467e461fbec53a0f1e590dee183915a58e94b5/public/redirect.php
[wd-php]: https://github.com/php/web-downloads/blob/42467e461fbec53a0f1e590dee183915a58e94b5/.github/workflows/php.yml
[webphp-winrel]: https://github.com/php/web-php/blob/master/public/backend/win-releases.json
[wdphp]: https://github.com/php/web-php/blob/master/include/download-instructions/windows-downloads.php
[src-rel]: https://api.github.com/repos/php/php-src/releases?per_page=10
[pwb-rel]: https://api.github.com/repos/php/php-windows-builder/releases?per_page=10
[pwb-publish]: https://github.com/php/php-windows-builder/blob/33b3ccd6bfdf50bbd7b2e2f4cd3e9028511100d7/.github/workflows/publish.yml
[pwb-php]: https://github.com/php/php-windows-builder/blob/33b3ccd6bfdf50bbd7b2e2f4cd3e9028511100d7/.github/workflows/php.yml
[pwb-vs]: https://github.com/php/php-windows-builder/blob/33b3ccd6bfdf50bbd7b2e2f4cd3e9028511100d7/php/BuildPhp/config/vs.json
[artifacts]: https://api.github.com/repos/php/php-windows-builder/actions/artifacts?per_page=3&name=artifacts
[distributions]: https://api.github.com/repos/php/web-php-distributions/git/trees/HEAD
[winutil]: https://github.com/php/php-src/blob/PHP-8.5/win32/winutil.c
[winps1]: https://www.php.net/include/download-instructions/windows.ps1
[phpnet-native]: https://www.php.net/downloads.php?os=windows&osvariant=windows-native&version=8.5
[phpnet-scoop]: https://www.php.net/downloads.php?os=windows&osvariant=windows-scoop&version=8.5
[phpnet-winget]: https://www.php.net/downloads.php?os=windows&osvariant=windows-winget&version=8.5
[phpnet-choco]: https://www.php.net/downloads.php?os=windows&osvariant=windows-chocolatey&version=8.5
[setup-php]: https://github.com/shivammathur/setup-php/blob/5ce7e2e576dd15b63ab967b972e95cf477a3a6a0/src/scripts/win32.ps1
[pm-constants]: https://github.com/mlocati/powershell-phpmanager/blob/1811d5f8649d4e2ef05a9c6c49af7546b912bf07/PhpManager/private/Constants.ps1
[pm-install]: https://github.com/mlocati/powershell-phpmanager/blob/1811d5f8649d4e2ef05a9c6c49af7546b912bf07/PhpManager/private/Install-PhpFromUrl.ps1
[pbw-cache]: https://github.com/shivammathur/php-builder-windows/blob/main/.github/workflows/cache.yml
[pbw-fetch]: https://github.com/shivammathur/php-builder-windows/blob/main/scripts/fetch.sh
[pbw-rel]: https://api.github.com/repos/shivammathur/php-builder-windows/releases/tags/php8.4
[pbw-rels]: https://api.github.com/repos/shivammathur/php-builder-windows/releases?per_page=100
[scoop-php-nts]: https://github.com/ScoopInstaller/Main/blob/master/bucket/php-nts.json
[scoop-php85]: https://github.com/ScoopInstaller/Versions/blob/master/bucket/php85.json
[scoop-vc]: https://github.com/ScoopInstaller/Extras/blob/master/bucket/vcredist2022.json
[scoop-phpbucket]: https://github.com/ScoopInstaller/PHP/blob/master/bucket/php8.4-nts.json
[choco-update]: https://github.com/chocolatey-community/chocolatey-packages/blob/master/automatic/php/update.ps1
[choco-verif]: https://github.com/chocolatey-community/chocolatey-packages/blob/master/automatic/php/legal/VERIFICATION.txt
[winget-php-nts]: https://github.com/microsoft/winget-pkgs/blob/master/manifests/p/PHP/PHP/NTS/8/5/8.5.13/PHP.PHP.NTS.8.5.installer.yaml
[winget-php]: https://github.com/microsoft/winget-pkgs/blob/master/manifests/p/PHP/PHP/8/5/8.5.13/PHP.PHP.8.5.installer.yaml
[winget-vc]: https://github.com/microsoft/winget-pkgs/blob/master/manifests/m/Microsoft/VCRedist/2015%2B/x64/14.52.37029.0/Microsoft.VCRedist.2015%2B.x64.installer.yaml
[winget-vc1444]: https://github.com/microsoft/winget-pkgs/blob/master/manifests/m/Microsoft/VCRedist/2015%2B/x64/14.44.35211.0/Microsoft.VCRedist.2015%2B.x64.installer.yaml
[vcredist-module]: https://github.com/EUCPilots/vcredist/blob/main/VcRedist/VisualCRedistributables.json
[learn]: https://learn.microsoft.com/en-us/cpp/windows/latest-supported-vc-redist
[spec-sums]: ../specs/core-and-config.md#checksums
