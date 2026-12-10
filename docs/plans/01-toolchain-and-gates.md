# Plan 01: Toolchain and gates

## Header

**Goal.** Today the repository holds only documents: no `go.mod`, no lint configuration and no CI, so the first Go file would land with no gate. When this part is done, the module exists with every development tool pinned in it, and every check of `AGENTS.md` runs on the developer's machine and in CI on Windows, Linux and macOS before a change reaches `main`. Dependabot and a weekly workflow keep Go and every module at their latest stable version. No user-facing command exists yet: part 02 brings `phpv`.

**Architecture.**

- `go.mod` declares the module `github.com/joalvm/phpv`, requires the latest Go, and pins golangci-lint, govulncheck, deadcode and actionlint with `tool` directives, so `go tool <name>` runs each one at its pinned version.
- `.golangci.yml` turns the rules of the `go-code-style`, `go-architecture` and `go-testing` skills into lint findings.
- `internal/conventions` holds only tests: the repository rules that no linter covers. `go test ./...` runs them against the repository itself.
- `.github/workflows/ci.yml` runs every check on each pull request and on `main`, and ends in one job, `ci`, that the ruleset on `main` will require.
- `.github/workflows/codeql.yml` scans the Windows build for security bugs.
- `.github/dependabot.yml` and `.github/workflows/go-version.yml` open the pull requests that keep modules, actions and Go current.

**Technologies.** Go 1.27.5 · golangci-lint v2.16.0 · govulncheck from `golang.org/x/vuln` v1.10.0 · deadcode from `golang.org/x/tools` v0.53.0 · actionlint v1.7.12 · go-cmp v0.7.0 · GitHub Actions `actions/checkout` v7.0.1, `actions/setup-go` v7.1.0, `github/codeql-action` v4.39.6 · the `gh` CLI that GitHub-hosted runners carry.

**Specification.** Read before the first task:

