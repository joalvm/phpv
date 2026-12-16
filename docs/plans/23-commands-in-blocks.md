# 23. Commands that print in blocks

**Goal:** a user reads the result of any command in one look. Today each command prints loose lines: nothing separates what phpv found, what it did and what is left to do, the warnings go to another stream than the result, the percentage of a download has no bar, and a question reads `[Y/n]`. When this part is done, every command prints the blocks of [terminal.md](../specs/terminal.md): a badge that says what kind of message it is, leader lines with the datum and the state on the right, and what to do next.

**What stays out:** `phpv sync`, the boxes to choose in, and reading the PHP of a project, which are part 24. The full screen, the colors of `phpv config` and everything inside `internal/phpini/screen`, which are part 25. `phpv ext sync` keeps what it does: it only prints in blocks here.

## Architecture

- **The look lives in `console`.** The commands say what each line is, a badge with its text, a fact with its datum and its state, a next step. `console` decides columns, dots, colors and streams. No command writes a badge, a dot or an escape sequence.
- **A report prints as it happens.** Each block goes out when it is known, so a command that stops half way leaves on screen what it did. With `--json`, the blocks write nothing and the command prints its document once, at the end.
- **Commands give keys, not text.** A block takes the key of a text and its arguments, as `console.Text` holds them, so `console` can tell the text of phpv from what an argument brings in.
- **A use case reports its steps.** `phpv install`, `phpv update` and the commands of Composer tell each step when it ends, with its size and its time, through a callback that the command gives them, as they tell today each URL. They still print nothing.
- **Time comes from outside.** Each Service that measures takes its clock from `app`, so a test prints the same times always.

## Technologies

- Go 1.27.5, with cobra as `go.mod` pins it: its command groups and its suggestions.
- No new module.

## Specification

The executor reads these before the first task:

- [terminal.md](../specs/terminal.md): "The look", "Questions" without "A box", and "Every other command". It is the contract of everything this part prints.
- [core-and-config.md](../specs/core-and-config.md): "Commands", "Errors", "Download sources" and "Messages and languages".
- The skills `plan-execution`, `terminal-design`, `go-architecture`, `go-code-style`, `go-testing` and `git-workflow`.

## Global constraints

- One commit per task, on one branch, in the order of the tasks. Each commit builds and passes its tests.
- Every text is in English and in Spanish, in the translation files. The samples of this plan are the English text; the executor writes the Spanish one, and its comments in English. The words of the badges and of the states are in terminal.md, in both languages.
- **The samples are exact** in their layout, their words and their order. Versions, sizes, times and paths in them are examples.
- **No document of `--json` changes,** except `phpv install`, which gains `activated` (task 4). The wording of `message` and `hint` changes with the texts.
- No exit code changes.
- The executor changes neither the READMEs, nor a spec, nor a skill.

## Libraries before code

| Piece | Candidate | Decision | Reason |
|---|---|---|---|
| Badges, leader lines, tables | `charm.land/lipgloss/v2`, already in `go.mod` | Not used | `go-architecture` keeps it in the screens. The blocks need six SGR sequences and a padding by code points, which `internal/console/grid.go` already does. |
| The same | `github.com/pterm/pterm` | Not added | It brings its own styles, tables and prompts, for a look that this part draws with one file. |
| The bar of a download | `charm.land/bubbles/v2/progress`, already in `go.mod` | Not used | It is a Bubble Tea model. The line is 52 cells and a percentage. |
| Suggestions of a misspelled command | `(*cobra.Command).SuggestionsFor` of the cobra in `go.mod` | Used | With `SuggestionsMinimumDistance` at 2 it gives the commands whose name is two letters away or starts with the word, and skips the hidden ones (`command.go` of the pinned cobra). |

No task adds a Go module.

## Pieces

| Piece | Package and file | What it does |
|---|---|---|
| Blocks | `internal/console/block.go` | Prints each kind of block: a badge with its text, a detail, a next step, a section title, a table. |
| Leader lines | `internal/console/leader.go` | Lays out a label, its datum and its state in 79 columns. |
| Marked texts | `internal/console/marks.go` | Paints the commands that a text marks, and removes the marks. |
| Numbers | `internal/console/numbers.go` | Writes megabytes and times in the language of the run. |
| Errors | `internal/console/report.go` | Prints an error as a block on stderr. |
| Questions | `internal/console/question.go` | Asks yes or no, with the default in color, and asks again. |
| The line of progress | `internal/console/progress.go` | Draws the bar. |
| Steps | `internal/versions/steps.go` | The steps that install and update report, and their lines. |
| Data of each check | `internal/doctor/datum.go` | The short datum of each result of `phpv doctor`. |
| The help | `internal/app/help.go` | The groups of commands and the template of the help. |

