# Changelog

## [0.2.0](https://github.com/lareira/ugreen-go/compare/v0.1.0...v0.2.0) (2026-12-29)


### Features

* add Theater and Recycle Bin operations ([#78](https://github.com/lareira/ugreen-go/issues/78)) ([5aa143f](https://github.com/lareira/ugreen-go/commit/5aa143ff675ef4f5ea4055071cabc7035f880106))
* **apps:** add App Center list, install, uninstall, start, stop ([#64](https://github.com/lareira/ugreen-go/issues/64)) ([2f5e8b1](https://github.com/lareira/ugreen-go/commit/2f5e8b162901f6ce9fa94046c68e2439b7a199b4))
* **ci:** add release automation ([#90](https://github.com/lareira/ugreen-go/issues/90)) ([552aed5](https://github.com/lareira/ugreen-go/commit/552aed56ae5e6e2f2c76725f0d4edf722d7fb144))
* **cli:** add CLI skeleton with auth commands and session caching ([#57](https://github.com/lareira/ugreen-go/issues/57)) ([191e7af](https://github.com/lareira/ugreen-go/commit/191e7af99881e6625d1f938935552ae9467d5139))
* **cli:** add read-modify-write update semantics and list edits ([#69](https://github.com/lareira/ugreen-go/issues/69)) ([c3a3f54](https://github.com/lareira/ugreen-go/commit/c3a3f5446c23e06bc6f339e8bc39ac1c45dc8c8c))
* **client:** add async task handle with Wait and Status ([#55](https://github.com/lareira/ugreen-go/issues/55)) ([ac6ed83](https://github.com/lareira/ugreen-go/commit/ac6ed83487a79dd6d008c8350ffacf6ad2a689fa))
* **client:** add heartbeat connectivity probe ([#51](https://github.com/lareira/ugreen-go/issues/51)) ([1ff7667](https://github.com/lareira/ugreen-go/commit/1ff7667ac62e6a65ad567e692e2016d6f8fff333))
* **client:** add logout and session check ([#52](https://github.com/lareira/ugreen-go/issues/52)) ([90d9bc7](https://github.com/lareira/ugreen-go/commit/90d9bc7b5666e66b17e0a693f6e585915bdea5f2))
* **client:** add mock UGOS server harness ([#44](https://github.com/lareira/ugreen-go/issues/44)) ([6b7377f](https://github.com/lareira/ugreen-go/commit/6b7377fa39227c65cfe568df62a0da85c517f864))
* **client:** add RSA login handshake and session sealing ([#48](https://github.com/lareira/ugreen-go/issues/48)) ([4fb7307](https://github.com/lareira/ugreen-go/commit/4fb7307a36d130e4129227f21ac0d958cd2c58b6))
* **client:** add transport, envelope, and pagination ([#45](https://github.com/lareira/ugreen-go/issues/45)) ([a5970f7](https://github.com/lareira/ugreen-go/commit/a5970f770797cd277b67a324885beb158cf9345c))
* **client:** add typed errors and single-flight re-auth ([#53](https://github.com/lareira/ugreen-go/issues/53)) ([852ae9b](https://github.com/lareira/ugreen-go/commit/852ae9bfe9bb34e682d9fee9608d3f48fe8e2f85))
* **client:** seal the confirmation password from the client ([#81](https://github.com/lareira/ugreen-go/issues/81)) ([b1cf45b](https://github.com/lareira/ugreen-go/commit/b1cf45b3633de5820f3cc82a6cdb708a1baaee73))
* **client:** version-less base URL with per-endpoint API version prefixes ([#63](https://github.com/lareira/ugreen-go/issues/63)) ([5ac5db5](https://github.com/lareira/ugreen-go/commit/5ac5db51ec0334376a9d85f97f9b67fc2144f59d))
* **downloads:** add download-center operations ([#76](https://github.com/lareira/ugreen-go/issues/76)) ([0193d81](https://github.com/lareira/ugreen-go/commit/0193d81530a3f0a8a42b69ed1853ed6d7cdf0ba8))
* **files:** add files domain through SDK, CLI, and MCP ([#61](https://github.com/lareira/ugreen-go/issues/61)) ([c30903b](https://github.com/lareira/ugreen-go/commit/c30903b5cc07a3f129b8f4934b28456da0f8c006))
* **groups:** add groups CRUD through SDK, CLI, and MCP ([#71](https://github.com/lareira/ugreen-go/issues/71)) ([c47b09e](https://github.com/lareira/ugreen-go/commit/c47b09edd3daaeeddd274aca71abaf307ae7da1e))
* **iscsi:** add LUN, target, group, and settings management ([#73](https://github.com/lareira/ugreen-go/issues/73)) ([01c2636](https://github.com/lareira/ugreen-go/commit/01c2636c1c8f8fadd483ad7d14864f1e4ddf2c66))
* **logs:** add Log Center query, filters, and export ([#68](https://github.com/lareira/ugreen-go/issues/68)) ([505952f](https://github.com/lareira/ugreen-go/commit/505952ff199ead0fe8d60cef7795af9e5dea87d9))
* **mcp:** add ugreen-mcp MCP server with auth tools ([#58](https://github.com/lareira/ugreen-go/issues/58)) ([3ab4dd7](https://github.com/lareira/ugreen-go/commit/3ab4dd76d4d780d35840b7d8df91039ed18108ca))
* **network:** add interface read/write and network settings ([#74](https://github.com/lareira/ugreen-go/issues/74)) ([b3f81ad](https://github.com/lareira/ugreen-go/commit/b3f81ad5fe3fed1c8d1f850d11bf0e1c5b1ff761))
* **photos:** add photo library, albums, and thumbnail reindex ([#77](https://github.com/lareira/ugreen-go/issues/77)) ([2c2b8b8](https://github.com/lareira/ugreen-go/commit/2c2b8b8ab2519680e86b7842bad0b34b0027af45))
* scaffolding — module, license, CI, docs skeleton (S0) ([#43](https://github.com/lareira/ugreen-go/issues/43)) ([2e48fd8](https://github.com/lareira/ugreen-go/commit/2e48fd862c6872c9eb2e8b0c3e81f05151f3a02b))
* share credential management between the CLI and MCP ([#83](https://github.com/lareira/ugreen-go/issues/83)) ([42fca87](https://github.com/lareira/ugreen-go/commit/42fca8781831cef9392b9ebdc5e522170ef000fe))
* **shares:** add shared folders CRUD through SDK, CLI, and MCP ([#72](https://github.com/lareira/ugreen-go/issues/72)) ([5ff583e](https://github.com/lareira/ugreen-go/commit/5ff583e3a1b94d15745bd84a26bf6cf16124bd3c))
* **snapshots:** add filesystem snapshot operations ([#75](https://github.com/lareira/ugreen-go/issues/75)) ([3211d4e](https://github.com/lareira/ugreen-go/commit/3211d4e7676eca1dc7bca53677399ff8222f1055))
* **syncbackup:** add Sync & Backup domain through SDK, CLI, and MCP ([#66](https://github.com/lareira/ugreen-go/issues/66)) ([92ef9cb](https://github.com/lareira/ugreen-go/commit/92ef9cbcb42abf035120179fb748bbe3096eeab9))
* **system:** add system info operations and version contract ([#59](https://github.com/lareira/ugreen-go/issues/59)) ([218efdc](https://github.com/lareira/ugreen-go/commit/218efdc4cc29b3ca70208a4fbafe7224450ac4f7))
* **tools:** add Playwright capture script for API discovery ([#54](https://github.com/lareira/ugreen-go/issues/54)) ([94c2e25](https://github.com/lareira/ugreen-go/commit/94c2e25a24578c5116fd277b89952730a4e7244e))
* **users:** add users CRUD through SDK, CLI, and MCP ([#70](https://github.com/lareira/ugreen-go/issues/70)) ([281e5f8](https://github.com/lareira/ugreen-go/commit/281e5f8a2e39209b6eb377a794130b212c211f89))
* **validate:** add SDK-side request validation layer ([#56](https://github.com/lareira/ugreen-go/issues/56)) ([8c8a293](https://github.com/lareira/ugreen-go/commit/8c8a2938dbb84004fbb486f6ac9eff794d577dd5))
* **volumes:** add volumes domain through SDK, CLI, and MCP ([#60](https://github.com/lareira/ugreen-go/issues/60)) ([f9be3fc](https://github.com/lareira/ugreen-go/commit/f9be3fc2d11a9c196c35e102ddabf9ef2a65de3e))


### Bug Fixes

* address real-NAS sweep findings ([#89](https://github.com/lareira/ugreen-go/issues/89)) ([bd797dd](https://github.com/lareira/ugreen-go/commit/bd797ddead8b8a6ad8e59f5ecacc0f30e902ed29))
* **ci:** update opencode review model to deepseek-v4.1-flash ([#65](https://github.com/lareira/ugreen-go/issues/65)) ([7de2c3a](https://github.com/lareira/ugreen-go/commit/7de2c3af698e8d94bbd0f0f80c22b0ff2512bc78))
