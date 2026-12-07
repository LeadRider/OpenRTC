# Testing

OpenRTC has three test layers:

1. Go unit and integration tests for the core, the mobile facade, and the
   packet path;
2. JVM unit tests for Android configuration handling;
3. a manual on-device end-to-end checklist for a real provider session.

The automated layers do not need a provider account or an Android device.

## Go core

From `core/go`:

```bash
go test ./...
go vet ./...
```

Packages:

| Package | Coverage |
| --- | --- |
| `openrtc` | Session lifecycle, manager supervision, reconnect/backoff, session listeners, configuration validation, backend adapters |
| `mobileapi` | gomobile facade conversion, session push adapter, diagnostics, protector propagation, tun2socks start/stop |
| `tun2socks` | Configuration validation, engine lifecycle, SOCKS5 address handling, packet-path integration |

`TestManagerPushesSessionUpdates` verifies the initial idle snapshot plus the
connected and idle pushes, and that removing the listener stops callbacks.
`TestClientPushesSessionUpdates` covers the gomobile facade adaptation.

### Packet-path integration tests

The Linux-only tests create a `SOCK_DGRAM` socketpair and start the engine on
one end.

`TestPacketPathReachesSOCKS5` writes a crafted IPv4/TCP SYN packet, completes
the TCP handshake by reading the SYN-ACK and writing an ACK, then verifies that
the engine opened a SOCKS5 CONNECT for `1.1.1.1:80` against a local fake SOCKS5
server.

`TestUDPPacketPathReachesSOCKS5` writes a crafted IPv4/UDP datagram, verifies
the SOCKS5 UDP ASSOCIATE request, and checks that the relayed response is
written back to the TUN side as a UDP packet.

Together they exercise:

- the TUN reader;
- the gVisor network stack;
- TCP and UDP transport handling;
- the SOCKS5 client, CONNECT, and UDP ASSOCIATE handshakes;
- the return packet path.

The tests require no `CAP_NET_ADMIN`, no `/dev/net/tun`, and no network access.

Run them alone with:

```bash
go test ./tun2socks -run 'TestPacketPathReachesSOCKS5|TestUDPPacketPathReachesSOCKS5' -v
```

### Race detector

When the host has enough memory:

```bash
go test -race ./...
```

The default test configuration is intentionally lightweight because the gVisor
build is memory-hungry.

## Android JVM tests

From `android/`:

```bash
./gradlew :app:testDebugUnitTest
```

`AppConfigTest` covers:

- valid and invalid key lengths;
- provider `none` without a room;
- DNS host parsing with ports and IPv6 brackets;
- JSON persistence round-tripping.

`ConfigEnvelopeTest` covers:

- IV and ciphertext round-tripping;
- Base64 output that does not expose the plaintext;
- rejection of invalid IV lengths, truncated ciphertext, and malformed
  encoded values.

`TrafficStatsTest` covers:

- binary byte formatting for B, KB, MB, and GB;
- clamping negative counters;
- the empty-state predicate used by the status card.

Keystore encryption itself is exercised on a device because the local JVM
tests do not provide `AndroidKeyStore`.

## AAR and APK builds

Build the AAR and its Java smoke test:

```bash
export ANDROID_HOME=/path/to/android-sdk
export ANDROID_NDK_HOME=$ANDROID_HOME/ndk/27.2.12479018
scripts/build-android-aar.sh
```

The script fails if `gomobile bind` cannot produce the AAR or if `javac`
cannot compile the generated API smoke test.

Build the application:

```bash
cp build/openrtc-mobile.aar android/app/libs/
cd android
./gradlew :app:assembleDebug
```

The debug APK is at
`android/app/build/outputs/apk/debug/app-debug.apk`.

## Manual device end-to-end test

A live session needs a provider room and a 32-byte tunnel key shared with the
remote peer. Without them, use the diagnostics buttons and the packet-path test
to validate the local pipeline.

### Prerequisites

- an Android 8.0 (API 26) or newer device or emulator with the x86_64 or
  arm64 ABI;
- a provider room URL and key;
- the remote olcRTC peer joined to the same room;
- the debug APK installed.

### Procedure

1. Install and launch the application:

   ```bash
   adb install -r android/app/build/outputs/apk/debug/app-debug.apk
   adb shell am start -n com.leadrider.openrtc.debug/com.leadrider.openrtc.MainActivity
   ```

2. Enter the provider, transport, room/URL, and the 64-hex-character key.
3. Tap **Check** to measure isolated RTC startup latency. Tap **Ping** to run
   an HTTP request through a temporary tunnel.
4. Tap **Connect** and grant the VPN permission and notification permission.
5. Confirm the notification appears and the status changes to **Connected**.
6. Verify traffic through the tunnel:
   - open a browser and load an HTTPS page;
   - run `adb shell 'ping -c 3 1.1.1.1'`;
   - if the device image includes `curl` or `wget`, fetch
     `https://ifconfig.me` and compare the public IP with the remote peer;
   - run `adb shell dumpsys connectivity | grep -i dns` to inspect the active
     DNS configuration.

   The session log should show the TUN descriptor, MTU, and state transitions.

7. Exercise reconnect behavior:
   - enable airplane mode for a few seconds and disable it;
   - confirm the status moves to **Reconnecting** and returns to
     **Connected**;
   - with automatic reconnect disabled, confirm the status moves to
     **Failed** instead of staying connected.

8. Tap **Disconnect**. Confirm the notification disappears, the TUN interface
   is released (`adb shell ip link` no longer lists `tun0`), and normal
   connectivity returns.

9. Repeat with a second provider/transport combination and with a failover
   room list.

### What to collect on failure

```bash
adb logcat -d | grep -iE 'openrtc|olcrtc|tun2socks|AndroidRuntime'
adb shell dumpsys connectivity | head -100
adb shell ip addr
```

Include the application log from the UI, the provider/transport names, and
whether the failure happened during `Connect`, TUN establishment, or packet
forwarding. Do not include the tunnel key or provider token in reports.

## CI expectations

The repository includes `.github/workflows/ci.yml`, which runs, in order:

1. `go test ./...` and `go vet ./...` in `core/go`;
2. `scripts/build-android-aar.sh` with the Android SDK and NDK;
3. `./gradlew :app:testDebugUnitTest :app:lintDebug :app:assembleDebug` in
   `android/`;
4. uploads the debug APK as a build artifact.

The manual device/provider test stays outside CI because it requires
credentials and a remote peer.

## Release workflow

`.github/workflows/release.yml` runs on `vX.Y.Z` tags and on manual dispatch:

1. validates the tag and derives the version name and code;
2. builds the AAR and runs the JVM unit tests;
3. assembles and verifies the release APK;
4. publishes `openrtc-X.Y.Z.apk` as a GitHub prerelease.

Repository secrets for production signing:

- `OPENRTC_KEYSTORE_BASE64` — Base64-encoded keystore file;
- `OPENRTC_KEYSTORE_PASSWORD` — keystore password;
- `OPENRTC_KEY_ALIAS` — signing key alias;
- `OPENRTC_KEY_PASSWORD` — signing key password.

Without these secrets the workflow still succeeds, but the attached APK is
debug-signed. Verify the signer with
`apksigner verify --print-certs app-release.apk` before treating an artifact as
a production build.
