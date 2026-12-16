---
name: go-code-style
description: How phpv's Go code is written, with one idea per file, guards and early returns, size and complexity ceilings, types, names, errors, comments, implementing instead of patching, and the linters that enforce each rule. Use when writing, changing, reviewing or refactoring Go code, tests included, and before calling a code change done.
---

# Go code style

Code is read far more often than it is written: a reader understands a function on the first pass, without jumping to another file. gofmt and the linters settle what is mechanical. This skill holds what the writer decides, and why the linters check what they check, so nobody fights them. The reasons behind each rule, with their sources, are in `docs/research/go-architecture-and-style.md`.

A bad lint rule is discussed with the owner, never dodged. `//nolint:<linter> // <why>` goes only where the language or an API with no alternative forces it; `nolintlint` rejects a `//nolint` without its linter and its reason.

## File

**One file, one idea.** The test: does the file name describe **everything** the file holds? If summing it up needs "and also", that is the cut: two files. Go has no "one type, one file" rule, and many tiny files hurt as much as one huge file: a file groups the code that changes together.

- These share a file: a function and the type of its options; several operations on the same data, with the file named after the data (`layer_file.go`); an exported function and its unexported helpers.
- A package's error contract, its sentinels and error types, lives in `errors.go`, as in the standard library. A package with a single error declares it beside the code that returns it.
- A helper with one caller lives in that caller's file. Moving it to another file to fit under the ceiling is not a seam: the seam is another idea the file also does.
- File names are the snake_case of what they hold: `layer_file.go`, `apply.go`. The suffixes `_test`, `_windows` and `_other` keep their Go meaning; `doc.go` holds a long package comment.
- A name that promises a category accepts anything and becomes a drawer: no file, and no package (`go-architecture`), is called `util`, `utils`, `helper`, `helpers`, `common`, `shared`, `misc`, `types`, `constants`, `models` or `interfaces`.
- Export only what another package uses. Everything else starts lowercase.
- **Ceiling: 300 lines of code per file, 400 in tests**, without comments and blank lines. Near the ceiling, look for the seam; never compress.

## Function

The normal path runs down the left edge: guards first, then the work, then the result.

```go
// LayerPath returns the path of the layer file of a minor version, like 8.5.
func (h Home) LayerPath(minor string) (string, error) {
	if minor == "" {
		return "", ErrEmptyVersion
	}

	if !minorPattern.MatchString(minor) {
		return "", &VersionError{Value: minor}
	}

	return filepath.Join(h.root, "config", minor+".toml"), nil
}
```

- Declare a variable where it is first needed, in the narrowest scope: `if err := f(); err != nil` keeps `err` inside the `if`. `if err != nil` sits right under the line that produced `err`.
- Guards exit early. No `else` after a `return`. A chain of conditions on one value is a `switch`, not an `else if` ladder.
- A blank line separates the steps of a function, the way a paragraph break separates ideas.
- **Ceilings:** 50 lines and 30 statements, nesting depth 3, cyclomatic complexity 10, cognitive complexity 15, 5 parameters counting `ctx`, 3 results. Past a ceiling, extract a **named function** along the seam:
  - a chain of conditions that returns values: a function that decides, or a table;
  - a loop that validates and a loop that builds: two functions;
  - a sixth parameter, or a boolean that picks a behavior: an options struct, like `InstallOptions`, or two functions.
- Inside a loop, a guard with `continue` keeps the work at the loop's level.
- A test function is exempt from the line and statement ceilings, because a table of cases is long by design. Its complexity and nesting ceilings still apply.

## Types

- Make the zero value useful, so a type works without a constructor when it can.
- A pointer field means "absent" only when absence means something different from the zero value.
- Variants are separate types behind a small interface. A field that only one variant uses is a badly modeled type.
- `any` appears only at a boundary, like decoding unknown JSON, and the code narrows it to a real type right there.
- A type assertion uses the two-value form, `v, ok := x.(T)`: a failed single-value assertion panics and kills the command.

## Names

| Thing | Form |
|---|---|
| Constructor | `NewX`, or `New` when the package has one main type |
| Parse with validation | `ParseX` |
| Disk | `ReadX`, `WriteX` |
| Check that returns an error | `ValidateX` |
| Function that reports whether | `IsX`, `HasX` |
| Boolean field or variable | a state, not an action: `active`, `missing`, `forced` |
| Options of a function | `XOptions` |
| Error type, sentinel | `XError`, `ErrX` |
| One-method interface | `-er`: `Runner`, `Fetcher` |
| Constant | `MixedCaps`, like any name: `maxRetries` |
| Unused parameter | `_` |

- Packages: short, lowercase, one word. The package name is part of every call, so names do not repeat it: `phpbuild.Index`, not `phpbuild.BuildIndex`.
- Initialisms keep one case: `URL`, `PHPVersion`, `ID`. Getters drop `Get`: `Owner()`.
- Receivers: one or two letters of the type, the same on every method.
- The farther a name is used from its declaration, the more it says.

## Errors

