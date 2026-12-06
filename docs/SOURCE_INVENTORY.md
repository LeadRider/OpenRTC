OpenRTC — Source Inventory

This document tracks external projects evaluated for research, interoperability, and possible integration into OpenRTC.

Important: Listing a project here does not mean its source code has been copied, integrated, or approved for use.

All dependencies must undergo technical and license review before integration.

---

1. Transport Engines

1.1 olcRTC

- Repository: https://github.com/ghostlane-project/olcrtc
- Language: Go
- License: Apache-2.0
- Purpose: Encrypted TCP-over-WebRTC transport engine.
- Status: Integrated as a pinned Go module dependency
  (`v0.17.1-0.20261203214610-353c5eb0ea1f`).
- Priority: High.

Areas to investigate:

- Public Go API.
- Session lifecycle.
- DataChannel and media-carried transport modes.
- Android integration through gomobile.
- Encryption and multiplexing.
- Build requirements and dependencies.

Integration policy: Prefer using the upstream library through a narrow Go adapter instead of copying its implementation.

1.2 webrtc-rs

- Repository: https://github.com/webrtc-rs/webrtc
- Language: Rust
- License: To be verified against the exact revision.
- Purpose: Rust implementation of WebRTC.
- Status: Research reference.
- Priority: Low.

Areas to investigate:

- Compatibility with the selected transport architecture.
- API maturity.
- Android support.
- Performance and resource usage.

Integration policy: Do not introduce a second WebRTC stack unless a concrete technical requirement justifies it.

---

2. Android Projects

2.1 olcOS Android

- Repository: https://github.com/olcOS/olcos-android
- Language: Kotlin, Jetpack Compose.
- License: To be verified at repository and dependency level.
- Purpose: Android client implementation and VPN integration reference.
- Status: Research reference.
- Priority: Medium.

Areas to investigate:

- Android application architecture.
- VpnService lifecycle.
- TUN integration.
- UI and configuration management.
- Native core communication.

2.2 olcOS Core

- Repository: https://github.com/olcOS/olcos-core
- Language: Go.
- License: To be verified for the exact revision and individual components.
- Purpose: Shared networking core and transport integration reference.
- Status: Research reference.
- Priority: Medium.

Areas to investigate:

- Core interfaces.
- olcRTC integration.
- Session management.
- Android binding strategy.
- Dependency structure.

---

3. Networking References

3.1 whitelist-bypass

- Repository: https://github.com/kulikov0/whitelist-bypass
- Language: Go.
- License: MIT.
- Purpose: WebRTC-based traffic tunneling reference.
- Status: Research reference.
- Priority: High.

Areas to investigate:

- Pion WebRTC integration.
- DataChannel transport.
- Video-based transport.
- Packet pipeline architecture.
- Android VPN integration.
- Go mobile bindings.

Important: DataChannel and video/media-carried transport are different transport modes. OpenRTC must represent them explicitly.

3.2 tun2socks

- Repository: https://github.com/xjasonlyu/tun2socks
- Language: Go.
- License: MIT.
- Purpose: TUN-to-SOCKS5 packet forwarding.
- Status: Integrated as `github.com/xjasonlyu/tun2socks/v2` `v2.7.0`.
- Priority: High.

Areas to investigate:

- Userspace TCP/IP stack behavior.
- TCP and UDP forwarding.
- SOCKS5 authentication.
- Android TUN descriptor compatibility.
- Shutdown and descriptor ownership.

3.3 gVisor

- Repository: https://github.com/google/gvisor
- Language: Go.
- License: Apache-2.0.
- Purpose: Userspace network stack used by tun2socks.
- Status: Integrated transitively, pinned to
  `v0.0.0-20260701204157-69c2d17aea96`.
- Priority: High.

---

4. License Policy

OpenRTC original source code is intended to use the MIT License.

Before integrating external code:

1. Verify the repository license.
2. Record the exact upstream commit or release.
3. Review transitive dependencies.
4. Preserve copyright and attribution notices.
5. Check compatibility with OpenRTC distribution goals.
6. Document modifications and source provenance.

Third-party licenses remain applicable to their respective components.

Apache-2.0 dependencies must retain required license and NOTICE information.

GPL and non-commercial-only components must not be copied into the project without a separate licensing decision.

---

5. Integration Rules

- Prefer upstream libraries over copied source code.
- Keep external components isolated behind internal interfaces.
- Avoid unnecessary duplication of WebRTC implementations.
- Do not vendor code before license review.
- Pin dependencies to known versions or commits.
- Document all local patches.
- Re-evaluate dependencies when upgrading.

---

6. Current Inventory Status

Project| Role| Status
ghostlane-project/olcrtc| Primary transport engine| Integrated Go module dependency
xjasonlyu/tun2socks| TUN-to-SOCKS5 forwarding| Integrated Go module dependency
google/gvisor| Userspace network stack| Integrated transitive dependency
webrtc-rs/webrtc| Rust WebRTC reference| Research
olcOS/olcos-android| Android architecture reference| Research
olcOS/olcos-core| Go core reference| Research
kulikov0/whitelist-bypass| WebRTC tunneling reference| Research

No third-party source code is currently vendored in OpenRTC. Dependencies are
consumed through Go modules and Gradle.

---

7. Updating This Document

For every new dependency, record:

- Project name and repository URL.
- Exact commit or release.
- Programming language.
- License.
- Intended purpose.
- Integration status.
- Local modifications.
- Known security or compatibility concerns.

Last updated: 2026-12-06.
