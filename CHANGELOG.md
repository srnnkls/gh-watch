# Changelog

## [0.7.9](https://github.com/srnnkls/gh-watch/compare/v0.7.8...v0.7.9) (2026-12-28)


### Bug Fixes

* end a request in flight when a watch is interrupted ([12b4cea](https://github.com/srnnkls/gh-watch/commit/12b4cea098b3de546ea0783eec8234a4b8bb4e1a))


### Documentation

* drop bold from the README and the plugin's skills ([3a18fdd](https://github.com/srnnkls/gh-watch/commit/3a18fddceb82bef09903f254238041694fc37eb1))


### Miscellaneous Tasks

* lint the pages agents read with loqui.agents ([59655cc](https://github.com/srnnkls/gh-watch/commit/59655cc0af04de50ae9d4713f4048709975eea2d))
* take loqui 0.6 by version range ([9eefc90](https://github.com/srnnkls/gh-watch/commit/9eefc90b06029e8758eb2bbbd76a56efed1a853e))

## [0.7.8](https://github.com/srnnkls/gh-watch/compare/v0.7.7...v0.7.8) (2026-12-27)


### Bug Fixes

* **hook:** give a background session its watch's command instead of starting it ([#23](https://github.com/srnnkls/gh-watch/issues/23)) ([d7c7e05](https://github.com/srnnkls/gh-watch/commit/d7c7e05c99aafbecad4cf6dc8d23f6529c0a8bb8))
* report CI cancelled by a newer push as superseded, not failed ([#22](https://github.com/srnnkls/gh-watch/issues/22)) ([999374b](https://github.com/srnnkls/gh-watch/commit/999374b402b0b67efee667338ff07e086e3caaac))

## [0.7.7](https://github.com/srnnkls/gh-watch/compare/v0.7.6...v0.7.7) (2026-12-27)


### Miscellaneous Tasks

* take loqui 9a84025 ([#24](https://github.com/srnnkls/gh-watch/issues/24)) ([502cf1c](https://github.com/srnnkls/gh-watch/commit/502cf1c010addd91acca18ab86e1f8623d6b45d2))

## [0.7.6](https://github.com/srnnkls/gh-watch/compare/v0.7.5...v0.7.6) (2026-12-21)


### Miscellaneous Tasks

* need gens 0.3.2 ([#20](https://github.com/srnnkls/gh-watch/issues/20)) ([1d67f71](https://github.com/srnnkls/gh-watch/commit/1d67f7132d6de04774f8de1e8182df8356745111))

## [0.7.5](https://github.com/srnnkls/gh-watch/compare/v0.7.4...v0.7.5) (2026-12-19)


### Miscellaneous Tasks

* take loqui d4b36a6 and need gens 0.3.1, which pins no core ([#18](https://github.com/srnnkls/gh-watch/issues/18)) ([885e9be](https://github.com/srnnkls/gh-watch/commit/885e9bedf79b560af6996cf1cfe14a1e08d21937))

## [0.7.4](https://github.com/srnnkls/gh-watch/compare/v0.7.3...v0.7.4) (2026-12-17)


### Bug Fixes

* **hook:** match wrapped commands and watch the --head branch's PR ([#17](https://github.com/srnnkls/gh-watch/issues/17)) ([cc52669](https://github.com/srnnkls/gh-watch/commit/cc526695daf5a09c7f89c0423a831afe9900aaaf))


### Miscellaneous Tasks

* take loqui 4b1c720 ([#16](https://github.com/srnnkls/gh-watch/issues/16)) ([8ebc2bc](https://github.com/srnnkls/gh-watch/commit/8ebc2bcb3cbfee965f2365ff52f48eb16db6b9f5))
* take loqui d4da3b8 and gens 0.2.2, lock tools in mise.lock ([#14](https://github.com/srnnkls/gh-watch/issues/14)) ([2541dfc](https://github.com/srnnkls/gh-watch/commit/2541dfc94f1456f8a6b8373d7a8f6de3efc8499c))

## [0.7.3](https://github.com/srnnkls/gh-watch/compare/v0.7.2...v0.7.3) (2026-12-15)


### Bug Fixes

* **hook:** watch the release tag of a repository without GitHub releases ([#13](https://github.com/srnnkls/gh-watch/issues/13)) ([3a21793](https://github.com/srnnkls/gh-watch/commit/3a21793c464b5d8fdad29feb17b8fe19a6823a1c))


### Miscellaneous Tasks

* migrate to loqui 987a047 ([#11](https://github.com/srnnkls/gh-watch/issues/11)) ([9cf73ca](https://github.com/srnnkls/gh-watch/commit/9cf73ca16f06f0d3b089db2b495d6fed5c1359ab))

## [0.7.2](https://github.com/srnnkls/gh-watch/compare/v0.7.1...v0.7.2) (2026-12-13)


### Bug Fixes

* **statefile:** create the state file's directory before saving ([8155c4b](https://github.com/srnnkls/gh-watch/commit/8155c4b60b7b8cc7e9936bb412ebaf22d93c53d5))

## [0.7.1](https://github.com/srnnkls/gh-watch/compare/v0.7.0...v0.7.1) (2026-12-13)


### Bug Fixes

* **hook:** follow cd and -R for PR and merge commands too ([52b173e](https://github.com/srnnkls/gh-watch/commit/52b173e7ffdcfcec6a4d65b64ce12c1fd3b05224))

## [0.7.0](https://github.com/srnnkls/gh-watch/compare/v0.6.0...v0.7.0) (2026-12-13)


### Features

* start and deliver agent watches with gh watch hook ([7948003](https://github.com/srnnkls/gh-watch/commit/7948003cf2f695dee670f7d65ebad28900d72aeb))

## [0.6.0](https://github.com/srnnkls/gh-watch/compare/v0.5.1...v0.6.0) (2026-12-10)


### Features

* watch a release until it is published, built and has its assets ([2a5e57f](https://github.com/srnnkls/gh-watch/commit/2a5e57ff683c743a569c0352f9856ab61887e70c))


### Miscellaneous Tasks

* gate on ubuntu only ([cabefc0](https://github.com/srnnkls/gh-watch/commit/cabefc00bd753b10fac944ae14f3f537b9ada7b1))

## [0.5.1](https://github.com/srnnkls/gh-watch/compare/v0.5.0...v0.5.1) (2026-12-09)


### Bug Fixes

* **commit:** watch a fork's commit in the fork, and log polls under GH_WATCH_DEBUG ([2e352de](https://github.com/srnnkls/gh-watch/commit/2e352deb730de12c499481684a5cf66218cffc66))


### Testing

* **commit:** resolve repositories against a fixed gh config ([5ac3bbf](https://github.com/srnnkls/gh-watch/commit/5ac3bbf524b553c36f01e11e65f87f577357cc58))


### Miscellaneous Tasks

* pin Go through loqui's go package ([f05c89a](https://github.com/srnnkls/gh-watch/commit/f05c89a50b9f531d81db34c0125abd3d0832cdc4))
* release through loqui's release-please flow as a gh extension ([f9b3a54](https://github.com/srnnkls/gh-watch/commit/f9b3a549c9cbee3995168b2495b55685a9dccc09))
