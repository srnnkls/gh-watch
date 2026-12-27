---
name: watch-commit
description: Watch a GitHub commit for CI status changes using the gh-watch extension. Use when the user wants to monitor a commit's CI checks, wait for a build to finish, or track CI progress on a specific SHA.
argument-hint: "<sha-or-url>"
---

# Watch a Commit

Monitor a commit's CI checks for state changes using the `gh watch` CLI extension. It polls GitHub and emits one JSON event per line to stdout, which makes it a natural fit for the **Monitor tool** — each event arrives in the conversation as a notification. Exits after the first `ci-failed` (as soon as any check fails, without waiting for the rest), after `ci-passed` (every check completed successfully), or after `ci-superseded` (a newer push cancelled the run).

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

Run with the **Monitor tool** (not `Bash` with `run_in_background`). The first notification is the `initial-state` snapshot, followed by `check` and `checks-settled` progress events and finally the terminal `ci-passed`, `ci-failed` or `ci-superseded`, after which gh-watch exits. If the commit already has a verdict, it follows `initial-state` right away.

**Watch a commit by SHA (current repo):**

- `command`: `gh watch commit $ARGUMENTS`
- `description`: `Commit $ARGUMENTS CI status`
- `persistent`: `false`
- `timeout_ms`: `1800000` (30 min — raise for slow CI)

**Watch a commit by GitHub URL:**

- `command`: `gh watch commit https://github.com/owner/repo/commit/abc1234`

**Watch a commit in another repo, giving up after 30 minutes:**

- `command`: `gh watch commit $ARGUMENTS -R owner/repo --timeout 30m`

**Also report what happened in the last two hours** (checks that started or completed since):

- `command`: `gh watch commit $ARGUMENTS --since 2h`

## Flags

| Flag | Description | Default |
|------|-------------|---------|
| `--since <duration-or-time>` | On start, also report check changes after this time: a duration ago (`2h`) or an RFC3339 time | none |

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
| `0` | `ci-passed`, or an `--exit`/`--exit-on`/`--once` event other than those below |
| `1` | `ci-failed`, or a failed `checks-settled` as the `--exit`/`--exit-on`/`--once` event |
| `2` | Bad arguments, or the resource cannot be read (not found, no permission, not authenticated) |
| `3` | GitHub stayed unreachable after retrying transient failures for 30 minutes |
| `4` | `ci-superseded`, or a superseded `checks-settled` as the `--exit`/`--exit-on`/`--once` event |
| `124` | `--timeout` elapsed |
| `130` | Interrupted (SIGINT or SIGTERM) |

## Event types

| Event | Description |
|-------|-------------|
| `initial-state` | Snapshot of commit CI state at the moment watching started (always emitted first) |
| `check` | A check run, commit status or check-less workflow run changed outcome; `details.outcome` is `running`, `waiting` (awaiting approval or environment protection), `passed`, `failed` or `superseded` |
| `checks-settled` | No check has been running for 30s; `details.outcome` is `failed`, `superseded`, `waiting` or `passed` |
| `ci-passed` | Every check completed with `success`, `skipped` or `neutral` (terminal, exit 0) |
| `ci-failed` | A check concluded `failure`, `timed_out`, `startup_failure`, or `cancelled` with no newer run in its place (terminal, exit 1) |
| `ci-superseded` | No check failed, but some were cancelled and a newer run of their workflow on another commit of the branch took their place; `superseded_by` is that commit, `url` its run (terminal, exit 4) |

## Output format

One JSON object per line on stdout. The **first line is always `initial-state`** — a snapshot of the commit's CI at the moment watching began:

```json
{"timestamp":"...","event":"initial-state","summary":"Commit abc1234: CI 3/5 passed, 2 pending","details":{"sha":"abc1234...","checks":5,"passed":3,"failed":0,"pending":2,"waiting":0,"superseded":0}}
```

Subsequent lines are change events:

```json
{"timestamp":"...","id":"ci-passed:abc1234...:9a41c0d27be5e310","event":"ci-passed","summary":"All CI checks passed","details":{"checks":5}}
```

`ci-failed` lists every failed check under `details.failures`, earliest failure first; `details.name` and `details.url` repeat the first. For up to three failed GitHub Actions jobs, a failure also carries the failed `step` and an `excerpt` of up to 15 error lines from its log (`excerpt_error` when the log could not be read):

```json
{"timestamp":"...","id":"ci-failed:abc1234...:9a41c0d27be5e310","event":"ci-failed","summary":"CI failed: lint","details":{"name":"lint","url":"https://github.com/o/r/actions/runs/1/job/2","failures":[{"name":"lint","url":"https://github.com/o/r/actions/runs/1/job/2","step":"Checkdoc","excerpt":["memex-evil.el:102: Symbols t and nil should not appear in single quotes"]}]}}
```

Every event carries an `id` that is stable across runs and restarts, so the same fact can be deduplicated, and an `actor` when the user who caused it is known.

## Interpreting the output

**The first notification is always `initial-state`.** Report it to the user immediately — don't just say "watching in background." Tell them how many checks passed/pending/failed.

A verdict already reached arrives right after `initial-state`, and the watch exits on its own: act on `ci-passed`, or investigate `ci-failed` starting from the `step` and `excerpt` of each failure. `ci-superseded` is neither: there is nothing to fix, and the commit in `superseded_by` is the one whose CI counts.
