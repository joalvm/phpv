# Plan 02: The phpv command, in two languages

## Header

**Goal.** After part 01 the repository has its gates but no command. When this part is done, `go build ./cmd/phpv` gives a `phpv` that prints its help, its version and a completion script, in English or Spanish, chosen the way the spec says. Every error prints as one line that says what happened and what to do, `--json` gives scripts a stable shape with an English `code`, and the exit code tells success, error and bad usage apart. Every later feature prints through the pieces this part builds.

**Architecture.**

- `cmd/phpv/main.go` builds `app.Deps` from the process: the arguments, the standard streams, the environment, and the Windows UI language. It runs `app.Run` and exits with the code it returns. It is the only caller of `os.Exit`.
- `internal/app` builds, per run, the translator in the chosen language, the console in text or JSON mode, and the root command with its global flags. It turns cobra's flag and argument errors into usage errors. `catalogs.go` lists every catalog of phpv, for the translator and for the parity test.
- `internal/i18n` chooses the language, looks texts up in the catalogs, and compares two catalogs for the parity test. It reads no environment itself: `app` hands it what to read.
- `internal/console` prints results, as text or as one JSON document, and turns an error into its user error: through a feature's table, or as an unexpected error. It owns the exit codes.
- `internal/platform` starts here with its first piece: the Windows user UI language, behind build tags.

**Technologies.** Go 1.27.5 · cobra v1.10.2 · pflag v1.1.0 · `golang.org/x/sys` v0.51.0 · go-cmp v0.7.0 · the standard `encoding/json` and `runtime/debug`.

**Specification.** Read before the first task:

