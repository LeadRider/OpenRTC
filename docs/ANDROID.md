# Android Integration

OpenRTC ships two Android-facing pieces:

- `core/go/mobileapi` — a gomobile-compatible facade around the Go core;
- `android/` — a Kotlin + Jetpack Compose application with an Android
  `VpnService` that owns the TUN interface.

The service passes the detached TUN descriptor to the Go `tun2socks` engine,
which forwards packets to the loopback SOCKS5 listener started by olcRTC.

## Prerequisites

- JDK 17;
- Android SDK platform 35 and build-tools 35;
- Android NDK 27.2.12479018 (any NDK supported by the installed gomobile also
  works);
- Go 1.27 or newer;
- `gomobile` and `gobind` from `golang.org/x/mobile`;
- Gradle is not required globally: the repository includes the Gradle 8.11.1
  wrapper.

Install the Go tools:

```bash
export PATH=/usr/local/go/bin:$PATH
go install golang.org/x/mobile/cmd/gomobile@latest
go install golang.org/x/mobile/cmd/gobind@latest
gomobile init
```

Run `gomobile init` once after installing the tools. Installing `gobind`
explicitly avoids the “gobind was not found” error on minimal Go
installations.

## Building the AAR

Set the SDK and NDK paths, then run:

```bash
export ANDROID_HOME=/path/to/android-sdk
export ANDROID_NDK_HOME=/path/to/android-ndk
scripts/build-android-aar.sh
```

The default output is `build/openrtc-mobile.aar` for `android/arm64`. After
building the AAR, the script extracts its `classes.jar` and compiles
`core/go/mobileapi/testdata/java/Smoke.java` against the generated Java API.
This catches incomplete or incompatible bindings without an Android device.

To build every gomobile Android ABI:

```bash
TARGETS=android/arm,android/arm64,android/386,android/amd64 \
  scripts/build-android-aar.sh
```

The build passes `-ldflags=-checklinkname=0`. The pinned olcRTC dependency uses
`github.com/wlynxg/anet`, which references `net.zoneCache`; without this flag
the Android link step fails.

The same linker flags include
`-extldflags=-Wl,-z,max-page-size=16384`, so the native libraries in the AAR
are aligned for devices with 16 KB page sizes. Override `GO_LDFLAGS` only if
you keep `-checklinkname=0`; for example:

```bash
GO_LDFLAGS="-checklinkname=0 -extldflags=-Wl,-z,max-page-size=16384" \
  scripts/build-android-aar.sh
```

Third-party license texts for the linked Go dependencies are stored in
`third_party/licenses/`.

The Android application expects the AAR at
`android/app/libs/openrtc-mobile.aar`. Copy it there, or let Gradle build it:

```bash
cp build/openrtc-mobile.aar android/app/libs/
# or, from android/:
./gradlew :app:buildGoAar
```

The `buildGoAar` task is wired into `preBuild` and runs
`scripts/build-android-aar.sh` when the AAR is missing. It builds
`android/arm64` and `android/amd64` by default. Pass `-PforceGoAar` to rebuild
an existing AAR.

The task derives `ANDROID_HOME` and `ANDROID_NDK_HOME` from the Gradle Android
plugin, but `go` must be on the `PATH` that Gradle inherits. If Go is installed
outside the default path, export it before running Gradle:

```bash
export PATH=/usr/local/go/bin:$PATH
```

## Generated Java API

`-javapkg com.leadrider.openrtc` places the generated classes in
`com.leadrider.openrtc.mobileapi`:

- `Mobileapi` — constants and the `newClient()` factory;
- `Client` — connect, disconnect, snapshot, stats, diagnostics, protector,
  `startTun2Socks`, and `stopTun2Socks`;
- `Config` and `ProbeConfig` — configuration structs;
- `Session`, `Stats`, and `ProbeResult` — snapshots;
- `Protector` — host socket-protection callback;
- `SessionListener` — pushed session-state callback.

Use the static factory so construction errors are reported:

```java
Client client = Mobileapi.newClient(); // throws Exception
```

## Connecting

```java
Config config = new Config();
config.setProvider("jitsi");
config.setTransport("vp8channel");
config.setEndpoint("https://example.test/room");
config.setKeyHex(keyHex);
config.setFailoverRooms("room-2\nroom-3");
config.setReconnect(true);
config.setTimeoutMS(15000);

client.connect(config);
Session session = client.snapshot();
```

`Config.failoverRooms` contains one room per line.

`connect`, `disconnect`, `check`, and `ping` are blocking calls. Invoke them
outside the Android main thread, for example on a coroutine dispatcher backed
by `Dispatchers.IO`.

Install a listener to receive session changes without polling:

```kotlin
client.setSessionListener(object : SessionListener {
    override fun onSessionUpdate(session: Session) {
        // Keep this fast; dispatch UI work to the main thread.
        VpnController.apply(session)
    }
})
```

The callback runs on a Go goroutine. It must return promptly and must not call
`connect` or `disconnect` synchronously; schedule those operations on another
thread. `setSessionListener(null)` removes the listener. The listener receives
the current snapshot immediately on registration.

When `Config.socksPort` is zero, the facade reserves an ephemeral loopback port
before connecting, checking, or pinging, and uses it for the SOCKS5 listener
and the tun2socks engine. The Android application uses port 1080 by default so
the value is visible and stable across reconnects; enter `0` in the SOCKS port
field to select an automatic port.

## TUN-to-SOCKS5

After `connect` returns, the core is listening on the configured SOCKS5
endpoint. Start the packet engine with a blocking TUN descriptor:

