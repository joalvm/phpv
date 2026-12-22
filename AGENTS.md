# phpv

phpv is a Go CLI for Windows. It installs official PHP builds, switches the active version through a junction, and generates each version's `php.ini` from TOML layers: a global layer and one per version. It ships as one binary, with a Composer launcher that always runs the right PHP and a `phpv config` terminal screen. The repository is public, at `github.com/joalvm/phpv`, under Apache-2.0.

**Status:** the design of the first release is approved, and its parts are indexed in `docs/plans/README.md`. Parts 01 to 26, and 28, are `done`. Parts 27 and 29 to 39 lead to v0.3.0, and each one has its plan; what needs no plan is under "Sin plan" there. The part in progress is the first one that is not `done`.

## Where things are

| Path | Holds | Owns |
|---|---|---|
| `docs/specs/core-and-config.md` | The design of the first release: decisions D1–D20, commands, configuration layers, Composer, the matrix of the screen, distribution, CI, open questions, acceptance tests. | Every design decision. Change a decision there, never only in code or a skill. |
| `docs/specs/terminal.md` | What a user sees: the look of every command, questions, `phpv sync`, the full screen. | What phpv prints and asks. Its decisions are D5 and D16 to D19 of the other spec. |
| `docs/specs/screens/` | The screens that the owner approved, line by line, with their tones. | The exact words, order and colors that phpv prints. Only the owner changes one. |
| `docs/research/` | Sourced research behind the decisions. | Facts with their sources. |
| `docs/plans/` | The index of the parts in `docs/plans/README.md`, one plan per part that is not built yet, and in `docs/plans/screens` the drawings of the parts not built yet; the index says which ones wait for approval. | What to build next. |
| `skills/` | The agent skills of this repository. | How to write code, tests, commits and plans. |
| `README.md`, `README.es.md` | User documentation, in English and Spanish. | What users read. Both change in the same commit. |
| `LICENSE`, `NOTICE`, `CLA.md`, `TRADEMARKS.md` | The legal terms of the code, the contributions and the name. | Only the owner changes them. |

## Skills

- Before writing or changing Go code, follow the skills `go-architecture`, `go-code-style` and `go-testing`.
- Before adding or changing anything a user sees or answers in the terminal, its texts included, follow the skill `terminal-design`.
- Before a branch, a commit or a pull request, follow the skill `git-workflow`.
- Before writing, splitting, reviewing or closing a plan, follow the skill `plan-writing`.
- Before building a task that comes from a plan, follow the skill `plan-execution`.

### Skill links

Agents reach `skills/` through two links that git ignores: `.claude/skills` for Claude Code and `.agents/skills` for other agents. Create them once per clone, from the repository root.

Windows, in PowerShell. `mklink /J` creates a junction, which needs no admin rights:

```powershell
New-Item -ItemType Directory -Force .claude, .agents
cmd /c mklink /J .claude\skills skills
cmd /c mklink /J .agents\skills skills
```

Linux and macOS:

```sh
mkdir -p .claude .agents
ln -s ../skills .claude/skills
ln -s ../skills .agents/skills
```

### Writing a skill

- **The description says what the skill gives and when to use it.** It starts with what the skill is, then "Use when…" with one case per branch. It is all an agent reads before opening the skill.
- **Each rule lives in one skill.** Another skill that needs it names that skill, without copying the rule.
- **It names phpv's packages, files and commands** that it governs, in English.
- **Test it before the commit.** Give a fresh agent a task that should trigger the skill, and check that it picks the skill, follows it, and does not clash with another one.
- **Announce it here**, with a line "Before …, follow the skill `<name>`".

## Checks

`go.mod` pins golangci-lint, govulncheck, deadcode and actionlint as tools, `.golangci.yml` turns the rules of the skills into lint findings, and `internal/conventions` holds the rules no linter covers.

| Check | Command |
|---|---|
| Build | `go build ./...` |
| Format | `go tool golangci-lint fmt --diff` prints nothing and exits 0; it sees new files too. `go tool golangci-lint fmt` rewrites them. |
| Lint | `go tool golangci-lint run ./...` |
| Vet | `go vet ./...` |
| Tests | `go test ./...` |
| Coverage | `go test -coverprofile=coverage.out ./...` |
| Unused code | `go tool deadcode -test ./...` reports nothing |
| Vulnerabilities | `go tool govulncheck ./...` |
| Workflows | `go tool actionlint` reports nothing, when a file in `.github/workflows` changed |

- **Touched checks:** format, lint, vet and tests, limited to the packages you changed, like `./internal/phpini/...`.
- **Full checks:** every row, over `./...`.
- Lint checks the `GOOS` of your machine. `go tool` builds a tool for `GOOS`, so a tool built for another system does not start: CI lints `windows` and `linux`, each on a runner of that system.
- CI also runs the race detector and the real end-to-end tests (`go-testing` skill).

## Rules for every change

- **Spanish for owner review.** Write everything the owner needs to review or approve in Spanish, including plans, audits, proposals, specifications for review, reports and acceptance criteria. Keep literal commands, paths, identifiers, required machine-readable syntax and quoted output intact. Code, code comments, commits, skills and these agent instructions remain in English. Users read English and Spanish. Every user-facing text has its key in the translation files of every language (spec D14), and `README.md` and `README.es.md` change together.
- **Public by default.** Nothing private enters the repository: no secrets, no employer or client names, no internal hosts, no paths of your machine.
- **Latest versions.** Go and every module, tools included, stay at their latest stable version (spec D12). A plan reads each version from `proxy.golang.org` on the day it adds the module.
- **Windows first.** phpv runs on Windows 10 and 11, 64-bit, until sub-project 4. Windows code sits in `_windows.go` files, so Linux and macOS still compile.
- **One owner per fact.** A design decision goes in the spec, a coding rule in a skill, user documentation in the READMEs. Each of the others links to it.
- **Plans first.** Go code comes from a plan in `docs/plans/`. A change of one commit that adds no package, no dependency and no import edge can skip the plan: it follows the "During" and "Closing a task" sections of the skill `plan-execution`. Anything bigger, or any request before the first plan exists, goes to the owner for a plan.
- **Through pull requests.** Changes reach `main` through a branch and a pull request, squashed by the owner (`git-workflow` skill). An agent merges only when asked.
