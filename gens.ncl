let loqui = import loqui in
{
  gens = "0.3.2",
  registries = {
    loqui = {
      git = "github:srnnkls/loqui",
    },
  },
}
& loqui.common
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
