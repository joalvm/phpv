# Plan 03: translations as files, faster checks

## Goal

Every text phpv shows comes from TOML translation files embedded in the binary, one folder per language, so a new language is a folder of files and one line in a list, with no other code. The tests of `cmd/phpv` build phpv once, and each CI job keeps a Go cache of its own, so the lint jobs stop rebuilding their tools on every run.

Today the texts are Go maps in `messages_en.go` and `messages_es.go` of `internal/app` and `internal/console`, and `internal/i18n` knows only English and Spanish: `Pair` has two fields, `Choose` names Spanish, and `Compare` checks two catalogs. A third language needs Go code in every package. In CI, the lint jobs spend about a minute of their two building golangci-lint, because they share one cache per system with the test jobs, which save it first.

Out of scope: a third language; plural forms (the spec words texts to avoid them); the cobra `MousetrapHelpText` (part 11); the coverage gate (part 06).

## Architecture

- `internal/i18n` owns the translation files, in `internal/i18n/locales/<language>/<package>.toml`, embedded with `embed`, and the list of languages phpv speaks, in `internal/i18n/languages.go`. Feature and base packages hold only keys.
- A key is `<package>.<name>`: the file stem gives `<package>`, and the file holds flat `name = "text"` lines.
- English is first in the list: the fallback of every missing text and the reference of the check.
- `app` builds the translator with `i18n.New(lang)` and hands it down, as today. No package registers catalogs anymore.
- CI: the lint jobs and the test jobs of one system key their setup-go cache on different dependency files, and `ci.yml` also runs on the push to `main` when `go.mod` or `go.sum` changes, so `main` holds the caches every pull request restores.

## Technologies

- Go go1.27.5, from `go.mod`.
- `github.com/pelletier/go-toml/v2` v2.4.3: already in `go.sum` as an indirect dependency of the tools, now required by phpv itself.
- Standard library: `embed`, `io/fs`, `testing/fstest`.
- `actions/setup-go` v7.1.0, already pinned in `ci.yml`.

## Specification

- Spec `docs/specs/core-and-config.md`: D14, Messages and languages, Testing, and CI and repository protection (the `ci.yml` and Caches bullets).
- Skills: `go-architecture`, `go-code-style` (User-facing text), `go-testing` (Fast tests), `plan-execution`, `git-workflow`.

## Global constraints

- Work in the folder and on the branch the orchestrator gives you, `refactor/translation-files`. A draft pull request is open on it.
- One commit per task, as `git-workflow` says, then `git push`. CI runs on every push: before reporting, read `gh pr checks` of the pull request, and fix any red job, the Linux lint included, which you cannot run on Windows.
- Every text keeps its exact bytes. The golden files of `internal/app` and `internal/console` do not change in any task.
- No skill, spec, `AGENTS.md`, README or CONTRIBUTING change: the orchestrator owns them.

## Libraries before code

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| Reading translation files | `github.com/pelletier/go-toml/v2` v2.4.3, MIT, published 2026-07-05 | Take | The spec already picks it for layer files (Tools). Strict, decodes a table into `map[string]string`, and reports a non-string value as an error. |
| Reading translation files | `github.com/BurntSushi/toml` v1.6.0, MIT | Discard | Already in `go.sum` through the tools, but the spec settles on go-toml for every TOML file. Two TOML libraries is one too many. |
| Reading translation files | `encoding/json` | Discard | No comments for translators, and multi-line texts become `\n` escapes. |
| Translation library | `github.com/nicksnyder/go-i18n/v2` | Discard | Spec D14: plural rules and templates phpv does not need, and a rewrite of every text. |
| Language of a locale value | `golang.org/x/text/language` | Discard | Its matcher covers regions and scripts that the list of primary codes does not use. Reading the letters before `_`, `-`, `.` or `@` is a few lines. |
| A separate cache per CI job | `cache-dependency-path` of `actions/setup-go` v7.1.0 | Take | Already in the workflow. A different list of dependency files gives each job a different key. |
| A separate cache per CI job | `actions/cache` v6.1.0 | Discard | Two more steps in every job, and one more action to pin. |

## Pieces