## Tasks

### [x] Task 1: the console draws blocks, and errors use them

**Goal:** `console` can print every block of "The look", and every error of phpv reads as a block.

**Delivery:**

- **One operation per kind of block,** in `block.go`: a badge with its text, one for the topic of a command, which takes its own word, and one for each of `INFO`, `DONE`, `WARNING` and `ERROR`; a detail, which is a faint line; a next step, which starts with `→`; the title of a section, strong; and a table. The names are the executor's choice.
- **Layout.** An empty line goes before each block, the first one too. Leader lines in a row are one block, and so are the detail lines in a row and the next steps in a row; the leader lines that follow the title of a section join its block. The word of a badge starts at column 3, as every other line does, and its text two spaces after it. Its color covers one space on each side of the word, so the columns are the same with color and without it.
- **Leader lines,** in `leader.go`, as "Blocks" of terminal.md says: 79 code points, at least two dots, and never a cut text. The datum and the state are optional. The state is bold, in its tone; the datum is faint unless the command asks for it plain or strong.
- **The states are a closed set.** `console` has one value for each state of the table "States" of terminal.md, which gives its word, from the key `console.state_<name>`, and its tone. A command names a state and never gives a word or a tone of its own. Only `INSTALLED` has two tones, and the command says which.
- **A test holds the sets to the spec.** In `internal/conventions`, it reads the tables of badges and of states of terminal.md, and compares them with the `console.badge_*` and `console.state_*` texts of English and of Spanish, both ways: a word that only one side has fails.
- **Wrapping,** as "Blocks" of terminal.md says: the text of a badge, a detail, a next step and a strong line wrap between words at 79 columns, and each line after the first starts under the first letter of the text. What an argument brings in, like a path with spaces or a line of PHP, stays in one piece. A text with a line break goes on in the next line, aligned the same way.
- **The table** is `Grid` with two spaces before each line and a line of `─`, 77 of them, below the header, whose cells are faint.
- **Marked texts.** In a text of the translation files, what is between two backticks is a command: it prints without the backticks, in the accent tone. A backtick that an argument brings in, like one in a path, prints as it is and marks nothing. The marks never reach the document of `--json`, nor what `Describe` and `Diagnose` return. The texts of the help carry none. The check of the translation files, `internal/i18n/check.go`, reports a text with an odd number of backticks, and one with a number of them that is not the one of English.
- **Counts.** `internal/i18n` gives the text of a count from its two keys, `<name>_one` and `<name>_many`, as "Messages and languages" of core-and-config.md says, and its check reports one without the other.
- **Tones** become the ones of "Color": bad is `91`, faint is `90`, and the accent, `36`, is new. `NO_COLOR` and `--no-color` work as today.
- **Two streams, two colors.** A console paints stdout and stderr apart: `Deps` gains `StderrColor`, which `cmd/phpv` reads with `platform.EnableColor` for stderr, as it reads `StdoutColor`.
- **The document.** One operation prints the document of a command with `--json`, and nothing without it. With `--json`, every block writes nothing.
- **Numbers,** in `numbers.go`: megabytes and times, as "Numbers" of terminal.md says, with the decimal mark of a new text, `console.decimal_mark`.
- **Errors.** `Report` prints the block of "Errors" in terminal.md on stderr, and so does the launcher of Composer. `Explain` prints the same block without its next step. `--verbose` adds `error chain: ` and the chain in a faint line, and `Trace` prints in a faint line.
- **The texts of the errors** start with a capital letter in every translation file, unless they start with an argument or with the name of a command, and mark their commands. They still have no final period, which `Report` adds to the message and not to the hint.

```text

  ERROR  PHP 8.3 is not installed.

  → Install it with phpv install 8.3
```

**Tests:**