- `AGENTS.md`, and the skills `go-architecture`, `go-code-style`, `go-testing`, `git-workflow` and `plan-execution`.
- `docs/specs/core-and-config.md`: [Messages and languages](../specs/core-and-config.md#messages-and-languages), [Errors](../specs/core-and-config.md#errors) (the format; the rest belongs to later parts), and [Common rules](../specs/core-and-config.md#common-rules) (flags, no arguments, completion, exit codes).

**Global constraints.**

- Prerequisite: part 01 is `done`.
- One branch for the whole plan, `feat/phpv-command`, from a fresh `origin/main`; one commit per task; push and open the pull request after the last task (`git-workflow`).
- Every text a user reads comes from a catalog, in both languages; command names, flag names, `--json` keys and error codes are English and never change with the language.
- Catalog keys are `<package>.<name>`, in snake_case. A message or a hint ends without a period: `console` adds the punctuation of the line.
- Tests choose the language through `Deps`, never through the real environment, so they run in parallel.
- Waits for a later part: questions and `--yes`, and `--force` (part 07, the first command that asks and the first that regenerates a `php.ini`); color and `--no-color` (part 08, the first colored output); `phpv` alone opening the screen (part 11; until then it prints the help).

## Libraries before code

Versions read from `proxy.golang.org` on 2026-12-09.

| Piece | Candidate | Version · license · published | Decision | Reason |
|---|---|---|---|---|
| Commands, help, completion | `github.com/spf13/cobra` | v1.10.2 · Apache-2.0 · 2025-12-03 | In | Spec Tools. Its latest release, a year old; cobra is stable and its maintainers still answer. |
| Typed flag errors | `github.com/spf13/pflag` | v1.1.0 · BSD-3-Clause · 2026-10-29 | In, required directly | Cobra parses flags with it. Its typed errors, `NotExistError`, `ValueRequiredError`, `InvalidValueError` and `InvalidSyntaxError`, name the bad flag, so `app` writes the message in the user's language without reading cobra's English text. Cobra asks for v1.0.9; requiring v1.1.0 takes the latest. |
| Windows UI language | `golang.org/x/sys/windows`, `GetUserPreferredUILanguages` | v0.51.0 · BSD-3-Clause · 2026-12-02 | In | Spec Tools; the official package. Only `platform` imports it (`go-architecture`). |
| Translation | `golang.org/x/text/message` | v0.45.0 · BSD-3-Clause · 2026-12-09 | Out | Two languages and a few plurals fit in plain Go maps (spec Tools). |
| JSON output | `encoding/json` | standard library | In | One document per command. |
| Version of the binary | `runtime/debug.ReadBuildInfo` | standard library | In | Since Go 1.24, `go build` stamps the main module version from the VCS tag, with `+dirty` when the tree has changes ([Go 1.24 notes](https://go.dev/doc/go1.24)). No linker flag and no package variable. |
| Diffs in tests | `github.com/google/go-cmp` | v0.7.0 | In | Already in the module since part 01. |

## Pieces

| Piece | Package · file | Responsibility |
|---|---|---|
| Entry point | `cmd/phpv/main.go` | Builds `Deps` from the process, runs `app.Run`, exits with its code. |
| App | `internal/app/app.go` | Package comment, `Deps`, and `Run`, which builds the translator, the console and the root command for one run and returns the exit code. |
| Root command | `internal/app/root.go` | `phpv`, its help in the chosen language, `--version`, the `help` and `completion` commands. |
| Global flags | `internal/app/flags.go` | `--json` and `--verbose`, and the early read of `--json` that chooses the output mode before cobra parses. |
| Bad usage | `internal/app/usage.go` | Turns cobra's flag and argument errors into usage errors. |
| Catalog list | `internal/app/catalogs.go` | Every catalog pair of phpv. |
| App texts | `internal/app/messages_en.go`, `internal/app/messages_es.go` | The keys of `app`. |
| Translator | `internal/i18n/i18n.go` | Package comment, `Lang`, `Catalog`, `Pair`, and the translator: built from a language and pairs, it returns a text with its arguments. |
| Language choice | `internal/i18n/choose.go` | `Choose`: the language from an environment lookup and the UI language. |
| Catalog parity | `internal/i18n/compare.go` | `Compare`: what differs between the two catalogs of a pair. |
| Console | `internal/console/console.go` | Package comment, `Console` and its options, and the output of a result as text or JSON. |
| User errors | `internal/console/user_error.go` | `UserError` and `Table`: what a feature maps its errors to. |
| Reporting | `internal/console/report.go` | The exit codes, and `Report`: an error becomes its line or its JSON document and an exit code. |
| Console texts | `internal/console/messages_en.go`, `internal/console/messages_es.go` | The keys of `console`. |
| Platform | `internal/platform/doc.go` | Package comment. |
| UI language | `internal/platform/ui_language_windows.go`, `internal/platform/ui_language_other.go` | `UserUILanguage`: the first preferred UI language of the user, like `es-ES`; empty outside Windows or when Windows gives none. |

## Contracts

### Language

`Choose` follows the spec's [order](../specs/core-and-config.md#messages-and-languages): `PHPV_LANG` when it is `en` or `es`; then the first non-empty of `LC_ALL`, `LC_MESSAGES` and `LANG`, where a value that starts with `es` is Spanish and any other is English; then the UI language; then English.

The translator returns a text in the chosen language, formatted with its arguments. A key missing in Spanish falls back to English; a key missing in both returns the key itself, so a gap shows in a test and never stops the command. Two pairs that share a key are an error when the translator is built.

`Compare` reports every key that one catalog has and the other lacks, and every key whose texts use different arguments. A text may reorder its arguments with explicit indexes, like `%[2]s`, as long as each argument keeps its verb. `%%` is not an argument.

### Output and user errors

- **A result:** the command hands the console a text and a value. In text mode the text goes to stdout with a final newline; in JSON mode the value goes to stdout as one JSON document.
- **A user error**, `UserError`, has a `code`, a message key, a hint key, the arguments of the message, and whether it is bad usage. It is also an error, so `app` can return one through cobra and `Report` finds it in the chain.
- **A table** of a feature maps errors to user errors, row by row: a row matches a sentinel with `errors.Is` or a type with `errors.As`, and may take the message arguments from the typed error's fields. The first row that matches wins.
- **`Report`**, for a nil error, prints nothing and returns 0. Otherwise it takes a user error already in the chain, or the first row of the table that matches, or the unexpected user error, and prints it:

| Mode | Stream | Shape |
|---|---|---|
| Text | stderr | `phpv: <message>. <hint>.` |
| JSON | stdout | `{"error": {"code": "<code>", "message": "<message>", "hint": "<hint>"}}` |

- **`--verbose`** adds the full error chain, in English, as one more line on stderr, in both modes.
- **Exit codes:** 0 success, 1 error, 2 bad usage.

Codes of this part: `usage` and `unexpected`.

### The command

| Input | Output | Exit |
|---|---|---|
| `phpv` | The help, in the chosen language, on stdout. | 0 |
| `phpv --help`, `phpv help [command]` | The help of the command. | 0 |
| `phpv --version` | `phpv <version>`: the tag when built from one, a pseudo-version otherwise, `(devel)` when the build has none. | 0 |
| `phpv --version --json` | `{"version": "<version>"}` | 0 |
| `phpv completion powershell\|bash\|zsh\|fish` | The completion script of that shell. | 0 |
| `phpv completion cmd` | Usage error naming the shell. | 2 |
| An unknown command or flag, a flag without its value, a value that does not parse, too many or too few arguments | Usage error naming the bad part, with the hint to run the command's `--help`. | 2 |

- The help is always text, even with `--json`.
- `--json` anywhere in the arguments before `--` selects JSON output, even when another argument is wrong, so `phpv --bogus --json` prints its usage error as JSON.
- `--version` has no short form.
- `completion` is phpv's own command, with one argument, the shell, and no flags; cobra's default `completion` command is turned off, so none of its English texts reach the help. `help` keeps cobra's behavior, with its texts from the catalog.
- **Arguments.** Every command, the root included, checks its arguments with a validator of `app` that returns a usage error naming the bad command, the bad shell or the expected count. Flag errors come typed from pflag. No message is built from the text of a cobra or pflag error.

Keys of `app`, with what each text says:

| Key | Text |
|---|---|
| `app.root_short`, `app.root_long` | What phpv is, in one line and in a paragraph. |
| `app.flag_help`, `app.flag_version`, `app.flag_json`, `app.flag_verbose` | What each flag does. |
| `app.help_short`, `app.help_long` | What the `help` command does. |
| `app.completion_short`, `app.completion_long` | What the `completion` command does, its four shells, and how to load the script. |
| `app.usage_title`, `app.commands_title`, `app.flags_title`, `app.global_flags_title` | The headings of the help. |
| `app.more_help` | The last line of the help: run `<command> [command] --help` for more. Argument: the command path. |
| `app.unknown_command`, `app.unknown_flag`, `app.flag_needs_value`, `app.unknown_shell` | Usage messages. Argument: the bad command, flag or shell. |
| `app.invalid_flag_value` | Usage message. Arguments: the value, then the flag. |
| `app.wrong_arguments` | Usage message. Arguments: the command path, then how many arguments it takes. |
| `app.usage_hint` | Run `<command> --help`. Argument: the command path. |

Keys of `console`: `console.unexpected`, that something went wrong that phpv did not expect, and `console.unexpected_hint`, to run the command again with `--verbose` and report it.

## Tasks

### [x] Task 1: Language choice and catalogs

- **Goal:** phpv knows which language to speak and can look up any text of any catalog in it.
- **Delivery:** `internal/i18n` (`i18n.go`, `choose.go`, `compare.go`) and `internal/platform` (`doc.go`, `ui_language_windows.go`, `ui_language_other.go`), with the contracts of [Language](#language).
- **Tests:**
  - `Choose`: `PHPV_LANG=es` wins over `LANG=en_US.UTF-8`; `PHPV_LANG=fr` is ignored and the next rule decides; `LC_ALL=C` chooses English even when the UI language is Spanish; an empty `LC_ALL` and `LC_MESSAGES` let `LANG=es_ES.UTF-8` decide; nothing set and the UI language `es-MX` is Spanish; nothing at all is English.
  - The translator: arguments formatted; a key missing in Spanish falls back to English; a key missing in both returns the key; two pairs that share a key fail to build.
  - `Compare`: a key missing on each side; `%s` against `%d`; `%%` ignored; `%[2]s %[1]d` against `%d %s` passes; the same verbs on different arguments fail.
  - `UserUILanguage` on Windows returns a tag like `xx-YY`; outside Windows it returns an empty string.
- **Do not:** catalogs of `app` or `console` (Tasks 2 and 3); read the real environment inside `i18n`.
- **Close:** the full checks of `AGENTS.md`.
- **Check:**

```check
file internal/i18n/i18n.go
tested internal/i18n/i18n.go
tested internal/i18n/choose.go
tested internal/i18n/compare.go
contains internal/i18n/choose.go "PHPV_LANG"
file internal/platform/doc.go
tested internal/platform/ui_language_windows.go
contains internal/platform/ui_language_windows.go "golang.org/x/sys/windows"
contains internal/platform/ui_language_other.go "//go:build !windows"
```

### [x] Task 2: Results and user errors

- **Goal:** a command can print a result and report any error in the shape and with the exit code the spec gives, in either language and either mode.
- **Delivery:** `internal/console` (`console.go`, `user_error.go`, `report.go`, and its two catalogs), with the contracts of [Output and user errors](#output-and-user-errors).
- **Tests:**
  - A result in text mode, and the same result as JSON, compared against golden files.
  - `Report`: nil prints nothing and returns 0; a sentinel row matches through `fmt.Errorf("...: %w", err)`; a typed row puts the error's fields in the message; the first matching row wins over a later one; an unmapped error is `unexpected` with exit 1; a usage error returns 2.
  - The text line ends with `.` after the message and after the hint, in English and in Spanish; the JSON document has exactly `code`, `message` and `hint` under `error`, compared against a golden file.
  - `--verbose` adds the chain on stderr in text mode and in JSON mode, and the JSON document on stdout stays the same.
- **Do not:** the root command or its flags (Tasks 3 and 4); colors.
- **Close:** the full checks of `AGENTS.md`.
- **Check:**

```check
file internal/console/console.go
tested internal/console/console.go
tested internal/console/user_error.go
tested internal/console/report.go
file internal/console/messages_en.go
file internal/console/messages_es.go
contains internal/console/messages_en.go "console.unexpected_hint"
contains internal/console/messages_es.go "console.unexpected_hint"
matches internal/console/testdata /"hint"/
```

### [x] Task 3: The root command

- **Goal:** `phpv` builds and runs, and prints its help, its version and its completion scripts in the chosen language.
- **Delivery:**
  - `cmd/phpv/main.go`, and `internal/app` (`app.go`, `root.go`, `catalogs.go`, and its two catalogs), with the rows of [The command](#the-command) for help, `--version` without `--json`, and `completion`.
  - `catalogs.go` lists the pairs of `app` and `console`. The help, the headings, the flag descriptions and the descriptions of `help` and `completion` all come from `app`'s catalog.
  - An error from a command goes through `console.Report`.
- **Tests:**
  - In `internal/app`, package `app_test`, running the root command in-process: `phpv` prints the help and returns 0, against a golden file in each language; `--version` prints `phpv (devel)`; `completion powershell` prints a script with `Register-ArgumentCompleter`; `PHPV_LANG=es` through `Deps` gives the Spanish help.
  - `catalogs_test.go`: `i18n.Compare` passes for every pair `catalogs.go` lists.
  - `cmd/phpv/main_test.go` builds the binary into `t.TempDir()` and runs it: `--version` exits 0. It is the only test that crosses `os.Exit`.
- **Do not:** `--json`, `--verbose` or usage errors (Task 4); `phpv` alone opening a screen (part 11).
- **Close:** the full checks of `AGENTS.md`.
- **Check:**

```check
file cmd/phpv/main.go
tested cmd/phpv/main.go
contains cmd/phpv/main.go "os.Exit"
file internal/app/app.go
tested internal/app/app.go
tested internal/app/root.go
tested internal/app/catalogs.go
file internal/app/messages_en.go
file internal/app/messages_es.go
contains internal/app/messages_en.go "app.root_short"
contains internal/app/messages_es.go "app.completion_long"
matches internal/app/testdata /phpv/
```

### [x] Task 4: Global flags and bad usage

- **Goal:** scripts get JSON and stable codes, people get the whole error with `--verbose`, and a mistyped command exits 2 with a message in their language.
- **Delivery:** `internal/app/flags.go` and `internal/app/usage.go`, with the rest of [The command](#the-command): `--json` and `--verbose` as global flags, `--version --json`, and every usage row, with the usage keys in both catalogs.
- **Tests:**
  - `phpv --version --json` prints `{"version": "(devel)"}`.
  - `phpv --bogus`, in English and in Spanish, exits 2 and names `--bogus`; `phpv nope` exits 2 and names `nope`; `phpv completion` with no shell and `phpv completion cmd` exit 2.
  - `phpv --bogus --json` prints the usage error as JSON on stdout with the code `usage`, writes nothing on stderr, and exits 2; `phpv --json -- --bogus` does not take `--bogus` for a flag.
  - A value that does not parse, on a flag that takes one, names the value and the flag.
  - `--verbose` on a usage error adds the chain line on stderr.
  - `cmd/phpv/main_test.go`: the built binary exits 2 on `--bogus`.
- **Do not:** questions and `--yes`, colors and `--no-color`, `--force` (later parts, see the header); suggestions like "did you mean".
- **Close:** the full checks of `AGENTS.md`.
- **Check:**

```check
file internal/app/flags.go
tested internal/app/flags.go
file internal/app/usage.go
tested internal/app/usage.go
contains internal/app/messages_en.go "app.invalid_flag_value"
contains internal/app/messages_es.go "app.usage_hint"
matches internal/app/flags.go /"verbose"/
matches cmd/phpv/main_test.go /--bogus/
```

## Debts

- `console.UserError` carries `HintArgs` besides the message arguments of [Output and user errors](#output-and-user-errors): `app.usage_hint` takes the command path, so a hint needs arguments of its own.
- pflag v1.1.0 prints every bool flag in the help as `--name[=true|false]`, cobra's own help flag included. The help reads `--json[=true|false]` in both languages; hiding it takes a custom flag value type, which no part plans.
- cobra prints an English text, `cobra.MousetrapHelpText`, when `phpv.exe` is started from Explorer instead of a terminal. No catalog covers it, and changing it means writing a package variable of cobra from `app`.
