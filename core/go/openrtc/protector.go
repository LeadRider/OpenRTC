package openrtc

// SocketProtector protects transport sockets from Android VPN routing loops.
//
// The Android host implements Protect by calling VpnService.protect(fd).
// olcRTC may call Protect from networking goroutines, so implementations must
// be safe for concurrent use.
type SocketProtector interface {
	Protect(fd int) bool
}