- golden files of each block, with color and without it, and one of a whole report that has them all;
- a leader line whose texts fit to the column, one that leaves one dot of room, and one longer than the line;
- a label with `ñ` and `á` lines up as one without them;
- a path with two backticks as an argument of a marked text;
- a text that wraps in the middle, one with a path of 100 characters with spaces, and one that ends right at column 79;
- an error with stdout a terminal and stderr a file: no escape sequence on stderr, and the other way around;
- with `--json`, each block writes nothing, and the document is the only output;
- 999 ms, 1 s and 61.04 s, and 0 bytes, 1 byte and 33 MB, in English and in Spanish;
- the check of the translation files on a text with one backtick, on one that marks less than the English one, and on a `_one` without its `_many`;
- a count of 0, 1, 2 and 21, in English and in Spanish;
- the launcher of Composer with no `composer.phar` prints its block;
- the test of the sets on a table with a state that no text has, on a text with a state that the table lacks, and on one whose Spanish word differs.

**Do not:** convert the output of any command, which still print with `Print` and `Warn`. Touch the questions.

**Close:** the touched checks of `./internal/console/...`, `./internal/i18n/...`, `./internal/app/...` and `./cmd/...`, and the full checks.

**Check:**

```check
file internal/console/block.go
tested internal/console/block.go
file internal/console/leader.go
tested internal/console/leader.go
file internal/console/marks.go
tested internal/console/marks.go
file internal/console/numbers.go
tested internal/console/numbers.go
contains internal/i18n/locales/en/console.toml "decimal_mark"
contains internal/i18n/locales/es/console.toml "decimal_mark"
matches internal/app/app.go /StderrColor +bool/
contains internal/i18n/locales/es/console.toml "YA ESTABA"
matches internal/conventions /console\.state_/
absent internal/console/report.go "phpv: %s. %s."
no-match internal/i18n/locales/en /^no_active_version = "no /
```

### [x] Task 2: questions and the bar of a download

**Goal:** a question shows its default and never takes a typing mistake for a no, and a download shows how far it is at a glance.

**Delivery:**

- **`Ask`** prints the question of "Yes or no" in terminal.md on stderr, with an empty line before it, and reads one line. Enter answers yes. A yes word or a no word of the language answers, in any case and with spaces around it. Any other text prints the line of `›` again and reads another line. The end of the input answers no, and leaves the cursor on a line of its own.
- **When no one can answer,** `Ask` still prints nothing: yes with `--yes`, and no with `--json` or without a terminal. Being a terminal now means stdin and stderr both: a question whose text goes to a file is one that no one sees.
- **Texts:** `console.yes` and `console.no`, the words that the question shows, `console.yes_words`, which exists, and `console.no_words`. `console.question_choices` goes away.
- **The bar** is the line of "Progress" in terminal.md, with its colors: the full cells in the accent tone, and the empty ones and the megabytes faint. The percentage rounds down, and the bar has as many full cells as `52 × percentage ÷ 100`, rounded down. `console` draws it from the bytes received and their total. `internal/app/progress.go` only hands them over, and its two texts go away.
- **Erasing** counts what shows, not the bytes of the escape sequences.

```text

  Use PHP 8.6 from now on? [yes/no]
  ›
```

**Tests:**

- `x`, then an empty line; `NO`; ` si ` in Spanish; the end of the input after `x`; the end of the input in the middle of a line;
- two questions in a row, whose answers come in one read;
- stdin a terminal and stderr a file: the answer is no, and nothing prints;
- the bar at 0, 1, 99.9 and 100 percent, without a total, and with more bytes than the total;
- a short line after a long one leaves nothing of the long one, with color and without it.

**Do not:** draw a box to choose in. Change when a download reports, which is ten times a second at most.

**Close:** the touched checks of `./internal/console/...` and `./internal/app/...`, and the full checks.

**Check:**

```check
contains internal/i18n/locales/en/console.toml "no_words"
contains internal/i18n/locales/es/console.toml "no_words"
absent internal/i18n/locales/en/console.toml "question_choices"
absent internal/i18n/locales/en/app.toml "download_progress"
matches internal/console/progress.go /█/
```

### [x] Task 3: the lists of versions, use and uninstall

**Goal:** `phpv list` says which PHP is active and what it has on, `phpv list --remote` fits on a screen, and `phpv use` and `phpv uninstall` say what their change reaches.

**Delivery:**

