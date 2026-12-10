# Plan 07: php.ini from layers

## Goal

`internal/phpini` holds the engine behind every configuration command: layer files read and edited without losing their comments, merged and rendered into each version's `php.ini`, checked by starting PHP before anything is written, and the first global layer.

Today each `php.ini` would be written by hand, as the PowerShell phpv left it. Versions (part 08) needs to generate the `php.ini` of a new or updated build, and extensions and settings (part 09) need to change a layer and regenerate every affected version, safely.

Out of scope: every command and user-facing text, `phpv ext` and `phpv ini` (part 09); `phpv ini import` and the migration (parts 09 and 11); the warning for a directive no version knows (part 09); `phpv ext sync` (part 10); the screen (part 12).

## Architecture

- `internal/phpini` is the first feature package (`go-architecture`, Inside a feature). It imports `home`, `phpexec`, `platform` and go-toml, never cobra. Its use cases take a `context.Context` first and never print: they return results with their notices, and errors with the fields a command needs.
- Layers are the source of truth and `php.ini` is derived from them (spec, Writing safely). `Apply` is the one path that changes a layer: every command and the screen call it.
- go-toml only reads layer files. Edits go through phpv's own line editor, which works on the text, so comments and order survive (spec, Edits keep comments).
- Whether a DLL is a Zend extension comes from its export table, through `platform.ReadExports` (spec, Rendering php.ini).
- Part 06 adds a coverage gate to CI that holds `phpini` at 85 %. The tests reach it from the first commit.
- Tasks 6 and 7 use `home` (part 05) and `phpexec` (part 06), both on `main`.

## Technologies

- Go go1.27.5, from `go.mod`.
- `github.com/pelletier/go-toml/v2` v2.4.3, MIT, published 2026-07-05, the latest on 2026-12-09; a direct requirement since part 03.
- phpv's base packages: `home` (part 05), `phpexec` and `phpexectest` (part 06), `platform` and `platformtest` (part 04).

## Specification

- Spec `docs/specs/core-and-config.md`: Configuration layers (The three layers, First global layer, Rendering php.ini, Writing safely, Edits keep comments), Versions on disk (phpv install, step 4.4), Commands (Common rules: Scope, Target version, Flags `--force`), Errors (No partial state, Lock).
- Skills: `go-architecture`, `go-code-style`, `go-testing` (Attacks by piece: Layer files, Render and apply; Golden files; Fast tests), `plan-execution`, `git-workflow`.

## Global constraints

- Work in the folder and on the branch the orchestrator gives you, `feat/phpini-engine`. A draft pull request is open on it.
- One commit per task, as `git-workflow` says, with the scope `phpini`, then `git push`. CI runs on every push, with the coverage gate once part 06 is merged: before reporting, read `gh pr checks` of the pull request, and fix any red job.
- Tests build version folders in `t.TempDir()`: a `php.ini-development` fixture, `ext` DLLs written by `platformtest.WritePE`, and, from task 6, the fake `php.exe` of `phpexectest.Build`. No test runs a real PHP.
- No skill, spec, `AGENTS.md` or README change.

## Libraries before code

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| Reading layers | `github.com/pelletier/go-toml/v2` v2.4.3 | Take | The spec's choice, already required. |
| Editing layers | go-toml's encoder | Discard | It drops comments and order (spec, Edits keep comments). |
| Editing layers | Own line editor | Take | Replace, add or delete one line inside a table; the parser checks the result. |
| Hash | `crypto/sha256` | Take | Standard library. |

## Pieces

| Piece | Package, file | Responsibility |
|---|---|---|
| Service | `internal/phpini/phpini.go` | The package doc, `Service` and its constructor. |
| Layer files | `internal/phpini/layer_file.go` | Reads a layer file and checks every rule of its format. |
| Line editor | `internal/phpini/layer_edit.go` | Sets or removes one key of a layer's text, keeping comments and order. |
| DLLs of a version | `internal/phpini/dlls.go` | The extensions a version's `ext` folder has, each normal or Zend. |
| Merge | `internal/phpini/merge.go` | The extensions and settings one version gets from the layers, with notices and errors. |
| Render and hash | `internal/phpini/render.go`, `internal/phpini/hash.go` | The text of a `php.ini`, and whether one was edited by hand. |
| Apply | `internal/phpini/apply.go` | A batch of layer changes, checked and written safely in every affected version. |
| Generate | `internal/phpini/generate.go` | The `php.ini` of one version folder, for install and update. |
| First global layer | `internal/phpini/global_layer.go` | Creates the spec's first global layer when it is missing. |
| Errors | `internal/phpini/errors.go` | The sentinels and error types of the package. |

## Tasks

### [x] Task 1: reading layer files

