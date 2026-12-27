---
name: watch-pr
description: Watch a GitHub pull request for CI status, reviews, comments, merge conflicts, and terminal states using the gh-watch extension. Use when the user wants to monitor a PR, wait for CI, or track PR progress.
argument-hint: "[PR number]"
---

# Watch a Pull Request

Monitor a pull request for state changes using the `gh watch` CLI extension. It polls GitHub and emits one JSON event per line to stdout, which makes it a natural fit for the **Monitor tool** — each event arrives in the conversation as a notification.

## Prerequisites

Check if the extension is installed:

```
gh watch --help
```

If not installed:

```
gh extension install justincampbell/gh-watch
```

## Usage

Run with the **Monitor tool** (not `Bash` with `run_in_background`). Each stdout line — starting with `initial-state` — is delivered as a notification, so you react to events as they land instead of polling an output file.

**Wait for CI to finish, then exit** — use a bounded `timeout_ms` and let `--exit-on` end the watch:

- `command`: `gh watch pr $ARGUMENTS --exit-on ci-passed,ci-failed,pr-merged,pr-closed`
- `description`: `PR $ARGUMENTS CI status`
- `persistent`: `false`
- `timeout_ms`: `1800000` (30 min — raise for slow CI)

**Wait for a code review:**

- `command`: `gh watch pr $ARGUMENTS --exit-on review-submitted`

**Wait until a queued PR resolves** (merges or gets kicked out of the merge queue):

- `command`: `gh watch pr $ARGUMENTS --exit-on pr-merged,merge-queue-removed`

**Watch the PR for the rest of the session** (CI + reviews + comments + merge state):

- `command`: `gh watch pr $ARGUMENTS`
- `description`: `PR $ARGUMENTS state changes`
- `persistent`: `true` (no timeout — stop with `TaskStop` or end of session)

**Catch up on what happened in the last two hours, then keep watching:**

- `command`: `gh watch pr $ARGUMENTS --since 2h`

If no PR number is provided, the PR for the current branch is detected automatically. To watch a PR in another repo, pass `-R owner/repo` (the `pr` subcommand takes a number, not a URL).

After a merge the watch keeps running for `--after-merge` (bots comment late) and exits 0; after a close it keeps running for `--after-close` (the PR may be reopened) and exits 1. A PR already merged or closed when watching begins follows the same rule, counted from the merge or close time.

## Flags

| Flag | Description | Default |
|------|-------------|---------|
| `--after-merge <duration>` | Keep watching this long after the merge; `0` exits immediately | `1h` |
| `--after-close <duration>` | Keep watching this long after closing; `0` exits immediately | `24h` |
| `--events <auto\|off>` | `auto` also listens to GitHub event streams (`gh event listen`) and polls right after a review, state change, push, merge conflict or completed check suite, falling back silently to interval polling when unavailable; `off` only polls on the interval | `auto` |
| `--since <duration-or-time>` | On start, also report what happened after this time: a duration ago (`2h`) or an RFC3339 time | none |

Common flags:

| Flag | Description | Default |
|------|-------------|---------|
| `-R`, `--repo <[HOST/]OWNER/REPO>` | Repository to watch | current repository |
| `--interval <duration>` | Polling interval (up to 10% jitter; stretched when the rate-limit quota runs low) | `60s` |
| `--exit` | Exit after any state change | `false` |
| `--exit-on <events>` | Exit after specific event types (comma-separated) | |
| `--once` | Exit after the first event other than `initial-state` | `false` |
| `--timeout <duration>` | Give up after this long and exit 124 | none |
| `--exclude-self` | Drop events whose `actor` is the authenticated user | `false` |
| `--state <file>` | Save the last snapshot after each poll; on start, report what changed since then instead of a fresh `initial-state` | none |

## Exit codes

| Code | Meaning |
|------|---------|
| `0` | `pr-merged` (after `--after-merge`), or an `--exit`/`--exit-on`/`--once` event other than those below |
| `1` | `pr-closed` without merging (after `--after-close`), or `ci-failed`, `pr-closed` or a failed `checks-settled` as the `--exit`/`--exit-on`/`--once` event |
| `2` | Bad arguments, or the resource cannot be read (not found, no permission, not authenticated) |
| `3` | GitHub stayed unreachable after retrying transient failures for 30 minutes |
| `124` | `--timeout` elapsed |
| `130` | Interrupted (SIGINT or SIGTERM) |

