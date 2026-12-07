# OpenRTC

**Open-source Android VPN project built around WebRTC.**

OpenRTC is an experimental project focused on exploring WebRTC-based
network tunneling on Android.

The goal is to build a modular Android application with a native VPN
interface and a transport core that can support different WebRTC-based
transport backends.

> **Status:** Early development. Not ready for production use.

## Project goals

-   Android VPN integration using `VpnService`.
-   WebRTC-based transport.
-   Modular transport backend architecture.
-   SOCKS5 integration.
-   TCP and UDP traffic support.
-   Connection lifecycle and reconnection management.
-   Live upload and download traffic counters.
-   Socket protection to prevent VPN routing loops.
-   Kotlin, Go and Rust components where appropriate.

## Architecture

Data path:

``` text
Android Application
        |
 Kotlin + Jetpack Compose
        |
 Android VpnService
        |
       TUN
        |
 Go tun2socks (gVisor)
        |
   SOCKS5 interface
        |
     Go Core
        |
  Transport Backend
        |
      WebRTC
```

The Android service owns the TUN interface. The Go core owns the packet engine
and the transport session. See `docs/ARCHITECTURE.md` for component
responsibilities and lifecycle details.

## Technology stack

  Component                    Technology
  ---------------------------- --------------------
  Android application          Kotlin
  UI                           Jetpack Compose
  VPN interface                Android VpnService
  Core                         Go
  Transport                    WebRTC
  Optional native components   Rust

## Related repositories

### OpenRTC

Main project repository:

https://github.com/LeadRider/OpenRTC

### olcRTC

Upstream WebRTC transport implementation used by the Go core:

https://github.com/ghostlane-project/olcrtc

Go module:

https://github.com/openlibrecommunity/olcrtc

OpenRTC is an independent project. olcRTC is an upstream dependency, not a
fork of OpenRTC. Its original license and copyright notices remain applicable
to its code.

## Repository structure

``` text
OpenRTC/
├── android/                 Kotlin + Jetpack Compose application
│   └── app/
│       └── src/main/java/com/leadrider/openrtc/
│           ├── data/        configuration model and persistence
│           ├── ui/          Compose screens and theme
│           └── vpn/         VpnService and connection controller
├── core/
│   └── go/
│       ├── mobileapi/       gomobile-compatible facade
│       ├── openrtc/         transport core
│       └── tun2socks/       TUN-to-SOCKS5 packet engine
├── docs/
├── scripts/                 AAR build helper
├── third_party/
└── README.md
```

See `docs/ANDROID.md` for the gomobile facade and Android app build, and
`docs/TESTING.md` for the automated and on-device test procedures.

## Quick start

Build the Go core and its tests:

```bash
cd core/go
go test ./...
```

Build the Android debug APK (requires JDK 17, Android SDK 35, NDK, and
`gomobile`):

```bash
export ANDROID_HOME=/path/to/android-sdk
export ANDROID_NDK_HOME=$ANDROID_HOME/ndk/27.2.12479018
scripts/build-android-aar.sh   # writes build/openrtc-mobile.aar
cp build/openrtc-mobile.aar android/app/libs/
cd android
./gradlew :app:assembleDebug
```

The Gradle `buildGoAar` task can also build the AAR automatically when
`android/app/libs/openrtc-mobile.aar` is missing.

## Releases

Pushing a `vX.Y.Z` tag builds and publishes a prerelease APK:

```bash
git tag v0.1.0
git push origin v0.1.0
```

`.github/workflows/release.yml` derives the version, runs the JVM tests, builds
the release APK, verifies its signature, and attaches it to the GitHub release.
Production signing uses the `OPENRTC_KEYSTORE_BASE64`,
`OPENRTC_KEYSTORE_PASSWORD`, `OPENRTC_KEY_ALIAS`, and `OPENRTC_KEY_PASSWORD`
repository secrets. Without them the workflow falls back to debug signing, so
configure the secrets before publishing a production build. See
`docs/TESTING.md` for details.

## Development status

-   [x] Initial project structure
-   [x] Architecture documentation
-   [x] Go Core interface prototype
-   [x] Initial Go Core tests
-   [x] olcRTC upstream source audit
-   [x] gomobile facade and AAR build
-   [x] Android VPN service
-   [x] TUN-to-SOCKS5 integration
-   [x] WebRTC transport integration
-   [x] End-to-end testing (automated TCP and UDP packet paths; manual
        device checklist in `docs/TESTING.md`)
-   [x] Android Keystore-backed configuration storage
-   [x] Live tunnel traffic counters
-   [x] Push-based session state updates
-   [x] Tag-driven release workflow with APK publishing

## License

OpenRTC original source code is licensed under the MIT License.

Third-party components retain their respective licenses. See
`third_party/UPSTREAMS.md` for upstream references and `third_party/licenses/`
for license texts.
