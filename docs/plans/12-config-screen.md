# 12. Configuration screen

**Goal.** `phpv config` shows the extensions and the settings of every layer side by side, changes cells with the keyboard, and applies every pending change in one step through `phpini`. `phpv` alone opens it in an interactive terminal.

**Pain today.** `phpv ext list` and `phpv ini list` show the matrices, but each change is one command, and a change that spans the global layer and a version's layer checks and regenerates the same versions twice.

**Limit.** Installing or switching versions from the screen stays out (spec D5). The screen reads `.php-version` in sub-project 3.

## Architecture

- `phpini`: one change edits several layers, so each affected version is checked once with all its layers edited.
- `phpini/screen`, a new subpackage: the Bubble Tea model of `phpv config`, split by concern as `go-architecture` says. Every I/O runs as a `tea.Cmd` that calls `phpini`. It imports `phpini` and base packages only (depguard `screen-imports`).
- `console`: the message and hint of an error as text, without printing it, so the footer says what the command line would.
- `app`: the `config` command, `phpv` alone opening it, and the `no_terminal` error. `cmd/phpv` reads whether stdout is a terminal.

## Technologies

Go 1.27.5, from `go.mod`. Modules that enter, each read from proxy.golang.org on 2026-12-10, at its latest version:

- `charm.land/bubbletea/v2` v2.3.0 (2026-12-09);
- `charm.land/bubbles/v2` v2.2.2 (2026-11-20);
- `charm.land/lipgloss/v2` v2.1.1 (2026-11-15), today an indirect module, which becomes direct;
- `github.com/charmbracelet/x/exp/teatest/v2` v2.0.0-20261206002344-4cc49e817cf1 (2026-12-06), for tests only.

Before adding a module, read its version from proxy.golang.org again; a newer one is the one that enters, and the report says so.

## Specification

Read before the first task:

- `AGENTS.md`, and the skills `go-architecture`, `go-code-style`, `go-testing`, `plan-execution` and `git-workflow`.
- `docs/specs/core-and-config.md`:
  - D5 and Terminal UI, every bullet;
  - Commands: Extensions, Settings, the bullets of the matrix, and Common rules, No arguments and Flags;
  - Writing safely; Messages and languages; Errors; Testing; Q6; the acceptance test of `phpv config`.
- The code the part builds on:
  - `internal/phpini`: `apply.go` (`Apply`, `Change`, the four edits, `ApplyOptions`, `ApplyResult`), `matrix.go` (`ExtensionMatrix`, `SettingMatrix`), `extensions.go`, `settings.go`, `commands_ext.go` and `commands_ini_list.go`, whose cell words and tones the screen shares;
  - `internal/console`: `console.go`, `report.go`, `user_error.go` and `grid.go`;
  - `internal/platform`: `EnableColor` and `IsTerminal`, with their tests;
  - `internal/app`: `app.go`, `root.go`, `flags.go`, and the tests `ext_test.go` and `e2e_real_test.go`;
  - `cmd/phpv/main.go`.

## Global constraints

- Work in the worktree and on the branch that the orchestrator names. One commit per task (`git-workflow` skill). After each task's commit, push the branch; the first push is `git push -u origin feat/config-screen`. Open no pull request.
- No skill, spec, `AGENTS.md` or README changes: they belong to the orchestrator.
- Every real end-to-end test of this part sits in `internal/app/e2e_real_config_test.go`, with the build constraint of `e2e_real_test.go`, and is named `TestRealPHP_<...>`, the pattern that `.github/workflows/e2e-real.yml` runs.
- Names you choose, like unexported helpers, message types, the split of a use case into functions, test helpers and golden file names, are yours, under the skills. The names, files, codes, keys and behaviors below are fixed.

