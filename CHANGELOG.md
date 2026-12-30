# Changelog

## [1.0.0](https://github.com/lareira/ugreen-go/compare/v0.2.0...v1.0.0) (2026-12-30)


### Features

* **client:** name the sync/backup and download-center error codes ([05a7aad](https://github.com/lareira/ugreen-go/commit/05a7aada7a253dca0161fd36677b6c58d07e2259))


### Miscellaneous Chores

* release 1.0.0 ([02e0216](https://github.com/lareira/ugreen-go/commit/02e02168e8a9d930ff37f56730fb06c28ab10501))

## [0.2.0](https://github.com/lareira/ugreen-go/compare/v0.1.0...v0.2.0) (2026-12-29)


### Features

* add Theater and Recycle Bin operations ([#78](https://github.com/lareira/ugreen-go/issues/78)) ([5aa143f](https://github.com/lareira/ugreen-go/commit/56ab6d8316f44b6169e1ed917d9d33deded82856))
* **apps:** add App Center list, install, uninstall, start, stop ([#64](https://github.com/lareira/ugreen-go/issues/64)) ([2f5e8b1](https://github.com/lareira/ugreen-go/commit/76a1454a350deb7d5d0fce59c23b422848ea3817))
* **ci:** add release automation ([#90](https://github.com/lareira/ugreen-go/issues/90)) ([552aed5](https://github.com/lareira/ugreen-go/commit/f49efe22c071e7da6c74e6a04fbc0607ae2a8143))
* **cli:** add CLI skeleton with auth commands and session caching ([#57](https://github.com/lareira/ugreen-go/issues/57)) ([191e7af](https://github.com/lareira/ugreen-go/commit/0bece4faae5b5ca4e7512ba7c680614e1f29b09f))
* **cli:** add read-modify-write update semantics and list edits ([#69](https://github.com/lareira/ugreen-go/issues/69)) ([c3a3f54](https://github.com/lareira/ugreen-go/commit/bd21c71727dbf0c11659fcd7c5674b3c8073804a))
* **client:** add async task handle with Wait and Status ([#55](https://github.com/lareira/ugreen-go/issues/55)) ([ac6ed83](https://github.com/lareira/ugreen-go/commit/cbb542225338d53fef55f0fe7e995ba1ab41f5d1))
* **client:** add heartbeat connectivity probe ([#51](https://github.com/lareira/ugreen-go/issues/51)) ([1ff7667](https://github.com/lareira/ugreen-go/commit/c75553d3a094db77520528bfa9b149eaf481311e))
* **client:** add logout and session check ([#52](https://github.com/lareira/ugreen-go/issues/52)) ([90d9bc7](https://github.com/lareira/ugreen-go/commit/e13a8331e76e551759374553406a62f5f122e7d5))
* **client:** add mock UGOS server harness ([#44](https://github.com/lareira/ugreen-go/issues/44)) ([6b7377f](https://github.com/lareira/ugreen-go/commit/a5b219362ceca11f25fe1b72de953e0e4945359f))
* **client:** add RSA login handshake and session sealing ([#48](https://github.com/lareira/ugreen-go/issues/48)) ([4fb7307](https://github.com/lareira/ugreen-go/commit/e83c8a35d8933a4d9a4f74a736e717f9c3d41f6c))
* **client:** add transport, envelope, and pagination ([#45](https://github.com/lareira/ugreen-go/issues/45)) ([a5970f7](https://github.com/lareira/ugreen-go/commit/d57c1ecb54a12893d101b86649e6bca475def1d7))
* **client:** add typed errors and single-flight re-auth ([#53](https://github.com/lareira/ugreen-go/issues/53)) ([852ae9b](https://github.com/lareira/ugreen-go/commit/d397557bd33de4333df087a59a0df898a4e5235f))
* **client:** seal the confirmation password from the client ([#81](https://github.com/lareira/ugreen-go/issues/81)) ([b1cf45b](https://github.com/lareira/ugreen-go/commit/1766014704ca82f9fdedeb53e97717ae23ed053b))
* **client:** version-less base URL with per-endpoint API version prefixes ([#63](https://github.com/lareira/ugreen-go/issues/63)) ([5ac5db5](https://github.com/lareira/ugreen-go/commit/7d38174fc3433171a5fe51bf1179868cf51cadfd))
* **downloads:** add download-center operations ([#76](https://github.com/lareira/ugreen-go/issues/76)) ([0193d81](https://github.com/lareira/ugreen-go/commit/76b439b513611918627bdf98301da1a4c200693a))
* **files:** add files domain through SDK, CLI, and MCP ([#61](https://github.com/lareira/ugreen-go/issues/61)) ([c30903b](https://github.com/lareira/ugreen-go/commit/45cb9912e4ebf36c817af17e28651e8bc289d138))
* **groups:** add groups CRUD through SDK, CLI, and MCP ([#71](https://github.com/lareira/ugreen-go/issues/71)) ([c47b09e](https://github.com/lareira/ugreen-go/commit/5f5bd3e6c8129ed36dde84f893f4ffcf8338f73d))
* **iscsi:** add LUN, target, group, and settings management ([#73](https://github.com/lareira/ugreen-go/issues/73)) ([01c2636](https://github.com/lareira/ugreen-go/commit/844d1266938a0ef7cb612b3aca0e206a77f5250b))
* **logs:** add Log Center query, filters, and export ([#68](https://github.com/lareira/ugreen-go/issues/68)) ([505952f](https://github.com/lareira/ugreen-go/commit/087a9e301f2075cca8d16b0eb248cac9b9bbb3cd))
* **mcp:** add ugreen-mcp MCP server with auth tools ([#58](https://github.com/lareira/ugreen-go/issues/58)) ([3ab4dd7](https://github.com/lareira/ugreen-go/commit/5762124d68a1e689122b2e29ac0d70a402e29fb4))
* **network:** add interface read/write and network settings ([#74](https://github.com/lareira/ugreen-go/issues/74)) ([b3f81ad](https://github.com/lareira/ugreen-go/commit/3c719310f781be28764e90e58f226c3718b8b2af))
* **photos:** add photo library, albums, and thumbnail reindex ([#77](https://github.com/lareira/ugreen-go/issues/77)) ([2c2b8b8](https://github.com/lareira/ugreen-go/commit/4623657771f411b789b94bfc7ab524a3534856a8))
* scaffolding — module, license, CI, docs skeleton (S0) ([#43](https://github.com/lareira/ugreen-go/issues/43)) ([2e48fd8](https://github.com/lareira/ugreen-go/commit/4305b0d03033f71db4203af9aa6032cb90a57ea6))
* share credential management between the CLI and MCP ([#83](https://github.com/lareira/ugreen-go/issues/83)) ([42fca87](https://github.com/lareira/ugreen-go/commit/a038605aa7b977ab37809ab9538a0b56796e3a50))
* **shares:** add shared folders CRUD through SDK, CLI, and MCP ([#72](https://github.com/lareira/ugreen-go/issues/72)) ([5ff583e](https://github.com/lareira/ugreen-go/commit/1d2eb9fa6062df68ec63b23665214c6e2123629b))
* **snapshots:** add filesystem snapshot operations ([#75](https://github.com/lareira/ugreen-go/issues/75)) ([3211d4e](https://github.com/lareira/ugreen-go/commit/a564409156aa5d6680a5702aa8fa4fe437f0da96))
* **syncbackup:** add Sync & Backup domain through SDK, CLI, and MCP ([#66](https://github.com/lareira/ugreen-go/issues/66)) ([92ef9cb](https://github.com/lareira/ugreen-go/commit/ee8e0da02ec8bb60a8c893320d5502b200718447))
* **system:** add system info operations and version contract ([#59](https://github.com/lareira/ugreen-go/issues/59)) ([218efdc](https://github.com/lareira/ugreen-go/commit/b4efdd8325d6d189c635fb2ca057cfa0af4debbc))
* **tools:** add Playwright capture script for API discovery ([#54](https://github.com/lareira/ugreen-go/issues/54)) ([94c2e25](https://github.com/lareira/ugreen-go/commit/ee93f83de9229ebb826d89b3ef13ea4e938a3b4b))
* **users:** add users CRUD through SDK, CLI, and MCP ([#70](https://github.com/lareira/ugreen-go/issues/70)) ([281e5f8](https://github.com/lareira/ugreen-go/commit/f30b4cbcbd39b7b9eeb1a179a326c99e20cea4d4))
* **validate:** add SDK-side request validation layer ([#56](https://github.com/lareira/ugreen-go/issues/56)) ([8c8a293](https://github.com/lareira/ugreen-go/commit/cc53a3935b170cf311b3fe44c0395d0c1580309c))
* **volumes:** add volumes domain through SDK, CLI, and MCP ([#60](https://github.com/lareira/ugreen-go/issues/60)) ([f9be3fc](https://github.com/lareira/ugreen-go/commit/ba6c0099514db69e82a5b65ef5bfeb2538dca27a))


### Bug Fixes

* address real-NAS sweep findings ([#89](https://github.com/lareira/ugreen-go/issues/89)) ([bd797dd](https://github.com/lareira/ugreen-go/commit/337b40638c646fb84ab9aa9cd4f783170e445d97))
* **ci:** update opencode review model to deepseek-v4.1-flash ([#65](https://github.com/lareira/ugreen-go/issues/65)) ([7de2c3a](https://github.com/lareira/ugreen-go/commit/f58e38c9507fe4fa4f75134c2d7bb1488099485e))
