OpenRTC — Third-Party Upstreams

This document tracks third-party source code, libraries, and external components used or evaluated by OpenRTC.

The purpose is to maintain license compliance, source provenance, and transparency.

1. General Policy

OpenRTC prefers upstream dependencies over copying external source code.

Every third-party component must be reviewed before integration.

A repository listed in this document is not automatically an approved dependency.

2. Upstream Registry

olcRTC

- Repository: https://github.com/ghostlane-project/olcrtc
- Language: Go
- License: Apache-2.0 (verify exact revision)
- Purpose: WebRTC-based transport engine.
- Integration status: Planned / under evaluation.
- Local modifications: None.

webrtc-rs

- Repository: https://github.com/webrtc-rs/webrtc
- Language: Rust
- License: To be verified.
- Purpose: WebRTC implementation reference.
- Integration status: Research only.
- Local modifications: None.

olcOS Android

- Repository: https://github.com/olcOS/olcos-android
- Language: Kotlin
- License: To be verified.
- Purpose: Android VPN client architecture reference.
- Integration status: Research only.
- Local modifications: None.

olcOS Core

- Repository: https://github.com/olcOS/olcos-core
- Language: Go
- License: To be verified.
- Purpose: Networking core reference.
- Integration status: Research only.
- Local modifications: None.

whitelist-bypass

- Repository: https://github.com/kulikov0/whitelist-bypass
- Language: Go
- License: MIT (verify exact revision).
- Purpose: WebRTC tunneling architecture reference.
- Integration status: Research only.
- Local modifications: None.

3. Required Information

Before integrating an upstream component, record:

- Project name.
- Original repository URL.
- Exact commit SHA or release tag.
- Original author or organization.
- License identifier.
- Required copyright notices.
- Dependency list.
- Integration method.
- Local modifications.
- Date of review.

4. License Compliance

OpenRTC original source code is intended to be licensed under MIT.

Third-party components retain their original licenses.

Requirements:

1. Preserve original copyright notices.
2. Include applicable LICENSE files.
3. Include Apache-2.0 NOTICE files when required.
4. Document modifications to third-party source code.
5. Review transitive dependencies.
6. Do not remove upstream attribution.
7. Do not assume that a public repository permits unrestricted reuse.

GPL-licensed and non-commercial-only components require a separate licensing decision before integration.

5. Source Integration Rules

- Prefer official releases and upstream repositories.
- Pin dependencies to specific versions or commits.
- Avoid untracked source modifications.
- Keep vendored code in clearly separated directories.
- Never mix third-party source code with original OpenRTC code without attribution.
- Keep dependency updates reproducible.
- Document security fixes and local patches.

6. Directory Convention

third_party/
├── UPSTREAMS.md
├── licenses/
└── patches/

The "licenses/" directory stores applicable third-party license texts.

The "patches/" directory stores documented patches when modifying upstream components is unavoidable.

Do not copy entire upstream repositories into this directory unless there is a specific technical reason.

7. Current Status

No third-party source code has been vendored into OpenRTC.

All listed projects are currently research references or integration candidates.

8. Change Log

Date| Change
2026-12-05| Initial upstream registry created

## Audited olcRTC revision

- Repository: https://github.com/ghostlane-project/olcrtc
- Go module: github.com/openlibrecommunity/olcrtc
- Branch: proofkit
- Audited commit: 353c5eb0ea1f6f09e778c2a303ff13a3ad0998e3
- Minimum Go version declared by upstream: 1.26.3

The commit above is the exact upstream revision audited during
initial OpenRTC integration research. It is not yet vendored or
integrated into the OpenRTC Go module.