- A use case returns a sentinel or an error type with the fields a caller needs. It never prints and never exits.
- Add context that names the failed action and its object, with no "failed to", and `%w` at the end: `fmt.Errorf("render php.ini for %s: %w", minor, err)`. Use `%w` when callers may test the cause, `%v` when the cause is a detail they must not depend on.
- Error strings start lowercase and end without punctuation.
- Test causes with `errors.Is` and `errors.AsType`, never with the error's text.
- **No Go error reaches the user.** `commands.go` maps each error of its feature, from a table, to a stable `code`, a message key and a hint key, each with its own arguments. `console` prints `phpv: <what happened>. <what to do>.` or, with `--json`, `{"error": {"code", "message", "hint"}}`. The message is translated, so scripts decide by `code`.
- Nothing is swallowed: every error is handled, returned with context, or mapped at the boundary.
- `panic` only for a programming error that no input can cause.

## Comments

- In English, about the **why**: the decision, the tradeoff, what breaks if you do the obvious thing.
- A doc comment on every exported name, starting with the name, and on struct fields that are not obvious. The package comment starts with `Package <name>`.
- Zero comments that repeat the name or narrate the mechanics. A line that needs a "what" comment needs a better name.
- Pending work goes to the `## Debts` of the plan, where someone reads it, never to a `TODO`, `FIXME`, `XXX` or `HACK` comment.

## User-facing text

- Every text a user reads comes from the translation files through `i18n`. Its key is `<package>.<name>`, and its text sits in `internal/i18n/locales/<language>/<package>.toml` for every language of the list. Code holds keys, never sentences.
- A text takes its values through `fmt` verbs. One that counts something has two keys, `<name>_one` and `<name>_many`, as "Messages and languages" of `docs/specs/core-and-config.md` says. A comment above it in the English file tells the translator what its arguments hold, when the key does not.
- `--json` keys, values and error codes are English and stable, whatever the language.
- `--verbose` lines stay in English and do not go through the translation files.

## Implement, don't patch

Something simple that opens a branch per case is debt with a date. Before adding an `if` or a `case`, find where the difference comes from:

| The difference is… | It becomes… |
|---|---|
| One more case of a set that grows with features | One entry in a table: a map or a slice of structs |
| A kind the package does not know | An interface the kind implements, wired by `app` |
| A rule of the feature | A function of the feature |
| State that two places read | One owner type with methods; each place asks it |
| Two truly different behaviors | Two named functions, no flag parameter |

A `switch` over a small, fixed set is idiomatic Go; when it switches on an enum, `exhaustive` checks every case. Signs of a patch: an `if` that names one particular caller · a `switch` that grows with every feature · a boolean that switches a whole other branch on · the same guard in two callers.

And the other way round: the abstraction arrives with the **second** real case. With one, write the concrete code, named, with no branch nobody walks. A little copying is better than an abstraction nobody needs yet.

## Guards the callee already guarantees

Before checking something in front of a call, read what the call and its test guarantee:

1. If the callee guarantees it and tests it, the guard is noise: delete it.
2. If not, the guard goes **inside** the callee, where it protects every caller.
3. A guard with no test is not deleted blindly: first the test of the case, seen red.

## Enforcement

`.golangci.yml` and the tests in `internal/conventions` turn the rules into checks; the checks of `AGENTS.md` run them.

| Rule | Check |
|---|---|
| File ceiling (non-test) | revive `file-length-limit` 300, comments and blank lines skipped |
| File ceiling (tests), category file names | `internal/conventions` |
| Function ceilings | `funlen` 50 / 30, outside tests; `cyclop` 10, `gocognit` 15, revive `max-control-nesting` 3, `argument-limit` 5, `function-result-limit` 3 |
| Early return, no `else` after `return` | revive `indent-error-flow`, `superfluous-else`, `early-return` |
| No flag parameter | revive `flag-parameter` |
| Two-value type assertion | `forcetypeassert` |
| Exhaustive enum switch | `exhaustive` |
| Errors handled and wrapped right | `errcheck`, `errorlint` (with `errorf: false`, so `%v` stays possible), `nilerr` |
| Error and sentinel names | revive `error-naming` |
| No pending-work comments | `godox` |
| `//nolint` names its linter and its reason | `nolintlint` |
| Duplicated code | `dupl`, outside tests |
| Unused code | `unused`, and `go tool deadcode` across the module |
| Imports in three groups | goimports, local prefix `github.com/joalvm/phpv` |

Blank lines and line length have no linter: Go sets no rule for either, and the linters that try fight Go's own idioms.

## Typical mistakes

| Mistake | Fix |
|---|---|
| `else` after a `return` | Guard and exit early |
| `if a {} else if b {} else if c {}` on one value | A `switch`, a table, or a function that decides |
| A boolean parameter that picks a behavior | Two functions, or an options struct |
| An exported helper that no other package uses | Lowercase it |
| `v := x.(T)` | `v, ok := x.(T)`, and handle `!ok` |
| A `TODO` comment | A line in the plan's `## Debts` |
| `//nolint` with no reason | Fix the code, or discuss the rule |
| A sentence in Go code | A key, with its text in every translation file |
| A file named after a category | Name it after its subject, or split it |

## Done

A Go change is done when the format check leaves no diff, the lint and the unused-code checks report nothing, every file holds one idea its name states, every exported name has its doc comment, every user-facing text has its key in every translation file, and a reader can tell what each function does from its name and its first lines.
