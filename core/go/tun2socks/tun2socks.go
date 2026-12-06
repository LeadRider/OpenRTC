// Package tun2socks forwards IP packets from a TUN device to a local SOCKS5
// proxy. It is the packet path between the Android VpnService and the
// olcRTC SOCKS5 listener.
//
// The implementation uses the gVisor userspace TCP/IP stack through the
// tun2socks project. It is deliberately small: it owns one TUN file
// descriptor and one SOCKS5 endpoint for the lifetime of an Engine.
package tun2socks

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/xjasonlyu/tun2socks/v2/core"
	"github.com/xjasonlyu/tun2socks/v2/core/device"
	"github.com/xjasonlyu/tun2socks/v2/core/device/fdbased"
	"github.com/xjasonlyu/tun2socks/v2/proxy/socks5"
	"github.com/xjasonlyu/tun2socks/v2/tunnel"
	"github.com/xjasonlyu/tun2socks/v2/tunnel/statistic"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
)

const (
	// DefaultMTU is the MTU used when Config.MTU is zero.
	DefaultMTU = 1500
	// MinMTU is the smallest MTU accepted by the engine.
	MinMTU = 576
	// MaxMTU is the largest MTU accepted by the engine.
	MaxMTU = 9000
	// DefaultUDPTimeout is how long an idle UDP association is kept.
	DefaultUDPTimeout = 60 * time.Second
)

var (
	// ErrInvalidConfig reports an unusable Engine configuration.
	ErrInvalidConfig = errors.New("tun2socks: invalid configuration")
	// ErrAlreadyStarted reports a duplicate Start call on one Engine.
	ErrAlreadyStarted = errors.New("tun2socks: engine already started")
	// ErrStopped reports an operation on a stopped Engine.
	ErrStopped = errors.New("tun2socks: engine is stopped")
)

// Config describes one TUN-to-SOCKS5 engine.
type Config struct {
	// FD is the file descriptor of an established TUN device. The engine
	// owns the descriptor and closes it on Stop.
	FD int
	// MTU is the TUN MTU. Zero selects DefaultMTU.
	MTU int
	// SOCKSAddr is the host:port of the local SOCKS5 listener.
	SOCKSAddr string
	// SOCKSUser and SOCKSPassword are optional RFC 1929 credentials.
	SOCKSUser     string
	SOCKSPassword string
	// UDPTimeout is how long an idle UDP association is kept. Zero selects
	// DefaultUDPTimeout.
	UDPTimeout time.Duration
}

// Engine is one running TUN-to-SOCKS5 forwarder.
type Engine struct {
	mu     sync.Mutex
	device device.Device
	stack  *stack.Stack
	tunnel *tunnel.Tunnel
	closed bool
}

// Start validates cfg, takes ownership of cfg.FD, and starts forwarding.
//
// The caller must keep the TUN device in blocking mode. On Android this means
// VpnService.Builder.setBlocking(true).
func Start(cfg Config) (*Engine, error) {
	if cfg.FD < 0 {
		return nil, fmt.Errorf("%w: file descriptor must not be negative", ErrInvalidConfig)
	}
	if cfg.MTU != 0 && (cfg.MTU < MinMTU || cfg.MTU > MaxMTU) {
		return nil, fmt.Errorf(
			"%w: MTU must be between %d and %d", ErrInvalidConfig, MinMTU, MaxMTU,
		)
	}

	socksAddr, err := normalizeSOCKSAddr(cfg.SOCKSAddr)
	if err != nil {
		return nil, err
	}

	mtu := cfg.MTU
	if mtu == 0 {
		mtu = DefaultMTU
	}

	dev, err := fdbased.Open(strconv.Itoa(cfg.FD), uint32(mtu), 0)
	if err != nil {
		// Validation has passed, so the caller handed us a descriptor with
		// the expectation that the engine owns it. Do not leak it if the
		// device could not be opened.
		_ = syscall.Close(cfg.FD)
		return nil, fmt.Errorf("tun2socks: open TUN fd %d: %w", cfg.FD, err)
	}

	proxy, err := socks5.New(socksAddr, cfg.SOCKSUser, cfg.SOCKSPassword)
	if err != nil {
		dev.Close()
		return nil, fmt.Errorf("tun2socks: create SOCKS5 proxy: %w", err)
	}

	udpTimeout := cfg.UDPTimeout
	if udpTimeout <= 0 {
		udpTimeout = DefaultUDPTimeout
	}

	forwarder := tunnel.New(proxy, statistic.DefaultManager)
	forwarder.SetUDPTimeout(udpTimeout)
	forwarder.ProcessAsync()

	networkStack, err := core.CreateStack(&core.Config{
		LinkEndpoint:     dev,
		TransportHandler: forwarder,
	})
	if err != nil {
		forwarder.Close()
		dev.Close()
		return nil, fmt.Errorf("tun2socks: create network stack: %w", err)
	}

	return &Engine{
		device: dev,
		stack:  networkStack,
		tunnel: forwarder,
	}, nil
}

// Stop shuts the engine down and closes the TUN descriptor. Repeated calls
// are safe and return nil.
func (e *Engine) Stop() error {
	if e == nil {
		return nil
	}

	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return nil
	}
	e.closed = true
	dev := e.device
	networkStack := e.stack
	forwarder := e.tunnel
	e.device = nil
	e.stack = nil
	e.tunnel = nil
	e.mu.Unlock()

	// Close the device first so blocked reads return, then tear down the
	// stack that owns the link endpoint. This mirrors the upstream engine.
	if dev != nil {
		dev.Close()
	}
	if networkStack != nil {
		networkStack.Close()
		networkStack.Wait()
	}
	if forwarder != nil {
		forwarder.Close()
	}

	return nil
}

// Stats returns the number of bytes uploaded and downloaded through the
// engine since process start. The counters are process-wide because the
// upstream tun2socks statistic manager is process-wide.
func Stats() (upload, download int64) {
	snapshot := statistic.DefaultManager.Snapshot()
	return snapshot.UploadTotal, snapshot.DownloadTotal
}

func normalizeSOCKSAddr(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("%w: SOCKS address is required", ErrInvalidConfig)
	}

	host, portText, err := net.SplitHostPort(value)
	if err != nil {
		// Accept a bare port or a bare host for convenience.
		if _, portErr := strconv.Atoi(value); portErr == nil {
			host, portText = "127.0.0.1", value
		} else {
			return "", fmt.Errorf("%w: SOCKS address %q: %v", ErrInvalidConfig, value, err)
		}
	}
	if strings.TrimSpace(host) == "" {
		return "", fmt.Errorf("%w: SOCKS address has no host", ErrInvalidConfig)
	}

	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return "", fmt.Errorf("%w: SOCKS port %q is invalid", ErrInvalidConfig, portText)
	}

	return net.JoinHostPort(host, strconv.Itoa(port)), nil
}
