# Security Policy

## Reporting a vulnerability

Please do not open a public issue for security problems. Report them privately through
GitHub's [private vulnerability reporting](https://github.com/kry-oss/dave-cli2/security/advisories/new)
for this repository. Include the affected version, steps to reproduce and the impact you
expect. We aim to acknowledge reports within five working days.

## Supported versions

Only the latest release receives fixes.

## Scope notes

dave only talks to the DAVE API and GitHub's releases API. It stores the DAVE session from
`dave auth login` locally with owner-only permissions; `DAVE_API_KEY` is read from the
environment and never written to disk.
