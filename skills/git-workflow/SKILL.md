---
name: git-workflow
description: Branch, commit and pull request conventions for a history that reads without opening the diff, with Conventional Commits titles in English, a body with what and why, checks before each commit, squash merges and cleanup after merging. Use before creating a branch, writing a commit, or opening, merging or closing a pull request.
---

# Git workflow

Goal: a history that reads without opening the diff.

Changes reach `main` through a branch and a pull request, merged with squash. The squash commit takes the pull request's title and body, so write both for the history.

## Branch

- Name it `type/short-description`: the type from the table below, and a kebab-case description (`[a-z0-9]` and single hyphens), like `fix/junction-replace`. Every segment describes the work: no agent, model or person names, and no prefix added by a tool.
- Start it from a freshly fetched `main`: `git fetch origin`, then `git switch --no-track -c <branch> origin/main`. The first push is `git push -u origin <branch>`, so its upstream is its own remote branch, never `main`.
- One branch carries one change and one pull request. A whole plan is one change: one branch.
- A finding outside the change is noted for another change and stays out of this diff.
- Main checkout busy, or agents in parallel: one worktree and one branch per agent, with `git worktree add --no-track -b <branch> <folder> origin/main`.
- Before opening the pull request, rebase the branch on a freshly fetched `origin/main` and publish it with `--force-with-lease`. Once the pull request is open, bring `main` in with a merge, in a new commit. After resolving conflicts, run the checks again.

## Title

Same format in commit and pull request: `type(scope): description`.

| Type       | When                                                    |
| ---------- | ------------------------------------------------------- |
| `feat`     | A new capability for the user or for a package's API    |
| `fix`      | Wrong behavior that becomes right                       |
| `refactor` | Same observable behavior, different shape               |
| `test`     | Tests only                                              |
| `docs`     | Documentation, skills and agent instructions only       |
| `build`    | Tooling, dependencies, CI, packaging, releases          |
| `chore`    | Maintenance that fits none of the above                 |

- `scope` is optional: the feature package touched, in lowercase and with its exact name, like `phpini`, `versions` or `composer`. Leave it out when the change crosses half the repository. No `!`: a breaking change ships in a new version, not in a title.
- **Whole title ≤ 72 characters**, type and scope included. GoReleaser copies titles into the changelog.
- Description in English, imperative mood, present tense ("add", not "added"). It states the effect (what phpv does now) and covers the axis of the change, not every file. Like the body, it names no skill, agent, plan or task.

## Body

- In English. What changed and why, without repeating the title. Wrap at 72 columns.
- One connected change: one short paragraph. Several fronts: a list, one change and its reason per line.
- It talks only about the delivered change, in terms of phpv and its repository. It never names a skill, an agent, a plan, a task, a phase or a milestone, and never says which rule or instruction asked for the change. A change to a skill file says what the rule now asks, not which skill holds it.
- No trailers such as `Co-Authored-By` or `Signed-off-by`, and nothing about what comes next.

## Before each commit

- [ ] Read `git status` and the whole `git diff --staged`: every staged file holds only changes of this task. A file with unrelated changes leaves with `git restore --staged <path>` until they are split. Add by path, never with `git add -A` or `git add .`.
- [ ] Zero secrets, zero absolute paths of your machine, zero local state files (`.env`, editor settings, build output, logs, `dist/`). What must stay out goes to `.gitignore`. Check this by eye in the diff: no automatic check looks for it.
- [ ] The checks that `AGENTS.md` names pass on what you touched: format, lint and the affected tests.
- [ ] A multi-line message goes in from a file outside the repository, with `git commit -F <file>`. If a pre-commit hook fails, the commit did not happen: fix the cause and commit again.

## Pull request

- Before opening it, the full checks of `AGENTS.md` pass **once** over the whole range of the pull request, against the real base (`origin/main`). Running them per commit costs time and proves nothing more.
- Write the target branch explicitly: `gh pr create --base main`. The pull request title is the future squash title.
- Body: what goes in, what stays out, how it was verified (command and result), and the head and base SHAs that were checked. The squash commit takes it, so it follows the rules of the commit body: no skill, agent, plan or task.
- Answer a review with new commits. No force push while the pull request is open.
- Only the owner merges; an agent merges only when asked. Merge with squash, with the checks green on the current head and base SHAs. A pull request from another author also needs its author's signature of `CLA.md`, which CLA Assistant checks once it is linked. If head or base change, check again.
- After merging, in this order: remove the worktree, delete the local branch with `git branch -D` (a squash does not mark it as merged), delete the remote branch, `git fetch --prune`, and update the main checkout with `--ff-only`. A branch of yours marked `[gone]` is deleted after checking that its pull request was merged.

## Guardrails

| Instead of                                          | Do                                                                      |
| --------------------------------------------------- | ----------------------------------------------------------------------- |
| `push --force` on a shared branch or on `main`      | A new commit on top                                                     |
| `--no-verify` or skipping hooks                     | Fix what the hook reports, and commit again                             |
| Merging with red or unrun checks                    | Run them on the exact SHAs of the pull request                          |
| `git stash` / `stash pop` without a label           | `git stash push -u -m <label>`, then `apply` and `drop` of that entry   |
| A branch with no change in progress                 | Create the branch when the change starts                                |
| Titles like `wip`, `fix`, `misc changes`            | A title that names the effect                                           |

## Done

A commit is ready when its staged diff belongs only to this task, holds nothing secret or local, the checks on what it touched pass, and its title and body follow the format. A pull request is ready when its body says what goes in, what stays out and how it was verified, and the checks pass against the current `main`.
