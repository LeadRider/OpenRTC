OpenRTC — Architecture Decision Records

This document records the key architectural and technical decisions made during the development of OpenRTC.

Decisions may be revised when new technical evidence becomes available.

---

ADR-001: Independent Project

Status: Accepted

Decision:

OpenRTC is developed as an independent project rather than a fork of an existing VPN client.

Rationale:

- Maintain full control over architecture.
- Avoid inheriting unnecessary dependencies.
- Keep the codebase modular.
- Define independent development goals.

---

ADR-002: Android-First Development

Status: Accepted

Decision:

Android is the primary target platform.

Rationale:

- Native VPN integration through Android VpnService.
- Kotlin and Jetpack Compose provide a modern application interface.
- Android supports integration with native networking components.

---

ADR-003: Multi-Language Architecture

Status: Accepted

Decision:

OpenRTC uses Kotlin, Go, and Rust with clearly separated responsibilities.

Responsibilities:

- Kotlin — Android application and UI.
- Go — networking core and session orchestration.
- Rust — optional performance-critical native components.

Rationale:

Each language is used where it provides a practical advantage.

Rust components must not duplicate functionality already implemented in Go.

---

ADR-004: WebRTC and olcRTC Transport

Status: Accepted

Decision:

WebRTC is the initial transport technology, with olcRTC evaluated as the primary transport engine.

Rationale:

- Explore WebRTC-based connectivity.
- Keep transport implementation modular.
- Allow future transport engines without redesigning the entire application.

Implementation note:

The actual olcRTC API, capabilities, limitations, and integration requirements must be verified before implementation.

---

ADR-005: Licensing

Status: Accepted

Decision:

Original OpenRTC source code is intended to be released under the MIT License.

Rationale:

- Permissive licensing.
- Clear reuse conditions.
- Compatibility with a broad range of development projects.

Important:

Third-party dependencies retain their original licenses. Every integrated component must undergo license review.

---

ADR-006: Single VPN Service

Status: Accepted

Decision:

A single Android VpnService instance owns the TUN interface.

Rationale:

- Avoid conflicting VPN services.
- Centralize Android VPN lifecycle management.
- Keep packet routing under one component's control.

---

ADR-007: Go as the Primary Networking Core

Status: Accepted

Decision:

Go is responsible for session orchestration and transport coordination.

Rationale:

- Clear separation from Android UI.
- Suitable for networking and concurrency.
- Provides a potential integration path for Go-based olcRTC components.

The Android binding mechanism will be selected after a technical prototype.

---

ADR-008: Modular Transport Architecture

Status: Accepted

Decision:

Transport engines must be accessed through an internal interface.

Rationale:

- Reduce coupling.
- Simplify testing.
- Allow transport implementations to evolve independently.

DataChannel-based transport and media-carried transport are treated as distinct modes and must not be conflated.

---

Future Decisions

New architectural decisions should be added as numbered ADR entries.

Each decision should include:

- Title.
- Status.
- Context.
- Decision.
- Rationale.
- Consequences or implementation notes.
