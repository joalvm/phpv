---
name: go-code-style
description: How phpv's Go code reads, with size and complexity limits, naming, errors, doc comments, context, user-facing text, and the format and lint checks that enforce them. Use when writing, changing or reviewing Go code, tests included, and before calling a code change done.
---

# Go code style

Code is read far more often than it is written. Every rule here serves one goal: a reader understands a function on the first pass, without jumping to another file. When two ways work, pick the **obvious** one.

## Limits

Small pieces are easy to read and easy to name. `.golangci.yml` enforces each limit; a finding is fixed by splitting, never by a `//nolint`.

| Limit | Value | Linter |
|---|---|---|
| Lines of code per non-test file, without comments and blank lines | 300 | revive `file-length-limit` |
| Lines / statements per function | 60 / 40 | `funlen` |
| Cognitive complexity per function | 15 | `gocognit` |
| Cyclomatic complexity per function | 10 | `cyclop` |
| Nested `if` complexity | 4 | `nestif` |
| Exported structs per file | 5 | revive `max-public-structs` |
| Parameters / results per function | 5 / 3 | revive `argument-limit`, `function-result-limit` |

A function that needs more than five parameters takes an options struct. One with more than three results returns a struct. Test files are exempt from the size limits, but not from readability: a long test is split into helpers and subtests.

## Shape of a function

- The happy path runs down the left edge. Handle the error or the special case first and return early; the normal code keeps minimal indentation.
- One level of abstraction per function: a function that orchestrates calls named steps, and the steps do the work.
- Name results only when the names document them; never use a naked `return` in a function longer than a few lines.
- Prefer a plain loop to a clever expression. Use generics only when they remove real duplication across types.
- A goroutine has an owner that waits for it and a way to stop it, through the `context.Context` it receives.

## Naming

- Packages: short, lowercase, one word, no underscores. The package name is part of every call, so names do not repeat it: `phpbuild.Index`, not `phpbuild.BuildIndex`.
- `MixedCaps` for multiword names. Initialisms keep one case: `URL`, `PHPVersion`, `ID`, never `Url`.
- Getters take the field name without `Get`: `Owner()`, not `GetOwner()`.
- Receivers: one or two letters of the type, the same on every method. Never `self` or `this`.
- One-method interfaces end in `-er`: `Runner`, `Fetcher`.
- The farther a name is used from its declaration, the more it says: `i` in a three-line loop, `installedVersions` across a function.
- Booleans read as questions: `isActive`, `hasDLL`, `force`.

## Errors

- Never drop an error with `_`. Handle it, or return it with context.
- Add context that names the failed action and its object, with no "failed to": `fmt.Errorf("render php.ini for %s: %w", minor, err)`. Put `%w` at the end.
- Wrap with `%w` when callers may test the cause with `errors.Is` or `errors.AsType`. Use `%v` when the cause is an implementation detail callers must not depend on.
- Error strings start lowercase and end without punctuation: `"layer file has a nested table"`.
- A condition callers test is a sentinel in `errors.go`: `var ErrVersionActive = errors.New("version is active")`. When callers need data, it is a type: `type MissingDLLError struct { Ext, Version string }`.
- Never compare error strings. Use `errors.Is`, and `errors.AsType` (Go 1.26+) rather than `errors.As`.
- The user never reads a raw error. `commands.go` turns an error into a `console` error with a translated message and a hint: `phpv: <what happened>. <what to do>.`

## Doc comments

- Every exported name has a doc comment, and so does every unexported function or type that is not obvious.
- A comment starts with the name and says what the thing does or represents, not how: `// Install downloads the latest patch of minor and moves it into place.` A boolean function "reports whether".
- The package comment starts with `Package <name>` and lives in one file: `<package>.go` or `doc.go`.
- Inside a function, a comment explains **why**, never what the next line does. A line that needs a "what" comment needs a better name.
- Comments and identifiers are in English.

## Context, imports and dependencies

- A function that does I/O, runs a process or may block takes `ctx context.Context` as its first parameter. A struct never stores a context. Cobra commands pass `cmd.Context()` down.
- Imports come in three groups, separated by a blank line: standard library, third-party, then `github.com/joalvm/phpv/...`. The formatter does it.
- Prefer the standard library. A new third-party module enters only through a plan (`plan-writing` skill).

## User-facing text

- Every text a user reads, on screen or in an error, comes from the feature's message catalog through `i18n`, with the same key in `messages_en.go` and `messages_es.go`. Code holds keys, never sentences.
- `--json` output keys and values are English and stable, whatever the language.
- Log and debug lines for `--verbose` stay in English and do not go through the catalogs.

## Checks

The format, lint and vet checks of `AGENTS.md` enforce this skill. The formatters are gofmt and goimports, with `github.com/joalvm/phpv` as the local prefix.

## Done

A Go change is done when the format check leaves no diff, the lint reports nothing, every exported name has its doc comment, every user-facing text has its key in both catalogs, and a reader can tell what each function does from its name and its first lines.
