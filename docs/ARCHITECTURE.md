OpenRTC — Architecture

1. Overview

OpenRTC is designed as a modular Android networking application.

Its architecture separates the Android interface, VPN lifecycle, networking core, and transport implementation.

The initial transport target is WebRTC through the olcRTC engine.

2. Core Components

Android Application

Technology: Kotlin, Jetpack Compose.

Responsibilities:

- Application interface.
- Connection controls.
- Configuration management.
- Connection status and diagnostics.
- Communication with the native core.

VPN Layer

Technology: Android VpnService.

Responsibilities:

- Create and manage the TUN interface.
- Establish VPN lifecycle.
- Receive outgoing IP packets.
- Deliver incoming packets to the system.
- Handle permissions and service notifications.

Only one VpnService instance should own the TUN interface.

Go Core

Responsibilities:

- Session orchestration.
- Transport lifecycle management.
- Configuration validation.
- Packet pipeline coordination.
- Error handling and reconnection.
- Integration with transport adapters.

Go is the primary networking core.

Transport Layer

The transport layer provides a common interface for different networking engines.

Initial implementation:

- olcRTC.
- WebRTC connectivity.

Transport implementations must remain independent of the Android UI.

Rust Components

Rust is reserved for components that demonstrate a measurable performance or safety benefit.

Potential responsibilities:

- Packet processing utilities.
- Performance-critical parsing.
- Low-level native operations.

Rust must not duplicate session orchestration already handled by Go.

3. Data Flow

Android Applications
        |
        v
Android Network Stack
        |
        v
      TUN
        |
        v
Android VpnService
        |
        v
     Go Core
        |
        v
Transport Adapter
        |
        v
    olcRTC
        |
        v
   WebRTC Session
        |
        v
     Remote Peer

Incoming traffic follows the reverse path.

4. Session Lifecycle

A connection session uses the following states:

- IDLE — no active session.
- PREPARING — validating configuration.
- CONNECTING — establishing transport.
- CONNECTED — transport is active.
- RECONNECTING — recovering from a temporary failure.
- STOPPING — shutting down the session.
- FAILED — unrecoverable error.

State transitions must be explicit and synchronized.

The Go core always supervises the active backend state. When
`Config.Reconnect` is enabled, it restarts a stopped generation with bounded
backoff until the session is disconnected. When reconnection is disabled, an
unexpected backend stop moves the session to `failed` instead of leaving it
in a stale `connected` state.

olcRTC handles reconnects inside a running generation and failover across
configured rooms; OpenRTC owns the outer restart loop.

The caller's connection context controls the initial connection. The core
owns the supervision and reconnect lifetime and cancels it during
`Disconnect`.

The olcRTC adapter exposes Android socket protection through
`SocketProtector`. The host adapts `VpnService.protect(fd)` and installs it
with `OlcRTCBackend.SetProtector` before connecting, or with
`OlcRTCProber.SetProtector` before running diagnostics. The adapter applies
the protector to the current Runtime, to every fresh Runtime created for a
reconnect, and to each isolated diagnostic Runtime.

5. Android Integration

The Android application communicates with the Go core through the
`core/go/mobileapi` facade, which is designed for `gomobile bind`. It exposes
only bindable primitives, strings, structs, and interfaces; the internal
`openrtc` package remains free of binding constraints.

The facade produces an AAR with generated Java classes for client lifecycle,
snapshots, diagnostics, and socket protection. Building the AAR and compiling
a Java caller validates the binding. Running the AAR on an Android device
remains an integration task.

The VPN service remains responsible for TUN ownership and Android lifecycle
integration.

6. Security Requirements

- Validate all connection configurations.
- Avoid logging credentials and sensitive session data.
- Use secure transport configuration.
- Handle unexpected disconnects.
- Release network resources correctly.
- Keep third-party dependencies and licenses documented.

7. Development Principles

- Modular architecture.
- Clear separation of responsibilities.
- Minimal native interfaces.
- No unnecessary duplication between Go and Rust.
- Testable transport adapters.
- Explicit dependency and license tracking.
- Documented architectural decisions.

8. Current Limitations

This document describes the intended architecture.

The components are not yet fully implemented, and the proposed packet flow must be validated during development.
