# phpv in the terminal

This document answers one question: what does a user see when they run phpv, and why?

It owns how every command prints and asks, what `phpv sync` does, and the full screen. What each command does on disk, the layers and the checks stay in [core-and-config.md](core-and-config.md). It is built in the parts of [the plans index](../plans/README.md).

Status: design approved on 2026-12-15.

## Problem

phpv v0.2.0 does the right thing and shows it badly:

- A result is a few loose lines. Nothing separates what phpv found, what it did and what is left to do.
- `phpv ext sync` was the most useful command for someone with a project, and it hid below `ext`. It asked nothing, and it never said which PHP the project needs.
- The only screen was `phpv config`. Installing, switching and checking needed commands that the user had to know.

## Goals

- A user reads the result of any command in one look: what it was about, how each step ended, and what to do next.
- `phpv sync`, run in a project, leaves its PHP and its extensions ready, and lets the user choose both.
- `phpv` alone opens one screen that does everything phpv does.
- Scripts keep working: `--json` keeps its documents, and no run without a terminal waits for an answer.

## Out of scope

- A PHP version per project. `current` stays global ([D9](core-and-config.md#d9-one-global-active-version-through-a-junction)), so choosing a PHP for a project changes it for every terminal, and phpv says so where the user chooses. That is sub-project 3.
- Installing PECL extensions, which is sub-project 2. phpv names the ones a project lacks.
- Themes and settings for the colors.

## Decisions

The decisions are D5, D16, D17, D18 and D19 of [core-and-config.md](core-and-config.md#decisions): the full screen for PHP in any folder, the look of the Laravel and Composer consoles, `phpv sync` as the only command that reads a project, what PHP loads in place of its layers, and lists that are whole and can be searched.

## The look

### Approved screens

The owner approved the look of phpv as drawings of whole screens, and [`screens/`](screens) holds each one as it was drawn. **phpv prints each of them line by line:** the same words, in the same order, with the same tones and the same empty lines. The rest of this document explains them. Where it says something else, the screen is right and this document is what changes.

A file of `screens/` has the command after `>`, an empty line, the screen in Spanish on a terminal with color, the line `--- tones ---`, and the same lines again with one letter per column:

| Letter | Tone |
|---|---|
| `S` `g` `r` `y` `c` `f` | Strong, good, bad, warning, accent, faint. A capital letter is the same tone in bold. |
| `.` | The dots of a leader line, the line below the header of a table, the empty part of a bar |
| `t` `i` `d` `w` `e` | The badge of a topic, of `INFO`, of `DONE`, of `WARNING`, of `ERROR` |
| a space | The normal color of the terminal |

- **A test compares each screen with what phpv prints,** text and tones. Only what a run brings may differ: the numbers, how long a step took, and so how many dots fill a line. A screen without its test fails the build.
- **English says the same,** line by line: each text is the translation of the approved one.
- **A command, a case or a text that has no screen** takes the blocks, the words and the tones of the screen that is closest to it.
- **Only the owner changes a screen.** A file of `screens/` changes when they approve a new drawing, before the code that prints it. Nobody fixes a screen to make a test pass.

A screen enters the repository with the code that prints it.

### Blocks

A command prints blocks, with an empty line before each one, the first one too. The text of a block starts two columns from the left.

A **badge** opens a block and says what kind of block it is. It is one word in capitals, and its text comes two spaces after it. With color it is a box, which starts two columns from the left and covers one space on each side of the word. Without color those two spaces go, and the word starts where the texts of the other blocks do:

| Badge | In Spanish | Says | Color (SGR) |
|---|---|---|---|
| The topic: `SYNC`, `PHP`, `EXTENSIONS`, `SETTINGS`, `DOCTOR`, `PHPV` | `SYNC`, `PHP`, `EXTENSIONES`, `AJUSTES`, `DOCTOR`, `PHPV` | What the command is about | White on dark blue, `1;97;48;5;24` |
| `INFO` | `INFO` | What phpv is doing now | White on blue, `1;97;44` |
| `DONE` | `LISTO` | It ended well | Black on green, `1;38;5;16;42` |
| `WARNING` | `AVISO` | It ended, and something needs a look | Black on yellow, `1;38;5;16;43` |
| `ERROR` | `ERROR` | It could not be done | White on red, `1;97;41` |

The word of a badge is a text of the translation files, like any other.

**How a command ends.** When a part failed and the command went on, `DONE` counts only what went well, and it is missing when nothing did. A command that finds nothing to do prints `DONE` alone, with the reason; one that has things to name, like the parts of `phpv setup`, gives each its line with `ALREADY SO`.

**The text after a badge** ends with a period, and the one after a topic, which is a title, does not.

**The width** is the one of the terminal, whatever it is: a line fills every column but the last, since a terminal may wrap what is written there. phpv asks for it again at each block, so it follows a window that changes size. Dots, rules, boxes and the bar of a download take more or fewer columns, and sentences wrap where the line ends. Nothing has a width of its own. An output that goes to a file or to another program has no terminal to follow, and takes the 79 columns of one of 80, which are those of the drawings of this file.

A **leader line** holds one fact: what on the left, its datum and the word of its state on the right, and dots between them, up to the end of the line:

```text
  php.ini of 8.5 ................................................... 98 ms DONE
  pdo_firebird .................................................. DOES NOT LOAD
```

- The word of a state is in capitals, and in bold when its tone is good, warning or bad. The datum before it is faint, unless it is the answer the user asked for.
- A value that changed shows the old one, a faint `→`, and the new one in strong.
- A minor version that opens a line, like `8.5`, stands two spaces before its patch. The active one is in strong.
- A line whose texts leave no room for two dots keeps two dots and grows past the line.
- A block of steps prints each line when its step ends.

A **sentence** wraps between words, and its next lines start under its first letter. What phpv quotes in it, like a path or a line of PHP, and a command that it names stay in one piece, however long: phpv never cuts a printed text, and half a command, pasted in a terminal, would run as another one. A list of names may break after a comma.

A list of names that a sentence says has commas, and the word for "and" before the last one: `gd, intl and redis`. In Spanish, `e` takes the place of `y` before a name that starts with the sound of `i`: `gd e intl`. A list after a colon, like the versions that PHP publishes, has only commas.

A **table** has a faint header, three spaces between columns, and no lines but the one below the header. Its first column takes at least 11 columns, and each of the others at least 5. What its marks mean comes after it as a faint block of its own.

A **finding** is one problem of a report: its title in strong, what was found, which adds to the title and does not repeat it, and each step of the fix on a line of its own after `→`.

A **list of names,** like the extensions that no layer names, takes two lines at most, and ends in `and more` when the names do not fit. What opens it is faint.

A **command** that a text tells the user to run is in the accent tone. A line that starts with `→`, in the accent tone too, says what to do next. It ends without a period, but in the fixes of `phpv doctor`, which are whole sentences.

### States

A state has one word and one tone, the same in every command:

| State | In Spanish | Tone | Says |
|---|---|---|---|
| `ACTIVE` | `ACTIVA` | Good | The PHP that a terminal runs, or an extension that is on |
| `ACTIVE` | `ACTIVAS` | Good | Every extension that the project asks for is on |
| `DONE` | `LISTO` | Good | A step ended |
| `MEETS` | `CUMPLE` | Good | The PHP is one that the project admits |
| `OK` | `BIEN` | Good | A check found nothing wrong |
| `TURNED OFF` | `DESACTIVADA` | Good | The command turned the extension off |
| `TURNED ON` | `ACTIVADA` | Good | The command turned the extension on |
| `UP TO DATE` | `AL DÍA` | Good | There is nothing newer |
| `UPDATED` | `ACTUALIZADA` | Good | The command moved it to a newer patch |
| `INSTALLED` | `INSTALADA` | Accent, or Warning with a newer patch | It is on this machine |
| `KEPT` | `CONSERVADA` | Warning | Something outside phpv, like an open program, did not let it change |
| `DOES NOT LOAD` | `NO CARGA` | Bad | PHP starts without the extension |
| `DOES NOT MEET` | `NO CUMPLE` | Bad | The PHP is not one that the project admits |
| `FAILED` | `FALLÓ` | Bad | An error stopped it |
| `NONE` | `NINGUNO` | Bad | No PHP is active |
| `NOT WRITTEN` | `NO ESCRITO` | Bad | The file stayed as it was |
| `PROBLEM` | `PROBLEMA` | Bad | A check found something to fix |
| `ALREADY ACTIVE` | `YA ACTIVA` | Faint | The extension was on before the command |
| `ALREADY SO` | `YA ESTABA` | Faint | It was as the command leaves it |
| `SKIPPED` | `OMITIDO` | Faint | The check does not apply here |

A row of a box says its state in lower case, `ACTIVE` aside, because there the user reads what Enter would do.

### Symbols

| Symbol | Means |
|---|---|
| `›` | Where the cursor is |
| `■` `□` | Marked, not marked |
| `●` `○` | Already active, not active |
| `!` | Needs a look |
| `→` | What to do, or from one value to another |
| `·` | Inherits from the layer below |
| `┌` `┐` `└` `┘` `│` `─` | The lines of a box, and the one below the header of a table |
| `═` | The line below the open tab |
| `█` `░` | The bar of a download |
| `↑` `↓` `←` `→` | The arrow keys, in the line that names the keys |
| `‹` `›` | There are more columns on that side |
| `…` | The cell was cut |

phpv uses no other symbol outside ASCII, and a spinner turns through `|`, `/`, `-` and `\`. All of them are in Consolas, the font of the classic console, as its character map shows on Windows 11 build 26300; `✓`, `✗`, `❯` and `⚠` are not, so they are not used.

### Color

| Tone | Used for | SGR |
|---|---|---|
| Good | A state that is fine | `32` |
| Bad | A state that is broken | `91` |
| Warning | A state that needs a look, the default answer | `33` |
| Accent | Commands, the cursor, the lines of a box | `36` |
| Faint | Detail | `90` |
| Rule | The dots of a leader line, the line of a table, the empty part of a bar | `2;90` |
| Strong | Headers, the answer, the row of the cursor | `1` |

- **A color never says something alone.** A word beside it says the same, so the output reads the same without color.
- **The 16 colors of the terminal,** so phpv follows the theme of the user. Red is the bright one, because the normal red of the Windows palette is hard to read on black. A badge takes two colors from the palette of 256: 24, the dark blue of a topic, and 16, its black. Windows Terminal may draw bold text in its bright color, and the bright version of the black of the 16 does not read on green; color 16 has no bright version.
- **When.** Color shows on a stream that is a terminal, without `--json`, `--no-color` or a `NO_COLOR` that is not empty. stdout and stderr are decided apart.

### Streams

- **stdout** gets the report of the command in reading order, with its warnings and with the error of each part that failed while the command went on. Sent to a file or to another program, it holds the same words without color. A box and the line of progress never reach it.
- **stderr** gets questions, boxes, the line of progress, and the error that ends the command.
- **`--json`** prints one document on stdout and nothing else there, and asks nothing. Warnings are fields of the document.
- **A value for a script.** `phpv current` and `phpv --version` print their value alone, with no block: they exist to be read by another program.

### Numbers

A megabyte is 1,048,576 bytes and shows one decimal. A time under one second shows whole milliseconds, `98 ms`, and any other shows seconds with one decimal, `2.4 s`. The decimal mark is the one of the language: a point in English, a comma in Spanish. `--json` always has a point.

### Progress

A download shows the name of the file, and below it a line that phpv rewrites, with a bar of 52 cells, the percentage rounded down, and the megabytes. It goes to stderr:

```text
  Downloading php-8.6.0-nts-Win32-vs17-x64.zip
  █████████████████████████████████░░░░░░░░░░░░░░░░░░░  64 %  20.9 of 32.7 MB
```

When the server gives no size, the line has the megabytes received and no bar. When the download ends, phpv erases both lines, and the step prints as a leader line. Without color, which may mean a terminal that does not read escape sequences, only the line of the bar shows. The rest is as [Download sources](core-and-config.md#download-sources) says.

## Questions

A question reaches the user only when stdin and stderr are terminals, without `--json` and without `--yes`.

### Yes or no

```text
  Use PHP 8.6 from now on? [yes/no]
  ›
```

The answers are in the good tone, and the default in the warning tone. Enter takes it, a yes word or a no word of the language answers, in any case, and after any other text the line of `›` comes back. The end of the input answers no. Every question of phpv has yes as its default.

Without a user to ask, the answer is yes with `--yes` and no otherwise.

### A box

A box lets the user choose with the arrows. It has the question in its top line, one row per option, and a count in its bottom line:

```text
 ┌ Which PHP do you use in this project? ─────────────────────────────────────┐
 │   ○ PHP 8.6     8.6.0                               will be installed      │
 │   ● PHP 8.5     8.5.13                              ACTIVE                 │
 │   ○ PHP 8.4     8.4.28                              installed              │
 │ › ○ PHP 8.3     8.3.37     the lowest it asks for   will be installed      │
 └──────────────────────────────────────────────────── 4 versions meet ^8.3 ──┘
```

- **Choose one.** `↑` and `↓` move, Enter takes the row of the cursor, and `esc` leaves with nothing chosen.
- **Choose several.** The same, and space marks the row, `a` marks every row or none, and Enter takes the marked ones. A row that cannot change has `●` or `!` in place of its mark, and space does nothing on it.
- **Below the box,** one faint line about the row of the cursor, and the keys, which take more lines in a terminal where they do not fit in one.
- **Size.** It is as wide as a line, and follows the terminal while it is open. The room that its cells leave goes to its columns in equal parts, and where they do not fit they are cut with `…`, the widest first. It shows at most 12 rows, and scrolls.
- **After the answer,** the box keeps its question and the names of what was chosen, one per line, with its lines in the tone of a rule and without marks, columns, count or keys. After `esc` it goes away.
- **`ctrl+c`** ends the command with exit code 1 and changes nothing more.

A box is drawn in place, below what is already printed. It never takes the whole terminal.

## phpv sync

`phpv sync` leaves the project of the current folder ready to run: the PHP it asks for, the extensions it needs and the settings that the user wants, all of it in the active PHP. It is the only command that reads a project ([D17](core-and-config.md#d17-phpv-sync-is-the-only-command-that-reads-a-project)), and what it compares is [D25](core-and-config.md#d25-phpv-sync-le-pregunta-a-composer-qué-ve).

```text
phpv sync [--yes] [--force] [--json]
phpv sync --check [--json]
```

- **In a terminal** it opens [a window](#the-window). It needs a terminal on stdin and on stdout, and none of `--yes`, `--json` and `--check`. An error of the project, of the active PHP or of the settings is printed before it opens.
- **Otherwise** it asks nothing: it turns on every extension that it can and prints [what it did](#without-the-window). With `--yes` it also takes a PHP that meets the project.

### What the project asks for

phpv reads `composer.json` and `composer.lock` as [the project's extensions](core-and-config.md#phpv-sync) says, with the same errors, and also:

- **Its name,** the `name` of `composer.json`. Without one, or with one that is not `vendor/package` in the characters that [Composer](https://getcomposer.org/doc/04-schema.md#name) allows, phpv shows the name of the folder.
- **The PHP it asks for,** the `php` of `require` and the one of `require-dev`, or those of `platform` and `platform-dev` in `composer.lock` when there is no `composer.json`. A version must meet every one, and phpv shows the first.
- **The PHP that its packages ask for,** the `php` of the `require` of every package in `packages` and `packages-dev`. `composer install` refuses a PHP that one of them refuses. It refuses one that a package conflicts with too, the `php` of its `conflict`, and so does the `conflict` of `composer.json`, which phpv counts under the name of the project.
- **The platform it simulates,** the versions that Composer takes in place of the real ones ([platform](https://getcomposer.org/doc/06-config.md#platform)): `platform-overrides` of `composer.lock`, which is what `composer install` uses; without that file, `config.platform` of `composer.json`; and when that says none, the one of Composer's own `config.json`. The value `false` hides a package from Composer. phpv skips a value that is neither a text nor `false`. **The PHP it is made for** is the `php` of that platform, a version of one to three numbers, where a missing one is 0.
- **Everything else it asks of the platform:** the other `php-*` keys, each `ext-*` with its constraint, each `lib-*`, and `composer`, `composer-plugin-api` and `composer-runtime-api`, from the same places as the extensions and from the `conflict` of `composer.json` and of each package. A key of `php-*` that Composer does not have is skipped.
- **Who asks for each extension:** `composer.json` first, and then the packages that name it in their `require`: those that `composer.json` itself requires, which the user knows, and then the ones that came with them, each group sorted by name. An extension that only `platform` or `platform-dev` names, or a package whose name Composer does not allow, is asked for by `composer.lock`, which goes last.

A package name that Composer does not allow, and a constraint with a character outside printable ASCII, are skipped, so no text of a project reaches the terminal raw.

### Constraints

A PHP version meets a constraint as Composer decides it. These are the forms of [its documentation](https://getcomposer.org/doc/articles/versions.md) and of [its parser](https://github.com/composer/semver/blob/main/src/VersionParser.php), read on 2026-12-15:

| Form | Means |
|---|---|
| `8.1.2`, `=8.1.2`, `==8.1.2` | That version alone. A missing part is 0, so `8.1` is only 8.1.0. |
| `!=8.1.2`, `<>8.1.2` | Any other version |
| `>8.1`, `>=8.1`, `<8.1`, `<=8.1` | Compared with 8.1.0 |
| `8.1.*`, `8.*`, `*` | `>=8.1 <8.2`, `>=8.0 <9.0`, any version |
| `~8.1`, `~8.1.2`, `~8` | `>=8.1 <9.0`, `>=8.1.2 <8.2.0`, `>=8.0 <9.0` |
| `^8.1`, `^8.1.2`, `^8`, `^0.3` | `>=8.1 <9.0`, `>=8.1.2 <9.0`, `>=8.0 <9.0`, `>=0.3 <0.4` |
| `8.1 - 8.3`, `8.1 - 8.3.2` | `>=8.1 <8.4`, `>=8.1 <=8.3.2` |
| a space or a comma | Both |
| `\|\|` or `\|` | Either. "Both" binds tighter. |

- A space may follow a comparison, like `>= 8.1`, but not `^` or `~`, and a `v` may come before a version. A stability suffix, like `-dev`, `@dev` or `RC1`, is read and changes nothing, because phpv installs only stable versions.
- A constraint that phpv cannot read is **unknown**. phpv shows it, says nothing about whether PHP meets it, and goes on. It is never an error: Composer has the last word. phpv either answers as Composer does or does not answer.
- `php-64bit` counts as `php`: with both, a version must meet both, and phpv shows `php`.
- The version of an extension, a library or an API is up to four numbers, like `20031129` or `7.1.0.18`, where a missing one is 0. One with a stability suffix meets only `*`: against any other constraint, phpv does not answer.

**A version meets the project** when it meets the constraint of the project and those of all its packages, unknown ones aside. An installed version is compared by its patch, and one that is not installed by its latest published patch.

### What this PHP meets

phpv asks Composer which platform it sees with that PHP, `composer show --platform`, which needs no network, and compares each thing that the project asks for twice ([D25](core-and-config.md#d25-phpv-sync-le-pregunta-a-composer-qué-ve)): with the simulated platform, which is what `composer install` answers, and with the real PHP, which is what runs afterwards. An extension that is off has no answer until it is on: `phpv sync` asks Composer again after it turns extensions on.

One `WARNING` per package, after the header and the warnings about PHP, with a faint second line:

| When | It says | The faint line |
|---|---|---|
| The version that is there does not meet the constraint | Who asks for it, the package with its constraint, and the version that is there | How many more packages refuse it, and that no setting of phpv changes that version |
| A `lib-*`, a `php-*` or an API of Composer is not there | That this PHP does not have it, and who asks for it | — |
| An extension is on, and PHP does not load it | That PHP does not load it | That a library that its DLL needs is usually missing |
| Only the simulated version meets the constraint | That the file that simulates it, `composer.json`, `composer.lock` or the `config.json` of Composer, tells Composer another version, which does meet it | That what runs afterwards uses the real PHP |
| Only the simulated version refuses the constraint | That the same file tells Composer a version that does not meet it, and who refuses it | A `→` in its place: change or remove `config.platform`, or `composer update --lock` when only `composer.lock` still says it |
| Composer is not installed, or gives no answer | What was left without a check, and why | How to check it, with `phpv install composer` when it is not installed |

- **Without an answer of Composer,** phpv still knows PHP and which extensions are on or built in. A constraint other than `*` on an extension, every `lib-*` and every API of Composer are left without a check.
- **An extension that is on and does not meet its constraint** is never offered: no setting of phpv changes its version.

### The header

```text
  SYNC  acme/shop-api

  PHP it asks for ........................................................ ^8.3
  Active PHP ..................................................... 8.5.13 MEETS
  Composer ............................................................. 2.11.4
  Extensions it asks for ....................................... 24, 3 missing
```

The window, the report and `--check` have the same four lines.

- **PHP it asks for:** the constraint. With a simulated PHP, also `made for 8.3.10`. Without a constraint, `does not say`.
- **Active PHP:** its patch, or its minor version when phpv cannot read the patch, and `MEETS` or `DOES NOT MEET`; no state when the patch is unknown, or when no package refuses that PHP and the project says nothing about it or its constraint is unknown; `NONE` when no version is active.
- **Composer:** its version, or `NONE`.
- **Extensions it asks for:** how many, and how many of them are not met. With none missing, how many of them are built into that PHP: `24, and PHP already includes 16`; when every one is on, the line is `23 of 23 ACTIVE`, or `1 of 1 ACTIVE`, with the word of its number in Spanish, and counts them all, the ones built in too. When PHP includes them all, it is `16, all included in PHP`, and with none asked for, `none`.

### The window

It looks and works as [the full screen](#the-full-screen), with the same frame, keys, messages, wheel and sizes ([its drawings](screens/sync.txt)). From the top: the project and the header, the tabs `1 Extensions` and `2 Settings`, the list of the tab, the messages and the footer.

- **Extensions** has two sections. `The project asks for them` has what the project asks for: first what can be turned on, then what is not met, what is on and what PHP builds in, by name in each group. `The others` has every other extension of the active PHP. The second column says what the extension is in that PHP or, when it is not met, what [`--check`](#--check) says; the third one says who asks for it, the first one and how many more. The text of a row names everyone who asks for it, or has the line of the manual.
- **Settings** is the tab of the full screen, for the active PHP.
- **The proposal.** What can be turned on is marked from the start, and counts in the `ctrl+s save 2` of the footer. `esc` drops what the user changed and goes back to it.
- **`space`** marks and unmarks. On a row that no setting can solve, a `WARNING` says why: it does not come in the builds, it does not exist on Windows, phpv does not know it, or its version is another one than the project asks for.
- **The warnings** of [What this PHP meets](#what-this-php-meets) that no row says show above the footer when the window opens and after each read: the first one, and how many more `phpv sync --check` gives.
- **`ctrl+s`** saves both tabs in the settings of the active PHP and of no other version, in one step. An extension that PHP cannot load stays out, with an `ERROR` that has what PHP said, and the rest is saved. The message says what the project still lacks, or that it has everything. A `php.ini` edited by hand opens the question of the full screen, and `--force` answers it.
- **Another terminal** may change the active PHP while the window is open: phpv saves in the version that the window shows, and says so.
- **A low window** gives way in this order: the text of the row, the header from its last line up, and the tabs. The project, the row of the cursor and the footer always show.
- **Leaving.** `q` and `ctrl+c` ask first only when a change is under way or the user changed something of the proposal. Then the terminal keeps the header as it ended and a last block: `DONE` when the project has everything, `INFO` with what it lacks, or the `ERROR` of the last change. The exit code is 1 when that change failed or no PHP is active, and 0 otherwise: `--check` is the one for CI.

### Choosing PHP

`v` opens the box of PHP in the place of the tabs and the list. It opens by itself when the active PHP does not meet the project, or when none is active, with **the reason** as a warning over it: that this PHP is newer than the project admits, `PHP 8.5 is newer than the project admits.`, when every version that meets it is older; that it is older than the project asks for, when every one is newer; that a package refuses it, with its name and its constraint, when the project itself admits it, and on a faint second line how many more packages refuse it; and that the project does not admit it in any other case.

**The rows** are every minor version, installed or published, newest first. Each has its patch, a note and what Enter does. The patch is the one that would run: the installed one or, when Enter installs or updates it, the latest published. It decides whether the version meets the project.

| State | When | Enter |
|---|---|---|
| `ACTIVE` | It is active | Closes the box |
| `installed` | Its installed patch meets the project, or its latest one does not either | Activates it, as `phpv use` does |
| `will be updated` | Its installed patch does not meet the project, and the latest does | Updates it as `phpv update <minor>` does, and activates it |
| `will be installed` | It is not installed, or it is damaged | Installs it as `phpv install` does, VC++ runtime and all, and activates it |

The note of a version that does not meet the project is `does not meet ^8.3`, or the package that refuses it when the project admits it, in the bad tone. Among the others, it says `the one composer.json sets` on the minor version of the simulated PHP, and otherwise `the lowest it asks for` on the last one, or `the lowest, security only` and `the lowest, no support` when PHP does not support it fully. Any other one says the support of PHP when it is not full: `security only` or `no support`. These are in the warning tone.

**The bottom edge** says how many versions meet the constraint, `4 of 5 meet ^8.3`, or the packages when only they ask for a PHP, and nothing when nobody does.

**The cursor starts** among the versions that meet the project: on the one of the simulated PHP. Otherwise, when the box opened by itself, on the newest one that is installed. Otherwise on the lowest one that PHP still supports, or on the last one. When none meets it, on the active one, or on the first row.

**Below the box,** when the version of the cursor does not meet the project, that `composer install` will refuse it, with the constraint or the package; and always `It changes the PHP of every terminal and the IDE, not only of this project.` The box never stops the user from choosing. The footer says what Enter does, `enter use PHP 8.4`, `enter install and use PHP 8.3`, `enter update and use PHP 8.3` or `enter go on with PHP 8.5`, and what `esc` does: `esc back`, `esc go on with PHP 8.5` in a box that opened by itself, or `esc leave` with no PHP active.

- **With changes that are not saved,** a question comes before another PHP: a yes drops them.
- **The change** shows its bar or its spinner in the state of its row, asks above the footer, and does not offer Composer. When it ends, the box closes, the project is read again with the proposal for the new PHP, and the message says `PHP 8.3.37 installed and active.`, `PHP 8.3.37 updated and active.` or `PHP 8.3.37 active.` When it fails, the box stays, with the `ERROR` and what was done.
- **The published versions** come from the release index, which phpv reads only when the box opens. When it cannot be read, the box has the installed versions and a warning says why there are no others. With `--json`, `notices` has the code `releases_unreadable`. With no installed version either, the command stops with the code `no_versions` before the window opens.

### Without the window

- **With `--yes`,** when the active PHP does not meet the project or none is active, phpv takes the version where the cursor of the box would start. When no version meets the project, it warns and names the constraint; with none active, it stops with code `no_php_for_project` and exit code 1.
- **Otherwise** it never changes the active PHP. When that PHP does not meet the project, phpv prints the header, the warnings and a `→` that says that `phpv sync` offers another one in a terminal and takes one with `--yes`, writes nothing and ends with exit code 1. The same happens with `--yes` when no version meets the project. With no active version, it stops as [`phpv current`](core-and-config.md#phpv-list-and-phpv-current) does, and with none installed, with the code `no_versions`.
- **Then it turns on every extension that it can,** in the settings of the active PHP, after PHP started clean with the new `php.ini`, and finishes a `php.ini` that a failed rename left. What the settings of that version turn off stays off.

```text
  INFO  Turning on 2 extensions in PHP 8.5.

  gd ................................................................ TURNED ON
  intl .............................................................. TURNED ON
  PHP starts with the new php.ini ........................................ DONE

  WARNING  redis does not come in the PHP builds for Windows.
           Its DLL is downloaded from PECL and goes in the ext folder of PHP 8.5:
           https://downloads.php.net/~windows/pecl/releases/redis/

  DONE  2 extensions turned on. The project only lacks redis.
```

- **The other lines of a `WARNING`,** when it has them, are faint and start below its text.
- **A name that PHP could not load** has the state `DOES NOT LOAD`, and a block with the badge `ERROR` says which PHP cannot load it. Two faint lines follow: what PHP said, and that a library that the DLL needs is usually missing and the others stay on. No `DONE` comes after it, and the command ends with exit code 1.
- **An extension without a DLL** has a `WARNING` that says where it comes from: from PECL, with its address, when PECL publishes a DLL of it for Windows; from nowhere, for `pcntl`, `posix`, `sysvmsg` and `sysvsem`, which do not exist on Windows; and for any other name, that phpv does not know it, and to check how it is written.
- **An extension that the settings of the version turn off** has a `WARNING` too, `gd is off in the configuration of PHP 8.5.`, and a `→` with the command that turns it on: `phpv ext enable gd --php 8.5`.
- **The last block** says what the project still lacks, or that it has everything it asks for, which phpv says only when it checked everything and everything is met. When nothing fails and something was left without a check, an `INFO` says that the project has all that phpv could check. When PHP meets everything and only the simulated platform refuses it, the block says that `composer install` will refuse the project, and because of what. It is an `INFO` when nothing was turned on and the project lacks something: `Nothing to turn on. The project only lacks redis.`
- **Nothing to turn on:** no `INFO` at the start. When `config.platform.php` names another minor version, which meets the project, a faint line names the command that changes to it: `phpv use 8.3`, or `phpv install 8.3`.

### `--check`

`phpv sync --check` says whether the project can run, for CI or for a user who only looks ([with extensions that are missing](screens/sync-check.txt), [with a PHP that does not meet it](screens/sync-check-refused.txt)). It asks nothing, writes nothing and does not wait for another phpv.

- **The table** has every extension that the project asks for: first the ones that are not met, then the ones that are on, then the ones that PHP includes, by name in each group. Its second column says what the extension is in that PHP, as `phpv ext list` says it, or the version that is there and the one that is asked for, or that it does not exist on Windows, or that phpv does not know it.
- **The warnings** are the ones of [What this PHP meets](#what-this-php-meets) that no row says.
- **The end:** `DONE` when everything is met, and an `INFO` when nothing fails and something was left without a check, both with exit code 0. An `ERROR` with exit code 1 when only extensions are missing, with their names, when anything else is not met, with how many requirements and which, or when PHP meets everything and `composer install` refuses the project by the simulated platform. A `→` says what to do next.
- **`--json`** prints the document below without the fields of the changes, and `ready`: `true`, `false`, or `null` when something was left without a check.
- **`--force`** with `--check` is bad usage.

### `--json`

The document has these fields first, and then the ones of every command that writes:

```json
{
  "project": "acme/shop-api",
  "php": {
    "requires": "^8.3", "platform": "", "version": "8.5.13", "meets": true,
    "refused_by": [{"package": "acme/old", "requires": "<8.5", "conflicts": ""}]
  },
  "extensions": [
    {"name": "gd", "state": "pending", "required_by": ["composer.json", "phpoffice/phpspreadsheet"]}
  ]
}
```

- `meets` is `null` when phpv cannot read the patch of PHP, and when no package refuses that PHP but the project says nothing about it, or phpv cannot read its constraint. `refused_by` is empty when no package refuses that PHP. Each entry has the constraint that the package asks for in `requires`, or the one that it conflicts with in `conflicts`, and the other one empty.
- `state` is the state before the run: `built_in`, `pending`, `active`, `not_loaded`, `off_in_version` or `missing`.
- `composer` is the version of Composer that answered, or `""`.
- `requirements` has everything that the project asks of the platform, as it was when the run ended. Each one has its `package`, its `constraint`, `conflicts`, which is true when the project refuses the versions that meet it, `required_by`, the `version` of the real PHP, `simulated` and `hidden`, which are what the project tells Composer, and two answers: `install`, whether `composer install` accepts it, and `run`, whether the real PHP meets it. Each is `null` when phpv does not know.
- Each entry of `needs_pecl` has its `source`, `pecl`, `not_on_windows` or `unknown`, and the `url` of its folder in PECL, or `""`.
- `requires` and `platform` are empty when the project does not say. `version` is what the header shows of the active PHP.
- `layer` is the version whose settings the run wrote, like `8.5`.
- `--yes` takes a PHP that meets the project, and the document says the version that the run ended with.

## Every other command

These are the blocks that each command prints. What it does is in [core-and-config.md](core-and-config.md#commands). The parentheses of this table mark what is faint, and phpv does not print them.

| Command | Prints |
|---|---|
| `phpv list` | Topic `PHP` and how many are installed. One leader line per version, newest first: the minor version and its patch, (how many extensions its PHP loads), `ACTIVE`; or, for a damaged one, that it lacks `php.exe` and `PROBLEM`. One line per damaged version with the `phpv install` that repairs it. A faint line with `phpv use` for another installed version, when there is one, and `phpv list --remote`. |
| `phpv list --remote` | Topic `PHP` and the host of the index. One leader line per published version, newest first: the minor version and its latest patch, its support with the day when it ends, `full support until 2027-12-31`, and `ACTIVE`, `INSTALLED`, or `8.4.10 INSTALLED` for an older patch, which adds a line with `phpv update 8.4`. A faint line with the `phpv install` of the newest version that is not installed and still has support. |
| `phpv install` | `INFO` with the patch. Steps: the zip (its size and time), its SHA-256, which is `FAILED` when the zip came whole with another one, the VC++ runtime (its version), `php.ini` (time). `DONE` with the patch. Then, when another version is active, the question whether to use this one from now on, and `DONE` with the version that is active in every terminal. Then the offer of Composer. |
| `phpv use` | `DONE` with the patch that is active now, and a faint line that says it is for every terminal, the IDE and Composer. |
| `phpv update` | `INFO`. One line per version, oldest first, which is the order it updates them in: `8.5.13 → 8.5.14 UPDATED`, `(8.4.28) UP TO DATE`, `(8.4.28) KEPT` or `(8.4.28) FAILED`, and one for Composer, whose version shows when it changed. After them, a `WARNING` for each version kept and an `ERROR` for each one that failed, with its `→`. `DONE` with how many updates it installed, or that everything is up to date. |
| `phpv uninstall` | `DONE`, and a faint line with the layer file that stays. |
| `phpv uninstall composer` | `DONE` with how many global packages left with Composer, a faint line with the files that stayed, when one did, and a faint line with `phpv install composer`. |
| `phpv install composer` | `INFO`. Steps: `composer.phar` with its release (its size and time), its SHA-256. `DONE` with the version, which says that `composer` works now. |
| `phpv ext list [text]` | Topic `EXTENSIONS`: how many rows, and how many each version loads, newest first; with a text, how many rows hold it, of how many, and the text. The table: one row per extension, one column per version, oldest first, with its [state](core-and-config.md#extensions) in lower case and its tone. A `WARNING` for each extension that does not load in some version, with its `→`. A faint line with `phpv ext list pdo` and `phpv ext enable soap`. |
| `phpv ext enable`, `disable` | `INFO` with what it does and where: every version, or only one. One line per name: `TURNED ON`, `TURNED OFF`, `(ALREADY ACTIVE)` or `(ALREADY SO)`. A name that leaves the version layer, because the global layer already gives what was asked, says what was asked: `TURNED ON` or `TURNED OFF`. One line per `php.ini`, with its time. |
| `phpv ini set`, `unset` | The same, with the old value, `→` and the new one, and `DONE`. `phpv ini unset` gives the word `removed` in place of the new one. |
| `phpv ini get` | Two leader lines: the directive with its value, and who sets it: `PHP 8.5`, with the file of its layer from the phpv folder, `config\8.5.toml`; every version, with `config\global.toml`; or `PHP 8.5` by default, with no file. |
| `phpv ini list` | Topic `SETTINGS`: how many directives; with a text, how many hold it, of how many, and the text. The table: one row per directive, one column per version, oldest first, with the value that its PHP uses, or `does not exist`, faint. A `■` in the accent tone before a value that the user set, which is strong. Below the table, when a cell has `■`, a faint line that says what `■` means. A faint line with `phpv ini set memory_limit 256M`. |
| `phpv ini path` | Topic `SETTINGS` with the phpv folder. One leader line per file, from that folder: your settings for every version and, for the active version or the `--php` version, your settings for it and the `php.ini` that its PHP reads. |
| `phpv ini edit` | `INFO`, before the text editor opens: a copy of your settings opens in Notepad, or in the text editor of `EDITOR`. With Notepad, the question whether the copy is saved. The step that checks the copy, one line per `php.ini` with its time, and `DONE` with how many versions took the settings. |
| `phpv ini import` | `INFO`. One leader line per version, oldest first: the names that moved into its settings and `DONE`, or `(without hand edits)` and `(SKIPPED)`. A `WARNING` for each entry left out. `DONE` with how many moved, and to the settings of which versions. A faint line per backup of a `php.ini`, with its path from the phpv folder. |
| `phpv setup` | `INFO`. One line per thing it sets: the `PATH`, `PHPV_HOME`, the launcher when Composer is installed, with `DONE` or `(ALREADY SO)`. One `WARNING` for each thing left to the user. `DONE`, which asks for a new terminal when the `PATH` changed. |
| `phpv self-update` | One step for the download, and `DONE` with both versions, or that this one is the newest. |

- **The question of `phpv install`** is new. Its answer is the field `activated` of the document, which is also true when the first version became active. A step that does not run, as when the version is installed already, prints no line.
- **`--json` keeps the order and the content it has:** `phpv list --remote` gives every version, in ascending order.

### phpv doctor

Topic `DOCTOR`. One leader line per check, below the title of its section, with a short datum and `OK`, `PROBLEM` or `(SKIPPED)`:

| Section | Checks, with the name each one prints |
|---|---|
| Terminal | `php_in_path` PHP, `composer_in_path` Composer, `launcher` Composer's launcher |
| This machine | `versions` the versions of PHP, `vc_runtime` Visual C++ Redistributable, `home_access` the phpv folder |
| php.ini | `php_ini_read` the one PHP reads, `php_ini_current` up to date with your settings, `php_ini_edited` hand edits |

The datum says in a few words what the check found, like `phpv\current\php.exe` or `another PHP first`. For a skipped check it says why. Its words take 30 columns at most, a path aside.

After the sections, `DONE` says that everything is fine, or a badge in the colors of `ERROR` has the number of problems, and each problem follows as a finding. A PHP or a Composer that comes first in the `PATH` is named with the program that brought it, XAMPP, Laragon or WampServer, when its folder has that name. `home_access` has one step for each of its two commands.

The order of the checks in `--json`, and all it holds, stays: its messages and its hints are texts of their own.

### Help

`phpv help`, `phpv --help` and `phpv` without a terminal print [one screen](screens/help.txt): phpv with its version and what it is for, `phpv` alone, which opens the full screen, and every command in five groups: your project, versions, extensions, settings and this machine. The commands of `ext` and of `ini` have a line each. The text of a line is the one that the help of its group prints. The help of a command keeps its usage, its flags and its long text, with the titles and the names in the strong tone.

### Errors

```text
  ERROR  PHP 8.3 is not installed.

  → Install it with phpv install 8.3
```

- **`phpv install` of a version that nobody publishes** names the ones to choose from, newest first, and counts the ones without support: `Published: 8.6, 8.5, 8.4, 8.3, 8.2 and another 6 without support`.
- An error that ends a command is one block on stderr: the message after the badge, and the hint after `→`. `--verbose` adds the chain of the error, in English, in a faint line, and so it does for a check of `phpv doctor` that could not run.
- A command that phpv does not have, and that is one or two letters away from one it has, gets that one as its hint: `Did you mean phpv install?`
- The launcher of Composer prints its own errors the same way.

## The full screen

`phpv` with no arguments opens one screen that takes the whole terminal, and gives it back as it was when the user leaves. It manages PHP on this machine and never reads the folder that it opens in ([D5](core-and-config.md#d5-one-full-screen-manages-php-in-any-folder)). It does what the commands do, through the same use cases. Its drawings are in [screens](screens), from `screen-versions` to `screen-diagnosis`; the ones of the parts that are not built yet wait in [docs/plans/screens](../plans/screens).

```text
   PHPV                                                       active PHP 8.5.13

  1 Versions   2 Extensions   3 Settings   4 Composer   5 Diagnosis
  ══════════
```

- **Opening.** It needs a terminal on stdin and on stdout, and no `--json`; `phpv` alone prints the help otherwise. It always opens on Versions.
- **The header** has the active PHP: its patch, its minor version when it is damaged, or that none is active.
- **Tabs.** `tab` and `shift+tab` go around, and `1` to `5` go to one. A tab reads what it shows the first time it opens, behind a spinner, and again, when it shows, after a change that touches it. While it reads again it keeps what it had. A tab that cannot read shows the error with its hint in the place of what it has, the other tabs work, and it reads again each time the user comes back to it.
- **Typing.** While the user types in a search or in a cell, every key but `ctrl+c` belongs to the text, the numbers, `q` and `?` included.
- **The footer** has the keys of the tab, and `?` shows all of them. `q` leaves, and `ctrl+c` leaves at once. With changes that wait for `ctrl+s`, `q` asks first, and a yes drops them.
- **Messages.** The result of an action shows above the footer until the next key, which does its work too. It is the last block that its command prints, with its badge. An error shows its message and the hint of its command; only Extensions and Settings have [hints of their own](core-and-config.md#terminal-ui), since a user who leaves the screen to follow one would lose their changes. A question of yes or no shows there as well, with its two keys after it, `y yes` and `n no`, or the letters of the language, and takes only those and `esc` for no. One at a time: what a change asks waits until the question that is open has its answer, and so does a message. A message that comes while another one shows takes its place, but the reason why something could not be read again waits for the next key, so the result of the change is read first.
- **One change at a time.** While phpv installs, updates or writes, the changes that `ctrl+s` applies included, its row shows the bar with its percentage in the place of the state, or the spinner when there is nothing to measure, the user can look at the other tabs, and the keys that change something do nothing. `q` then asks first: leaving stops the work, which leaves nothing half done, as a command that the user stops.
- **The mouse.** A step of the wheel does what three presses of `↑` or `↓` do, also while the user types in a search; with a question open or while a value is edited it does nothing. Clicks do nothing. The screen reads the mouse, so the terminal selects text with Shift, and the list of `?` says so.
- **Size.** It takes the whole terminal, and a resize lays it out again: its lines and its columns take what there is. From 80 columns and 24 rows on, nothing is cut but a value longer than the room of its column. Rows scroll when they do not fit, and so do Diagnosis and the list of `?`. A narrower terminal cuts cells with `…`, the widest first. In a lower one, the text of the row of the cursor goes first, and then the rows scroll.
- **Writing.** The screen writes no file itself. It calls the use cases of each feature.

### Its lists

The tabs share one list ([D19](core-and-config.md#d19-every-list-is-whole-and-can-be-searched)):

- **What shows,** from the top: the line of the search, when the list has one; the titles of the columns, faint; the rows, under the title of their section when there are sections; an empty line, and the text of the row of the cursor, faint, in one line or two. A message takes the place of that text, and a question goes below it.
- **The cursor** is always on a row, and never on a title. `↑` and `↓` move it by one, `pgup` and `pgdown` by a page, and `home` and `end` to the first and the last row. It does not go around. When the rows change, it stays on its own; when that one is gone, it stays on the one that took its place.
- **The columns** are laid out with every row, the ones out of sight and the ones that the search hides too, so nothing moves when the user searches or scrolls.
- **The search.** `/` starts it. It keeps the rows whose name holds the text, whatever its case and its accents, and moves the cursor to the first one. `enter` keeps it and `esc` clears it. The right of its line has the total of the list or, with a text, how many rows are left, of how many, and that `esc` clears it. Without any row, a faint line names the text.

### Versions

One row per version, newest first: every published one and every installed one, with the patch, the support with the day when it ends, and the state.

| State | Tone | Mark | When |
|---|---|---|---|
| `ACTIVE` | Good | `●` | Every terminal runs it |
| `ACTIVE, 8.5.14 is out` | Good, and Warning after the comma | `●` | It is active, and there is a newer patch |
| `installed` | Accent | `●` | It is installed and up to date |
| `8.4.29 is out` | Warning | `●` | It is installed, and there is a newer patch |
| `PROBLEM` | Bad | `!` | It is [damaged](core-and-config.md#installed-versions). Its patch is the one that the repair would put |
| `can be installed` | Faint | `○` | It is not installed |

- **The support** is `full until 2027-12-31`, `security only until 2027-12-31`, in the warning tone, or `none`, faint. Without the day, it says only the kind, and without an answer of php.net it is empty.
- **The text of a row** says until when PHP gives that version full support and security fixes, or when they ended; for a damaged one, that it lacks `php.exe` and that Enter repairs it. A row whose dates are not known has no text.

| Key | What it does |
|---|---|
| Enter | Activates an installed version, repairs a damaged one, or installs one and then asks whether to use it from now on. The footer says which. On the active version it does nothing, and the footer does not have it |
| `u` | Updates every version and Composer, as `phpv update` does. A `php.ini` edited by hand opens the same question as [a save](#extensions-and-settings) |
| `x` | Removes it, after a question. The active version cannot be removed, and the message says so: phpv asks the machine which one it is, and not the list, which another terminal may have left behind |

What a command asks, like installing the VC++ runtime, the screen asks too, but for the offer of Composer, which has its tab. A version that is removed takes with it the changes of its column that wait for `ctrl+s`; the others stay. When the published versions cannot be read, the tab has the installed ones and says why.

### Extensions and Settings

Two tabs with the rules of [Terminal UI](core-and-config.md#terminal-ui): everything that each PHP has, with what it uses, and the changes that wait for `ctrl+s`.

```text
  Scope   ○ Every version   ○ 8.4   ● 8.5
  / limit                                                 5 of 251  esc clears
      directive                          in PHP 8.5  set by
    Resource Limits
    ■ memory_limit                       removed     not saved
      max_memory_limit                   -1          PHP
```

- **The scope** has its line over the search, the same in both tabs: every version, and then the installed ones, oldest first. `→` and `←` go to the next one and the one before, without going around. A line that does not fit shows the versions around the chosen one, which is always whole, with `…` where it goes on.
- **The columns** are the name, what PHP uses, and a third one: in every version, which ones have something else, `512M in PHP 8.5`; in one version, who sets it, `you, every version`, `you, only PHP 8.5` or `PHP`, faint. In Settings a value too long for its column ends in `…`, and gives way before any name does.
- **Settings** has the sections of the manual, with the directives in its order, and a last one for the ones without a section.
- **The text of a row** is its name and the line of the manual, `memory_limit: ` and what it does. A row without a line has no text.

| Extension | Tone | Mark |
|---|---|---|
| `built in` | Good | `●` |
| `on` | Accent | `■` |
| `off`, `does not exist` | Faint | `□` |
| `does not load` | Bad | `!` |
| `missing` | Warning | `!` |

A directive that the user set in the scope has `■`, in the accent tone, and any other one has no mark.

| Key | What it does |
|---|---|
| `space` | In Extensions, asks for the other state, `turns on` or `turns off`. Again, it drops the change |
| Enter | In Settings, edits the value in its cell. Enter keeps what is typed, and `esc` drops it |
| `delete` | In Settings, drops an edit that is not saved or, with none, removes what the user set in the scope |
| `ctrl+s` | Saves the changes of both tabs and of every scope |
| `esc` | Closes the editor, then the search, and then drops every change |

- **A row that changed** has its new state or its new value in the good tone, the mark that it will have once saved, and `not saved`, in the warning tone, in its third column.
- **The editor** takes the third column too, and a value longer than that shows the part around the caret, with `…` where it goes on.
- **How many changes wait** is in the footer, `ctrl+s save 2`, and in the question that `q` asks.
- **After a read,** the cursor stays on its row, and a change that is already saved does not wait any more. A `php.ini` that is behind gets a `WARNING` that names its version and says that `ctrl+s` brings it up to date.
- **A `php.ini` edited by hand** opens a question of yes or no when the user saves ([D26](core-and-config.md#d26-la-pantalla-pregunta-antes-de-pisar-un-phpini-editado-a-mano)): it names the versions, says that a copy stays, and that `phpv ini import` keeps those edits. A yes saves, and the message has the path of each copy. A no writes nothing, and the changes still wait.

### Composer

A list with a search and two sections ([D5](core-and-config.md#d5-one-full-screen-manages-php-in-any-folder)): Composer, with one row, and its [global packages](core-and-config.md#global-packages), one per row, or `none yet`. Each has its version. The right of the search has how many global packages there are.

- **The state of Composer** is `up to date`, in the good tone, `2.11.5 is out`, in the warning tone, or `can be installed`, faint, and empty when the latest release cannot be read.
- **The text of the row** of Composer has its version and the PHP that it runs with or, when it is not installed, where it is downloaded from. The one of a package has its description and its commands, as Composer wrote them on the disk. None of that text is trusted: phpv takes out what a terminal would take as an order.
- **The state of a package** is the spinner while Composer looks for new versions, then `up to date`, in the good tone, or `2.1.32 is out`, in the warning tone, and empty when Composer cannot tell. The tab does not wait for it.
- **A PHP too old.** When the active PHP is below the one that the global packages ask for, their commands do not start. A `WARNING` with both versions, and the way to take the packages to that PHP, takes the place of the text of every row.
- **While Composer works,** the row says `updating`, `removing` or `adding`, and its text says what Composer does, with which PHP, and the last line that it said. `q` asks whether to leave when Composer ends: phpv never stops it halfway.
- **What cannot be read** is a message above the footer, and the tab shows the rest.

| Key | What it does |
|---|---|
| Enter | Installs Composer when it is missing |
| `u` | Updates Composer or the package. It asks first when the new version is not one that `composer.json` asks for |
| `x` | Removes the package or, on the row of Composer, Composer with its global packages, after a question that says so |
| `a` | Opens the box that adds a global package |

- **The box** searches packagist.org while the user types, and shows each package with its downloads and its description, or that it is already a global one. The arrows and the wheel move its cursor, Enter adds the package, and `esc` closes the box; every other key is text. It goes under the list, which gives way when both do not fit.

### Diagnosis

The sections of [`phpv doctor`](#phpv-doctor), without its opening line and without the count and the blocks of its problems. Below them, each problem is one `→` with its way out: the command that solves it, or the tab that does. With no problem, the last block of `phpv doctor` goes there. It runs when the tab opens, and `r` runs it again: the tab then shows the spinner and not what it had, which the user may have just fixed. When lines are out of sight, the arrows and the wheel move them, and the footer starts with `↑↓ move`. The tab fixes nothing.

## Testing

- **The approved screens** are compared with the output, as [Approved screens](#approved-screens) says.
- **Golden files** hold the printed output of each command in English, with color and without it, and the boxes and the tabs at 80 columns. Tests print the same in narrower and wider terminals, and in one that changes size. One more set in Spanish covers the widest texts.
- **A test reads the table of [Symbols](#symbols),** and then every text of the translation files and every string of the code: a symbol that is not in the table fails. Another one lays out the leader lines of every language in their 79 columns.
- **The constraints** have a table of cases with the result that Composer gives, read from its parser, and a fuzz test.
- **The boxes and the screen** are driven with teatest, by keys.

## Acceptance tests

- [ ] In a Laravel project, `phpv sync` shows the PHP it asks for, lets the user choose its extensions, and `composer check-platform-reqs` passes after it, PECL extensions aside.
- [ ] In a project whose `composer.json` asks for `^8.3`, with PHP 8.5 active, `v` installs 8.3 and makes it active, and the extensions follow.
- [ ] In a project that asks for `<8.5`, with PHP 8.5 active, `phpv sync` offers the newest installed version that meets it.
- [ ] `phpv sync | more`, and `phpv sync` in CI, print whole lines with no color and wait for no answer.
- [ ] `phpv` opens the same screen on Versions in any folder, and each tab does what its commands do.
- [ ] Every command reads well in Windows Terminal and in the classic console, with a dark and with a light theme.