**Goal:** phpv can read a layer file and reject every one the spec does not allow, with the file and the key in the error.

**Delivery:**

- `internal/phpini/phpini.go`: the package doc. `Service` and its constructor come with task 6, their first consumer.
- `internal/phpini/layer_file.go`: `ReadLayer(path string) (Layer, error)`. A `Layer` holds its extensions, by name, on or off, and its settings, by directive, as the text `php.ini` gets. A missing file is an empty layer. It follows The three layers: only `[extensions]` and `[settings]`, flat keys; booleans in `[extensions]`; strings, integers, floats and booleans in `[settings]`, where a number becomes its decimal text, like `512` or `1.5`, and a boolean `On` or `Off`; no `extension_dir`; no value with a line break or a double quote. Extension names are a DLL name without `php_` and `.dll`; directive names are letters, digits, `_`, `.` and `-`.
- `internal/phpini/errors.go`: a `*LayerError` with the path, the key when there is one, and what is wrong.

**Tests:** the spec's examples read as written; a nested table, an array, a table other than the two, `extension_dir`, a value with a line break, a value with a double quote, a string in `[extensions]`, a bare dotted key like `xdebug.mode = "x"` (a nested table in TOML) and a TOML syntax error each return `*LayerError` with path and key; `"xdebug.mode"` quoted is a setting; `memory_limit = 512`, `= 1.5` and `= true` give `512`, `1.5` and `On`; a missing file is empty.

**Do not:** write any file (tasks 2 and 6).

**Close:** touched checks on `./internal/phpini/...`, then the full checks of `AGENTS.md` once, with the task marked.

```check
file internal/phpini/phpini.go
file internal/phpini/layer_file.go
tested internal/phpini/layer_file.go
file internal/phpini/errors.go
matches internal/phpini/layer_file.go /^func ReadLayer\(path string\) \(Layer, error\)/
```

### [x] Task 2: the line editor

**Goal:** phpv can turn an extension on or off, or set or remove a setting, in a layer file, and the user's comments and order survive.

**Delivery:** `internal/phpini/layer_edit.go`: functions over the text of a layer file that set one key of `[extensions]` or `[settings]` and remove one, following Edits keep comments: a set replaces the key's line inside its table, or adds a line at the end of the table, creating the table at the end of the file when it is missing; a remove deletes the line, and removing a missing key changes nothing. A directive name that TOML would read as a dotted key is written quoted. A string value is written as a TOML string. The edited text must read back through `ReadLayer` with the change, or the edit is an error and the text is not returned.

**Tests:** golden files, before and after, for: a set that replaces a line with a comment above it and one at its end; a set that adds a key at the end of its table, before the next table; a set into a missing table; a remove of the last key of a table; a file with CRLF line endings keeps them; a key written quoted in the file, `"gd" = true`, is found; an empty file. A value with a double quote is refused, and the text is unchanged.

**Do not:** take the lock or write the file (task 6).

**Close:** touched checks on `./internal/phpini/...`, then the full checks once, with the task marked.

```check
file internal/phpini/layer_edit.go
tested internal/phpini/layer_edit.go
matches internal/phpini/testdata /./
```

### [x] Task 3: the DLLs of a version, and the merge

**Goal:** phpv knows which extensions each version loads, and how, from the layers and the DLLs the build has.

**Delivery:**

- `internal/phpini/dlls.go`: the extensions of a version's `ext` folder, from its `php_<name>.dll` files, each normal or Zend by its export table: `zend_extension_entry` is Zend, `get_module` is normal, and a DLL with neither is not an extension and is left out.
- `internal/phpini/merge.go`: for one version, from the global layer, its layer and its DLLs: the extensions to load, each with its kind, and the settings, with the version layer winning over the global one. Following Rendering php.ini, Missing DLL: an extension the global layer turns on that the version lacks is skipped with a notice naming the version and the extension; one the version layer turns on is a `*MissingDLLError` with both.

**Tests:** on in global, off in the version; off in global, on in the version; a setting in both; a Zend DLL and a normal one; a DLL with no exports; a global extension missing in the version (notice); a version extension missing (error); no layers at all.

**Do not:** render text (task 4).

**Close:** touched checks on `./internal/phpini/...`, then the full checks once, with the task marked.

```check
file internal/phpini/dlls.go
tested internal/phpini/dlls.go
file internal/phpini/merge.go
tested internal/phpini/merge.go
```

### [x] Task 4: rendering and the hash

**Goal:** phpv writes `php.ini` as the base plus one marked block, and can tell when someone edited a generated `php.ini` by hand.

**Delivery:**

