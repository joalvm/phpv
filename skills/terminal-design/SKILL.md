---
name: terminal-design
description: The design the owner approved for everything phpv shows in the terminal, printed literally, screen by screen, with the test that compares each one, and the closed set of blocks, states, symbols, tones and words for what has no screen. Use when adding or changing what a command prints or asks, an error, the help, a box to choose in, or a tab of the full screen, when writing or translating their texts, and when planning or reviewing such a change.
---

# Terminal design

The owner drew phpv and approved it, screen by screen. Those drawings are in `docs/specs/screens`, and phpv prints them **literally**: the same words, order, states, tones, columns and empty lines. Your work is to reach the drawing, and the design is already decided.

What has no drawing takes its look from a **closed set** of blocks, states, symbols and tones, which `docs/specs/terminal.md` owns with its reasons.

## Steps

1. **Find the screen.** List `docs/specs/screens`, and open every file of what you are changing, with its tones. "Approved screens" of `docs/specs/terminal.md` says how to read one. Then read the sections of that spec about it: "The look" always, and "Questions", "phpv sync", "Every other command", "Errors" or "The full screen".
2. **Write its test first.** `consoletest.Screen(t, "<name>", output)` compares what phpv prints, in Spanish and with color, with the file. Give the command the data of the drawing, and see the test red.
3. **Change the code until it is equal.** A text, a helper of `internal/console`, an older test or a golden file that says something else is what changes. A helper that cannot draw the screen gets what it lacks, for every command.
4. **For what has no screen,** like an error or a case that went another way, take the closest screen: its blocks, its words, its tones. Name the block of each line with the table below. A line that fits no row says two things, or says nothing: split it or drop it.
5. **Write the texts** in every language, as "Words" says. Spanish is the text of the drawing, letter by letter, and English is its translation, line by line.
6. **Prove it,** as "Proof" says.

The change is done when every screen of what you touched is equal to the output, every line without a screen has its row in the table, and every point of "Proof" holds.

**The design does not fit?** A drawing that clashes with the spec, with another drawing or with what the command can know goes to the owner, with the drawing and the output side by side. Until they answer, the output follows the drawing. A preference, like a clearer word or a tidier order, is not a clash: print the drawing.

## Which block

| The line says | Block | Where |
|---|---|---|
| What a command that only reads is about | Topic badge | First, once |
| What a command that changes something is doing | `INFO` | First, before its steps |
| One fact, or one step that ended | Leader line | Facts are nouns, `Active PHP`. Steps are verbs, `Download the zip`. |
| The same facts of many things, to compare | Table | From three columns on. With two, leader lines. |
| It went on, and something needs a look | `WARNING` | After the lines it is about |
| One part failed, and the command went on | `ERROR` in the report | After the lines it is about |
| It ended well, or had nothing to do | `DONE` | Last badge, once. An error that ends the command takes its place. |
| One problem of a report, with its fix | Finding: title in strong, what was found, a `→` for each step | Below the badge that counts them |
| What to do next | `→` | Right below its `WARNING` or `ERROR`, or last of all |
| What helps and nobody needs | Faint detail | Below the badge it explains |

- **A report reads downwards:** what it is about, how each part ended, what needs a look, how it ended, what to do next.
- **A step prints when it ends,** so a command that stops halfway leaves on screen what it did.
- **A badge opens one sentence,** two at most. `DONE` gives the datum, `PHP 8.6.0 installed.`, because the badge already says that it went well.
- **A `WARNING` or an `ERROR` gives its cause and its way out:** what happened, with its name or its path, and a `→` with the command that fixes it.
- **A state comes from the table of "States"** in the spec, with its tone and its word in each language. A step that has no state of its own there is `DONE`.

## Words

- Plain and short, for someone who does not know phpv inside: what happened, then what to do. The tone is calm: no exclamation mark, no joke, no apology.
- A thing keeps one name everywhere, the one of the glossary of `docs/specs/core-and-config.md`.
- A command is whole, so it can be copied, and its text has it between backticks, which keep it in one line: `phpv use 8.4`, with a version that the user really has.
- A sentence starts with a capital letter. The text of a badge ends with a period, but for the one of a topic, which is a title. A label, a state and a `→` have none.
- Spanish is the neutral one of Latin America, and speaks to the user as `tú`: `Ejecuta`, `Abre`. It runs longer than English, so write a label that fits its line in both.
- Where texts live, and how they take a number or a value, is in the skill `go-code-style`, "User-facing text".

## Who draws

- **`internal/console` draws what a command prints.** A command says what each line is, and `console` decides columns, dots, tones and streams. When it lacks something that a screen or the spec has, add it there, with its golden file, for every command.
- **Everything follows the terminal.** No line, column or box has a width of its own: `console.LineWidth` says how many columns a line fills, asked again at each block and at each resize, and "The width" of the spec says who takes the room that is left. The 79 columns of a drawing are those of a terminal of 80, not a limit.
- **The boxes and the full screen** are drawn by the packages that the skill `go-architecture` names, with the same tones, symbols and states. A key does the same thing in all of them, as "A box" and "The full screen" of the spec say.
- **The document of `--json` is an API,** apart from the look: a change of the look leaves it byte by byte as it was, and a new datum is a new field.

## What the owner decides

- **Every file of `docs/specs/screens`.** A screen changes when the owner approves another drawing, and it never changes to make a test pass.
- **A new kind of output,** like a command or a tab without a screen. Draw it first: the exact text, in 79 columns, with data that looks real, for the case that goes well, the one that fails and the one that has nothing to do.
- **A new badge, state, symbol, tone, kind of block or key,** and a new use for one that exists. Bring the drawing with it and the drawing without it.

What the owner approves enters `docs/specs/screens` and the spec first, and then the code.

## Proof

- **Equal to the approved screen,** text and tones, with a test for each one that you print. Only the numbers and the times of a run may differ.
- **Golden files** of the output, as the skill `go-testing` shares them out: when it goes well, when a part fails, and when there is nothing to do, in English and without color; and the fullest scene of the command in Spanish, and with color. Read each golden beside the closest screen, column by column.
- **Seen in a terminal.** Build phpv and run the command with `PHPV_HOME` in a throwaway folder, in windows of 80, 50 and 160 columns, and change the size while a box or the full screen is open. Tests do not see an ugly screen: you do.
- **Read without color,** with `NO_COLOR=1`: every line still says everything, because a word goes with each tone.
- **Read by a program.** With stdout in a file or a pipe, it has whole lines, no escape sequence, and no question that waits. With `--json`, only the document.
- **Shown in the pull request:** the output before and after, in a text block.

Some rules check themselves. A finding means that the output left the design: change the output, or take the design to the owner. The check stays as it is.

| Rule | Checked by |
|---|---|
| The output is equal to the approved screen | `consoletest.Screen`, in the tests of each command |
| Every approved screen has that test, and is well formed | `internal/conventions` |
| The badges and the states, and their words, are those of the spec | `internal/conventions`, which reads its tables |
| Only `internal/console` holds an escape sequence | `internal/conventions` |
| Every symbol, in the code and in the translation files, is in the table of the spec | `internal/conventions`, which reads that table |
| Only `console` writes to the terminal | `forbidigo` |
| Bubble Tea and Lip Gloss stay in the packages that draw screens | `depguard` |
| A text has no letter that its language does not write | `internal/conventions` |
| Every language has every text, with the same arguments | The tests of `internal/i18n` |
