---
name: plan-writing
description: A plan for an already-decided part, written for an executor agent that was not in the conversation, saying what to build, precise enough that no sentence allows two builds, and never how; libraries before code, tasks with a check block that fails today, the index kept current, and the close that deletes the built plan. Use when writing, splitting or reshaping a plan, when reviewing a built part, and when closing its plan.
---

# Writing a plan

A plan says **what** to build; the skills say **how**. It is written for an agent that was not in the conversation: everything it needs is in the plan or in a file the plan names. Detailed means precise about the what, its contracts, behaviors and attacks, and never the code or the edits of each file.

There are two roles:

- **Orchestrator.** Writes the plan, gets ready the skills the part follows, indexes it, reviews the built part and closes the plan. It is the only one that writes skills, `AGENTS.md`, specs and other documentation.
- **Executor.** Builds the plan one task at a time, with the `plan-execution` skill. Writes the code and the tests, marks its tasks and notes its debts in the plan.

This skill orders a part whose value is already decided. If the part's value is in doubt, or a decision of the owner is missing, like a name or a scope, ask before writing.

## Steps

1. **Anchor the current state.** Search first, then open only what the plan cites: the code, the skills and the specs the part touches. The code wins over a spec or a plan that says otherwise: the plan points out the clash, and the owner chooses. A gap the spec leaves, like an exit code or an edge case, the orchestrator settles in the spec before the plan and names in its report to the owner, so the executor never guesses it; a change to a decision or to the scope waits for the owner.
2. **Name the pain, the gain and the limit.** What is missing today, what phpv can do when the part is done, and what stays out, with the part that brings it. What is planned for later does not justify work today.
3. **Libraries before code.** A required section, before the first task. For each piece: candidate, decision and reason. Every candidate that goes in carries its exact version, its license and its publish date, read from `proxy.golang.org` or `pkg.go.dev` at that moment. The version is the latest stable one: phpv keeps Go and its dependencies current. A version with no release in twelve months, or a pre-release, goes in only with a written reason. Writing the piece by hand needs the same justification as adding a dependency: a big library for a small part loses to own code.
4. **Place each piece.** Each piece names its package and its file according to the `go-architecture` skill, and its responsibility in one sentence.
5. **Justify what is new.** A new package, dependency or shared type names the consumer in this part that asks for it.
6. **Get the skills and specs ready.** Before the executor starts, every rule the part follows is in its skill, and every decision is in its spec. The plan names the skill and the spec, and does not copy the rule. A part that prints or draws something has its approved screens in `docs/specs/screens` first, and each task names the ones it must reproduce and their tests.
7. **Split into tasks**, with the shape below.
8. **Read it cold.** Read each task as the executor will, with only the plan and the files it names. Where a sentence allows two builds, decide it, or say in one line that the choice is the executor's and what it must still meet. Where a name has nothing to point at, anchor it or give it to a task that creates it.
9. **See every check red.** By hand, with an `ls` or a search per line. A line that is green on the day it is written checks the past: rewrite it or delete it.
10. **Index the part.** Add it to `docs/plans/README.md`, with its plan, what it delivers, its prerequisites and its status.

The plan is ready when every task has goal, delivery, tests, do not, close and a whole red `check` block; a cold read finds no sentence that allows two builds; the libraries section decides every piece; the skills hold the part's rules; and the index lists it.

## What it carries

The plan carries the goal, the scope, the behavior and its rules, and the CLI contract of every command it adds or changes: name, arguments, flags, text and `--json` output, exit codes, and the message keys, each with what it tells the user; the executor writes their texts in every language. It also carries the new pieces with their name, package, file and responsibility, the attacks the tests make, the checks that run, and when each task ends. It names the files the executor follows: a skill, a spec, a type or a script.

### Without ambiguity

An executor fills every gap of a plan with a guess, and a guess in a contract is a hallucination that compiles. Each of these closes one kind of gap:

- **Anchored names.** Every package, file, type, function, command, flag, message key and error code the plan names exists today, found by a search, or is born in a task of this plan. A name that is neither invites the executor to invent what it means.
- **Observable behavior.** A rule says what goes in and what comes out: the text, the `--json` document, the exit code, the files written. Each edge has its outcome: an empty input, a missing file, a second writer, a value with spaces or letters beyond ASCII. An error is its code, its message key and its exit code.
- **Closed decisions.** A contract holds no open word, like "maybe", "if needed", "for example", "etc.", "or similar" or "as appropriate". Where a choice is the executor's, one line says so, with what the choice must still meet.
- **One word, one meaning.** A term keeps the meaning that the spec's glossary gives it, and the same name all through the plan: the global layer, a version layer and the base stay three things.
- **Sourced facts.** A behavior of PHP, Windows or a library that the plan relies on carries its source: the documentation, or the command that showed it, with the version and the date. A library function names its package at the version the plan pins. What nobody checked goes in as a question the executor answers first, never as a fact.
- **Labeled examples.** A sample of output says whether it is the exact contract or an illustration.