## Libraries

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| The screen | Bubble Tea v2.3.0 | In | Spec D5 and `go-architecture`. |
| Text input, spinner, key bindings and help | Bubbles v2.2.2: `textinput`, `spinner`, `key`, `help` | In | The search, the edit of a setting, the loading and the `?` list. |
| The grid | Bubbles `table` | Out | It selects rows; the screen needs a cursor on one cell, a tone and a pending mark per cell, and version columns that scroll. Own grid, drawn with Lip Gloss. |
| Styles | Lip Gloss v2.1.1 | In | Only in `phpini/screen` (depguard `charm-only-in-screens`). |
| Screen tests | teatest v2 at `v2.0.0-20261206002344-4cc49e817cf1` | In, tests only | Q6. |

## Pieces

| File | Responsibility |
|---|---|
| `internal/phpini/apply.go` | `Service.ApplyChanges`: one change of several layers. `Apply` is `ApplyChanges` with one layer. |
| `internal/phpini/screen/model.go` | The state of the screen, `screen.New`, `Init`, and `screen.Run`, which runs the program. |
| `internal/phpini/screen/update.go` | `Update`: keys, window sizes, and the results of `phpini`. |
| `internal/phpini/screen/view.go` | `View`: header, tabs, grid, footer, and the `?` list. |
| `internal/phpini/screen/keys.go` | The key bindings, and the lines of the footer and of `?`. |
| `internal/phpini/screen/styles.go` | The Lip Gloss styles of each tone, and none without color. |
| `internal/phpini/screen/msgs.go` | The messages that the `tea.Cmd`s return. |
| `internal/phpini/screen/extensions.go` | The Extensions tab: its rows, its cells and their cycle. |
| `internal/phpini/screen/settings.go` | The Settings tab: its rows, the edit of a cell and the search of directives. |
| `internal/app/config.go` | `phpv config`, `phpv` alone, and `no_terminal`. |
| `internal/i18n/locales/en/screen.toml`, `internal/i18n/locales/es/screen.toml` | The texts of the screen. |

## Common contract

**The screen.** The spec's Terminal UI is the contract: its two drawings give the layout and its bullets the behavior. The cell words, `on`, `off`, `·` and `missing`, and the tones of each are those of `phpv ext list` and `phpv ini list`; the `effective` column of Settings is the value of `SettingMatrix` for the active version.

**Reading.** On opening and after each apply, one `tea.Cmd` reads `ExtensionMatrix("")` and `SettingMatrix` for every installed version with no filter, behind a spinner. The Settings tab lists the rows that a layer sets; the search adds the rest of that matrix.

**Pending changes.** A pending change is the state a cell will have, kept per layer and name. A cell cycled back to what its layer says is no longer pending. `ctrl+s` turns the pending changes into one `phpini.Change` per touched layer, with the same edits `ext enable`, `ext disable`, `ext reset`, `ini set` and `ini unset` make, and calls `ApplyChanges` once, with `Force` from `phpv config --force`.

**Footer.** Under the grid: the basic keys of the tab; or, after an action, its result or its error. It wraps to the width of the screen, and the grid gives it the rows it needs. An error reads as the message and the hint that the command line prints for it, in the user's language, from the error tables `app` hands down. Three errors take a hint of the screen instead, because the command line's tells the user to run a command again: `php_ini_edited` names `phpv ini import` and `phpv config --force`; `php_ini_not_renamed` says to close the programs that use that PHP and press `ctrl+s` again; `locked` says to wait and press `ctrl+s` again.

**Errors.** `no_terminal`, exit 1: `phpv config` without a terminal on stdin or on stdout, or with `--json`. Its row and its texts, `app.no_terminal` and `app.no_terminal_hint`, live in `app`; the hint names `phpv ext list` and `phpv ini list`. Every error of a change shows in the footer and ends nothing; an error while reading on opening ends the screen and prints through the console as any error does.

**Texts.** The texts of the screen live in `internal/i18n/locales/<language>/screen.toml`, in English and Spanish, with keys `screen.<name>`. A task lists the keys it adds, with what each tells the user. The help of `phpv config` is `app.config_short`, `app.config_long` and `app.flag_force` in `app.toml`.

## Tasks

### [x] Task 1: one change for several layers