- **`phpv list`:**

  ```text

    PHP  2 versions installed

    8.5  8.5.13 ............................................. 7 extensions ACTIVE
    8.4  8.4.28 .................................................... 7 extensions

    Switch: phpv use 8.4   See the published ones: phpv list --remote
  ```

  The number of extensions is how many the layers turn on for that version and its build has a DLL for, read from `phpini.ExtensionMatrix`. When the matrix cannot be read, as with a broken layer, the lines have no number, `--verbose` says why, and the command ends as today. The part `Switch:` names the newest installed version that is not active, and is missing when there is none. With none installed: the topic with `No version is installed`, and the next step `Install one with phpv install 8.5`.
- **`phpv list --remote`:** the topic `PHP` with `Published on downloads.php.net`, and the lines of "Every other command" in terminal.md, newest first. The support is the datum: full support is faint, security only is a warning, end of life is faint. The line of the ones it leaves out is `and 6 more at end of life, from 7.0 to 8.1: phpv list --remote --all`, and `and 1 more at end of life, 8.1: phpv list --remote --all` for one. An older installed patch shows `8.4.10 INSTALLED`, in the warning tone, and adds, after the list, the next step `Update it with phpv update 8.4`, one per version. When the support cannot be read, a `WARNING` after the list says so, and no version is left out.
- **`--all`,** a flag of `phpv list`, with its help text. Without `--remote` it is bad usage, with the error code `flag_needs_remote` and the hint to run `phpv list --remote --all`.
- **`phpv use`:** `DONE` with `PHP 8.4.28 is the active version.`, and the detail `For every terminal, the IDE and Composer.` A `php` of the `PATH` that is not the active one is a `WARNING`, with its next step: `Run phpv setup, then open a new terminal`, or `See how to remove it with phpv doctor`.
- **`phpv uninstall`:** `DONE` with `PHP 8.4 removed.`, and the detail `Its settings stay in config\8.4.toml, in case you install it again.` when that file exists. The folder that a program still uses is a `WARNING`.
- **`phpv current`** prints as today.

**Tests:**

- golden files of each command, in English and in Spanish, with color and without it;
- a list of 1 version and one of 0; one whose active version is the oldest; one with a broken layer;
- `--remote` with every version installed, with one at end of life left out, with none left out, and with the support document down;
- `--remote --all` has every version, and `--json` is the same document with and without `--all`, in ascending order;
- `phpv uninstall` of a version with a layer file and of one without it.

**Do not:** change `phpv install` or `phpv update`.

**Close:** the touched checks of `./internal/versions/...` and `./internal/app/...`, and the full checks.

**Check:**

```check
contains internal/i18n/locales/en/versions.toml "flag_needs_remote"
contains internal/i18n/locales/es/versions.toml "flag_needs_remote"
absent internal/i18n/locales/en/versions.toml "remote_header_version"
no-match internal/versions/commands.go /^func columns/
```

### [x] Task 4: install, update and the other downloads

**Goal:** the user sees each step of a download end, and can use a new PHP right after installing it.

**Delivery:**

- **The clock.** `Deps` gains `Now func() time.Time`; nil is `time.Now`. `app` gives it to each Service that measures, here and in task 5.
- **Steps,** in `steps.go`: install and update report, in the order they happen, the source they download from, the end of the download with its bytes and its time, the checked SHA-256, the VC++ runtime that serves the build, and the checked `php.ini` with its time. A failed step reports nothing: the error ends the command.
- **`phpv install`:**

  ```text

    INFO  Installing PHP 8.6.0 for Windows x64.

    Download the zip ...................................... 32.7 MB in 2.4 s DONE
    Check its SHA-256 ...................................................... DONE
    Visual C++ Redistributable ....................................... 14.50 DONE
    Write and check php.ini ......................................... 104 ms DONE

    DONE  PHP 8.6.0 installed.

    Use PHP 8.6 from now on? [yes/no]
    › yes

    DONE  PHP 8.6.0 is the active version.

    For every terminal, the IDE and Composer.
  ```

  The question, and when it is asked, is step 7 of "`phpv install`" in core-and-config.md. Yes activates the version as `phpv use` does, its warning about the `PATH` included. The document gains `activated`, true when this run made the version the active one, and `active` says the state after the question. A version installed already has no step: `DONE` with `PHP 8.5.13 is already installed.`, and the detail `Its newest patch: phpv update 8.5`.
