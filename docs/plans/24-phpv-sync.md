# 24. `phpv sync`

**Goal:** one command leaves the project of the current folder ready to run. Today `phpv ext sync` hides under `ext`, turns on every extension without asking, and says nothing about PHP: a project that asks for PHP 8.3 runs with 8.5, or fails, and the user finds out from Composer. When this part is done, `phpv sync` shows what the project asks for, lets the user choose the PHP and the extensions in a box, installs or changes what is missing, and says what the project still lacks.

**What stays out:** installing extensions from PECL, which is sub-project 2. The full screen, which is part 25. A PHP per project: phpv has one active PHP, and `phpv sync` changes it for every terminal, after it says so.

## Architecture

- **`composer` reads the project,** files and constraints, and knows nothing of what is installed. It is the only package that knows how Composer writes a requirement.
- **`project` compares** what the project asks for with what the machine has, and decides every state: which PHP meets it, which extension is pending. Its use cases never print and never ask. Its `commands.go` prints, asks, and calls them again with the answer.
- **`picker` draws the box** and returns what the user chose. It knows nothing of PHP. It uses Bubble Tea without its full screen, so the box stays in the flow of the terminal.
- **`versions` and `phpini` do the work.** `project` installs, updates and activates through `versions`, and turns extensions on through `phpini`, with the same checks, lock and steps as their own commands.

## Technologies

- Go 1.27.5, with `charm.land/bubbletea/v2` v2.3.0, as `go.mod` pins it, and `teatest/v2` in the tests, as `phpini/screen` uses it.
- No new module.

## Specification

The executor reads these before the first task:

- **The approved screens,** [`docs/specs/screens`](../specs/screens): `sync*.txt` and `error-sync.txt`. They are the contract of this part, line by line and tone by tone, as the skill `terminal-design` says. Each one belongs to the task that names it.
- [terminal.md](../specs/terminal.md): "The look", "Questions", "phpv sync", "Testing" and "Acceptance tests". It is the contract of everything this part prints and asks.
- [core-and-config.md](../specs/core-and-config.md): D16, D17, "phpv sync", "`phpv install`", "`phpv update`", "`phpv use`" and "Errors".
- The skills `plan-execution`, `terminal-design`, `go-architecture`, `go-code-style`, `go-testing` and `git-workflow`.

## Global constraints

- One commit per task, on one branch, in the order of the tasks. Each commit builds and passes its tests.
- Every text is in English and in Spanish, in the translation files. The Spanish text is the one of the approved screens, letter by letter, and the English one is the one of the samples of the spec, or its translation. The texts of `project` are in `project.toml`, and those of `picker` in `picker.toml`.
- **The screens are exact** in their layout, their words, their order and their tones. Versions, counts and names in them are the data of the test that reproduces them.
- **The box of task 3 was built before its screens were in the repository.** Where the two differ, in a tone, a column or the last drawing, the box is what changes.
- `TestApprovedScreens` of `internal/conventions` names the screens that no test compares yet, so it is red until the last task.
- **A project is not trusted.** Every name and every constraint that comes from its files reaches the terminal only in the characters that the spec allows.
- The executor changes neither the READMEs, nor a spec, nor a skill.
- **Golden files** follow the skill `go-testing`: one for each look, and one scene per command in Spanish and with color. Every other case of a "Tests" list is a row of a table.

## Libraries before code

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| Constraints of Composer | `github.com/Masterminds/semver/v3` | Not added | It reads another language: in it `~8.1` is `>=8.1 <8.2`, and in Composer `>=8.1 <9.0`; it has no `@dev`. An answer that differs from Composer's is worse than none. |
| The same | By hand, in `composer` | Chosen | Ten forms, all in the table "Constraints" of terminal.md, and a real Composer to compare with: `require 'phar://<composer.phar>/vendor/autoload.php'` gives `Composer\Semver\Semver::satisfies`. Checked on 2026-12-15 with Composer 2.11.4 and PHP 8.5.13. |
| The box | `charm.land/bubbletea/v2` v2.3.0, already in `go.mod` | Used | It reads keys in every Windows terminal and redraws in place; `phpini/screen` already relies on it. |
| The same | `github.com/charmbracelet/huh`, or the list of `charm.land/bubbles/v2` | Not used | Neither draws the frame of the spec, a row that cannot change, or a third answer like `v`. |
| Colors of the box | `charm.land/lipgloss/v2` | Not used | The tones live in `console`. |