**Goal.** `phpini` applies edits of several layers as one change, so the screen checks each affected version once and writes all or nothing.

**Delivery.**

- `internal/phpini/apply.go`: `Service.ApplyChanges(ctx context.Context, changes []Change, opts ApplyOptions) (ApplyResult, error)`, with every step of Writing safely, under one lock:
  - The changes of one layer apply in their order, as one edit of that layer.
  - The affected versions are the union of each change's: the global layer reaches every installed version, a version's layer reaches that version. Each affected version is rendered once, with every edited layer, and checked once.
  - A refusal of any version, or of any layer, writes nothing. The layers are written, then each `php.ini`, in one step each, as `Apply` does now.
  - `ApplyResult` lists each affected version once.
  - An empty list, or changes that leave every layer as it was, regenerate what an unchanged run of `phpv ext enable` regenerates (Writing safely, step 7): a stale or missing `php.ini` is regenerated, a matching one starts no PHP and is not written, and one edited by hand, or without a phpv hash, only with `Force`. The reach is every installed version for an empty list, and the reach of the changes otherwise.
- `Apply(ctx, change, opts)` becomes `ApplyChanges` with that one change, and every caller keeps its behavior, the refresh of an unchanged run included.

**Tests.**

- The global layer and one version's layer in one call: that version is checked once (the fake PHP counts its startup checks), and both layers and every affected `php.ini` change.
- Two changes of the same layer: one edit of the file, in order.
- A startup failure of one version, a missing DLL in one version's layer, and a `php.ini` edited by hand without `Force`: no layer and no `php.ini` changes. With `Force`, the hand edit is overwritten.
- An empty list, and changes that leave every layer as it was: a stale `php.ini` and a missing one are regenerated; matching ones start no PHP and nothing is written; one edited by hand stays without `Force` and is regenerated with it.
- Every existing test of `Apply` and of its callers passes unchanged.

**Do not.** Touch the screen (tasks 2 to 5).

**Close.** Touched checks of `phpini`; the full checks.

```check
matches internal/phpini/apply.go /func \(s \*Service\) ApplyChanges\(/
matches internal/phpini/apply_test.go /ApplyChanges/
```

### [x] Task 2: phpv config opens, reads and quits

**Goal.** `phpv config`, and `phpv` alone in an interactive terminal, open the screen on the Extensions tab, read every layer behind a spinner, switch tabs, list every key, and quit.

**Delivery.**

- `go.mod`: the four modules of Technologies, at the versions there.
- `internal/phpini/screen`: the files of Pieces for the frame of the screen: header, tabs, the empty grid of each tab while it loads, the footer, the `?` list, and quitting under the spec's keys. `screen.Run(ctx context.Context, opts Options) error`, where `screen.Options` carries the `phpini.Service`, the translator, the error tables, the input and output streams, whether color is on, and `Force`.
- `internal/console`: the message and the hint of an error as the console would print them, for the footer.
- `internal/platform`: `EnableColor` gets tests that run without an attached console: a console that takes virtual terminal processing, one that refuses it, and a stream that is not a console. A debt of part 09, which leaves the refusal path untested and its console test dependent on an attached console.
- `internal/app/config.go`: `phpv config`, which takes no argument, with `--force`. `phpv` alone opens the screen when stdin and stdout are terminals and `--json` is not given, and prints the help otherwise. `Deps.StdoutIsTerminal`, from `platform.IsTerminal(os.Stdout)` in `cmd/phpv/main.go`; a test sets it. The `no_terminal` row. The help of `phpv` lists `config`: its goldens change by that line alone.
- Keys in `screen.toml`:
  - `title`, the name of the screen; `active`, the active version; `active_none`, no version active;
  - `tab_extensions`, `tab_settings`, the names of the tabs; `search_hint`, the key that searches;
  - `column_extension`, `column_directive`, `column_global`, `column_effective` with the version, the column heads;
  - `loading`, beside the spinner;
  - `footer_extensions`, `footer_settings`, the basic keys of each tab;
  - `help_title`, and one key per line of the `?` list, `key_<name>`, one per key the spec's Keys bullet names;
  - `quit_pending`, the number of pending changes that a second `q` drops.
