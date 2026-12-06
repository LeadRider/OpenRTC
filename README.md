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
-   Socket protection to prevent VPN routing loops.
-   Kotlin, Go and Rust components where appropriate.

## Architecture

Planned architecture:

``` text
Android Application
        |
 Kotlin + Jetpack Compose
        |
 Android VpnService
        |
       TUN
        |
    tun2socks
        |
   SOCKS5 interface
        |
     Go Core
        |
  Transport Backend
        |
      WebRTC
```

The architecture is under development and may change.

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

Upstream WebRTC transport implementation being evaluated for
integration:

https://github.com/ghostlane-project/olcrtc

Go module:

https://github.com/openlibrecommunity/olcrtc

OpenRTC is an independent project. olcRTC is an upstream dependency
candidate, not a fork of OpenRTC. Its original license and copyright
notices remain applicable to its code.

## Repository structure

``` text
OpenRTC/
├── core/
│   └── go/
│       ├── mobileapi/   gomobile-compatible facade
│       └── openrtc/     transport core
├── docs/
├── scripts/             AAR build helper
├── third_party/
└── README.md
```

See `docs/ANDROID.md` for the gomobile facade and AAR build.

## Development status

-   [x] Initial project structure
-   [x] Architecture documentation
-   [x] Go Core interface prototype
-   [x] Initial Go Core tests
-   [x] olcRTC upstream source audit
-   [x] gomobile facade and AAR build
-   [ ] Android VPN service
-   [ ] TUN-to-SOCKS5 integration
-   [ ] WebRTC transport integration
-   [ ] End-to-end testing

## License

OpenRTC original source code is licensed under the MIT License.

Third-party components retain their respective licenses. See
`third_party/UPSTREAMS.md` for upstream references.
