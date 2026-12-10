# Contributing

Thanks for looking. Issues and pull requests are welcome. This file says what a contribution
needs before it is merged; how the code is written lives in [AGENTS.md](AGENTS.md) and the skills
it points to.

## Before your first pull request

- The code is licensed under the [Apache License 2.0](LICENSE), and so is what you contribute.
- Contributions need the [Contributor License Agreement](CLA.md), signed once, with a comment on
  your first pull request. You keep the copyright of your work; the agreement lets the project
  change its license in the future.
- The name "phpv" is not covered by the code license: see [TRADEMARKS.md](TRADEMARKS.md).
- Vulnerabilities are reported privately, as [SECURITY.md](SECURITY.md) describes, never in an
  issue.

## Where to start

- [AGENTS.md](AGENTS.md) is the entry point for people and coding agents alike: where things are,
  the skills that say how code, tests and commits are written, and the checks a change passes.
- [docs/specs/core-and-config.md](docs/specs/core-and-config.md) holds every design decision.
  A change that contradicts it starts as an issue.
- [docs/plans/README.md](docs/plans/README.md) lists the parts of the first release and the one
  in progress.

## A pull request

- One branch, one change, one pull request, from a fresh `main`. The `git-workflow` skill gives the
  branch name, the title and the body.
- The checks of `AGENTS.md` pass on your machine, and `ci.yml` passes on the pull request.
- Every text a user reads is in the translation files of every language, under
  `internal/i18n/locales/`. A new language follows
  [Messages and languages](docs/specs/core-and-config.md#messages-and-languages).
- Pull requests are squashed into one commit on `main`, whose title and body are the pull
  request's.