- Keys in `app.toml`: `config_short`, `config_long`, `flag_force`, `no_terminal`, `no_terminal_hint`.

**Tests.**

- teatest, against a `phpini.Service` over a temporary phpv folder with the fake PHP: opening shows the spinner, then the Extensions tab; `tab` shows Settings and back; `?` lists every key; `q` quits; `ctrl+c` quits; the final output at 80 columns, compared with golden files, in English and Spanish.
- A layer file that breaks the layer format: the screen ends, and the error prints as `phpv ext list` prints it, exit 1.
- `internal/app`: `phpv config` with stdin or stdout not a terminal, and with `--json`: `no_terminal`, exit 1, as text and as JSON; `phpv` alone without a terminal prints the help, as today.
- `internal/platform`: `EnableColor` on a console that takes virtual terminal processing, on one that refuses it, and on a stream that is not a console, each without an attached console, so they run in CI.

**Do not.** Change a cell (tasks 3 and 4). Apply (task 5).

**Close.** Touched checks of `phpini/screen`, `console`, `platform` and `app`; the full checks.

```check
matches internal/platform/color_windows_test.go /[Rr]efus/
matches go.mod /charm\.land\/bubbletea\/v2 v2\./
matches go.mod /charmbracelet\/x\/exp\/teatest\/v2/
file internal/phpini/screen/model.go
tested internal/phpini/screen/model.go
file internal/phpini/screen/view.go
file internal/phpini/screen/keys.go
file internal/app/config.go
tested internal/app/config.go
file internal/i18n/locales/en/screen.toml
file internal/i18n/locales/es/screen.toml
matches internal/app/app.go /StdoutIsTerminal/
matches internal/i18n/locales/en/app.toml /^no_terminal = /
```

### [x] Task 3: the Extensions tab

**Goal.** The Extensions tab shows every extension against the global layer and each version, and its cells cycle under the spec's rules, pending until applied.

**Delivery.**

- `internal/phpini/screen/extensions.go`: the rows of `ExtensionMatrix`, in its order; one column for the global layer and one per installed version.
  - `space` cycles a cell: on, off, inherit, on. A version cell whose build lacks the DLL cycles off, inherit, off.
  - A cell whose state differs from its layer shows `*` after its word. `esc` drops every pending change of both tabs.
  - `←` and `→` move the cursor between columns, and the version columns scroll when it leaves the ones on screen; the extension column stays. `↑`, `↓`, `pgup`, `pgdown`, `home` and `end` move between rows, which scroll when they do not fit.
  - `/` opens the search in the header: the rows whose name holds the text, without case, as the user types; `enter` keeps the filter, `esc` clears it.
- `internal/phpini/screen/styles.go`: the tones of the spec's Colors bullet; no color when `Options` says so, with every word and mark kept.
- Keys in `screen.toml`: `pending`, the number of pending changes, for the footer.

**Tests.**

- teatest and the model's `Update` and `View`: each cycle, the global and a version column; a version without the DLL; a cell cycled back, no longer pending; `esc`; the search, kept and cleared; the cursor across a scroll, with five versions at 80 columns and with one version at 60 columns; the output with and without color, compared with golden files.

**Do not.** Settings (task 4). Apply (task 5).

**Close.** Touched checks of `phpini/screen`; the full checks.

```check
file internal/phpini/screen/extensions.go
tested internal/phpini/screen/extensions.go
file internal/phpini/screen/styles.go
matches internal/i18n/locales/en/screen.toml /^pending = /
```

### [x] Task 4: the Settings tab

**Goal.** The Settings tab shows the directives that a layer sets against every layer and the active version's value, edits a cell in place, makes one inherit, and finds any directive PHP knows.

**Delivery.**