## Event types

| Event | Description |
|-------|-------------|
| `initial-state` | Snapshot of PR state at the moment watching started (always emitted first) |
| `ci-passed` | Every check on the head commit completed with `success`, `skipped` or `neutral` |
| `ci-failed` | A check on the head commit failed; emitted on the first failure, once per head commit (again after a re-run fails anew) |
| `check` | A check run, commit status or check-less workflow run changed outcome; `details.outcome` is `running`, `waiting`, `passed`, `failed` or `superseded` |
| `checks-settled` | No check on the head commit has been running for 30s; `details.outcome` is `failed`, `superseded`, `waiting` or `passed` |
| `review-submitted` | A review was submitted |
| `comment-added` | A new comment was posted; inline review comments carry `inline: true`, `path`, `line` and `in_reply_to` |
| `pr-pushed` | The head moved; `kind` is `normal` or `force`, `before`/`after` hold the SHAs |
| `review-requested` | A review was requested from a user or team (`reviewer`) |
| `ready-for-review` | The draft PR was marked ready for review |
| `converted-to-draft` | The PR was converted to a draft |
| `labeled` / `unlabeled` | A label was added or removed (`label`) |
| `auto-merge-enabled` / `auto-merge-disabled` | Auto-merge was turned on or off |
| `review-thread-resolved` | A review thread was resolved (`path`, `line`, `resolved_by`) |
| `merge-conflict-changed` | Mergeable state changed |
| `merge-queue-entered` | PR was added to the merge queue |
| `merge-queue-status-changed` | Merge queue entry changed state (e.g. `AWAITING_CHECKS` → `UNMERGEABLE`) |
| `merge-queue-removed` | PR left the merge queue without merging (e.g. kicked out on failure) |
| `pr-merged` | PR was merged (the watch ends `--after-merge` later, exit 0) |
| `pr-closed` | PR was closed without merging (the watch ends `--after-close` later, exit 1) |
| `pr-reopened` | The closed PR was reopened; watching continues as before |

## Output format

One JSON object per line on stdout. The **first line is always `initial-state`** — a snapshot of the PR at the moment watching began:

```json
{"timestamp":"...","event":"initial-state","summary":"PR #123: Title — CI: 5/8 passed, 3 pending, 1 reviews","details":{"number":123,"title":"...","status":"open","mergeable":"MERGEABLE","checks":8,"passed":5,"failed":0,"pending":3,"reviews":1,"comments":2}}
```

Subsequent lines are change events:

```json
{"timestamp":"...","id":"ci-passed:abc1234...:9a41c0d27be5e310","event":"ci-passed","summary":"All CI checks passed","details":{"checks":8}}
```

`ci-failed` lists every failed check under `details.failures`, earliest failure first; `details.name` and `details.url` repeat the first. For up to three failed GitHub Actions jobs, a failure also carries the failed `step` and an `excerpt` of up to 15 error lines from its log (`excerpt_error` when the log could not be read):

```json
{"timestamp":"...","id":"ci-failed:abc1234...:9a41c0d27be5e310","event":"ci-failed","summary":"CI failed: lint","details":{"name":"lint","url":"https://github.com/o/r/actions/runs/1/job/2","failures":[{"name":"lint","url":"https://github.com/o/r/actions/runs/1/job/2","step":"Checkdoc","excerpt":["memex-evil.el:102: Symbols t and nil should not appear in single quotes"]}]}}
```

Every event carries an `id` that is stable across runs and restarts, so the same fact can be deduplicated, and an `actor` when the user who caused it is known.

## Interpreting the output

**The first notification is always `initial-state`.** Report it to the user immediately — don't just say "watching in background." Tell them what you see: how many checks passed/pending/failed, review status, mergeable state.

**Use `initial-state` to decide next steps:**
- If CI already passed and reviews are approved → you may not need to wait; check if the PR can be merged or marked ready
- If CI already failed → investigate immediately instead of waiting (consider stopping the monitor with `TaskStop`)
- If there are merge conflicts → flag them before waiting for CI
- If reviews have changes requested → address those before watching CI

**Subsequent notifications are state changes.** Each one is the full JSON event — react in context (e.g., "CI failed" combined with initial-state showing 28/29 passed tells you only 1 check broke).