- **`phpv update`:** `INFO` with `Looking for new patches.`, then one line per version, newest first, when that version ends, and the line of Composer:

  ```text

    PHP 8.5 ............................................. 8.5.13 → 8.5.14 UPDATED
    PHP 8.4 ................................................... 8.4.28 UP TO DATE
    Composer .................................................. 2.11.4 UP TO DATE

    DONE  1 update installed.
  ```

  The states are `UPDATED`, `UP TO DATE`, `KEPT` and `FAILED`. A version kept adds a `WARNING` after the lines, with its reason and its next step, and one that failed an `ERROR` with the message and the hint of its error. `DONE` counts the updates of PHP and of Composer, or says `Everything is up to date.`, and is missing when no update was installed and a version was kept or failed. The versions update newest first; the document keeps them in ascending order. The steps of a version do not print; `--verbose` does not add them.
- **The VC++ runtime.** A build that needs a newer one: a `WARNING` that says which one it needs and which one Windows has, the question, and the line `Visual C++ Redistributable` with `INSTALLED`, or a `WARNING` with what its installer came to. A restart that Windows asks for is a `WARNING` at the end.
- **Composer:** `phpv composer install` and `phpv composer update` print the step `Download composer.phar` with its size and its time, and `DONE`. The offer of `phpv install` asks `Composer is not installed. Install it now?`, and prints the same. A Composer that could not be installed or updated is a `WARNING` with the message of its error, and the next step `Try again with phpv composer install`, or `update`.
- **`phpv self-update`:** the step `Download phpv 0.3.0`, and `DONE` with `phpv updated from 0.2.0 to 0.3.0.`, or with `phpv 0.3.0 is the newest release.` For Scoop and WinGet, `INFO` and the next step with their command.
- **Sources.** A source that fails is a `WARNING` with its URL, and the detail `Trying <URL of the next one>.` The URL of a source that works shows only with `--verbose`, through `Trace`.

**Tests:**

- golden files of each command in English and in Spanish;
- an install of a first version asks nothing and activates it; one with another active version answered yes, no, with `--yes`, without a terminal and with `--json`: the document says `activated` and `active` right in each;
- an install with `current` a real folder asks nothing;
- an install that fails at each step prints the steps before it and the error, and leaves nothing;
- a first source that answers 404, and a second one that works;
- an update with one version updated, one kept and one failed prints the three, ends with exit code 1, and its document keeps the order;
- an update with the context canceled between two versions.

**Do not:** change what install and update write to disk, the lock, or the order of their steps.

**Close:** the touched checks of `./internal/versions/...`, `./internal/composer/...`, `./internal/selfupdate/...` and `./internal/app/...`, the real end-to-end tests of `phpv install` and `phpv update` (`go-testing` skill), and the full checks.

**Check:**

```check
file internal/versions/steps.go
tested internal/versions/steps.go
matches internal/versions/install.go /json:"activated"/
matches internal/app/app.go /Now +func\(\) time\.Time/
absent internal/i18n/locales/en/versions.toml "install_download"
absent internal/i18n/locales/en/composer.toml "Downloading %s."
```

### [x] Task 5: extensions, settings and setup

**Goal:** a change of a layer says what changed, where, and that PHP starts with it.

**Delivery:**

- **`phpv ext list`,** as "Every other command" says: the topic `EXTENSIONS` with `9 with settings, 28 off everywhere`; the table with the extensions that the global layer or a version's layer names; `Off everywhere:` and the names of the others, separated by commas and wrapped at 79 columns; the meaning of `·`, and of `missing` when the table has one; and `Change: phpv ext enable gd   On a screen: phpv config`. The cell of a layer that says nothing is `·`, in this command, in `phpv ini list` and in the document of none. With no extension in the table, the topic says so and the table is left out.
- **`phpv ini list`:** the topic `SETTINGS` with how many directives it lists, and its table.
- **`phpv ext enable`, `disable` and `reset`,** and **`phpv ini set` and `unset`:**

  ```text

    INFO  Changing every version.

    memory_limit ................................................. -1 → 512M DONE
    php.ini of 8.4 .................................................. 117 ms DONE
    php.ini of 8.5 ................................................... 95 ms DONE
  ```

  The first line is `Changing every version.` or `Changing only PHP 8.5.` The states of a name are `TURNED ON`, `TURNED OFF`, `INHERITS` and `DONE`, and a faint `ALREADY SO` for one that did not change. The old value of a directive is the one that the changed layer had, and is missing when it had none. The time of a `php.ini` is the one that PHP took to start clean with it. A `php.ini` that a failed rename left says `NOT WRITTEN`, in the bad tone, before the error. Each notice and each skipped extension is a `WARNING`.