- `internal/phpini/screen/settings.go`: the rows of `SettingMatrix` that a layer sets, sorted by directive; one column for the global layer, one per installed version, and `effective <active version>`, empty when no version is active.
  - `enter` opens a text input over the cell, with its value; `enter` keeps the value as pending, `esc` drops the edit. The value is refused, with the reason in the footer, when it holds a line break or a double quote, or when the directive is `extension_dir`; one that no installed PHP knows is kept, with a notice in the footer.
  - `delete` makes the cell inherit, pending.
  - `/` filters as on Extensions, and adds the directives of `SettingMatrix` whose name holds the text.
  - Movement and scrolling as on Extensions; the directive column and the `effective` column stay.
- Keys in `screen.toml`: `edit_line_break`, `edit_double_quote`, `edit_extension_dir`, why a value was refused; `notice_directive_unknown`, the directive that no installed PHP knows.

**Tests.**

- teatest and the model's `Update` and `View`: an edit kept, an edit dropped; each refusal; an unknown directive; `delete`; a cell edited back to its layer's value, no longer pending; the search adding a directive no layer sets; no active version; the output compared with golden files, in English and Spanish.

**Do not.** Apply (task 5).

**Close.** Touched checks of `phpini/screen`; the full checks.

```check
file internal/phpini/screen/settings.go
tested internal/phpini/screen/settings.go
matches internal/i18n/locales/en/screen.toml /^edit_double_quote = /
```

### [x] Task 5: apply with ctrl+s

**Goal.** `ctrl+s` applies every pending change of both tabs in one step, and the screen tells what came of it.

**Delivery.**

- `internal/phpini/screen`: `ctrl+s` runs one `tea.Cmd` that calls `ApplyChanges` with the pending changes, under the Common contract, behind the spinner; keys other than `ctrl+c` wait until it ends.
  - Success: the pending changes clear, the screen reads again, and the footer names the regenerated versions, or says that no `php.ini` needed it.
  - Failure: nothing written, the pending changes stay, and the footer shows the error: the exact `PHP Startup` line and its version, or the message and hint of the error, under the Common contract.
  - A failed rename: the layers were written, so the pending changes clear and the screen reads again; the footer names the versions that kept their old `php.ini`.
  - With nothing pending, `ctrl+s` is the same apply with no change: it regenerates what an unchanged run regenerates, which finishes what a failed rename left.
- Keys in `screen.toml`: `applied`, the versions whose `php.ini` was regenerated; `nothing_changed`, no `php.ini` needed regenerating; `applying`, beside the spinner; `hint_edited`, `hint_not_renamed` and `hint_locked`, the three hints of the screen.
- `internal/app/e2e_real_config_test.go`: the acceptance test "`phpv config` toggles cells, applies with `ctrl+s`, and writes nothing when a check fails", through teatest, over a phpv folder with real PHP: turning `gd` on in the global column and applying makes `php -m` list it; a setting that breaks PHP's startup shows the `PHP Startup` line, and leaves every layer and `php.ini` byte for byte.

**Tests.**

- teatest against the fake PHP: a change in the global layer and one in a version's layer, applied together, with each affected version checked once; a startup failure, which keeps the pending changes; a hand-edited `php.ini`, without and with `--force`, with the screen's hint; the lock held by another phpv, with the screen's hint; a failed rename, on Windows with the `php.ini` held open, then `ctrl+s` with nothing pending once it is released, which finishes it; `ctrl+s` with nothing pending over matching `php.ini` files, which starts no PHP and says so; the footer of a long `PHP Startup` line at 80 columns.
- Real end-to-end: the test above.

**Do not.** Add a key the spec does not name.

**Close.** Touched checks of `phpini/screen` and `app`; the real end-to-end test of this task, alone, with `go test -tags e2e ./internal/app -run <its name>`; the full checks.

```check
matches internal/phpini/screen /ApplyChanges/
matches internal/i18n/locales/en/screen.toml /^applied = /
matches internal/i18n/locales/en/screen.toml /^hint_not_renamed = /
file internal/app/e2e_real_config_test.go
```

## Debts

