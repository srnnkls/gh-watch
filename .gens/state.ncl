# Written by gens sync: what it wrote into each file, and where each value came from.
{
  ".github/settings.yml" = {
    record = {
      scheme = 'meros-1,
      entries = {
        "actions.can_approve_pull_request_reviews" = { owned = "b5bea41b6c623f7c09f1bf24dcae58ebab3c0cdd90ad966bc43a45b44867e12b" },
        "actions.default_workflow_permissions" = { owned = "6f3658822a73dc4c1d09ba64a062d0d1ef89fb250f5f5923c3a1755c2f63b1db" },
        rulesets = { owned = "3f98b6246815f58da68f34bde935448b2d7a0873d10385c4866d47c3c0dee63b" },
        version = { owned = "6b86b273ff34fce19d6b804eff5a3f5747ada4eaa22f1d49c01e52ddb7875b4b" },
      },
      containers = [
        "actions",
      ],
      comments = {
        rulesets = [
          {
            within = [
              0,
              "name",
            ],
            slot = "above",
            text = "GitHub's ruleset REST API body; integration 15368 is the GitHub Actions app.",
          },
        ],
      },
    },
    origins = {
      "actions.can_approve_pull_request_reviews" = "github/github.actions.can_approve_pull_request_reviews",
      "actions.default_workflow_permissions" = "github/github.actions.default_workflow_permissions",
      rulesets = "github/github.outputs.\".github/settings.yml\".rulesets",
      version = "github/github.outputs.\".github/settings.yml\".version",
    },
    registries = {
      github = {
        registry = "loqui",
        commit = "43f97acdb513d9361ec7014b837f0051493852eb",
      },
    },
    containers = {
      actions = 'Members,
    },
    created = true,
  },
  ".github/workflows/ci.yml" = {
    record = {
      scheme = 'meros-1,
      entries = {
        "concurrency.cancel-in-progress" = { owned = "b5bea41b6c623f7c09f1bf24dcae58ebab3c0cdd90ad966bc43a45b44867e12b" },
        "concurrency.group" = { owned = "a54c088b6b140772bcd5d81f895caaa34f82a99be678dcf350ac4fd07ff47d69" },
        "jobs.gate.runs-on" = { owned = "143aa7b7add26b5b9dac6a97b3c390d5c93105c52bf6bb961bd28bc38176114a" },
        "jobs.gate.steps" = { owned = "8226e2acf3c0c3f2969702bae09ff8d677368f00cb83e7360db3f35bee86ae53" },
        "jobs.gate.strategy" = { owned = "e458be59f2fbac89387195b0c55a2f10e06439d7b5c79610ba488d4ffc05e6b7" },
        "jobs.gate.timeout-minutes" = { owned = "624b60c58c9d8bfb6ff1886c2fd605d2adeb6ea4da576068201b6c6958ce93f4" },
        "jobs.loqui-gate.if" = { owned = "3e7f2749e07c18b0aa14980a447b58bf0b46118730da1f6cd1be390d64332b4f" },
        "jobs.loqui-gate.needs" = { owned = "e484ea92d0ae096a79a7fc55741d620c91de56d74b0122e4a2b0377de58906bb" },
        "jobs.loqui-gate.runs-on" = { owned = "a89f3a1c7e4302eb4860a8ef69b915548d36d68425a4fba174fcc2fcf1036018" },
        "jobs.loqui-gate.steps" = { owned = "ffd7c6c0c5ccf723edc5cfe7dd6093be9bf65d68b9942c2a296c91160c58678a" },
        "jobs.loqui-gate.timeout-minutes" = { owned = "ef2d127de37b942baad06145e54b0c619a1f22327b2ebbcfbec78f5564afe39d" },
        name = { owned = "ef173e6ef1eadabebf697a84c0c819b54cd6176f87a2d15098eb6316e5d84b12" },
        on = { owned = "8a324c0626f6d862860cca96e075031faea73ddbc51d230f2c6ea2d54088c164" },
        "permissions.contents" = { owned = "6f3658822a73dc4c1d09ba64a062d0d1ef89fb250f5f5923c3a1755c2f63b1db" },
      },
      containers = [
        "concurrency",
        "jobs.gate",
        "jobs.loqui-gate",
        "permissions",
      ],
      comments = {
        "jobs.gate.steps" = [
          {
            within = [
              0,
              "uses",
            ],
            slot = "trailing",
            text = "v7.0.1",
          },
          {
            within = [
              1,
              "uses",
            ],
            slot = "trailing",
            text = "v5.4.0",
          },
        ],
      },
    },
    origins = {
      "concurrency.cancel-in-progress" = "ci/ci.outputs.\".github/workflows/ci.yml\".concurrency.cancel-in-progress",
      "concurrency.group" = "ci/ci.outputs.\".github/workflows/ci.yml\".concurrency.group",
      "jobs.gate.runs-on" = "ci/ci.outputs.\".github/workflows/ci.yml\".jobs.gate.runs-on",
      "jobs.gate.steps" = "ci/ci.outputs.\".github/workflows/ci.yml\".jobs.gate.steps",
      "jobs.gate.strategy" = "ci/ci.outputs.\".github/workflows/ci.yml\".jobs.gate.strategy",
      "jobs.gate.timeout-minutes" = "ci/ci.outputs.\".github/workflows/ci.yml\".jobs.gate.timeout-minutes",
      "jobs.loqui-gate.if" = "github/github.job.\"if\"",
      "jobs.loqui-gate.needs" = "github/github.outputs.\".github/workflows/ci.yml\".jobs.loqui-gate.needs",
      "jobs.loqui-gate.runs-on" = "github/github.job.runs-on",
      "jobs.loqui-gate.steps" = "github/github.outputs.\".github/workflows/ci.yml\".jobs.loqui-gate.steps",
      "jobs.loqui-gate.timeout-minutes" = "github/github.job.timeout-minutes",
      name = "ci/ci.outputs.\".github/workflows/ci.yml\".name",
      on = "ci/ci.outputs.\".github/workflows/ci.yml\".on",
      "permissions.contents" = "ci/ci.outputs.\".github/workflows/ci.yml\".permissions.contents",
    },
    registries = {
      ci = {
        registry = "loqui",
        commit = "43f97acdb513d9361ec7014b837f0051493852eb",
      },
      github = {
        registry = "loqui",
        commit = "43f97acdb513d9361ec7014b837f0051493852eb",
      },
    },
    sources = {
      "jobs.gate.strategy" = 'project,
    },
    containers = {
      concurrency = 'Members,
      jobs = 'Members,
      "jobs.gate" = 'Members,
      "jobs.loqui-gate" = 'Members,
      permissions = 'Members,
    },
  },
  ".github/workflows/release-please.yml" = {
    registries = {
      release-please = {
        registry = "loqui",
        commit = "43f97acdb513d9361ec7014b837f0051493852eb",
      },
    },
    text = {
      hash = "d1a2075e66baf28ec85321a6e553eb0bb5c207989020631233e56a64a38160fb",
      origin = "release-please/release-please.outputs.\".github/workflows/release-please.yml\"",
      source = 'registry,
    },
  },
  ".golangci.yml" = {
    registries = {
      golangci-lint = {
        registry = "loqui",
        commit = "43f97acdb513d9361ec7014b837f0051493852eb",
      },
    },
    text = {
      hash = "2007fbce246374f602e0a705adfa23e4401574772b8c3154a6a03264feab2586",
      origin = "golangci-lint/golangci-lint.outputs.\".golangci.yml\"",
      source = 'registry,
    },
  },
  ".loqui/check-pins.py" = {
    registries = {
      mise = {
        registry = "loqui",
        commit = "43f97acdb513d9361ec7014b837f0051493852eb",
      },
    },
    text = {
      hash = "480a2a784bb96e065e8f2ff06a92c99bc8c84e682a6010aff4eb955d80d99433",
      origin = "mise/mise.outputs.\".loqui/check-pins.py\"",
      source = 'registry,
    },
  },
  ".loqui/forge/github.py" = {
    registries = {
      github = {
        registry = "loqui",
        commit = "43f97acdb513d9361ec7014b837f0051493852eb",
      },
    },
    text = {
      hash = "10a474896b538522a073aa325cece5a5aa21fb84e9496c2121165cebd345bf61",
      origin = "github/github.script",
      source = 'registry,
    },
  },
  ".release-please-manifest.json" = {
    record = {
      scheme = 'meros-1,
      entries = {
        "\".\"" = { seeded = "99f980892d5dcda14eb45933dd2ffcefadc1ca26aeef90025d3b733318b3fcc5" },
      },
    },
    origins = {
      "\".\"" = "release-please/release-please.outputs.\".release-please-manifest.json\".\".\"",
    },
    registries = {
      release-please = {
        registry = "loqui",
        commit = "43f97acdb513d9361ec7014b837f0051493852eb",
      },
    },
    created = true,
  },
  "hk.pkl" = {
    registries = {
      hk = {
        registry = "loqui",
        commit = "43f97acdb513d9361ec7014b837f0051493852eb",
      },
    },
    text = {
      hash = "4ff0378544938d7c8d5c73fea52f778aba1dfff9d712a9e29c1b89d60d10c946",
      origin = "hk/hk.outputs.\"hk.pkl\"",
      source = 'registry,
    },
  },
  "mise.toml" = {
    record = {
      scheme = 'meros-1,
      entries = {
        "hooks.postinstall" = { owned = "b6bf428965e777136c1b0aa4e4ff9d9a6c4c1b50ae743403b7ab6022f6a25249" },
        "settings.experimental" = { owned = "b5bea41b6c623f7c09f1bf24dcae58ebab3c0cdd90ad966bc43a45b44867e12b" },
        "tasks.\"loqui:gens\".description" = { owned = "7059cf147eff6945a7f409fd0a03792e95ede77113e512e09d3876ac0d6f8fbb" },
        "tasks.\"loqui:gens\".run" = { owned = "c5d4f1f34f4108d244d18595266d51354d039aeafdb028924fe9000f67065514" },
        "tasks.\"loqui:protect\".description" = { owned = "aa970b274699fb430f4370b38f9c6d35ab427701a8fdfd32b1bcc6eb31b6e85c" },
        "tasks.\"loqui:protect\".run" = { owned = "f0fac83de57aa059120ed488770dcc5a64ad29a03745513c7ee1a8df616598ed" },
        "tasks.\"test:go\".description" = { owned = "76ce79cc9032ea388d4dc57cd341fdaf530774308fde1d9a8b9d9f5cf44dd4f5" },
        "tasks.\"test:go\".run" = { owned = "21b87d8ba3905b722972b015062532e5ebc43088fd2eae02242ce8034fd32350" },
        "tasks.test.depends[=\"test:*\"]" = { owned = "7f99be9a0fcfe66dd13d5880341407a252bb8192c9b33ffc1434cec9839843c6" },
        "tasks.test.description" = { owned = "b92e650084b966e3007af37522cd4e76db61b293264ce28ddf0feeaf2911f89f" },
        "tools.\"github:noirbizarre/gh-settings\"" = { owned = "a09e2d94133d00d7d72ce4dcb988afb0adf5e34fc0dd8068f9fd582899d63034" },
        "tools.go" = { owned = "e916da012c0d06ea7ed518daa80d7a516194ff446a32200aede1fec46eebccd2" },
        "tools.golangci-lint" = { owned = "ddd8b6a6967273a58e756f9e396a8bc26446016ad099dc24b7ecb01bc9ed021b" },
        "tools.goreleaser" = { owned = "3759b7574b1353f061ca831271797dd304be70a185f4d377ef88e40368d52df7" },
        "tools.hk" = { owned = "3b269e1ece970ba24802d56fa572af6ef4cd3bc14851156a20bd38ac16b527a0" },
        "tools.jactionlint" = { owned = "4da3a32e407f0547e5f68742271d356c7f9e8fd6a02e1dff1f1c58a6310690e7" },
        "tools.shellcheck" = { owned = "3b86e7201bc6023aba138a7b502b5a3d16d3bcc87fb95b1654b716a8a3ea2f6b" },
        "tools.uv" = { owned = "10002d4ecb244059bd44f5116c08e13293402c4fe56f26fa07acafb0ca99df2d" },
        "tools.yq" = { owned = "1039b6c995b129aa3b28918dd651b5a5480182b890ee49a6ec66c6905103d5a4" },
      },
      containers = [
        "hooks",
        "settings",
        "tasks",
        "tasks.\"loqui:gens\"",
        "tasks.\"loqui:protect\"",
        "tasks.\"test:go\"",
        "tasks.test",
        "tasks.test.depends",
        "tools",
      ],
    },
    origins = {
      "hooks.postinstall" = "mise/mise.hooks.postinstall",
      "settings.experimental" = "mise/mise.settings.experimental",
      "tasks.\"loqui:gens\".description" = "mise/mise.tasks.\"loqui:gens\".description",
      "tasks.\"loqui:gens\".run" = "mise/mise.tasks.\"loqui:gens\".run",
      "tasks.\"loqui:protect\".description" = "mise/mise.tasks.\"loqui:protect\".description",
      "tasks.\"loqui:protect\".run" = "mise/mise.tasks.\"loqui:protect\".run",
      "tasks.\"test:go\".description" = "mise/mise.tasks.\"test:go\".description",
      "tasks.\"test:go\".run" = "mise/mise.tasks.\"test:go\".run",
      "tasks.test.depends[=\"test:*\"]" = "mise/mise.tasks.test.depends",
      "tasks.test.description" = "mise/mise.tasks.test.description",
      "tools.\"github:noirbizarre/gh-settings\"" = "mise/mise.tools.\"github:noirbizarre/gh-settings\"",
      "tools.go" = "mise/mise.tools.go",
      "tools.golangci-lint" = "mise/mise.tools.golangci-lint",
      "tools.goreleaser" = "mise/mise.tools.goreleaser",
      "tools.hk" = "mise/mise.tools.hk",
      "tools.jactionlint" = "mise/mise.tools.jactionlint",
      "tools.shellcheck" = "mise/mise.tools.shellcheck",
      "tools.uv" = "mise/mise.tools.uv",
      "tools.yq" = "mise/mise.tools.yq",
    },
    registries = {
      mise = {
        registry = "loqui",
        commit = "43f97acdb513d9361ec7014b837f0051493852eb",
      },
    },
    containers = {
      hooks = 'Members,
      settings = 'Members,
      tasks = 'Members,
      "tasks.\"loqui:check\"" = 'Members,
      "tasks.\"loqui:check-pins\"" = 'Members,
      "tasks.\"loqui:ci\"" = 'Members,
      "tasks.\"loqui:fix\"" = 'Members,
      "tasks.\"loqui:gate-job\"" = 'Members,
      "tasks.\"loqui:gens\"" = 'Members,
      "tasks.\"loqui:protect\"" = 'Members,
      "tasks.\"loqui:update\"" = 'Members,
      "tasks.\"loqui:verify\"" = 'Members,
      "tasks.\"test:go\"" = 'Members,
      "tasks.test" = 'Members,
      "tasks.test.depends" = 'Set,
      tools = 'Members,
    },
    created = true,
  },
  "release-please-config.json" = {
    record = {
      scheme = 'meros-1,
      entries = {
        "\"$schema\"" = { seeded = "fa23e0b8a46ffa09ac2177d1ac0b5658050b9a42096aed2fdf40c762ad2645da" },
        bump-minor-pre-major = { seeded = "b5bea41b6c623f7c09f1bf24dcae58ebab3c0cdd90ad966bc43a45b44867e12b" },
        changelog-sections = { seeded = "7240b445ab16b651f594fb69f26114d56496d9170a19065e0e490a6c18676f3b" },
        include-component-in-tag = { seeded = "fcbcf165908dd18a9e49f7ff27810176db8e9f63b4352213741664245224f8aa" },
        initial-version = { seeded = "8e633b4f41f99d4c388915bc852f2143cf4e9f5eaad70c76a81d4f4aa629eec1" },
        "packages.\".\".release-type" = { seeded = "cdbca2a1e5e496bb4115ba35d19bfac361e6e4ba638e74c6a0552cd8c80c7795" },
      },
      containers = [
        "packages",
        "packages.\".\"",
      ],
    },
    origins = {
      "\"$schema\"" = "release-please/release-please.outputs.\"release-please-config.json\".\"$schema\"",
      bump-minor-pre-major = "release-please/release-please.outputs.\"release-please-config.json\".bump-minor-pre-major",
      changelog-sections = "release-please/release-please.outputs.\"release-please-config.json\".changelog-sections",
      include-component-in-tag = "release-please/release-please.outputs.\"release-please-config.json\".include-component-in-tag",
      initial-version = "release-please/release-please.outputs.\"release-please-config.json\".initial-version",
      "packages.\".\".release-type" = "release-please/release-please.outputs.\"release-please-config.json\".packages.\".\".release-type",
    },
    registries = {
      release-please = {
        registry = "loqui",
        commit = "43f97acdb513d9361ec7014b837f0051493852eb",
      },
    },
    containers = {
      packages = 'Members,
      "packages.\".\"" = 'Members,
    },
    created = true,
  },
}
