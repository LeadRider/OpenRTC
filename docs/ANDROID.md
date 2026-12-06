# Android Integration

The Go core exposes a gomobile-compatible facade in
`core/go/mobileapi`. It wraps the internal `openrtc` package without exposing
its maps, slices, `time.Time` values, or backend interfaces to Java.

## Building the AAR

Prerequisites:

- `gomobile` from `golang.org/x/mobile`;
- Android SDK with API 21 or newer;
- Android NDK supported by the installed gomobile;
- Java 8 or newer.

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

## Generated Java API

`-javapkg com.leadrider.openrtc` places the generated classes in
`com.leadrider.openrtc.mobileapi`:

- `Mobileapi` — constants and the `newClient()` factory;
- `Client` — connect, disconnect, snapshot, diagnostics, protector;
- `Config` and `ProbeConfig` — configuration structs;
- `Session` and `ProbeResult` — snapshots;
- `Protector` — host socket-protection callback.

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
reconnects.

## Current limits

- The facade has no push-based state listener yet; poll `snapshot()` for
  connection state changes.
- The facade is a bindable core API, not a complete Android VPN service.
- `VpnService`, TUN ownership, and `tun2socks` remain application
  responsibilities.
- The AAR and generated Java API are build-tested; running against a real
  Android device and provider remains an integration task.
