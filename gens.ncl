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
}
