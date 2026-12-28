let loqui = import loqui in
{
  gens = "0.5.1",
  registries = {
    loqui = {
      git = "github:srnnkls/loqui",
      version = "0.6",
    },
  },
}
& loqui.common
& loqui.agents
& {
  # The package only lints; it sets up no harness.
  henia.harnesses = [],
  satz.reading-paths =
    {
      project = ["CLAUDE.md"],
      plugin = ["plugin/CLAUDE.md"],
    }
    # An agent loads one skill of the plugin at a time.
    & (
      ["watch-branch", "watch-commit", "watch-pr", "watch-release", "watch-tag"]
      |> std.array.map (fun name => { field = name, value = ["plugin/skills/%{name}/SKILL.md"] })
      |> std.record.from_array
    ),
  # Tables of flags, exit codes and events take most of these two.
  satz.lint.config.over-budget.max-page = {
    "plugin/skills/watch-pr/SKILL.md" = 900,
    "plugin/skills/watch-release/SKILL.md" = 750,
  },
}
& { license.terms = 'Mit { holder = "Justin Campbell", year = "2026" } }
& loqui.ci
& {
  # Hosted macOS runners never picked up this repository's gate job; the
  # binaries are cross-compiled, so the ubuntu gate covers every platform.
  github-actions.workflow.jobs.gate = { strategy.matrix.os = ["ubuntu-latest"] },
}
& loqui.go
& { release-please.release = 'GhExtension { version = "0.5.0" } }
& loqui.git