- `internal/phpini/render.go`: the text of a `php.ini`, following Rendering php.ini: the base unchanged, then the block with its marker line, the `phpv-hash` line, `extension_dir` quoted, the normal extensions then the Zend ones, each sorted by name, then the settings sorted by directive. The block uses the base's line endings, and starts on a new line when the base lacks a final one. A value with `;` is written inside double quotes.
- `internal/phpini/hash.go`: the hash of a text without its `phpv-hash` line, and `Edited(text []byte) bool`: true when the text has no `phpv-hash` line, or when the hash does not match.

**Tests:** golden files for a base with CRLF and one with LF, with and without a final newline; an extension of each kind; a setting with `;`; `E_ALL & ~E_DEPRECATED` written as it is. `Edited` is false for a rendered text, true after one changed byte anywhere, true for a `php.ini` without the hash line, like one from the PowerShell phpv.

**Do not:** write files (task 6).

**Close:** touched checks on `./internal/phpini/...`, then the full checks once, with the task marked.

```check
file internal/phpini/render.go
tested internal/phpini/render.go
file internal/phpini/hash.go
tested internal/phpini/hash.go
matches internal/phpini/hash.go /^func Edited\(text \[\]byte\) bool/
```

### [x] Task 5: values PHP reads as written, and layers with a byte order mark

**Goal:** every value of a layer reaches PHP with the meaning the user gave it, and a layer that a Windows editor saved with a byte order mark reads and edits like any other.

**Delivery:**

- `internal/phpini/render.go`: values follow Rendering php.ini, Values. A string goes bare only when it is an expression by the spec's grammar; every other string, and `extension_dir`, goes inside double quotes, with `$` and every `\` before `\`, `$` or the closing quote escaped. This replaces the rule of task 4, which quoted only a value with `;`.
- `internal/phpini/layer_file.go` and `internal/phpini/layer_edit.go`: The three layers, Encoding. A UTF-8 byte order mark at the start of a layer is read past, and a set or a remove keeps it at the start.

**Tests:** golden files where each side of the rule shows:

