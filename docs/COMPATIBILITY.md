# Provider and Transport Compatibility

This document describes compatibility verified against the upstream
olcRTC source revision used by OpenRTC.

## Providers

| Provider | Engine | VideoTrackCapable | Notes |
|---|---|---:|---|
| jitsi | jitsi | Yes | Video transports are supported by the engine |
| telemost | goolom | Yes | Video transports are supported by the engine |
| wbstream | livekit | Yes | DataChannel publishing requires an account token with canPublishData=true |
| salutejazz | salutejazz | No | Video transports are unsupported by the engine |
| vkcalls | vkcalls | Yes | Video transports are supported by the engine |
| mtslink | mtslink | Yes | vp8channel is the documented transport; the SFU forwards VP9/H264 |
| dion | dion | Yes | Only vp8channel is allowed by provider validation |
| ktalk | jitsi | Yes | Only datachannel is allowed by provider validation |
| max | max | No | Documentation describes a DataChannel tunnel |
| none | user-selected | Depends | Direct engine mode; compatibility depends on selected engine |

## Transports

- `datachannel`: uses the engine byte-stream interface.
  Peer routing and datagrams are optional capabilities.
- `vp8channel`: carries tunnel data in a video track.
- `seichannel`: carries tunnel data in an H.264 video track.
- `videochannel`: carries tunnel data in a VP8 video track.

The three video transports require the engine to implement
`engine.VideoTrackCapable`. Otherwise upstream returns
`ErrVideoTrackUnsupported` when creating the transport.

## Hard provider restrictions

These restrictions are enforced by upstream validation:

- `dion`: only `vp8channel`.
- `ktalk`: only `datachannel`.

## Direct engine configuration

`EngineName`, `EngineURL`, and `EngineToken` are forwarded to the upstream
Runtime through `SetEngine`. Upstream honours these values only for provider
`none`; auth-backed providers select their engine from the provider flow.
Setting any engine field for an auth-backed provider produces a compatibility
warning because upstream will ignore it.

When provider `none` does not set `EngineName`, upstream uses `livekit`.

`GetProviderInfo` exposes the engine selected by each auth-backed provider.
Provider `none` reports an empty engine because the caller selects it.

## UDP relay

The OpenRTC adapter calls `SetUDP(true)` before starting every session. Upstream
keeps the SOCKS5 UDP ASSOCIATE relay disabled by default, but tun2socks needs it
for DNS and other datagram flows. Provider and server support for the upstream
datagram lane still determines whether UDP works end to end.

## Additional constraints

- `wbstream` + `datachannel`: a guest token does not have
  `canPublishData=true`; an account token with publishing permission is needed.
- `mtslink`: `vp8channel` is the documented configuration. Other video
  transports are not confirmed by provider documentation.
- `max`: only `datachannel` is documented. Other combinations are not
  confirmed and must not be treated as supported.
- `none`: compatibility is determined by the selected engine.

## Compatibility policy

OpenRTC should reject only combinations with confirmed hard incompatibilities.
Undocumented combinations should be marked unverified rather than silently
treated as supported.

A successful capability check does not guarantee a successful network
connection. Provider permissions, room configuration, codecs, and server
behavior can still prevent a session from working.