| Piece | Package, file | Responsibility |
|---|---|---|
| Check of translation files | `internal/i18n/check.go` | Reports every way a folder of languages disagrees with English. |
| Translation files | `internal/i18n/locales/<language>/<package>.toml` | The texts of every package, one file per package and language. |
| Embedded files | `internal/i18n/locales.go` | Embeds `locales/` in the binary. |
| List of languages | `internal/i18n/languages.go` | The languages phpv speaks, English first: the one line a new language adds. |
| Translator | `internal/i18n/i18n.go` | `New(lang)` reads the files of a language, with English as the fallback. |
| Language choice | `internal/i18n/choose.go` | Picks a language of the list from the environment and the UI language. |
| Build once | `cmd/phpv/main_test.go` | One build of phpv for every exit-code case. |
| CI caches | `.github/workflows/ci.yml` | A cache per job, and the run on `main` that saves them. |

## Tasks

### [x] Task 1: the check of translation files

**Goal:** a test can tell whether a folder of translation files is complete against English, for any list of languages, before any text moves.

**Delivery:**

- `internal/i18n/check.go`: an unexported `check(fsys fs.FS, langs []Lang)` that reads `<language>/<package>.toml` from `fsys`, whose root is the locales folder, and returns every problem, sorted, each with the path, the key when there is one, and what is wrong. English is the reference. It reports:
  - a language of the list with no folder, and a folder whose language is not in the list;
  - a file English has that a language lacks, and one a language has that English lacks;
  - a key English has that a file lacks, and one a file has that English lacks;
  - a text whose arguments differ from the English text, with the rule `Compare` uses today: each argument keeps its verb, and explicit indexes may reorder them;
  - a file that is not valid TOML, or holds a value that is not a string, like a table, an array or a number.
- `go.mod` requires `github.com/pelletier/go-toml/v2` v2.4.3 directly; today it is an indirect dependency of the tools.
- The argument reading of `compare.go` is reused. `Compare` and `Pair` stay until task 2.

**Tests:** a complete pair of languages, and a list of three, report nothing. Each problem above, alone, is reported once with its path and key. A text that reorders its arguments with `%[2]s %[1]d` passes; `%%` is no argument. A nested table, an array and a number are reported, never a panic. An empty folder of a listed language reports each English file as missing. Fixtures are `fstest.MapFS` values in the test.

**Do not:** embed files, move texts or touch `app` and `console` (task 2); change `Choose` (task 3).

**Close:** touched checks on `./internal/i18n/...`, then the full checks of `AGENTS.md` once, with the task marked.

```check
file internal/i18n/check.go
tested internal/i18n/check.go
matches internal/i18n/check.go /^func check\(fsys fs\.FS, langs \[\]Lang\)/
no-match go.mod /go-toml\/v2 v2\.4\.3 \/\/ indirect/
```

### [x] Task 2: texts in translation files

**Goal:** phpv reads every text from the embedded translation files, and no Go catalog is left, with every text and every golden file unchanged.

**Delivery:**

- `internal/i18n/locales/en/app.toml`, `locales/es/app.toml`, `locales/en/console.toml` and `locales/es/console.toml`: the texts of `internal/app` and `internal/console`, with the same names, as `root_short = "..."`, and the same bytes. A multi-line text uses a TOML multi-line string. A comment above a text tells the translator what its arguments hold, where the key does not say it.
- `internal/i18n/locales.go` embeds the `locales` folder. `internal/i18n/languages.go` holds the list, `en` then `es`.
- `internal/i18n/i18n.go`: `New(lang Lang) (*Translator, error)` reads the files of `lang` and of English from the embedded folder. A text missing in `lang` falls back to English, and a key missing in both returns the key, as `Text` does today. A language not in the list is an error. `Pair`, `NewTranslator`, `DuplicateKeyError`, `Compare` and `Mismatch` go, with their tests; `check` keeps every case they covered.
- `internal/app` builds its translator with `i18n.New`. `catalogs.go`, `catalogs_test.go`, `messages_en.go` and `messages_es.go` of `app`, and `messages_en.go`, `messages_es.go`, `MessagesEN` and `MessagesES` of `console`, are deleted. Tests that built a translator from those maps use `i18n.New`.
- A test runs `check` over the embedded folder with the list, and wants no problem.

