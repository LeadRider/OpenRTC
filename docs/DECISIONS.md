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

ADR-009: Manager-Owned Supervision and Reconnection

Status: Accepted

Context:

The upstream olcRTC mobile Runtime keeps one generation alive while it
reconnects within a room and moves through the configured failover rooms.
When every room is exhausted, the generation ends and the Runtime moves to
the `stopped` state. Upstream intentionally does not restart generations
forever: the host application owns the outer retry loop and can re-evaluate
the network between attempts.

A host that only observes `Manager.Snapshot` would otherwise keep seeing
`connected` after the backend has stopped, because nothing polls the backend
unless reconnection is enabled.

Decision:

After the initial connection succeeds, OpenRTC's Manager always monitors the
backend state. If the backend leaves the connected state:

- with `Config.Reconnect` enabled, the Manager reports `reconnecting`,
  closes the failed backend state, calls `Backend.Connect` again with the
  original configuration, retries with bounded exponential backoff up to
  30 seconds, and returns to `connected` without changing the session
  identity;
- with `Config.Reconnect` disabled, the Manager reports `failed` with an
  explanatory error and leaves the session available for a new explicit
  `Connect`.

`Disconnect` cancels an in-flight reconnect attempt before closing the
backend. The caller's `Connect` context governs the initial connection only;
the Manager owns the monitoring and reconnect lifetime until `Disconnect`.

Rationale:

- Does not duplicate upstream room failover inside a generation.
- Uses the public Backend lifecycle instead of adding unsupported OlcRTC API.
- Makes `Config.Reconnect` a real behavior rather than a no-op setting.
- Prevents a stale `connected` state when automatic recovery is disabled.
- Keeps reconnection bounded and cancellable on shutdown.

Consequences:

- A Backend must honor context cancellation while connecting.
- A Backend must tolerate `Close` before each reconnect attempt and repeated
  `Close` calls.
- A Backend must expose thread-safe `State` values that become `idle` or
  `failed` when a session stops unexpectedly.
- The Manager runs a supervision goroutine for every active session, even
  when `Config.Reconnect` is disabled.
- Detection latency includes polling the backend state; the default poll
  interval is 500 ms.

ADR-010: Fresh Runtime Per Connection

Status: Accepted

Context:

The olcRTC mobile Runtime keeps setter values as defaults for future runs.
Several values cannot be reset to an empty state: DNS requires a valid
server, SOCKS host and port reject empty values, and failover rooms are
appended to the existing list. Reusing one Runtime for different OpenRTC
configurations would therefore leak settings from the previous session.

Decision:

The production `OlcRTCBackend` creates a fresh `mobile.Runtime` for every
successful `Connect` call. A Runtime injected through the internal test
constructor is retained as-is for unit tests.

Consequences:

- Every connection is configured from a complete, isolated snapshot.
- A previous Runtime must be stopped before the next connection; the
  backend lifecycle enforces this.
- Runtime construction cost is paid once per connection, not per reconnect
  attempt beyond the normal reconnect flow.

---

ADR-011: Android Socket Protection

Status: Accepted

Context:

Android `VpnService` routes packets by default. Sockets opened by the
transport engine for provider authentication, DNS, and WebRTC traffic can be
captured by the VPN and loop back into the tunnel. Android requires the host
to protect such sockets with `VpnService.protect(fd)`.

The pinned olcRTC revision exposes `mobile.SocketProtector` and
`Runtime.SetProtector`. Upstream installs the callback process-wide and uses
it from its network dialers.

Decision:

OpenRTC exposes a `SocketProtector` interface,
`OlcRTCBackend.SetProtector`, and `OlcRTCProber.SetProtector`. The backend
installs the protector on the active Runtime immediately and on every fresh
Runtime before `Start`, so managed reconnection keeps the same protection.
The prober installs it before each isolated diagnostic Runtime. Because
olcRTC protection is process-wide, a callback installed by either component
also applies to Runtimes created later by the other.

Passing nil to the backend clears protection on the active Runtime. Before
any Runtime has been created, nil only prevents this backend from installing
a protector; it does not reach into another component's process-wide
callback. Passing nil to the prober only prevents that prober from installing
a protector on future diagnostic runs.

Rationale:

- Matches the verified upstream API instead of emulating socket protection.
- Prevents transport traffic from being routed back into the VPN tunnel.
- Keeps Android-specific behavior in the olcRTC adapter.
- Applies automatically to reconnects and fresh Runtimes.

Consequences:

- The Android host must adapt `VpnService.protect` to `SocketProtector`.
- `Protect` must be safe for concurrent use.
- A false result surfaces as an upstream dial error.
- The host should install the protector before the first `Connect` or
  diagnostic run.
- Non-Android hosts can leave socket protection unconfigured.

---

ADR-012: Gomobile Facade

Status: Accepted

Context:

The `openrtc` package exposes the full Go API, including maps, slices,
`time.Time` values, and backend interfaces. `gomobile bind` does not support
these types and silently skips fields or methods that use them, which would
produce an incomplete Java API.

Decision:

OpenRTC adds a separate `core/go/mobileapi` package that uses only bindable
types:

- strings, booleans, integers, and structs;
- generated struct pointers for snapshots;
- a `Protector` interface with `Protect(fd int) bool`.

`mobileapi.Config` mirrors `openrtc.Config` with primitives. Failover rooms
are carried as one room per line and the manager timeout is expressed in
milliseconds. `mobileapi.Client` owns one manager and exposes blocking
connect, disconnect, snapshot, check, and ping calls. The internal `openrtc`
package remains the source of truth.

Rationale:

- Keeps the transport API free of gomobile constraints.
- Produces a complete generated Java API without skipped members.
- Gives Android hosts a small, stable surface.
- Keeps configuration conversion and validation testable in Go.

Consequences:

- New `openrtc.Config` fields must be added to the facade explicitly.
- The generated Java package is selected with `-javapkg`.
- The facade is built with `-ldflags=-checklinkname=0` until the pinned olcRTC
  dependency stops referencing `net.zoneCache`.
- Blocking calls must run off the Android main thread.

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
