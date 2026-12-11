let loqui = import loqui in
{
  registries = {
    loqui = {
      git = "github:srnnkls/loqui",
    },
  },
}
& loqui.common
& loqui.go
& loqui.forge
& {
  license = {
    terms = 'Mit { holder = "Justin Campbell", year = "2026" },
  },
  release-please.release = 'GhExtension { version = "0.5.0" },
  # Hosted macOS runners never picked up this repository's gate job; the
  # binaries are cross-compiled, so the ubuntu gate covers every platform.
  ci.workflow.jobs.gate = { strategy.matrix.os = ["ubuntu-latest"] },
}
