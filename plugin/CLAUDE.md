# gh-watch plugin

Watches GitHub resources for state changes — pull requests (CI, reviews, comments, merge conflicts), commits (CI status), branches (new commits), tags (new tags, optionally ones including a specific commit), and releases (published, built and with their assets).

## Requires

The `gh-watch` extension must be installed:

```
gh extension install justincampbell/gh-watch
```

## Usage

Use the `/watch-pr` skill to monitor a PR after pushing code or when waiting for CI/reviews.

Use the `/watch-commit` skill to monitor a commit's CI checks — useful when waiting for a build to finish on a specific SHA.

Use the `/watch-branch` skill to monitor a branch for new commits — useful when waiting for merges to main or tracking branch activity.

Use the `/watch-tag` skill to monitor a repository's tags — useful when waiting for a release tag, or for the tag that includes a specific merged commit.

Use the `/watch-release` skill to wait until a release is ready — published, its release builds passed and its assets uploaded — given by tag, by the commit its tag points at, or as the newest release after a time.