**Tests:** every key of the deleted Go maps returns the same bytes from `New`, in both languages: compare them before deleting the maps, then keep the golden files of `app` and `console` as the proof. A text missing in Spanish falls back to English, and a key missing in both returns itself, with a fixture folder. A text formats its arguments. `New` with a language outside the list is an error. The embedded files pass `check`.

**Do not:** change `Choose` (task 3); add a language; change any text.

**Close:** touched checks on `./internal/i18n/... ./internal/app/... ./internal/console/...`, then the full checks once, with the task marked.

```check
file internal/i18n/locales/en/app.toml
file internal/i18n/locales/es/app.toml
file internal/i18n/locales/en/console.toml
file internal/i18n/locales/es/console.toml
file internal/i18n/locales.go
file internal/i18n/languages.go
matches internal/i18n/i18n.go /^func New\(lang Lang\) \(\*Translator, error\)/
absent internal/i18n/i18n.go "type Pair struct"
matches internal/app/app.go /i18n\.New\(/
no-file internal/app/catalogs.go
no-file internal/app/messages_en.go
no-file internal/app/messages_es.go
no-file internal/console/messages_en.go
no-file internal/console/messages_es.go
```

### [ ] Task 3: the language choice reads the list

**Goal:** `Choose` picks any language of the list, so adding a language to the list makes phpv choose it with no other change.

**Delivery:** `internal/i18n/choose.go` follows the spec's rule, first match wins: `PHPV_LANG` when its language is in the list; the first non-empty of `LC_ALL`, `LC_MESSAGES` and `LANG`, which chooses its language when it is in the list and English otherwise; the UI language when its language is in the list; English. The language of a value is its letters before the first `_`, `-`, `.` or `@`, in lowercase. No Go code outside the list names a language other than English: the `Spanish` constant goes, and tests write `"es"`.

**Tests:** a table over `lookup` and the UI language: `PHPV_LANG` as `es`, `ES`, `es-MX` and `es_PE.UTF-8`; `PHPV_LANG=fr`, ignored for the next rule; `LC_ALL=C`, English even when `LANG` is Spanish; `LANG=es_ES.UTF-8@euro`; the UI language `es-419` and `fr-FR`; everything empty. A list with a third language, given to the unexported function that `Choose` calls, chooses it from each source.

**Do not:** read the process environment inside `i18n`: `lookup` stays injected.

**Close:** touched checks on `./internal/i18n/... ./internal/app/...`, then the full checks once, with the task marked.

```check
absent internal/i18n/choose.go "Spanish"
absent internal/i18n/i18n.go "Spanish Lang"
no-match internal/i18n/choose.go /HasPrefix\(locale, "es"\)/
```

### [ ] Task 4: one build of phpv, one cache per CI job

**Goal:** `go test ./cmd/phpv` builds phpv once, and in CI each job restores and saves its own Go cache, saved on `main` after every change of `go.mod` or `go.sum`.

**Delivery:**

- `cmd/phpv/main_test.go`: one test builds the binary, then runs each exit-code case as a parallel subtest.
- `.github/workflows/ci.yml`: the lint jobs set `cache-dependency-path` to `go.mod` and `go.sum`, and the test jobs keep the default, `go.sum`, so no two jobs of one system share a cache key. `on.push` adds `main` with `paths` `go.mod` and `go.sum`. The header comment says why: one cache per job, and the one run on `main` that saves the caches pull requests restore.

**Tests:** `--version` still exits 0 and prints a version, and `--bogus` exits 2. CI shows the cost: on the second CI run of the pull request, with its caches saved by the first, the Format step of each lint job takes under 15 seconds. Write both timings in the report.

**Do not:** add or remove jobs or steps; touch `codeql.yml`, `go-version.yml` or Dependabot.

**Close:** `go tool actionlint`, the touched checks on `./cmd/phpv/...`, then the full checks once, with the task marked.

```check
contains .github/workflows/ci.yml "cache-dependency-path"
matches .github/workflows/ci.yml /^\s*push:/
matches cmd/phpv/main_test.go /t\.Run\(/
```

## Debts

- `CONTRIBUTING.md` line 31 still says every text is "in the feature's two message catalogs"; since task 2 the texts live in `internal/i18n/locales/<language>/<package>.toml` (spec D14).