- **The old value** of a directive and the time of each version travel in the result of the use case without entering its document.
- **`phpv ini get`:** two leader lines, `memory_limit` with its value, and `Set by` with `PHP 8.5` and, faint, its file; `every version` and its file for the global layer; `the php.ini of the build` for neither.
- **`phpv ini edit` and `phpv ini import`:** `INFO` with the layer, one leader line per change, one per `php.ini`, the entries left out as a `WARNING` each, and the copy of the old `php.ini` as a detail. `phpv ini path` prints as today.
- **`phpv ext sync`:** its header is `INFO`, then one line per name that it turns on, one per `php.ini`, a detail with the ones that PHP includes, a `WARNING` per name that needs PECL, and an `ERROR` per name that PHP could not load, with PHP's line. `DONE` says that the project has every extension it asks for, when it does.
- **`phpv setup`:**

  ```text

    INFO  Making this machine ready.

    User PATH .............................................................. DONE
    PHPV_HOME ....................................................... D:\php DONE
    Composer launcher ................................................ ALREADY SO

    DONE  Open a new terminal to use phpv.
  ```

  The line of `PHPV_HOME` shows only when the run saved it. The migration of the PowerShell phpv prints what it does today, one detail per line, after the lines. Another PHP in the `PATH` is a `WARNING` with the next step `See how to remove it with phpv doctor`. The last block is `This machine is ready.` when the `PATH` did not change.

**Tests:**

- golden files of each command in English and in Spanish;
- `ext list` with 0 and with 1 version installed, with every extension off, and with one missing;
- `ini set` over a value, over none, and with the same value;
- a directive whose value has spaces, is empty, and is longer than the line;
- a change that PHP refuses prints the error and no `php.ini` line;
- a rename that fails in one version of two;
- `ext sync` with a name of each kind at once;
- every document of `--json` is byte by byte the one of before this task, proved with the golden files that exist.

**Do not:** touch `internal/phpini/screen`, nor offer a choice in `ext sync`.

**Close:** the touched checks of `./internal/phpini/...`, `./internal/setup/...` and `./internal/app/...`, and the full checks.

**Check:**

```check
absent internal/i18n/locales/en/phpini.toml "regenerated ="
absent internal/i18n/locales/en/setup.toml "path_unchanged = "
no-match internal/phpini/commands.go /strings\.Join\(lines, "\\n"\)/
no-match internal/setup/commands.go /strings\.Join\(c\.lines/
```

### [x] Task 6: doctor, the help, and one look for all

**Goal:** `phpv doctor` reads as a check list, the help tells what phpv is for, and no command prints the old way.

**Delivery:**

- **`phpv doctor`,** as terminal.md says, in this order and with these names:

  ```text

    DOCTOR  Checking PHP, Composer and your project

    Terminal
    PHP ............................................... another PHP first PROBLEM
    Composer ........................................... phpv\bin\composer.exe OK
    Composer launcher .................................................. 0.3.0 OK

    This machine
    Visual C++ Redistributable ......................................... 14.50 OK
    phpv folder ........................................... only you change it OK

    php.ini
    The one PHP reads .............................. phpv\versions\8.5\php.ini OK
    Hand edits .......................................................... none OK

    Project
    Extensions ......................................... no composer.json SKIPPED

    1 PROBLEM

    Another PHP runs before the one of phpv: C:\xampp\php\php.exe

    → Remove the folder of that PHP from the PATH, or uninstall that PHP
  ```

  With no problem, the last block is `DONE` with `Everything is fine.` The badge of the problems is in the colors of `ERROR`.
