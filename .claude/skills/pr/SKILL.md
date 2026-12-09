---
name: pr
description: Push the current feature branch and open a pull request that follows CLAUDE.md, after make ci passes. Never merges.
argument-hint: "[issue-number]"
disable-model-invocation: true
---

# /pr $ARGUMENTS

Open a pull request for the current branch in MaximIoan0411/plate-watch.

## 1. Preconditions: refuse if any fails
- `git branch --show-current`: if it is `main`, STOP and refuse.
- `git status --porcelain`: if the tree is not clean, STOP, list the files and refuse.
- `git log --oneline main..HEAD`: if there are no commits, STOP.

## 2. Find the issue
- Use the issue number from the arguments ($ARGUMENTS) if given.
- Otherwise infer it from the commit messages or the branch; if it is still unclear, ask.
- Read it with `mcp__github__issue_read` (method `get`) for the acceptance criteria.

## 3. Verify
- Run `make ci`. If it fails, STOP and report the failure; do not push.
- Keep the exact commands you ran and their results for the PR body.

## 4. Push
- `git push -u origin <current-branch>`. Never force push.

## 5. Open the PR
Use `mcp__github__create_pull_request` with base `main` and head the current branch.
- Title: a Conventional Commit (max ~72 chars). It becomes the squash commit on main.
- Body, in this order:
  - `## What`: what changed, file by file or area by area.
  - `## Why`: the reason, linked to the issue's acceptance criteria.
  - `## How tested`: the exact commands run and their results (include the `make ci` output).
  - `Closes #<issue>` as the last line.

## 6. Report
- The PR URL.
- The check status from `mcp__github__pull_request_read` (method `get_check_runs`): each check and its state.
  If checks are still queued or running, say so; if one fails, suggest the ci-debugger subagent.

Never merge the PR: I squash-merge it myself.