- `AGENTS.md`: the checks, and the rules for every change.
- The skills `go-code-style` (its Enforcement table above all), `go-architecture` (import direction, capabilities with one home, no package state, splitting packages), `go-testing`, `git-workflow` and `plan-execution`.
- `docs/specs/core-and-config.md`: [Tools](../specs/core-and-config.md#tools), [D12](../specs/core-and-config.md#d12-always-the-latest-go-and-dependencies), [Testing](../specs/core-and-config.md#testing) and [CI and repository protection](../specs/core-and-config.md#ci-and-repository-protection).

**Global constraints.**

- Prerequisite: this plan, the index and the skill and spec changes it names are merged on `main`.
- One branch for the whole plan, `build/toolchain-and-gates`, from a fresh `origin/main`, and one commit per task (`git-workflow`).
- After Task 2, push the branch and open the pull request as a draft with `gh pr create --draft --base main`, so `ci.yml` runs on GitHub. Each later task pushes to the same pull request. Mark it ready when Task 4 closes.
- The race detector needs cgo and a C compiler. A machine without `gcc` runs the tests without `-race`; CI runs them with it.
- `workflow_dispatch` only starts a workflow that exists on `main`. `go-version.yml`, and `ci.yml` on demand, are first run after the merge, by the orchestrator.
- After the merge, the owner adds the `ci` check to the ruleset on `main`. The setting that lets GitHub Actions open pull requests is already on.
- Waits for a later part: the `phpv` command, languages and `--json` (part 02); the coverage gate (part 05, with `phpbuild`, the first package it gates); `e2e-real.yml` (part 07); GoReleaser in CI and `release.yml` (part 13).

## Libraries before code

Versions read from `proxy.golang.org` and the GitHub API on 2026-12-09.

| Piece | Candidate | Version · license · published | Decision | Reason |
|---|---|---|---|---|
| Format, lint, size and import rules | `github.com/golangci/golangci-lint/v2/cmd/golangci-lint` | v2.16.0 · GPL-3.0 · 2026-12-09 | In, as a tool | One runner for every linter and formatter the skills name (spec Tools). A tool directive builds it for development only; it is never linked into phpv, so its license does not reach the binary. |
| Known vulnerabilities | `golang.org/x/vuln/cmd/govulncheck` | v1.10.0 · BSD-3-Clause · 2026-11-17 | In, as a tool | The Go team's scanner; it reports only vulnerabilities in code phpv calls. |
| Unused code across packages | `golang.org/x/tools/cmd/deadcode` | v0.53.0 · BSD-3-Clause · 2026-11-17 | In, as a tool | `unused` only sees unexported code inside one package. Checked on 2026-12-09: `deadcode -test ./...` exits 0 on a module whose only package holds tests, which is this part's state. |
| Workflow files | `github.com/rhysd/actionlint/cmd/actionlint` | v1.7.12 · MIT · 2026-03-30 | In, as a tool | Without it, a broken workflow shows only after a push. |
| Diffs in tests | `github.com/google/go-cmp` | v0.7.0 · BSD-3-Clause · 2025-01-14 | In | `go-testing` compares slices with `cmp.Diff`. No release in 23 months: its API is one function, finished, and the Go team keeps it; it is still the latest. |
| Counting lines of code | `go/scanner`, `go/token` | standard library | In | Telling a comment line from a code line needs a Go tokenizer, and the standard library has one. |
| Walking the repository | `io/fs`, `path/filepath` | standard library | In | `filepath.WalkDir` is enough. |
| Check out, set up Go | `actions/checkout`, `actions/setup-go` | v7.0.1 `3d3c42e5aac5ba805825da76410c181273ba90b1` (2026-07-20) · v7.1.0 `d8cbb8045d7f43706b9177cceb36c1f91a6644d5` (2026-11-17) · MIT | In, pinned by SHA | GitHub's own actions; `setup-go` reads the Go version from `go.mod`. |
| Code scanning | `github/codeql-action` | v4.39.6 `819595899d1cfe1cc8699600736abce75d59edb3` · MIT · 2026-12-09 | In, pinned by SHA | Spec Workflows. |
| Opening the Go pull request | `gh` CLI on the runner, or `peter-evans/create-pull-request` | — | `gh` | It is already on every GitHub-hosted runner, so there is no third-party action to pin and trust. It also starts `ci.yml` on the branch, which a pull request opened with the workflow token does not do. |

## Pieces

| Piece | Path | Responsibility |
|---|---|---|
| Module | `go.mod`, `go.sum` | The module path, `go 1.27.5`, the requirements, and the four tool directives. |
| Lint configuration | `.golangci.yml` | Every linter, setting, depguard and forbidigo rule and formatter the skills name, in golangci-lint's version 2 format. |
| Conventions | `internal/conventions/doc.go` | The package comment: what the package checks and why its code is only tests. |
| File length of tests | `internal/conventions/file_length_test.go` | Fails on a test file over the ceiling of `go-code-style`. |
| Names | `internal/conventions/names_test.go` | Fails on a file or a package named after a category, per `go-code-style` and `go-architecture`. |
| Walking the tree | `internal/conventions/walk_test.go` | Lists the Go files and folders of a tree, skipping what is not phpv's code. |
| CI | `.github/workflows/ci.yml` | Every check on each pull request, each push to `main` and on demand, ending in the `ci` job. |
| Code scanning | `.github/workflows/codeql.yml` | CodeQL for Go on the Windows build. |
| Updates | `.github/dependabot.yml` | Weekly pull requests for Go modules, tools included, and for actions. |
| Go releases | `.github/workflows/go-version.yml` | Weekly pull request that raises the `go` line when Go publishes a release. |

## Tasks

### [x] Task 1: The module and its rules

- **Goal:** `go.mod` exists, every tool runs with `go tool`, and lint and `go test ./...` fail on code that breaks a rule of the skills.
- **Delivery:**
  - `go.mod`: module `github.com/joalvm/phpv`, `go 1.27.5`, tool directives for the four tools at the versions above, and go-cmp, which the conventions tests use to compare the paths they find. `go.sum` matches.
  - `.golangci.yml`, version 2: every row of the Enforcement table of `go-code-style`, with its numbers; the import direction, the capabilities with one home and the places of cobra and of Bubble Tea, Bubbles and Lip Gloss of `go-architecture`, through depguard and forbidigo, with `_test.go` files and `<package>test` subpackages exempt; `gochecknoglobals` and `gochecknoinits`; `thelper` and `usetesting` for `go-testing`; the formatters gofmt and goimports, with the local prefix `github.com/joalvm/phpv`. Rules that name packages which do not exist yet are written now, so the first file of each package lands under them.
  - `internal/conventions`, three rules no linter covers. Each one is a function that takes the root of a tree and returns the offending paths, so a test runs it on fixtures and on the repository:
    - a `_test.go` file holds at most the test ceiling of lines of code of `go-code-style`, without comments and blank lines;
    - no `.go` file is named after a category of `go-code-style`'s list, once the suffixes `_test`, `_windows` and `_other` are stripped: `helpers_windows.go` is `helpers`;
    - no folder under `cmd/` or `internal/` takes a package name banned by `go-architecture`.
  - The walk skips `.git`, `.claude`, `.agents`, `dist` and every `testdata` folder. Fixtures live in `internal/conventions/testdata/`, as valid Go files, because the line counter reads them with the Go tokenizer.
- **Tests:**
  - A test file with one line of code over the ceiling fails; one at the ceiling, padded with comments and blank lines, passes.
  - `utils.go`, `helpers_windows.go` and `types_test.go` fail; `layer_file.go` and `errors.go` pass, because `errors.go` holds a package's error contract.
  - A folder `internal/common` fails; `internal/commonmark` passes, because only the exact name counts.
  - A fixture under `testdata/` with a banned name is never reported when the rule runs on the repository.
  - The repository itself passes all three rules.
- **Do not:** write Go code outside `internal/conventions`; add workflows (Tasks 2 to 4).
- **Close:** `go tool golangci-lint config verify`, then the full checks of `AGENTS.md`, except Workflows, which waits for the first workflow.
- **Check:**

```check
file go.mod
contains go.mod "module github.com/joalvm/phpv"
contains go.mod "go 1.27.5"
contains go.mod "golangci-lint/v2/cmd/golangci-lint"
contains go.mod "golang.org/x/vuln/cmd/govulncheck"
contains go.mod "golang.org/x/tools/cmd/deadcode"
contains go.mod "rhysd/actionlint/cmd/actionlint"
file .golangci.yml
contains .golangci.yml "depguard"
contains .golangci.yml "forbidigo"
contains .golangci.yml "file-length-limit"
contains .golangci.yml "gochecknoglobals"
contains .golangci.yml "github.com/joalvm/phpv"
file internal/conventions/doc.go
file internal/conventions/file_length_test.go
file internal/conventions/names_test.go
file internal/conventions/walk_test.go
contains go.mod "github.com/google/go-cmp"
matches internal/conventions/testdata /^package /
```

### [x] Task 2: CI on every pull request

- **Goal:** a pull request to `main` cannot look green while any check of `AGENTS.md` fails on Windows, Linux or macOS.
- **Delivery:** `.github/workflows/ci.yml`:
  - **Triggers:** pull requests to `main`, pushes to `main`, and `workflow_dispatch`. A new push to the same branch cancels the run in progress.
  - **Permissions:** `contents: read` for the whole workflow.
  - **Go:** every job sets up Go from the `go` line of `go.mod`, with the module cache.
  - **Lint job**, once for `GOOS=windows` and once for `GOOS=linux`, so every file behind a build tag is checked: the format check with no diff, vet, golangci-lint, deadcode, govulncheck and actionlint.
  - **Windows job** on `windows-latest`: `go test -race ./...`.
  - **Portable job** on `ubuntu-latest` and `macos-latest`: `go test ./...`, and `go build ./...` for `windows/amd64`, `windows/arm64`, `linux/amd64` and `darwin/arm64`.
  - **`ci` job:** needs every other job, always runs, and passes only when each of them passed. A failed, cancelled or skipped job turns it red.
  - Every action is pinned by its full SHA, with its version in a comment.
- **Tests:** the workflow is its own test: on the draft pull request, every job runs and `ci` is green. Before pushing, actionlint reports nothing.
- **Do not:** CodeQL (Task 3); coverage thresholds (part 05); GoReleaser (part 13).
- **Close:** the Workflows check of `AGENTS.md`; push the branch and open the draft pull request; `ci` green on it.
- **Check:**

```check
file .github/workflows/ci.yml
contains .github/workflows/ci.yml "workflow_dispatch"
contains .github/workflows/ci.yml "go-version-file: go.mod"
contains .github/workflows/ci.yml "windows-latest"
contains .github/workflows/ci.yml "macos-latest"
contains .github/workflows/ci.yml "-race"
contains .github/workflows/ci.yml "GOOS"
contains .github/workflows/ci.yml "contents: read"
matches .github/workflows/ci.yml /actions\/checkout@[0-9a-f]{40}/
matches .github/workflows/ci.yml /^  ci:/
no-match .github/workflows/ci.yml /@v[0-9]/
```

### [x] Task 3: Code scanning

- **Goal:** CodeQL looks for security bugs in the code phpv ships, on every pull request and every week.
- **Delivery:** `.github/workflows/codeql.yml`: on pull requests to `main`, pushes to `main` and once a week; the Go analysis of the Windows build, the only one phpv ships until sub-project 4; `security-events: write` for its job only, `contents: read` for the rest; actions pinned by SHA.
- **Tests:** the first run on the pull request finishes and uploads its results. Actionlint reports nothing.
- **Do not:** make CodeQL part of the `ci` job: it has its own check, and the ruleset does not require it.
- **Close:** the Workflows check of `AGENTS.md`; push; the CodeQL run green on the pull request.
- **Check:**

```check
file .github/workflows/codeql.yml
contains .github/workflows/codeql.yml "security-events: write"
contains .github/workflows/codeql.yml "schedule"
contains .github/workflows/codeql.yml "windows-latest"
matches .github/workflows/codeql.yml /github\/codeql-action\/[a-z-]+@[0-9a-f]{40}/
no-match .github/workflows/codeql.yml /@v[0-9]/
```

### [x] Task 4: Staying current

- **Goal:** a new release of Go, of a module, of a tool or of an action reaches phpv as a pull request within a week, with CI already run on it.
- **Delivery:**
  - `.github/dependabot.yml`: version 2, `gomod` and `github-actions` at the root, weekly, with commit messages that start with `build` so they read as Conventional Commits. For `gomod` it updates the direct requirements and, by name, the four tool modules, because `go.mod` may mark a tool's module `// indirect`.
  - `.github/workflows/go-version.yml`, weekly, on `workflow_dispatch`, and on pull requests that change the workflow file itself:
    - reads the first line of `https://go.dev/VERSION?m=text` and the `go` line of `go.mod`. When Go has no newer release, it ends green and changes nothing;
    - when it has one, and no branch `build/go-<version>` exists yet, it raises the `go` line, tidies the module, commits as `github-actions[bot]` with the title `build: require go <version>`, pushes the branch, opens a pull request to `main` whose body says why (spec D12), and starts `ci.yml` on that branch through `workflow_dispatch`;
    - on a pull request it only compares and prints the result, and never creates a branch or a pull request, so the change to the workflow is tried before the merge;
    - its job alone gets `contents: write`, `pull-requests: write` and `actions: write`; the `gh` commands use the workflow token.
- **Tests:** actionlint reports nothing. On the pull request, the run of `go-version.yml` compares and ends green without creating a branch. After the merge, the orchestrator runs it on demand once.
- **Do not:** merge anything from the workflow; group or ignore updates.
- **Close:** the full checks of `AGENTS.md`; push; mark the pull request ready.
- **Check:**

```check
file .github/dependabot.yml
contains .github/dependabot.yml "gomod"
contains .github/dependabot.yml "github-actions"
contains .github/dependabot.yml "weekly"
contains .github/dependabot.yml "golangci-lint"
file .github/workflows/go-version.yml
contains .github/workflows/go-version.yml "https://go.dev/VERSION?m=text"
contains .github/workflows/go-version.yml "workflow_dispatch"
contains .github/workflows/go-version.yml "pull_request"
contains .github/workflows/go-version.yml "pull-requests: write"
contains .github/workflows/go-version.yml "build: require go"
matches .github/workflows/go-version.yml /gh workflow run/
no-match .github/workflows/go-version.yml /@v[0-9]/
```

## Debts

- `GOOS=linux go tool golangci-lint run ./...` fails on Windows: `go tool` builds the tool for `GOOS`, and a Linux binary does not start there. `ci.yml` lints each `GOOS` on a runner of that system. The spec ([Workflows](../specs/core-and-config.md#workflows)) and `AGENTS.md` do not say how to lint the other `GOOS` on a developer's machine; today it takes `go build -o <dir> github.com/golangci/golangci-lint/v2/cmd/golangci-lint` and running that binary with `GOOS` set.