No task adds a Go module.

## Pieces

| Piece | Package and file | What it does |
|---|---|---|
| What a project asks for | `internal/composer/project.go` | Reads the name, the PHP, the PHP of each package and the extensions with who asks for each. |
| Constraints | `internal/composer/constraint.go` | Reads a constraint and says whether a version meets it. |
| The box | `internal/picker/picker.go`, `model.go`, `view.go` | Lets the user choose one row or several. |
| The comparison | `internal/project/project.go`, `extensions.go` | What the project asks for against the active PHP and the layers. |
| The choice of PHP | `internal/project/php.go` | The versions that meet the project, their states, the reason and the first one to offer. |
| The command | `internal/project/commands.go`, and one `commands_<topic>.go` per part that outgrows it | `phpv sync`. |

## Tasks

### [x] Task 1: `composer` says everything a project asks for

**Goal:** phpv knows which PHP a project and its packages ask for, and who asks for each extension.

**Delivery:**

- **`composer.ReadProject(dir)`** returns a `Project`: its name, the constraints of PHP of the project itself, those of its packages with the name of each, the version of `config.platform.php`, and the extensions, sorted, each with who asks for it. The rules are "What the project asks for" and the line about `php-64bit` of "Constraints", in terminal.md. Constraints stay as text here.
- **Its errors** are those of `ProjectExtensions` today: no file of the two, or one that is not JSON.
- **`ProjectExtensions` goes away.** `phpv ext sync` and `phpv doctor` take the names from the `Project`, and neither prints anything new.
- The name of the project and those of the packages follow the pattern of the [schema of Composer](https://getcomposer.org/doc/04-schema.md#name): `^[a-z0-9]([_.-]?[a-z0-9]+)*/[a-z0-9](([_.]|-{1,2})?[a-z0-9]+)*$`. The folder gives the name otherwise.

**Tests:**

- `composer.json` alone, `composer.lock` alone, both, and neither;
- an extension that `composer.json`, two packages and `platform` ask for; one that only `platform-dev` names; one that only a package called `Acme/UPPER` names, whose PHP is skipped too;
- `require.php` as a number, as a list, empty, with a line break, with an escape sequence, and with `ñ`;
- `php` and `php-64bit` together, in the project and in a package; `php-zts` alone;
- `config.platform.php` as `8.3.10`, `8.3`, `8`, `false`, `8.3.10-dev` and `../8.3`;
- a name of 10,000 characters, and a lock of 2,000 packages;
- every case that the tests of `ProjectExtensions` hold today.

**Do not:** decide whether a version meets a constraint. Print who asks for an extension.

**Close:** the touched checks of `./internal/composer/...`, `./internal/phpini/...`, `./internal/doctor/...` and `./internal/app/...`, and the full checks.

**Check:**

```check
matches internal/composer/project.go /^func ReadProject\(dir string\) \(Project, error\)/
no-match internal/composer/project.go /^func ProjectExtensions/
matches internal/doctor/project.go /composer\.ReadProject\(/
```

### [x] Task 2: constraints mean what Composer says

**Goal:** phpv answers whether PHP 8.5.13 meets `^8.1 || ^9.0` as Composer does.

**Delivery:**

- **`constraint.go`** reads a constraint into a value that says whether a `phpbuild.Version` meets it, and reports a constraint that phpv cannot read. The forms are the table "Constraints" of terminal.md and the lines below it.
- **The one rule above the others:** for any text, phpv either answers as Composer does or says that it cannot read it. Every form of the table gets an answer. A version of four numbers, a branch like `dev-main` or `8.x-dev`, and an alias with `as` may be unknown.
- A number that does not fit in an `int` makes the constraint unknown.

**Tests:**

- every row of the table, with the versions right at each limit and beside it;
- the precedence of a space over `||`; commas with and without spaces; `>= 8.1`, which is read, and `^ 8.1`, which is not;
- `''`, `' '`, `^8.1 ||`, `|| ^8.1`, `>=8.1,`, `>=8.1.*`, `!=8.1.*`, `^8.1.*`, `8.1-8.3`, `8.1 -8.3`, `>=8.1&&<8.3`, `foo` and `^8.1 || foo` are unknown, as Composer refuses them;
- a fuzz test: any text ends, and an answer never changes when spaces go around the whole constraint;
- **a real end-to-end test** that asks the real `composer.phar`, with the real PHP, about a list of at least 200 constraints built from the forms of the table, their limits and their mistakes, against at least 15 versions: where phpv answers, Composer gives the same answer, and phpv answers every form of the table. It runs with the other `TestRealPHP_` tests and installs what it needs in its own phpv folder, as they do.

**Do not:** use the constraint anywhere yet.

**Close:** the touched checks of `./internal/composer/...`, the new real end-to-end test, run on purpose, and the full checks.

**Check:**

```check
file internal/composer/constraint.go
tested internal/composer/constraint.go
matches internal/composer/constraint_test.go /^func Fuzz/
matches internal/app /TestRealPHP_.*Constraint/
```

### [x] Task 3: a box to choose in

**Goal:** any command can let the user choose one row or several, with the arrows, without leaving the flow of the terminal.

**Delivery:**

- **`picker`** has two operations: choose one, and choose several. Both take the question, the rows, the text of the bottom line and the key hints, and draw the box of "A box" in terminal.md on the writer that the caller gives, reading keys from the reader that it gives. The names are the executor's choice.
- **A row** has its cells, each with its tone, the faint line that shows below the box while the cursor is on it, and its mark: free, already there (`●`), or a warning (`!`). Choosing one, the marks are `○` and `●`, and the cursor can stop on any row. Choosing several, only a free row can be marked, and it starts marked or not, as the caller says. The box can have a header row.
- **Texts that follow the state,** like `2 marked` and `enter turn on 2`, come from the caller, as functions of how many rows are marked or of the row of the cursor.
- **One more key.** The caller can name one, like `v`, and gets it back as an answer, with the marks of that moment, so the box can open again as it was.
- **The answers** are: chosen, with the rows; left with `esc`; the other key; and interrupted with `ctrl+c`, which is an error of its own. The end of the context ends the box as an interruption.
- **After the answer** the box is drawn one last time, faint, with only the chosen rows, or removed, as "A box" says. The cursor of the terminal ends on the line after it, visible.
- **Width and height.** 79 columns, or the width of the terminal when it is narrower: the cells shrink from the widest, with `…`, and the frame stays whole. It shows 12 rows at most, and fewer in a terminal where 12 do not fit, one at least; the row of the cursor is always in sight.
- The colors are the tones of `console`. Without color, the same characters and no escape sequence of color.

**Tests:**

- golden files of both boxes: 1 row, 4, 12 and 30; the cursor on the first, the last, and one that scrolls; 79, 60 and 30 columns; with color and without it; with a header and without it;
- the two samples of terminal.md, character by character;
- space on a row that is already there, and on one with a warning; `a` with every row marked, with some and with none; enter with none marked;
- `↑` on the first row and `↓` on the last one; the numbers and the letters that mean nothing;
- a cell with `ñ`, one with `…` already, and one longer than the box;
- a terminal resized while the box is open, to fewer columns and to fewer rows;
- `ctrl+c`, the end of the context, and the end of the input;
- the last drawing after choosing, after `esc` and after the other key, read from the bytes that a real program writes, with `teatest`.

**Do not:** open a box from any command. Read the terminal from the process: the caller gives the reader and the writer.

**Close:** the touched checks of `./internal/picker/...` and `./internal/i18n/...`, and the full checks.

**Check:**

```check
file internal/picker/picker.go
file internal/picker/model.go
tested internal/picker/model.go
file internal/picker/view.go
tested internal/picker/view.go
no-match internal/picker /lipgloss|bubbles\/v2/
```

### [ ] Task 4: `phpv sync` takes the place of `phpv ext sync`

**Goal:** the user runs `phpv sync` and reads what the project asks for, what phpv turned on and what is still missing.

**Delivery:**

- **The command,** in `internal/project`, with the flags of "phpv sync" in terminal.md. It asks nothing yet: it turns on every pending extension, and it never changes the active PHP. `app` adds it to phpv, with its group of "Help" in terminal.md, first in `help.go` of `app`, and adds the same command, hidden, under `ext`.
- **The header,** as "The header" says. Whether PHP meets the project takes in the constraints of the packages.
- **The warning about PHP** of "Choosing PHP", when the active PHP does not meet the project, with the reason that applies.
- **The states** of the extensions, as the table of "Choosing extensions" has them, computed for the active PHP, or for the `--php` version.
- **What it turns on** goes through `phpini.SyncExtensions`, which keeps its rules: the names that the project asks for, for now all of them.
- **What it prints after,** as "Applying" says, `--dry-run` included, and the line that names the command that changes PHP, when there is nothing to turn on.
- **The document** of `--json`, as "`--json`" says: `project`, `php` and `extensions` first, and then the fields of today, with the same values.
- **`phpini` stops importing `composer`.** The rule that turns a module of `php -m` into the name of its DLL, `ExtensionName`, moves to `phpexec`, which lists the modules, and `composer`, `phpini`, `doctor` and `project` use it from there. The rule `phpini-imports` of `.golangci.yml` denies `composer` from then on. The code and the texts of `phpv ext sync` leave `phpini`.
- **CI** runs the fuzz test of the constraints, in the job `fuzz` of `ci.yml`, which is in `main` by then.

**Screens:** `error-sync`, `sync-ready`, `sync-does-not-load` and `sync-plain`, each with its `consoletest.Screen` test, written before the code.

**Tests:**

- golden files of: everything active; two pending and one in PECL, in Spanish and with color too; a name that does not load; a project with no extension; `--dry-run`. In a table: nothing to turn on and one in PECL, and `--php 8.4`;
- a PHP that the project refuses, and one that only a package refuses: the warning names each;
- a constraint that phpv cannot read, a project that says nothing about PHP, and a `php.exe` whose patch cannot be read;
- an extension off in the layer of the active version and on in the global one;
- two installed versions, where one lacks the DLL that the other has;
- no version installed, and versions installed with none active: codes `no_versions` and `no_active_version`, and nothing written;
- a project with an escape sequence in its name, in the name of a package and in its constraint: none reaches the output;
- `phpv ext sync` prints the same bytes as `phpv sync`, and no help lists it;
- every test of `phpv ext sync` that exists, moved, with its document checked field by field.

**Do not:** open a box. Read the release index: nothing here needs the network.

**Close:** the touched checks of `./internal/project/...`, `./internal/phpini/...`, `./internal/composer/...`, `./internal/doctor/...`, `./internal/phpexec/...`, `./internal/i18n/...` and `./internal/app/...`.

**Check:**

```check
file internal/project/project.go
tested internal/project/project.go
file internal/project/extensions.go
tested internal/project/extensions.go
file internal/project/commands.go
file internal/i18n/locales/en/project.toml
file internal/i18n/locales/es/project.toml
no-match internal/phpini /phpv\/internal\/composer"/
absent internal/i18n/locales/en/phpini.toml "ext_sync_short"
matches internal/phpexec /^func ExtensionName\(/
matches .github/workflows/ci.yml /composer:Fuzz.*Constraint/
matches internal/project /[sS]creen\(\w+, "sync-ready"/
```

### [ ] Task 5: the user chooses the extensions

**Goal:** the user sees every extension that the project asks for, who asks for it, and turns on only the ones they want.

**Delivery:**

- **The box** of "Choosing extensions" in terminal.md, when there is someone to ask, as "Questions" says, and some row is pending. Its rows, their order, their marks, its columns and its lines below are the ones of that section.
- **The answer** goes to `phpini.SyncExtensions` as the names that the project asks for without the ones left unmarked, so what `phpini` reports about PECL and about what PHP includes stays whole.
- **`esc`** and no row marked end as that section says. `ctrl+c` ends with exit code 1, prints nothing more and writes nothing.
- **The last block** counts the unmarked ones among what the project lacks.
- The key `v` is not there yet.

**Screens:** `sync`, `sync-unmarked`, `sync-applied` and `sync-left`, each with its `consoletest.Screen` test, written before the code: the box is open in the first two, and answered in the others. `sync` and `sync-unmarked` name the key `v`, so their tests are green when task 6 ends.

**Tests:**

- every state of the table at once, in order; one pending and none pending; 30 pending;
- gd marked and intl not: the layer has gd, the last block names intl, and the document is not printed;
- unmarking all and enter, `esc`, and `ctrl+c`: no file changes, and the exit code of each;
- an extension that a package of 60 characters asks for, and one that 12 ask for;
- `--php 8.4`: the column is named 8.4 and says what its layer gives;
- `--yes`, `--json`, stdin that is no terminal, and stderr that is no terminal: no box, and every pending one on;
- the whole run in a terminal, from the header to the last block, with `teatest`, as the tests of `phpv config` do.

**Do not:** change the PHP.

**Close:** the touched checks of `./internal/project/...`, `./internal/picker/...` and `./internal/app/...`.

**Check:**

```check
matches internal/project /picker\./
contains internal/i18n/locales/en/project.toml "Which extensions do I turn on?"
contains internal/i18n/locales/es/project.toml "Sin cambios: no se activó ninguna extensión."
matches internal/project /[sS]creen\(\w+, "sync-applied"/
```

### [ ] Task 6: the user chooses the PHP

**Goal:** inside a project, the user changes to the PHP it asks for, or installs it, without leaving `phpv sync`.

**Delivery:**

- **`php.go`** gives the rows of "Choosing PHP" in terminal.md: the versions that meet the project, installed and published, each with its state and its note, the row where the cursor starts, and the reason that comes before the box.
- **The box of PHP** opens by itself or with `v`, as that section says, with the line about the change reaching every terminal. `esc` from a box that opened with `v` goes back to the box of extensions with its marks; from one that opened by itself, it goes on with the active PHP.
- **The change** runs the same use cases as `phpv use`, `phpv update <minor>` and `phpv install`, and prints the same steps and blocks, without the offer of Composer, the question to use it from now on and the document. The VC++ runtime works as in `phpv install`. `versions` exports what this needs, and no more.
- **After it,** the extensions are those of the new PHP, as "After the change" says. A change that fails ends the command with its error, and the extensions are not touched.
- **Without a user to ask,** with no index, and with no version that meets the project, as that section says, with the code `no_php_for_project` and its hint, which names the constraint.

**Screens:** `sync-choose-php`, `sync-choose-php-refused` and `sync-php-chosen`, each with its `consoletest.Screen` test, written before the code. The last one starts at the header that follows the steps of the install.

**Tests:**

- each row of the table of states: active, installed, to be updated and to be installed, chosen with enter: what is on disk and what is active after it;
- `^8.3` with 8.5 active, and `v`: the cursor is on 8.3, enter installs it and activates it, and the box of extensions is the one of 8.3;
- `>=8.1 <8.5` with 8.5 active: the box opens by itself, with its reason, on the newest installed one;
- a package that refuses the active PHP while the project admits it; every version too old; every version too new;
- `config.platform.php` that is a row, and one that is not;
- the index down with two versions installed, and with none; the support document down;
- `--yes` with an active PHP that meets the project, which changes nothing, and with one that does not; `--yes --dry-run`, which changes nothing; `--json` with and without `--yes`;
- `--php 8.4` never opens it;
- `esc` at each box, with an active version and with none; `ctrl+c` at the box of PHP;
- an install that fails at the checksum: the active PHP stays, and no layer changes;
- a new PHP that builds in an extension that the old one had as a DLL: it leaves the box;
- the real end-to-end test: a project that asks for a PHP that is not installed, `phpv sync --yes`, and the real `composer check-platform-reqs` passes.

**Do not:** keep a PHP per project, nor write in the project.

**Close:** the touched checks of `./internal/project/...`, `./internal/versions/...` and `./internal/app/...`, and the real end-to-end test of this task, run on purpose.

**Check:**

```check
file internal/project/php.go
tested internal/project/php.go
contains internal/i18n/locales/en/project.toml "no_php_for_project"
contains internal/i18n/locales/es/project.toml "no_php_for_project"
matches internal/app /TestRealPHP_Sync/
matches internal/project /[sS]creen\(\w+, "sync-php-chosen"/
```

## Debts

- `console.PaintAccent` paints the cyan of a box with its own sequence, because the branch of part 23 adds `ToneAccent`: once both are in `main`, `picker` paints with `Paint(ToneAccent, ...)` and `PaintAccent` goes away.
- `picker` reads a reader that has `Fd()` as a terminal and never sees it end, so a command must check that stdin is a terminal before it opens a box.
- A wide character (CJK, emoji) counts as one column in a cell, as in `console`, and a box that holds one can come out wider than the terminal.
