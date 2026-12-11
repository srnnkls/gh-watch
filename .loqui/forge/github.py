# /// script
# requires-python = ">=3.12"
# ///
"""Hold a repository's default branch to its workflow's gate job.

`check SETTINGS` fails unless exactly one workflow job reports each GitHub Actions check the
rulesets in SETTINGS, a gh-settings file, require, and that job gates its whole workflow: the
workflow runs on every pull request, and the job runs always, needs every other job of the
workflow and reads their results. A skipped check passes a required check on GitHub, so a gate
job that a failure could skip would let the failure merge.
"""

import argparse
import json
import re
import shutil
import subprocess
import sys
from dataclasses import dataclass
from pathlib import Path

YQ = shutil.which("yq") or "yq"
WORKFLOWS = Path(".github", "workflows")
RESULTS = re.compile(r"needs\.\*\.result|toJSON\(\s*needs\s*\)")
UNREPORTED_FILTERS = ("paths", "paths-ignore")
ACTIONS_APP = 15368


class GateError(Exception):
    """A file the check cannot read."""


@dataclass(frozen=True, kw_only=True)
class Job:
    """A workflow job, as far as gating reads it."""

    id: str
    check: str
    always: bool
    matrix: bool
    needs: frozenset[str]
    reads_results: bool


@dataclass(frozen=True, kw_only=True)
class Workflow:
    """A workflow file, as far as gating reads it."""

    path: str
    on_pull_request: bool
    path_filtered: bool
    jobs: tuple[Job, ...]


def mapping(value: object) -> dict[str, object]:
    """Return VALUE when it is a mapping, else an empty one."""
    return {str(key): item for key, item in value.items()} if isinstance(value, dict) else {}


def sequence(value: object) -> list[object]:
    """Return VALUE when it is a list, else an empty one."""
    return list(value) if isinstance(value, list) else []


def parse_events(value: object) -> dict[str, object]:
    """Parse a workflow's `on` VALUE into its events and their filters."""
    if isinstance(value, str):
        return {value: None}
    if isinstance(value, list):
        return {str(event): None for event in value}
    return mapping(value)


def parse_needs(value: object) -> frozenset[str]:
    """Parse a job's `needs` VALUE into the job ids it names."""
    if isinstance(value, str):
        return frozenset({value})
    return frozenset(map(str, sequence(value)))


def step_reads_results(step: object) -> bool:
    """Tell whether STEP reads the results of the jobs its job needs."""
    fields = mapping(step)
    texts = [str(fields.get("run", "")), *map(str, mapping(fields.get("env")).values())]
    return any(RESULTS.search(text) for text in texts)


def parse_job(job_id: str, value: object) -> Job:
    """Parse JOB_ID's job VALUE."""
    fields = mapping(value)
    return Job(
        id=job_id,
        check=str(fields.get("name", job_id)),
        always="always()" in str(fields.get("if", "")),
        matrix="strategy" in fields,
        needs=parse_needs(fields.get("needs")),
        reads_results=any(map(step_reads_results, sequence(fields.get("steps")))),
    )


def parse_workflow(path: str, value: object) -> Workflow:
    """Parse the workflow VALUE read from PATH."""
    fields = mapping(value)
    events = parse_events(fields.get("on"))
    filters = mapping(events.get("pull_request"))
    return Workflow(
        path=path,
        on_pull_request="pull_request" in events,
        path_filtered=any(key in filters for key in UNREPORTED_FILTERS),
        jobs=tuple(parse_job(job_id, job) for job_id, job in mapping(fields.get("jobs")).items()),
    )


def read_yaml(path: Path) -> object:
    """Return the YAML document at PATH, read through yq as JSON."""
    result = subprocess.run(
        [YQ, "--output-format=json", ".", str(path)], capture_output=True, text=True, check=False
    )
    if result.returncode != 0:
        msg = f"yq {path}: {result.stderr.strip()}"
        raise GateError(msg)
    return json.loads(result.stdout)


def load_workflows(root: Path) -> list[Workflow]:
    """Return the workflows under ROOT."""
    directory = root / WORKFLOWS
    paths = sorted([*directory.glob("*.yml"), *directory.glob("*.yaml")])
    return [parse_workflow(str(path.relative_to(root)), read_yaml(path)) for path in paths]


def required_checks(settings: object) -> list[str]:
    """Return the check names the rulesets in SETTINGS require that a workflow job can report."""
    return [
        str(mapping(check).get("context", ""))
        for ruleset in sequence(mapping(settings).get("rulesets"))
        for rule in sequence(mapping(ruleset).get("rules"))
        if mapping(rule).get("type") == "required_status_checks"
        for check in sequence(
            mapping(mapping(rule).get("parameters")).get("required_status_checks")
        )
        if mapping(check).get("integration_id", ACTIONS_APP) == ACTIONS_APP
    ]


def gate_problems(workflow: Workflow, job: Job) -> list[str]:
    """Return why JOB does not gate WORKFLOW."""
    problems = []
    if not workflow.on_pull_request:
        problems.append("its workflow does not run on pull_request, so the check never reports")
    elif workflow.path_filtered:
        problems.append("a paths filter on pull_request leaves the check unreported")
    if not job.always:
        problems.append("it lacks `if: always()`, so a failed job skips it and the skip passes")
    if job.matrix:
        problems.append("a matrix adds its values to the check's name")
    missing = sorted({other.id for other in workflow.jobs} - {job.id} - job.needs)
    if missing:
        problems.append(f"it does not need {', '.join(missing)}")
    if not job.reads_results:
        problems.append("no step reads `needs.*.result`, so it passes whatever the jobs did")
    return problems


def check(checks: list[str], workflows: list[Workflow]) -> list[str]:
    """Return why WORKFLOWS do not report and gate each of CHECKS."""
    problems = []
    for name in checks:
        reporters = [
            (workflow, job) for workflow in workflows for job in workflow.jobs if job.check == name
        ]
        if len(reporters) != 1:
            problems.append(f"{name}: {len(reporters)} workflow jobs report it, not one")
            continue
        workflow, job = reporters[0]
        problems.extend(
            f"{workflow.path}: job {job.id!r}: {problem}"
            for problem in gate_problems(workflow, job)
        )
    return problems


def main(argv: list[str]) -> int:
    """Run the subcommand ARGV names."""
    parser = argparse.ArgumentParser(prog="github.py", description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    checking = commands.add_parser("check", help="fail unless a gate job reports each check")
    checking.add_argument("settings", type=Path)
    args = parser.parse_args(argv)
    try:
        problems = check(required_checks(read_yaml(args.settings)), load_workflows(Path.cwd()))
    except GateError as error:
        sys.stderr.write(f"{args.command}: {error}\n")
        return 1
    for problem in problems:
        sys.stderr.write(f"gate-job: {problem}\n")
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
