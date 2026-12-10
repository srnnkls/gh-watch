---
name: watch-release
description: Watch a GitHub release until it is ready using the gh-watch extension. Use when the user wants to know when a release is published, its build jobs finished, or its binaries/assets are uploaded — by tag, by the commit a release-please release PR merged as, or the next release after now.
argument-hint: "[<tag>] [--commit <sha>] [--latest-after <duration-or-time>]"
---

# Watch a Release

Monitor a release until it is ready using the `gh watch` CLI extension. It polls GitHub and emits one JSON event per line to stdout, which makes it a natural fit for the **Monitor tool** — each event arrives in the conversation as a notification. Exits 0 on `release-ready` (published, release builds passed, assets uploaded), 1 on `release-build-failed` (as soon as a release build fails) or `release-incomplete` (builds passed but assets still missing after `--asset-grace`).

Three ways to name the release:

- **By tag** — `gh watch release v1.2.0`. The tag and release may appear later; a draft is followed until published.
- **By commit** — `--commit <sha>` watches the release whose tag points at the commit (annotated tags peeled). The tag may not exist yet: release-please tags the release PR's merge commit only after the merge, so the watch waits for it.
- **By time** — `--latest-after <duration-or-time>` watches the newest release created after then.

Readiness counts only the runs of the release workflows on the tagged commit (runs for a `release` event, for the tag itself, or of workflows named like `release`/`release-please`), not the regular CI that ran on the commit before it was released. `--workflow` names the release workflows explicitly.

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

Run with the **Monitor tool** (not `Bash` with `run_in_background`). The first notification is the `initial-state` snapshot, followed by `release-created`, `release-published`, `asset-uploaded` and `check` progress events and finally the terminal `release-ready`, `release-build-failed` or `release-incomplete`, after which gh-watch exits. A verdict already reached follows `initial-state` right away.

**Watch a release by tag:**

- `command`: `gh watch release $ARGUMENTS`
- `description`: `Release $ARGUMENTS readiness`
- `persistent`: `false`
- `timeout_ms`: `3600000` (1 hour — raise for slow release builds)

**Watch the release cut from a merged release PR:**

- `command`: `gh watch release --commit <merge-sha> --timeout 1h`

**Require specific assets:**

- `command`: `gh watch release v1.2.0 --expect 'linux-*' --expect 'darwin-*'`

**Watch the next release in another repo:**

- `command`: `gh watch release --latest-after 10m -R owner/repo --timeout 1h`

## Flags

| Flag | Description | Default |
|------|-------------|---------|
| `--commit <sha>` | Watch the release whose tag points at this commit | |
| `--latest-after <duration-or-time>` | Watch the newest release created after this duration ago (`1h`) or RFC3339 time | |
| `--expect <glob>` | Asset name glob that must match at least one uploaded asset (repeatable) | |
| `--min-assets <n>` | Uploaded assets the release needs; `0` lets a release without assets be ready | `1` |
| `--asset-grace <duration>` | How long assets may lag behind the published release and its passed builds before `release-incomplete` | `2m` |
| `--workflow <name>` | Workflow name or file name whose runs build the release (repeatable; replaces the default selection) | release workflows |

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
| `0` | `release-ready`, or an `--exit`/`--exit-on`/`--once` event other than those below |
| `1` | `release-build-failed` or `release-incomplete`, or one of them as the `--exit`/`--exit-on`/`--once` event |
| `2` | Bad arguments, or the resource cannot be read (not found, no permission, not authenticated) |
| `3` | GitHub stayed unreachable after retrying transient failures for 30 minutes |
| `124` | `--timeout` elapsed |
| `130` | Interrupted (SIGINT or SIGTERM) |

## Event types

| Event | Description |
|-------|-------------|
| `initial-state` | Snapshot of the release, its assets and release builds at the moment watching started (always emitted first) |
| `release-created` | The release appeared, draft or not; `"preexisting": true` if it existed at watch start |
| `release-published` | The release was published; `"preexisting": true` if already published at watch start |
| `asset-uploaded` / `asset-removed` | An asset finished uploading or was deleted (`name`, `size`, `url`) |
| `check` | A release build job changed outcome (`running`, `waiting`, `passed`, `failed`) |
| `release-build-failed` | A release build failed (terminal, exit 1); `failures` carry the failed step and log excerpt |
| `release-ready` | Published, release builds passed, assets satisfy `--expect`/`--min-assets` (terminal, exit 0) |
| `release-incomplete` | Builds passed but assets still missing after `--asset-grace` (terminal, exit 1); `missing` lists unmatched globs |

## Output format

One JSON object per line on stdout. The **first line is always `initial-state`**:

```json
{"timestamp":"...","id":"initial-state:release:v0.5.1:...","event":"initial-state","summary":"Release v0.5.1: published, 12 assets; release builds 2/2 passed","details":{"tag":"v0.5.1","release_id":476521760,"sha":"c36dac6...","workflows":["release-please"],"assets":12,"checks":2,"passed":2,"failed":0,"pending":0,"waiting":0,"outcome":"ready"}}
```

Subsequent lines are change events:

```json
{"timestamp":"...","id":"asset-uploaded:476521760:3001","event":"asset-uploaded","summary":"Asset linux-amd64 uploaded on v0.5.1","details":{"tag":"v0.5.1","release_id":476521760,"asset_id":3001,"name":"linux-amd64","size":7561400,"url":"https://github.com/o/r/releases/download/v0.5.1/linux-amd64"}}
{"timestamp":"...","id":"release-ready:476521760","event":"release-ready","summary":"Release v0.5.1 is ready (12 assets)","details":{"tag":"v0.5.1","sha":"c36dac6...","workflows":["release-please"],"assets":["darwin-amd64","..."]}}
```

`release-build-failed` lists every failed release build under `details.failures`, as `ci-failed` does: for up to three failed GitHub Actions jobs, the failed `step` and an `excerpt` of up to 15 error lines from its log (`excerpt_error` when the log could not be read).

Every event carries an `id` that is stable across runs and restarts, so the same fact can be deduplicated.

## Interpreting the output

**The first notification is always `initial-state`.** Report it to the user immediately — whether the release exists, is a draft or published, how many assets it has and how its release builds stand. Don't just say "watching in background."

On `release-ready`, the release can be installed or announced. On `release-build-failed`, investigate starting from the `step` and `excerpt` of each failure. On `release-incomplete`, report the `missing` globs — the build passed but did not upload what was expected.