- bare: `128M`, `On`, `-1`, `hello world`, `E_ALL & ~(E_NOTICE | E_DEPRECATED)`;
- quoted: `phpstorm://open?file=%f&line=%l`, `C:\Program Files (x86)\php\error.log`, `it's`, `Hello!`, `(E_ALL`, `E_ALL &`, a value with a space at its start, `a;b` and the empty string;
- escaped: `\\server\share`, `C:\php\`, `C:\$x` and `${HOME}`, and an `extension_dir` on a UNC path.

A fixture `testdata/edit/bom.toml` that starts with a byte order mark reads like the same layer without one, and the line editor's golden test gets cases that set and remove a key in it and keep the mark.

**Do not:** change which values a layer rejects: a double quote and a line break stay rejected. Quote extension names or directives.

**Close:** touched checks on `./internal/phpini/...`, then the full checks once, with the task marked.

```check
file internal/phpini/testdata/edit/bom.toml
matches internal/phpini/testdata/edit/bom.toml /^\ufeff/
matches internal/phpini/testdata/TestLayerEdit_KeepsCommentsAndOrder /\ufeff/
matches internal/phpini/testdata /= "phpstorm:\/\/open\?file=%f&line=%l"$/
matches internal/phpini/testdata /= E_ALL & ~\(E_NOTICE \| E_DEPRECATED\)$/
matches internal/phpini/testdata /"\\\\\\server\\share/
```

### [x] Task 6: applying a change safely

**Goal:** one call changes a layer and regenerates every affected version, and a change that breaks PHP, or meets a hand edit, writes nothing.

**Delivery:** `internal/phpini/phpini.go` gains `Service` and `New`, with the `home.Home` it works in. `internal/phpini/apply.go`: `(*Service) Apply(ctx context.Context, change Change, opts ApplyOptions) (ApplyResult, error)` follows Writing safely, steps 1 to 7. A `Change` targets the global layer, or the layer of one installed version, and holds a batch of extension and setting edits; a version that is not installed is an error. The affected versions are every installed one for the global layer, or that one. `ApplyOptions.Force` skips step 3. The result names, for each affected version, whether its `php.ini` was written, and the notices of the merge. The errors carry what a command needs: the version and path of a hand-edited `php.ini`; the version and PHP's exact lines of a failed startup check (wrapping `phpexec`'s error); the versions that kept their old `php.ini` when a rename fails. The layer is written with `home.WriteFile`, and each temporary `php.ini` is a file in its version folder whose name starts with `.tmp-`, so `home.Clean` removes what an interrupted run left.

**Tests**, with fake versions 8.4 and 8.5: turning `gd` on in the global layer writes the layer and both `php.ini`; a setting `phpv_test.startup_error` breaks the check of 8.5, and neither the layer nor any `php.ini` changes, nor a temporary file is left; a hand-edited `php.ini` of 8.4 stops the change, and `Force` overrides it; a version layer change touches only that version; a `php.ini` held open without delete sharing makes its rename fail, on Windows, and the result names that version while the others are written; a second `Apply` waits for the lock of the first.

**Do not:** print, or map errors to messages (part 09); read `ini_get_all()` (part 09).

**Close:** touched checks on `./internal/phpini/...`, then the full checks once, with the task marked.

```check
file internal/phpini/apply.go
tested internal/phpini/apply.go
matches internal/phpini/apply.go /^func \(\w+ \*Service\) Apply\(ctx context\.Context, change Change, opts ApplyOptions\) \(ApplyResult, error\)/
matches internal/phpini /home\.WriteFile\(/
matches internal/phpini /"\.tmp-/
```

### [x] Task 7: generating a version's php.ini, and the first global layer

**Goal:** install and update can give a new build its `php.ini` from the layers, checked against its own DLLs, and a first install starts with the spec's global layer.

**Delivery:**

- `internal/phpini/generate.go`: `(*Service) Generate(ctx context.Context, minor, dir string) (GenerateResult, error)` writes `dir\php.ini` for the build in `dir`, a staging folder or an installed one, from the current layers. `extension_dir` is the final folder, `versions\<minor>\ext`, but the startup check runs on a copy whose `extension_dir` is `dir\ext`, so a staged build is checked against its own DLLs. That copy is a `.tmp-` file in `dir`, removed after the check, and `php.ini` is written with `home.WriteFile`. The caller holds the lock, as install and update hold it for their whole run. The result carries the notices of the merge.
- `internal/phpini/global_layer.go`: `(*Service) EnsureGlobalLayer() (bool, error)` writes the spec's First global layer to `config\global.toml` when the file is missing, and reports whether it did. When to call it is the caller's decision.

**Tests:** a staged build whose `ext` folder differs from the installed one: the check reads the staged DLLs and the file points at the final folder; a layer that turns on a DLL the build lacks; a startup failure leaves no `php.ini` and no temporary file; `EnsureGlobalLayer` writes the spec's set once, reads back through `ReadLayer`, and leaves an existing file untouched.

**Do not:** stage, download or unzip (part 08); decide whether an earlier PowerShell installation exists (part 11).

**Close:** touched checks on `./internal/phpini/...`, then the full checks once, with the task marked.

```check
file internal/phpini/generate.go
tested internal/phpini/generate.go
file internal/phpini/global_layer.go
tested internal/phpini/global_layer.go
matches internal/phpini/generate.go /^func \(\w+ \*Service\) Generate\(ctx context\.Context, minor, dir string\) \(GenerateResult, error\)/
```

### [x] Task 8: words PHP reads only alone, every hand edit named, and leftovers removed first

**Goal:** a value like `yes please` reaches PHP as text, a change blocked by hand edits names every `php.ini` the user must look at, and a change first removes what an interrupted run left, as every command that writes in `versions` does.

**Delivery:**

- `internal/phpini/render.go`: Rendering php.ini, Values, as amended: the words `true`, `false`, `on`, `off`, `yes`, `no`, `none` and `null`, in any case, go bare only as the whole value; in a longer phrase, beside an operator or in parentheses, the value goes inside double quotes.
- `internal/phpini/errors.go` and `internal/phpini/apply.go`: Writing safely, step 3, as amended. `*EditedError` holds `Files []EditedFile`, where `EditedFile` has the `Version` and the `Path` of each `php.ini` edited by hand, in version order; `Apply` checks every affected version before it stops.
- `internal/phpini/apply.go`: once `Apply` holds the lock, it calls `home.Clean` before any other step (Set-aside folders, last paragraph). An error of `Clean` stops `Apply`, and nothing changes.

**Tests:** golden values: `yes please`, `say yes`, `null value`, `E_ALL & yes`, `!On` and `(On)` go quoted; `On`, `NULL` and `none` alone stay bare. `Apply` with the `php.ini` of 8.4 and of 8.5 both edited by hand returns one `*EditedError` that names both, with their paths, and changes nothing; `Force` still writes both. A `.tmp-php.ini-` file left in a version folder and a `.old-8.4-` folder left in `versions` are gone after an `Apply`.

**Do not:** clean in `Generate`, whose caller holds the lock and cleans first (part 08).

**Close:** touched checks on `./internal/phpini/...`, then the full checks once, with the task marked.

```check
matches internal/phpini/testdata /= "yes please"$/
matches internal/phpini/testdata /= "\(On\)"$/
matches internal/phpini/errors.go /^type EditedFile struct/
matches internal/phpini/apply.go /\.Clean\(\)/
```

## Debts
