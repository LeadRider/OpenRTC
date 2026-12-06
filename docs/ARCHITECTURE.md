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
- TUN-to-SOCKS5 forwarding.
- Error handling and reconnection.
- Integration with transport adapters.

Go is the primary networking core. The `openrtc` package owns transport
sessions and the `tun2socks` package owns the userspace packet stack.

tun2socks

Technology: `github.com/xjasonlyu/tun2socks/v2` with the gVisor userspace
network stack.

Responsibilities:

- Read IP packets from the Android TUN descriptor.
- Terminate TCP and UDP flows in userspace.
- Dial the olcRTC loopback SOCKS5 listener for every flow.
- Write return packets back to the TUN descriptor.

The engine owns the TUN descriptor for its lifetime and requires it to be in
blocking mode.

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
        v  detached fd + MTU
Go tun2socks (gVisor stack)
        |
        v
SOCKS5 listener (127.0.0.1)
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

Incoming traffic follows the reverse path: the SOCKS5 listener returns bytes to
the gVisor stack, which writes IP packets to the TUN descriptor and the Android
network stack delivers them to applications.

The VpnService owns the Android TUN interface and the foreground notification.
The Go engine owns the descriptor after `startTun2Socks`. The transport opens
its provider, DNS, and WebRTC sockets through the Android socket protector so
they bypass the tunnel and do not loop back into tun2socks.

The olcRTC adapter enables the upstream SOCKS5 UDP relay before starting a
session. Upstream keeps it off by default; tun2socks needs it for DNS and other
datagram flows.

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
snapshots, diagnostics, socket protection, and tun2socks control. Building the
AAR and compiling a Java caller validates the binding.

The Kotlin application in `android/` provides:

- a Compose configuration and status screen;
- persisted configuration (`AppConfig` / `ConfigStore`);
- `OpenRtcVpnService`, a foreground service that establishes the TUN
  interface, installs the socket protector, starts the Go session, and hands
  the detached descriptor to `startTun2Socks`;
- `VpnController`, a process-wide state and log flow shared by the UI and the
  notification;
- cleanup that stops tun2socks, disconnects the core session, closes the TUN
  descriptor, and removes the foreground notification.

The service polls the core snapshot every 500 ms because the facade does not
yet expose a push-based state listener.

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

The core packet path is implemented and covered by automated Linux tests that
drive IPv4/TCP and IPv4/UDP flows through the engine into a local SOCKS5 server,
including the return path. The Android application builds and runs, but a live
WebRTC session still requires a real provider room and key. Device and provider
validation is a manual integration test; see `docs/TESTING.md`.

The facade has no push-based state listener, so the service polls `snapshot()`.
The AAR is built for 64-bit ARM and x86_64 by default. 32-bit ABIs require an
explicit gomobile target and an update to the application `abiFilters`.
