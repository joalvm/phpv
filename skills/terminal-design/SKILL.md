---
name: terminal-design
description: How everything phpv shows in the terminal keeps one look, with the closed set of blocks, states, symbols and tones, which one fits each message, the words of a text, who draws, and the proof that an output follows the design. Use when adding or changing what a command prints or asks, an error, the help, a box to choose in, or a tab of the full screen, when writing or translating their texts, and when planning or reviewing such a change.
---

# Terminal design

phpv reads as one program because its look is a **closed set**: a few blocks, states, symbols and tones, and every command composes its output with them. `docs/specs/terminal.md` owns the set, the samples and the reasons. This skill says how to compose with it, and how to prove that the result follows it.

## Steps

1. **Find the sample.** Open the spec at the section of what you are changing: "The look" always, and then "Questions", "phpv sync", "Every other command", "Errors" or "The full screen". A sample there is the contract: its layout, its words and their order.
2. **Without a sample, design first.** Write it as the spec does: the exact text, in 79 columns, with data that looks real, for the case that goes well, the one that fails and the one that has nothing to do. The owner approves it, and it enters the spec before the code. The same holds for a task that asks for something else than the sample says.
3. **Name the block of each line** with the table below. A line that fits no row says two things, or says nothing: split it or drop it.
4. **Write the texts** in every language, as "Words" says.
5. **Prove it,** as "Proof" says.

The change is done when every line of its output has its row in the table, and every point of "Proof" holds.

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
- A command is whole, so it can be copied: `phpv use 8.4`, with a version that the user really has.
- A sentence starts with a capital letter. The text of a badge ends with a period. A label, a state and a `→` do not.
- Spanish is the neutral one of Latin America, and speaks to the user as `tú`: `Ejecuta`, `Abre`. It runs longer than English, so write a label that fits its line in both.
- Where texts live, and how they take a number or a value, is in the skill `go-code-style`, "User-facing text".

## Who draws

- **`internal/console` draws what a command prints.** A command says what each line is, and `console` decides columns, dots, tones and streams. When it lacks something that the spec has, add it there, with its golden file, for every command.
- **The boxes and the full screen** are drawn by the packages that the skill `go-architecture` names, with the same tones, symbols and states. A key does the same thing in all of them, as "A box" and "The full screen" of the spec say.
- **The document of `--json` is an API,** apart from the look: a change of the look leaves it byte by byte as it was, and a new datum is a new field.

## What the owner decides

A new badge, state, symbol, tone, kind of block or key, and a new use for one that exists. Bring the sample with it and the sample without it. When the owner agrees, it enters the spec first, and then the code.

## Proof

- **Golden files** of the output, in English and in Spanish, with color and without it: when it goes well, when a part fails, and when there is nothing to do. Read each golden beside the sample of the spec, column by column.
- **Seen in a terminal.** Build phpv and run the command with `PHPV_HOME` in a throwaway folder, in a window of 80 columns. Tests do not see an ugly screen: you do.
- **Read without color,** with `NO_COLOR=1`: every line still says everything, because a word goes with each tone.
- **Read by a program.** With stdout in a file or a pipe, it has whole lines, no escape sequence, and no question that waits. With `--json`, only the document.
- **Shown in the pull request:** the output before and after, in a text block.

Some rules check themselves. A finding means that the output left the design: change the output, or take the design to the owner. The check stays as it is.

| Rule | Checked by |
|---|---|
| Only `internal/console` holds an escape sequence | `internal/conventions` |
| Every symbol, in the code and in the translation files, is in the table of the spec | `internal/conventions`, which reads that table |
| Only `console` writes to the terminal | `forbidigo` |
| Bubble Tea and Lip Gloss stay in the packages that draw screens | `depguard` |
| Every language has every text, with the same arguments | The tests of `internal/i18n` |
