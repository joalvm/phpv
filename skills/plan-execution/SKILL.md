---
name: plan-execution
description: Building a plan one task at a time, with the baseline, the first unmarked task, its check seen red before the code, tests first, the check ladder without repeats, one commit per task and the report to the orchestrator. Use before touching code for a task that comes from a plan, and when resuming a half-built plan.
---

# Building a plan

A task is done when every line of its `check` block passes and its checks pass too. Before that, it is an opinion.

The plan says **what** to build; the skills say **how**. You write the code and the tests. The plan, the skills, `AGENTS.md`, the specs and other documentation belong to the orchestrator (`plan-writing` skill): of them you only change, in the plan, the mark of each task and the `## Debts` section.

## Before the code

1. **Baseline.** If the previous task closed green and the base has not changed since, that close is the baseline: do not repeat it. Otherwise, run the full checks once on a clean tree and note what already fails. Without a baseline, any later red is yours.
2. **Read the plan.** The whole header, the whole task and, of the following tasks, only their title and goal: they explain why this task is cut where it is. Also read every skill and spec the specification names.
3. **Check the prerequisites.** In `docs/plans/README.md`, every prerequisite of the part is `done`.
4. **Take the first unmarked task.** Nothing from a later task, even if it looks obvious.
5. **See its check red.** Its `check` block fails entirely. Verify it by hand: an `ls` or a search per line. A line that already passes is a plan error: note it in `## Debts` and say so in your report.

## During

- **Scope.** Build what the task says, in the packages and files it names. What its "Do not" says waits for its task.
- **Tests first.** Write the test, see it red for the right reason, running only that test with `go test ./<package> -run <Name>`, then write the minimal code that turns it green (`go-testing` skill).
- **Every new file is born with its test**, in the same commit, even when small.
- **Shape.** Every file and package follows `go-architecture`, and every line follows `go-code-style`.
- **Libraries.** Use the ones the plan decided, at their exact version. A dependency the plan does not name waits for the orchestrator.
- **Impossible task.** If the task cannot be built as written, or clashes with a skill or with the code, stop and explain why in your report. The plan is not silently reinterpreted.
- **Finding outside the scope.** Note it in the plan's `## Debts`, one line per finding: do not fix it, because it dirties the diff, and do not hide it, because it gets lost.

## Check ladder

Each check answers a different question, and running a costlier one too early gives the same answer later. The commands are the ones in `AGENTS.md`.

| Check | When | Scope |
|---|---|---|
| One test | In the tests-first cycle | That test |
| Touched checks | After each coherent block of changes | Format, lint and tests of the touched packages |
| Full checks | Once, when closing the task, already marked | The whole repository, with coverage |

- A green check is not repeated without a change in between. A red one is fixed, and only that check is repeated, not the whole ladder.
- From the output, read the failure, not the whole log: filter by the error and read the first one.

## Closing a task

In this order:

1. Regenerate every derived artifact the task left behind, like golden files, and include it.
2. Read the whole diff: only changes of the task, no secrets, no paths of your machine, and no violations injected to see a rule go red.
3. Verify by hand every line of its `check` block: all green.
4. Mark the task, `### [x] Task N:`, with a lowercase `x`, the form someone resuming the plan searches for, and run the full checks.
5. Commit the task (`git-workflow` skill). The push waits for what the plan's global constraints say.
6. Go on with the next task.

## Plan finished

With the last task marked, its full checks green and its commit made, hand the part to the orchestrator with a report: for each task, its commit and what it delivered; what departed from the plan and why; the debts noted; and the commands you ran with their result.

The plan stays in the repository until the orchestrator reviews the part and closes it.

## Typical failures

| Mistake | Consequence |
|---|---|
| Marking a task with its check or its checks red | "Done" becomes an opinion again |
| Writing the check after the code | It describes what came out, not what was asked |
| Two tasks in one commit | The reviewer cannot isolate a failure |
| Writing the test after the code | Nobody knows whether the test tests anything |
| Repeating the full checks when green, or running them on every change | Minutes spent on the same answer |
| Adding a package, shared type or dependency the plan does not ask for | Scope nobody asked for or reviewed |
| Changing a skill, a spec or `AGENTS.md` | A rule the orchestrator did not decide |