```kotlin
val pfd = vpnBuilder
    .setBlocking(true)
    .establish()
    ?: error("VPN permission was not granted")

client.startTun2Socks(pfd.detachFd().toLong(), 1500L)
```

`startTun2Socks` takes ownership of the descriptor. Call `stopTun2Socks`
before closing anything else; `disconnect` also stops the engine. The TUN
device must be in blocking mode.

`client.stats()` returns the process-wide tun2socks upload and download byte
counters. The upstream statistic manager is global, so the values keep growing
across sessions until the Go runtime restarts. The Android service records a
baseline after `startTun2Socks` and exposes the per-session delta to the UI.

The engine uses the gVisor userspace network stack from
`github.com/xjasonlyu/tun2socks/v2`. TCP and UDP flows are forwarded to the
SOCKS5 listener; DNS configured through `VpnService.Builder.addDnsServer` is
resolved through the same path. The olcRTC adapter enables the upstream SOCKS5
UDP relay before each connection because upstream keeps it disabled by
default.

## Socket protection

```kotlin
class VpnProtector(private val vpnService: VpnService) : Protector {
    override fun protect(fd: Long): Boolean {
        return vpnService.protect(fd.toInt())
    }
}

client.setProtector(VpnProtector(vpnService))
```

Install the protector before calling `connect` or running diagnostics. The
bridge applies it to transport and diagnostic runtimes, including managed
reconnects. The Android service also calls
`VpnService.Builder.addDisallowedApplication(packageName)` so the application's
own sockets do not re-enter the tunnel.

## Android application

The application lives in `android/` and uses:

- Kotlin 2.0.21 and Jetpack Compose (Material 3);
- `minSdk` 26, `targetSdk` 35;
- a foreground `VpnService` with the `specialUse` type;
- Keystore-encrypted `SharedPreferences` for configuration persistence;
- a process-wide `VpnController` state/log flow shared by the UI and service.

Key classes:

| Class | Responsibility |
| --- | --- |
| `MainActivity` | VPN and notification permission flow, Compose host |
| `MainViewModel` | Configuration editing, connect/disconnect, diagnostics |
| `ConfigStore` | Keystore-backed persistence of `AppConfig` |
| `ConfigCrypto` | AES-256-GCM encryption with an Android Keystore key |
| `ConfigEnvelope` | Portable IV/ciphertext serialization used by `ConfigCrypto` |
| `OpenRtcVpnService` | TUN lifecycle, Go client, notification, traffic baseline, cleanup |
| `VpnController` | Shared state machine, traffic counters, and bounded session log |

Configuration is stored as JSON encrypted with an AES-256-GCM key generated in
`AndroidKeyStore`. The key is non-exportable and bound to the installation.
Builds before this change used plaintext `SharedPreferences`; `ConfigStore`
migrates that value on first load and removes it after a successful encrypted
write. If the Keystore key becomes unavailable, the app falls back to safe
defaults instead of crashing.

The service establishes `10.10.0.2/32` and `fd00::2/128`, routes `0.0.0.0/0`
and `::/0`, applies the configured DNS server and MTU, then hands the TUN
descriptor to Go. It polls `snapshot()` every 500 ms and maps the core state to
the UI and notification.

## Building the APK

```bash
cd android
echo "sdk.dir=$ANDROID_HOME" > local.properties
./gradlew :app:assembleDebug
```

The debug APK is written to
`android/app/build/outputs/apk/debug/app-debug.apk`. The debug build uses the
`com.leadrider.openrtc.debug` application ID so it can be installed next to a
release build.

Run the JVM unit tests:

```bash
./gradlew :app:testDebugUnitTest
```

The unit tests cover configuration validation, DNS host parsing, JSON
round-tripping, and the encrypted envelope format. The Go core, including the
packet-path test, is tested with `go test ./...` from `core/go`.

## Release builds

`assembleRelease` produces `android/app/build/outputs/apk/release/app-release.apk`.
The version is supplied by Gradle properties:

```bash
./gradlew :app:assembleRelease \
  -PopenrtcVersionName=0.1.0 \
  -PopenrtcVersionCode=100
```

The defaults are `0.1.0` and `1`. To sign a release build, export the keystore
values before running Gradle:

```bash
export OPENRTC_KEYSTORE_PATH=/secure/openrtc-release.keystore
export OPENRTC_KEYSTORE_PASSWORD=...
export OPENRTC_KEY_ALIAS=openrtc
export OPENRTC_KEY_PASSWORD=...
```

Without these variables the release build falls back to the Android debug key.
That keeps local and CI builds installable, but debug-signed APKs must not be
published as production releases. The release workflow sets all four variables
from repository secrets; see `.github/workflows/release.yml`.

## Current limits

- Session state changes are pushed by the core, but traffic counters are still
  polled once per second. The packet engine has no per-flow statistics API.
- `connect` blocks until the initial transport handshake completes. The
  service runs it on `Dispatchers.IO`.
- Real provider rooms and keys are required for a live WebRTC session; the
  automated tests use fake backends and a local SOCKS5 server.
- Running against a real Android device and provider remains a manual
  integration test. See `docs/TESTING.md`.
- The AAR currently targets 64-bit ARM and x86_64. Add 32-bit ABIs by building
  them explicitly and extending the `abiFilters` list.
- Configuration is encrypted with a non-exportable Android Keystore key, so it
  does not survive a reinstall or a backup restore on another device. Users
  must re-enter the tunnel key and provider token after reinstalling.
