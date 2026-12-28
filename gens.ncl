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
