# Security

## Reporting a vulnerability

Report it privately, through GitHub: open the repository's **Security** tab and choose
**Report a vulnerability**. Do not open a public issue, a pull request or a discussion for it.

Include what you found, the version of phpv (`phpv --version`), the steps that show it, and what
an attacker gains. You get an answer within seven days, and a fix or a decision is published as a
GitHub security advisory with credit to you, unless you ask to stay anonymous.

## Supported versions

Only the latest release gets security fixes. `phpv self-update`, or `scoop update phpv`, moves to
it.

## What counts

phpv downloads PHP builds and Composer, writes `php.ini`, changes the user `PATH`, and starts PHP
and Composer. A flaw in any of those is in scope: a download that is not checked, a path a
project can redirect, a command built from untrusted text, or a file written outside
`PHPV_HOME`. A vulnerability in PHP or Composer themselves goes to their own projects.
