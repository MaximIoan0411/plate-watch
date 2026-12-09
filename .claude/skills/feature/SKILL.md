---
name: feature
description: Implement one GitHub issue end to end on its own branch, following CLAUDE.md, stopping for plan approval and never pushing.
argument-hint: <issue-number>
disable-model-invocation: true
---

# /feature $ARGUMENTS

Implement GitHub issue #$ARGUMENTS in MaximIoan0411/plate-watch, following every rule in CLAUDE.md.
If no issue number was given, stop and ask for one.

## 1. Read the issue
- Read issue #$ARGUMENTS with the GitHub MCP tool `mcp__github__issue_read` (method `get`).
- Note its title, labels, milestone and every acceptance criterion (the checkboxes).
- Read REQUIREMENTS.local.md for context.

## 2. Prepare the branch
- Run `git status --porcelain`. If the tree is not clean, STOP and report what is uncommitted.
- `git switch main` then `git pull --ff-only`.
- Create the branch `<type>/<short-description>`: `<type>` is the Conventional Commit type from the
  issue title (feat, fix, chore, ci, docs, refactor, test, build); `<short-description>` is 2-4
  kebab-case words. Example: `feat/post-reads`.

## 3. Plan, then STOP
Propose a short plan and wait for explicit approval before touching any file:
- Files to create or change, by package, respecting the hexagonal architecture.
- A table mapping EACH acceptance criterion to the tests that prove it (test function and cases),
  including boundary cases for every validation rule and missing-field cases for every required field.
- The planned commits (Conventional Commits, max ~72 chars).
- Anything that needs my permission per CLAUDE.md (new dependency, .golangci.yml, CI workflows,
  Makefile targets, applied migrations, //nolint).
- Unrelated problems you noticed: list them, do not fix them.

Do not continue until I approve.

## 4. Implement
- Small Conventional Commits; code and its tests in the SAME commit.
- Follow CLAUDE.md: doc comments, error handling, no global state, context first, one JSON error format,
  privacy rules, testing rules (table-driven, black-box, no testify, fakes, httptest).
- Stay within the issue's scope.

## 5. Make it green
- Run `make ci` and fix failures until it passes. Never delete, skip or weaken a test to pass.

## 6. Review
- Run the `code-reviewer` subagent on the branch.
- Fix every BLOCKER (new commits), run `make ci` again, and re-run the reviewer if anything changed.
- SHOULD-FIX and NIT: fix if in scope and cheap, otherwise list them in the report.

## 7. Report
- Branch name and the list of commits (`git log --oneline main..HEAD`).
- The `make ci` result (pass/fail, with the relevant output).
- The code-reviewer verdict and any findings left open.
- Each acceptance criterion: done / not done, with the test that covers it.

Never push and never open a PR: that is what /pr is for, after I have reviewed the diff.
