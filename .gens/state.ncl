# Written by gens sync: what it wrote into each file, and where each value came from.
{
  ".github/settings.yml" = {
    record = {
      scheme = 'meros-1,
      entries = {
        "actions.can_approve_pull_request_reviews" = { owned = "b5bea41b6c623f7c09f1bf24dcae58ebab3c0cdd90ad966bc43a45b44867e12b" },
        "actions.default_workflow_permissions" = { owned = "6f3658822a73dc4c1d09ba64a062d0d1ef89fb250f5f5923c3a1755c2f63b1db" },
        rulesets = { owned = "4855a0fb01e0b20f56deb70e1a0609e435584b2f3dfd3eaa85c86017496f7268" },
        version = { owned = "6b86b273ff34fce19d6b804eff5a3f5747ada4eaa22f1d49c01e52ddb7875b4b" },
      },
      containers = [
        "actions",
      ],
    },
    origins = {
      "actions.can_approve_pull_request_reviews" = "gh-settings/gh-settings.actions.can_approve_pull_request_reviews",
      "actions.default_workflow_permissions" = "gh-settings/gh-settings.actions.default_workflow_permissions",
      rulesets = "gh-settings/gh-settings.rulesets",
      version = "gh-settings/gh-settings.version",
    },
    registries = {
      gh-settings = {
        registry = "loqui",
        commit = "9a8402588d3ea84b6e66a3d5b35cf9adc2126cc7",
      },
    },
    created = true,
  },
  ".github/workflows/ci.yml" = {
    record = {
      scheme = 'meros-1,
      entries = {
        "concurrency.cancel-in-progress" = { owned = "b5bea41b6c623f7c09f1bf24dcae58ebab3c0cdd90ad966bc43a45b44867e12b" },
        "concurrency.group" = { owned = "a54c088b6b140772bcd5d81f895caaa34f82a99be678dcf350ac4fd07ff47d69" },
        "jobs.gate.env.MISE_LOCKED" = { owned = "391552c099c101b131feaf24c5795a6a15bc8ec82015424e0d2b4274a369a0bf" },
        "jobs.gate.env.MISE_LOCKED_SCOPES" = { owned = "471cacee86a419f75111098ba664eeb1e7db51b9436a9821c23851df5ed52c15" },
        "jobs.gate.runs-on" = { owned = "143aa7b7add26b5b9dac6a97b3c390d5c93105c52bf6bb961bd28bc38176114a" },
        "jobs.gate.steps" = { owned = "47f3b42fb2c2fb448df143f949007a8bc40e235891df2c7edc24cd7c728768af" },
        "jobs.gate.strategy" = { owned = "e458be59f2fbac89387195b0c55a2f10e06439d7b5c79610ba488d4ffc05e6b7" },
        "jobs.gate.timeout-minutes" = { owned = "624b60c58c9d8bfb6ff1886c2fd605d2adeb6ea4da576068201b6c6958ce93f4" },
        name = { owned = "ef173e6ef1eadabebf697a84c0c819b54cd6176f87a2d15098eb6316e5d84b12" },
        on = { owned = "8a324c0626f6d862860cca96e075031faea73ddbc51d230f2c6ea2d54088c164" },
        "permissions.contents" = { owned = "6f3658822a73dc4c1d09ba64a062d0d1ef89fb250f5f5923c3a1755c2f63b1db" },
      },
      containers = [
        "concurrency",
        "jobs.gate",
        "jobs.gate.env",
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
      "concurrency.cancel-in-progress" = "github-actions/github-actions.workflow.concurrency.cancel-in-progress",
      "concurrency.group" = "github-actions/github-actions.workflow.concurrency.group",
      "jobs.gate.env.MISE_LOCKED" = "github-actions/github-actions.workflow.jobs.gate.env.MISE_LOCKED",
      "jobs.gate.env.MISE_LOCKED_SCOPES" = "github-actions/github-actions.workflow.jobs.gate.env.MISE_LOCKED_SCOPES",
      "jobs.gate.runs-on" = "github-actions/github-actions.workflow.jobs.gate.runs-on",
      "jobs.gate.steps" = "github-actions/github-actions.outputs.\".github/workflows/ci.yml\".jobs.gate.steps",
      "jobs.gate.strategy" = "github-actions/github-actions.workflow.jobs.gate.strategy",
      "jobs.gate.timeout-minutes" = "github-actions/github-actions.workflow.jobs.gate.timeout-minutes",
      name = "github-actions/github-actions.workflow.name",
      on = "github-actions/github-actions.workflow.on",
      "permissions.contents" = "github-actions/github-actions.workflow.permissions.contents",
    },
    registries = {
      github-actions = {
        registry = "loqui",
        commit = "9a8402588d3ea84b6e66a3d5b35cf9adc2126cc7",
      },
    },
    sources = {
      "jobs.gate.strategy" = 'project,
    },
  },
  ".github/workflows/release-please.yml" = {
    registries = {
      release-please = {
        registry = "loqui",
        commit = "9a8402588d3ea84b6e66a3d5b35cf9adc2126cc7",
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
        commit = "9a8402588d3ea84b6e66a3d5b35cf9adc2126cc7",
      },
    },
    text = {
      hash = "1adcb8ed31df9315ea99e084195b34a71737045e07c59e4b548af39afb5811fc",
      origin = "golangci-lint/golangci-lint.config",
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
        commit = "9a8402588d3ea84b6e66a3d5b35cf9adc2126cc7",
      },
    },
    sources = {
      "\".\"" = 'project,
    },
    created = true,
  },
  "hk.pkl" = {
    registries = {
      hk = {
        registry = "loqui",
        commit = "9a8402588d3ea84b6e66a3d5b35cf9adc2126cc7",
      },
    },
    text = {
      hash = "e82a230ab2b7ae40470eb921b7ac50c6d04958335e2f2f1f459e895a909e22b1",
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
        "settings.lockfile" = { owned = "b5bea41b6c623f7c09f1bf24dcae58ebab3c0cdd90ad966bc43a45b44867e12b" },
        "settings.lockfile_platforms[=\"linux-x64\"]" = { owned = "8def0d7e4a8dd04bd853afa8d981a0fad00544bc8fcf500a450912f130bab394" },
        "settings.lockfile_platforms[=\"macos-arm64\"]" = { owned = "b995fbcf0f43e0f868d64448ce086ce9b2be4840e5444a415c01ab493302c60f" },
        "tasks.\"test:go\".description" = { owned = "76ce79cc9032ea388d4dc57cd341fdaf530774308fde1d9a8b9d9f5cf44dd4f5" },
        "tasks.\"test:go\".run" = { owned = "21b87d8ba3905b722972b015062532e5ebc43088fd2eae02242ce8034fd32350" },
        "tasks.test.depends[=\"test:*\"]" = { owned = "7f99be9a0fcfe66dd13d5880341407a252bb8192c9b33ffc1434cec9839843c6" },
        "tasks.test.description" = { owned = "b92e650084b966e3007af37522cd4e76db61b293264ce28ddf0feeaf2911f89f" },
        "tools.\"github:noirbizarre/gh-settings\"" = { owned = "a09e2d94133d00d7d72ce4dcb988afb0adf5e34fc0dd8068f9fd582899d63034" },
        "tools.arbitre" = { owned = "536c8d78e8a0acbef96c0881c0b313c1dc7090176417df5982b2c7c82423ca16" },
        "tools.go" = { owned = "e916da012c0d06ea7ed518daa80d7a516194ff446a32200aede1fec46eebccd2" },
        "tools.golangci-lint" = { owned = "ddd8b6a6967273a58e756f9e396a8bc26446016ad099dc24b7ecb01bc9ed021b" },
        "tools.goreleaser" = { owned = "3759b7574b1353f061ca831271797dd304be70a185f4d377ef88e40368d52df7" },
        "tools.hk" = { owned = "3b269e1ece970ba24802d56fa572af6ef4cd3bc14851156a20bd38ac16b527a0" },
        "tools.shellcheck" = { owned = "3b86e7201bc6023aba138a7b502b5a3d16d3bcc87fb95b1654b716a8a3ea2f6b" },
        "tools.uv" = { owned = "10002d4ecb244059bd44f5116c08e13293402c4fe56f26fa07acafb0ca99df2d" },
      },
      containers = [
        "hooks",
        "settings",
        "settings.lockfile_platforms",
        "tasks",
        "tasks.\"test:go\"",
        "tasks.test",
        "tasks.test.depends",
        "tools",
      ],
    },
    origins = {
      "hooks.postinstall" = "hk/hk.mise.hooks.postinstall",
      "settings.experimental" = "mise/mise.settings.experimental",
      "settings.lockfile" = "mise/mise.settings.lockfile",
      "settings.lockfile_platforms[=\"linux-x64\"]" = "mise/mise.settings.lockfile_platforms",
      "settings.lockfile_platforms[=\"macos-arm64\"]" = "mise/mise.settings.lockfile_platforms",
      "tasks.\"test:go\".description" = "mise/mise.tasks.\"test:go\".description",
      "tasks.\"test:go\".run" = "mise/mise.tasks.\"test:go\".run",
      "tasks.test.depends[=\"test:*\"]" = "mise/mise.tasks.test.depends",
      "tasks.test.description" = "mise/mise.tasks.test.description",
      "tools.\"github:noirbizarre/gh-settings\"" = "gh-settings/gh-settings.mise.tools.\"github:noirbizarre/gh-settings\"",
      "tools.arbitre" = "mise/mise.tools.arbitre",
      "tools.go" = "mise/mise.tools.go",
      "tools.golangci-lint" = "mise/mise.tools.golangci-lint",
      "tools.goreleaser" = "mise/mise.tools.goreleaser",
      "tools.hk" = "hk/hk.mise.tools.hk",
      "tools.shellcheck" = "mise/mise.tools.shellcheck",
      "tools.uv" = "mise/mise.tools.uv",
    },
    registries = {
      gh-settings = {
        registry = "loqui",
        commit = "9a8402588d3ea84b6e66a3d5b35cf9adc2126cc7",
      },
      hk = {
        registry = "loqui",
        commit = "9a8402588d3ea84b6e66a3d5b35cf9adc2126cc7",
      },
      mise = {
        registry = "loqui",
        commit = "9a8402588d3ea84b6e66a3d5b35cf9adc2126cc7",
      },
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
        commit = "9a8402588d3ea84b6e66a3d5b35cf9adc2126cc7",
      },
    },
    created = true,
  },
}