- **The datum,** in `datum.go`: each result has one, of at most 30 characters in each language, its own paths and numbers aside. A path inside the phpv folder starts at the name of that folder. A check that could not run says `could not check`. The document does not have it.
- **Each problem** follows with its message, strong, and its hint as a next step. A hint that holds commands to copy, like the two of `home_access`, prints each command whole on a line of its own.
- **The help,** in `help.go`: the groups of "Help" in terminal.md, with `phpv` and its version first, and one line of what phpv is. `ext` and `ini` are lines of their own. The titles of every help, like `Usage` and `Flags`, are in the warning tone, and the names of commands and flags in the good one. `sync` is not there yet: its group comes with part 24, and the part leaves no empty title.
- **A misspelled command,** of `phpv` or of a group, is an error with the hint `Did you mean phpv install?`, with the first command that `SuggestionsFor` gives, or the hint of today when it gives none. An empty word has no suggestion.
- **Nothing is left:** `Warn` and every text, function and type that no command uses any more go away.
- **One test reads every text** of every language: it fails on a character outside ASCII that is not a letter of that language, one of its punctuation marks, or a symbol of "Symbols" in terminal.md. Another one lays out every leader line of fixed texts, in every language, and fails on one longer than 79 columns.

**Tests:**

- golden files of the report with no problem, with one, with several, with all skipped, and with a check that cannot run, in English and in Spanish, with color and without it;
- the document of `phpv doctor` does not change;
- `phpv instal`, `phpv ext enabel`, `phpv xyz`, and `phpv ""`;
- the help of phpv, of `ext`, of `install` and of `completion`, with color and without it, and the scripts of `completion`, which do not change;
- the test of the symbols fails on `✓`.

**Do not:** add or change a check of `phpv doctor`.

**Close:** the touched checks of `./internal/doctor/...`, `./internal/console/...`, `./internal/i18n/...` and `./internal/app/...`, and the full checks.

**Check:**

```check
file internal/doctor/datum.go
tested internal/doctor/datum.go
file internal/app/help.go
tested internal/app/help.go
no-match internal/console/console.go /\) Warn\(/
no-match internal/app/root.go /^func usageTemplate/
matches internal/app/usage.go /SuggestionsFor/
```

## Debts

- The text of a topic badge, like `No version is installed` and `Published on downloads.php.net`, has no period, as the samples of terminal.md and of this plan show, while the skill `terminal-design` says the text of a badge ends with one.
- A zip whose SHA-256 does not match ends `phpv install` with the error and no step line before it: the download checks the checksum while it saves the file, so the download fails as a whole and neither `Download the zip` nor `Check its SHA-256` is printed.
- A URL longer than 79 columns, in a `Trying` line or in an error, cannot wrap at a space, so the line is wider than the screen.
- A value, a path or a line of PHP wider than 79 columns, like a directive with a long value in `phpv ini set`, the path of a backup in `phpv ini import` or PHP's startup line under an `ERROR` of `phpv ext sync`, is one piece that cannot wrap, so its line is wider than the screen.
- `phpv ext sync` prints no `DONE` when a name needs PECL or PHP could not load one, as the plan asks for `DONE` only when the project has every extension; a dry run always ends with `Dry run: nothing was written.`
- `phpv ini get` has no topic badge: the plan shows two leader lines and nothing above them.
- `phpv ext enable` and the like on a machine with no PHP installed print the name lines alone, with no `php.ini` line, as there is no `php.ini` to write.
- The tests of `internal/phpini/screen` and the other tests outside `internal/console` that still hold an escape sequence in a string are left as they are.
- `phpv sync` is in the help, as the approved drawing of the help has it, before the command exists: `phpv ext sync` is the only one today, so the row and the line at the end of the help point to a command that is not there yet.
- Only the PHP of `php_in_path` has the words of the screen for what was found and what to do; the Composer of `composer_in_path` still says the message and the hint of the document.
- A list of names inside a message of `phpv doctor`, like the extensions or the versions, is one word that cannot wrap, so a long one makes a line wider than the screen; only the accounts of `home_access` are a `console.List`, since the document shares the other arguments.
- A step of `home_access` that holds an `icacls` command with the folder and the three accounts is longer than a line, so its command wraps, each line with the color of a command.
- `Finding` and `FindingOf` are a block of the console that `docs/specs/terminal.md` and the skill `terminal-design` do not list yet.
- The test that lays out the leader lines covers the ones of `phpv doctor`, whose texts are fixed; the leaders of the other commands hold versions, sizes and paths, so their width depends on the data.
- In every output, the colored space of a badge starts one column before the drawing of the owner, the arrow of a next step has no accent color, and a faint state like `SKIPPED` or `ALREADY SO` is bold, where the drawings have it plain.