The executor writes everything else with the skills: the code of the types, the functions and the tests, every edit of every file, and every text, like the translation files, the log lines or the commit messages. A plan that brings them ready-made takes from the executor the decision that is theirs, and ages with the first change to the code.

A plan never asks the executor to change a skill, `AGENTS.md`, a spec or other documentation: that belongs to the orchestrator, before or after the part.

## Shape

- **File.** `docs/plans/NN-topic.md`, where `NN` is the part's number in the index.
- **Header.** Goal; architecture, in bullets; technologies, with their version; specification, with the skills and specs the executor reads; global constraints, like the commands, the commits, the push and what waits for another part; the libraries section; and the table of pieces, with their package and what they do.
- **Tasks.** The title is exact: `### [ ] Task N: what it delivers`. The executor marks it `[x]`, lowercase, so a search for `[x]` or `[ ]` finds every done or pending task. The title is the mark, with no other checklist.
- **Size.** Four to six tasks of new work, and each task is one commit. More than six are two plans. A task that pays the debt of an earlier plan does not count toward the ceiling.
- **Debts.** The plan ends in `## Debts`, empty when written: there the executor notes what it finds outside the scope.

Each task reads without jumping to another:

- **Goal:** what can be done when it ends that could not before.
- **Delivery:** the pieces, with their package, file and responsibility, and the contract they meet.
- **Tests:** the attacks that prove it, written as behaviors.
- **Do not:** what is one step away and belongs to another task or part.
- **Close:** the checks from `AGENTS.md` that run when it ends: the touched checks of its packages, and anything more that only this task can prove. The full checks and the real end-to-end tests wait for the review of the part (`plan-execution` skill). Check that each command exists before writing it: a command that does not exist is a false close.
- **Check:** one block, with the shape below.

## `check` block

It is what a third party verifies without reading the diff. It goes in a code block with the language `check`, one verification per line, with seven verbs; no line runs anything.

| Verb | Verifies |
|---|---|
| `file` | The path exists |
| `no-file` | The path no longer exists |
| `contains` | The file holds the literal |
| `absent` | The file exists and no longer holds the literal |
| `matches` | Something under the path matches the expression |
| `no-match` | The path exists and nothing under it matches the expression |
| `tested` | The Go file has its test file beside it: `x.go` has `x_test.go` |

- A line is `verb path [value]`. The path is relative to the repository root and has no spaces. A literal goes in quotes (`"text"`), an expression between slashes and without flags (`/text/`), and `#` starts a comment. `matches` and `no-match` read each file line by line, so `^` and `$` anchor to a line.
- Every file the task creates that the `go-testing` skill tests in its own file carries a `tested` line. A file tested through another one, like a file of plain types, does not: coverage covers it.
- A `tested` line for a file that already has its test is green from the start: a task that adds functions to an existing file checks them with `matches`.
- What does not fit in seven verbs is a test, not a check.
- A task whose block cannot be written without inventing paths is not designed yet.

## Solution ladder

Climb one rung only when the one below is not enough:

1. A local, reversible change.
2. A split along a real responsibility: a new file in the same package.
3. An extracted piece with a clear owner.
4. A new package, shared type or dependency.

## Reviewing a built part

When the executor delivers the part:

1. Every task is marked, and every line of its `check` block, verified by hand, is green.
2. Read the diff of each commit against its task: its delivery, its do not and its tests.
3. Run the full checks of `AGENTS.md` once, and the real end-to-end tests of what the part changed.
4. Fix what the review changes in its owner: you change the skill or the spec, and the executor changes the code, with a debt task in the plan.

## Closing a plan

A built plan does not stay in the repository: what matters is already in the code, the tests and the history, and an old plan is noise someone reads to learn that it does not apply. With the part reviewed and approved by the owner, the close is the last commit of the part's own pull request, before its merge; it never opens a pull request of its own. A debt that needs a code fix is fixed in that same pull request, before the close:

1. Move every open debt of the plan, and every piece the plan leaves for later, to its owner, in one line: to the index entry of the part that builds it or, if it waits for its first consumer or its first case, to the skill of the piece, which says when it arrives. It is neither fixed nor lost.
2. Delete the plan.
3. Mark the part in the index: its box, its status `done` and what it delivered, with no link to the plan, no dates and no review history. Its explanation stays, because the index also tells what is already done.
4. Change every skill or spec that named the plan so it names the code.
5. Make one commit with the close.

## Index

The index lives in `docs/plans/README.md`. Each part has its entry, with its number, its name, what it delivers and what that means, in words a user understands without reading the code, its plan, its prerequisites, its status, and a box that is marked when it is done:

- `no plan`: the part waits for its plan.
- `planned`: the plan exists. The marks of its tasks say how far it got.
- `done`: the part was reviewed and its plan closed.

The part in progress is the first one that is not `done`.

## Signs of a bad plan

More technology than problem · tasks by symmetry · abstract language without pieces or contracts · code or edits of each file · a name that neither the code nor a task gives · an open word in a contract · a fact without its source · steps that assume growth nobody proved · a soft close, like "it is cleaner" · checks that already pass · a new structure with no pain that asks for it · a task that asks to change a skill, a spec or `AGENTS.md`.
