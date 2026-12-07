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

ADR-013: Go-Owned TUN-to-SOCKS5 Engine

Status: Accepted

Context:

Android `VpnService` delivers raw IP packets through a TUN descriptor, while
the olcRTC runtime exposes a loopback SOCKS5 listener rather than a packet
interface. OpenRTC therefore needs a userspace TCP/IP stack that terminates
flows from the TUN and relays them to SOCKS5.

Options considered:

- a separate native tun2socks binary or JNI library;
- a Go tun2socks implementation linked into the existing gomobile AAR;
- a custom packet forwarder.

Decision:

OpenRTC uses `github.com/xjasonlyu/tun2socks/v2` with the gVisor userspace
network stack inside the Go core. The new `core/go/tun2socks` package owns one
TUN descriptor and one SOCKS5 endpoint per engine. `mobileapi.Client` exposes
`startTun2Socks(fd, mtu)` and `stopTun2Socks()`, derives the SOCKS endpoint from
the active session configuration, and stops the engine from `Disconnect`.

Rationale:

- Keeps the packet path in the same process and language as session
  orchestration.
- Avoids shipping and coordinating a second native daemon.
- Reuses a maintained tun2socks implementation with TCP, UDP, DNS, and IPv4 /
  IPv6 support.
- Produces one AAR for both the transport and the packet path.
- Makes lifecycle cleanup deterministic: `disconnect` cannot leave a packet
  engine running.

Consequences:

- The AAR includes gVisor and is larger than a transport-only build.
- The TUN descriptor must be blocking; the Android service calls
  `VpnService.Builder.setBlocking(true)`.
- `startTun2Socks` takes ownership of the descriptor. The service detaches it
  from `ParcelFileDescriptor` and lets the engine close it.
- The gVisor dependency is pinned to
  `v0.0.0-20260701204157-69c2d17aea96`; newer pseudo-versions failed to build
  because of a test-file package conflict.
- The engine is tested with a Linux socketpair and a local SOCKS5 server that
  receives a real TCP CONNECT and a UDP ASSOCIATE from crafted IPv4 packets,
  including the return packet path.

---

ADR-014: Keystore-Backed Configuration Storage

Status: Accepted

Context:

The Android application persists provider rooms, the tunnel key, provider
tokens, and SOCKS credentials between launches. The initial implementation
stored the configuration as plaintext JSON in app-private
`SharedPreferences`. App-private storage is protected from other applications
on a healthy device, but it is readable on rooted devices, in some backup
flows, and through debugging tools.

Decision:

`ConfigStore` encrypts the configuration JSON with AES-256-GCM using a
non-exportable key generated in `AndroidKeyStore`. `ConfigCrypto` owns key
creation and encryption; `ConfigEnvelope` serializes `IV || ciphertext` as
Base64 and is unit-tested independently of Android. The key is created on
first use, remains bound to the installation, and is never written to disk.

The legacy plaintext preferences file is read once, re-encrypted into
`openrtc.config.secure`, and removed only after the encrypted write succeeds.
If decryption fails, the store returns defaults instead of crashing; the next
save replaces the unusable ciphertext.

Rationale:

- Keeps secrets out of plaintext preference files without a new dependency.
- The Keystore key is non-exportable and cannot be copied off the device.
- Migration preserves existing user configuration.
- The envelope format is platform-independent and testable on the JVM.
- Failure to access the Keystore degrades to defaults rather than a crash.

Consequences:

- Configuration does not survive a reinstall or transfer to another device;
  users must re-enter the tunnel key and provider token.
- Backup and restore cannot recover the configuration because the key is
  device-bound. `android:allowBackup` remains false.
- Keystore operations can fail on devices with a corrupted keystore; the app
  logs the failure and continues without persisted secrets.

---

ADR-015: Push-Based Session Updates

Status: Accepted

Context:

The Android service originally polled `Client.snapshot()` twice per second to
learn about session transitions. Polling added latency to failure and reconnect
notifications, and the service had to duplicate the core state machine.

Decision:

`openrtc.Manager` exposes `SetListener(SessionListener)`. After every session
mutation the manager publishes a copied snapshot outside its lock. The
`mobileapi` facade adapts that callback to the exported `SessionListener`
interface, and the Android service registers a listener before connecting. The
service treats pushed updates as its primary state source; the monitor loop
remains only for traffic counters and notification text.

Callbacks run on the goroutine that changed the state. They must return
promptly and may call `Snapshot`, but must not start `Connect` or `Disconnect`
synchronously.

Rationale:

- The UI and foreground notification react immediately to connecting,
  connected, reconnecting, failed, and idle transitions.
- Polling is no longer needed for the state machine, only for byte counters.
- Publishing copies outside the lock keeps callbacks free of manager locks and
  avoids lock-order problems.

Consequences:

- Hosts must treat callbacks as concurrent events and marshal UI work onto the
  main thread.
- A slow callback delays the goroutine that changed the state; the generated
  API documents the contract.
- Traffic counters still require a periodic poll.

---

## Future Decisions

New architectural decisions should be added as numbered ADR entries.

Each decision should include:

- Title.
- Status.
- Context.
- Decision.
- Rationale.
- Consequences or implementation notes.