- Task 1: `internal/phpini/apply_test.go` sits at 389 of the 400 code lines a test file may hold, so the tests of `ApplyChanges` live in `internal/phpini/apply_changes_test.go`, beside `apply_changes.go`; the plan's check line for `apply_test.go` matches a mention of `ApplyChanges` in the doc comment of its `applyOK` helper.
- Task 1: the fake PHP did not count its runs, which the plan's tests need. `fakephp/runlog.go` makes it append one line of arguments to `phpv-fakephp-runs.log` beside `php.exe`, only when a test created that file, and `phpexectest.WatchRuns` creates it and reads it back. The `snapshot` helper of `phpini_test.go` skips that file. A source change gives the fake a new hash folder in `%TEMP%`, so no existing build is replaced.
- Task 1: `ApplyChanges` joins the layers it edits and writes them one after the other. If a later layer cannot be written, the earlier ones stay written and no `php.ini` changes; the same call again finishes the job. No rollback, because a failure there needs a disk that fails between two writes, which no test can cause on Windows.
- Task 1: `home.Clean()` now runs after the layers are edited in memory, in the write phase, not before them. A change that fails to parse no longer clears set-aside folders first.
- Task 2: the golden files of the screen hold the plain text of the final model's `View`, at a fixed size and with color off, not the escape-coded bytes of the program's output: teatest's `RequireEqualOutput` shells out to the system `diff`, and its bytes depend on how the renderer diffs frames. The `-update` flag is the one teatest declares, so the screen's tests do not declare their own.
- Task 2: the spinner is checked on the model's `View` before the read ends, not on the program's output, because a fast fake PHP can finish the read before the renderer flushes its first frame, and a wait on that frame would be flaky. The teatest tests wait for the head of the first column, which only the loaded frame has.
- Task 2: `Options.Errors` is carried, as the plan says, but nothing reads it until the footer shows the error of a change (task 5); the error of a failed read on opening leaves through `Run` and prints from `app`. `model.pending` and `cellKey` are the smallest state that makes `q` ask first and `esc` drop; tasks 3 and 4 shape what a pending change holds.
- Task 2: `phpv` alone and `phpv config` read `--json` from the arguments with `readGlobalFlags`, the same read that builds the console, so the screen and the console agree on it; `phpv --json` on two terminals prints the help.
- Task 2: `app.config_long` and the Spanish texts of `screen.toml` are mine; the plan names the keys only.
- Task 3: the grid, the cursor and the filter sit in three files that the plan's Pieces table does not name, `grid.go` (columns, widths, head and rows), `cursor.go` (the position of each tab, the keys that move it, the scroll) and `search.go` (the filter), so that `extensions.go` holds only the rules of Extensions and the Settings tab of task 4 reuses the other three. The tests of the cursor sit in `cursor_test.go`, those of the grid and the layout in `grid_test.go`, and those of the filter in `search_test.go`.
- Task 3: `textinput` pulls in `github.com/atotto/clipboard` v0.1.4, its latest version, as an indirect module.
- Task 3: the cursor is the cell between brackets, `[on]`, with or without color. Columns that are out of sight show `<` and `>` in the head only, as the `‹` and `›` signs next to the first and the last version in view. The widths hold the widest word of each column over every row, filtered or not, plus a slot for the mark, so a filter or a change moves no column.
- Task 3: the search keeps its text and caret in a `textinput`, and the header draws `/ text_` itself, with the `_` at the caret, because the input's own `View` carries escape codes and a blinking cursor. While the user types, `enter` keeps the filter, `esc` drops it, `up`, `down`, `pgup` and `pgdown` still move between rows, `tab` does nothing, `q` is a letter, and `ctrl+c` quits. A kept filter is closed by `esc` before `esc` drops the pending changes, which reads the spec's "closes an open search" before "otherwise drops". A search belongs to its tab.
- Task 3: while the list of keys is open only `?` and `esc` work, so no key changes a cell that the list hides. The spec does not say.
- Task 3: the pending count is a second footer line, `pending changes: N   ctrl+s: apply   esc: drop`, that shows below the keys of the tab; `ctrl+s` is bound in task 5, and the `?` list already names it since task 2. The question of a `q` with changes pending replaces that line.
- Task 3: a version cell whose build has no DLL cycles off, inherit, off, so a layer that says on for a DLL that went away goes off with the first `space` and cannot go back to on; the global cell cycles all three states.
- Task 3: the color golden spells each escape character as `<ESC>` so a diff of it can be read. `settingsData` in `grid.go` holds only the head of Settings until task 4 moves it into `settings.go`. `TestLayout_KeepsTheTailColumnAtTheRight` and `TestStyleOf_NoToneAddsNothing` came after the code, to cover the tail column that task 4 fills and a branch that `paint` never reaches.
- Task 4: `phpini.SettingRow` gained `Known`, true when the PHP of at least one installed version knows the directive, and `json:"-"` keeps it out of `phpv ini list`. The plan does not list it: without it the matrix only says what the active PHP reads, and the notice of a directive that no installed PHP knows has nothing to rest on. It touches `internal/phpini/matrix.go` and `matrix_settings_test.go`, which part 09 owns, so it may conflict when the branch moves onto `main`.
- Task 4: the rows of Settings are those a layer sets or a pending change touches, plus, while the filter has a text, every directive of the matrix whose name holds it; the filter then lets through only the rows whose name holds the text. A row that was added by a search and got a change stays when the search is cleared. The widths hold the widest word over those rows, as on Extensions.
- Task 4: a cell shows a value as it is, `""` for the empty one, and the first 13 characters and an ellipsis of one longer than 14; the editor shows the whole text, so the column widens while the user types. The cell that inherits shows `·`, and the `effective` cell shows `·` when PHP has no value. An edit opens with the value that the cell shows, which is empty for a cell that inherits, and a text that equals what the layer says is no change.
- Task 4: while an edit is open every key but `enter`, `esc` and `ctrl+c` goes to the text input, so `q`, `/`, `?` and `tab` are text. A refused value keeps the edit open and gives the reason in red under the keys, until the next key. A line break cannot be typed, as the input turns it into a space, so the refusal of a line break works on a paste, and `refusal` checks it at `enter` too, in the order that `phpini` checks: `extension_dir`, line break, double quote.
- Task 4: the directive `extension_dir` is a constant of the screen, `extensionDirective` in `edit.go`, because the one of `phpini` is not exported. Its row is shown when a layer sets it or the search finds it, and refuses every value at `enter`, which is what `phpv ini set` does.
- Task 4: the notice of an unknown directive says "No installed PHP knows", as the plan does, while `phpv ini set` says "No PHP that this change reaches knows": a value for a version layer of a directive that another installed version knows has no notice here. With no version installed nothing is unknown.
- Task 4: `footer_edit` and `footer_search` are mine: the line of keys under the grid changes while an edit or a search is open, so the user sees which keys still work. `status` is the line under the keys that says why a key was refused or what came of it, and it clears at the next key; task 5 uses it for the result of an apply.
- Task 4: `delete` on a cell that already inherits changes nothing, and on one that a pending change gave a value, it makes the cell inherit again, so it is no change when the layer inherits too. `enter` and `delete` do nothing on Extensions, nor while the list of keys is open.
- Task 4: in the full run that closed this task, `TestIniEdit_EachErrorHasItsExitCodeAndText/version_not_installed` (`internal/app/ini_edit_test.go:344`) failed once, after a 10 second wait for the lock of its phpv folder, while the other packages ran; alone and with its whole package it passed. It belonged to part 09: its parallel subtests shared one machine, one `PHPV_HOME` and so one lock, and a subtest waited for another's. Each subtest now has a machine of its own, and the check that the editor never ran sits after the group of subtests, since it ran before any of them did.
- Task 5: while an apply runs every key but `ctrl+c` is dropped, not queued, and so is a paste. The spinner and its text stay under the grid until the layers are read again, not only until `ApplyChanges` returns, so the keys come back with the new grid.
- Task 5: the pending changes clear when the read after the apply ends, not when the apply returns. A read that fails after a good apply therefore clears them and shows the error of the read, with the screen as it was.
- Task 5: `ctrl+s` does nothing while an edit or a search is open, since those keys go to the text, and while the list of keys is open, which only `?` and `esc` close. The spec does not say.
- Task 5: the footer of a failure reads `message. hint.` in red, the message as `console.Describe` words it for the command line, and the hint always the one of the screen, never the one of the command line, which tells the user to run a command again, or names another command, when the screen has none: a user who follows it quits and loses every pending change. Each error that `ApplyChanges` can return to a screen has its own hint in `hints.go`, and each says what to do in the screen and to press `ctrl+s` again: `hint_check`, `hint_layer_invalid`, `hint_missing_dll` (space on the cell until it shows `missing` with a `*`, which is how a cell without its DLL shows that it inherits), `hint_not_installed` (`esc`, then `ctrl+s` reads the versions again), `hint_php_failed`, `hint_locked`, `hint_not_renamed`. Only `hint_edited` names commands, `phpv ini import` and `phpv config --force`, because the screen can neither keep the edits of a php.ini nor overwrite them. Any other error, the one that phpv did not expect included, shows its message, `hint_retry` and its error chain, as `--verbose` prints it. `phpini.ErrorTable()` does not map `*home.LockedError`, which only `versions.ErrorTable` does, so the lock reads as the unexpected error when `app` does not pass its whole table, as it does.
- Task 5: a change reaches `ApplyChanges` as one `phpini.Change` per touched layer, the global layer first and then each version in the order of the columns; the edits of a layer are ordered by tab and name. A cell that a pending change turns back to inherit is a `RemoveExtension` or a `RemoveSetting`.
- Task 5: the success line is `Applied. php.ini regenerated: 8.4, 8.5`; when pending changes were applied and no php.ini was regenerated, as no PHP is installed, it is `Applied to the layers. No php.ini was regenerated`; and when nothing was pending it is `Nothing regenerated: no php.ini is missing or behind the layers. A php.ini edited by hand stays as it is`, which claims only what the apply checked, as it leaves a hand-edited php.ini alone without `--force`; the extensions that a build skips for lack of a DLL are not named there, as the screen shows them in their cell. The failed rename keeps the pending changes only until the read, because the layers already hold them.
- Task 5: a footer taller than the terminal keeps its last lines, the status of the apply, and the body gives up rows first.
- Task 5: the real end-to-end tests install the same three builds as the others, so the shared folder of cached zips is not trimmed, and they run through `screen.New` at 200 by 30 so that a long line of PHP wraps little. The one of the failed check reads the `PHP Startup` line from the output of the program and not from its last frame, because the key that quits clears the line. `internal/app/app_test.go` declares `-update` only when teatest has not, as the import of teatest in the end-to-end file declares it first.
- Task 5: the test of the failed rename holds `php.ini` open with `FILE_SHARE_READ|FILE_SHARE_WRITE` and no delete sharing, and takes about 2 seconds, the time that `ApplyChanges` retries a rename. The screen was never driven on a real console by hand: its tests are teatest and in-process, and the real end-to-end tests run it through teatest as well.
- Task 5: the tests of `internal/app` drive `phpv config` through `app.Run` over two pipes. A session in `config_keys_test.go` types the keys, and the size of the terminal as the report that a terminal sends, `CSI 8 ; rows ; cols t`, first and again in every wait: a program whose output is no terminal starts at 0 by 0 and sends that size to itself, and when that message comes after the report the screen stays blank until the next one. Color is forced on the process with `TTY_FORCE`, `TERM` and `COLORTERM`, so the test of the color cannot run in parallel. `app.Deps` gained `LockWait`, which only a test sets, so a lock held by another phpv costs milliseconds and not the 10 seconds of the `home` package; `cmd/phpv` leaves it zero, and the `phpini` service of `ext`, `ini` and `config` reads it.
