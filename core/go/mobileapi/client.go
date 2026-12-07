package mobileapi

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"

	"github.com/LeadRider/OpenRTC/core/go/openrtc"
	"github.com/LeadRider/OpenRTC/core/go/tun2socks"
)

// Session states exposed to mobile hosts.
const (
	StateIdle         = string(openrtc.StateIdle)
	StatePreparing    = string(openrtc.StatePreparing)
	StateConnecting   = string(openrtc.StateConnecting)
	StateConnected    = string(openrtc.StateConnected)
	StateReconnecting = string(openrtc.StateReconnecting)
	StateStopping     = string(openrtc.StateStopping)
	StateFailed       = string(openrtc.StateFailed)
)

// Protector protects transport sockets from Android VPN routing loops.
//
// On Android, implement Protect by calling VpnService.protect(fd).
type Protector interface {
	Protect(fd int) bool
}

// Session is a gomobile-friendly session snapshot.
type Session struct {
	ID          string
	State       string
	StartedAtMS int64
	UpdatedAtMS int64
	Error       string
	Warnings    string
}

// SessionListener receives session snapshots pushed by the core. Callbacks run
// on a Go goroutine and must return promptly; the host may call Snapshot from
// the callback but should not start Connect or Disconnect there.
type SessionListener interface {
	OnSessionUpdate(session *Session)
}

// Stats reports packet counters for the process-wide tun2socks engine.
//
// The upstream statistic manager is global, so the values accumulate across
// sessions until the Go runtime is restarted.
type Stats struct {
	UploadBytes   int64
	DownloadBytes int64
}

// ProbeResult is a gomobile-friendly diagnostic result.
type ProbeResult struct {
	Provider  string
	Transport string
	LatencyMS int64
}

type protectorBackend interface {
	openrtc.Backend
	SetProtector(openrtc.SocketProtector)
}

type protectorProber interface {
	openrtc.Prober
	SetProtector(openrtc.SocketProtector)
}

// tun2socksEngine is the packet forwarder owned by a Client.
type tun2socksEngine interface {
	Stop() error
}

type tunnelStarter func(tun2socks.Config) (tun2socksEngine, error)

// Client owns one OpenRTC manager for a mobile host.
type Client struct {
	backend protectorBackend
	prober  protectorProber
	manager *openrtc.Manager

	mu          sync.Mutex
	tunnel      tun2socksEngine
	startTunnel tunnelStarter
	socksAddr   string
	socksUser   string
	socksPass   string
}

type protectorAdapter struct {
	protector Protector
}

func (p protectorAdapter) Protect(fd int) bool {
	return p.protector.Protect(fd)
}

func adaptProtector(protector Protector) openrtc.SocketProtector {
	if protector == nil {
		return nil
	}
	return protectorAdapter{protector: protector}
}

// NewClient creates a client backed by the olcRTC backend and prober.
func NewClient() (*Client, error) {
	return newClient(openrtc.NewOlcRTCBackend(), openrtc.NewOlcRTCProber())
}

func newClient(backend protectorBackend, prober protectorProber) (*Client, error) {
	if backend == nil {
		return nil, fmt.Errorf("mobileapi: backend is nil")
	}
	if prober == nil {
		return nil, fmt.Errorf("mobileapi: prober is nil")
	}

	manager, err := openrtc.NewManagerWithProber(backend, prober)
	if err != nil {
		return nil, err
	}

	return &Client{
		backend:     backend,
		prober:      prober,
		manager:     manager,
		startTunnel: startTun2Socks,
	}, nil
}

func startTun2Socks(cfg tun2socks.Config) (tun2socksEngine, error) {
	return tun2socks.Start(cfg)
}

// ensureSOCKSPort returns the configured port, or reserves an ephemeral
// loopback port when the caller selected automatic mode (zero).
func ensureSOCKSPort(port int) (int, error) {
	if port != 0 {
		return port, nil
	}
	return pickFreePort()
}

// pickFreePort reserves an ephemeral loopback port for the session SOCKS5
// listener. The listener is created by the Go core immediately afterwards.
func pickFreePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()

	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		return 0, fmt.Errorf("unexpected listener address %q", listener.Addr())
	}
	return address.Port, nil
}

func defaultSOCKSEndpoint(cfg openrtc.Config) (host string, port int) {
	host = strings.TrimSpace(cfg.SOCKSHost)
	if host == "" {
		host = "127.0.0.1"
	}
	port = cfg.SOCKSPort
	if port == 0 {
		port = 1080
	}
	return host, port
}

// SetProtector installs Android VpnService socket protection for active and
// future transport and diagnostic runtimes.
func (c *Client) SetProtector(protector Protector) {
	adapted := adaptProtector(protector)
	c.backend.SetProtector(adapted)
	c.prober.SetProtector(adapted)
}

// Connect establishes a session from the supplied configuration.
func (c *Client) Connect(config *Config) error {
	cfg, err := config.openRTC()
	if err != nil {
		return err
	}
	port, err := ensureSOCKSPort(cfg.SOCKSPort)
	if err != nil {
		return fmt.Errorf("mobileapi: choose a SOCKS port: %w", err)
	}
	cfg.SOCKSPort = port
	if err := c.manager.Connect(context.Background(), cfg); err != nil {
		return err
	}

	host, port := defaultSOCKSEndpoint(cfg)

	c.mu.Lock()
	c.socksAddr = net.JoinHostPort(host, strconv.Itoa(port))
	c.socksUser = cfg.SOCKSUser
	c.socksPass = cfg.SOCKSPassword
	c.mu.Unlock()

	return nil
}

// StartTun2Socks forwards packets from an established TUN descriptor to the
// SOCKS5 listener of the active session.
//
// fd must be a blocking TUN file descriptor. The engine takes ownership of it
// and closes it when StopTun2Socks or Disconnect runs. mtu zero selects 1500.
func (c *Client) StartTun2Socks(fd int, mtu int) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.tunnel != nil {
		return fmt.Errorf("mobileapi: tun2socks is already running")
	}
	if c.socksAddr == "" {
		return fmt.Errorf("mobileapi: connect before starting tun2socks")
	}
	if c.startTunnel == nil {
		return fmt.Errorf("mobileapi: tun2socks starter is not configured")
	}

	engine, err := c.startTunnel(tun2socks.Config{
		FD:            fd,
		MTU:           mtu,
		SOCKSAddr:     c.socksAddr,
		SOCKSUser:     c.socksUser,
		SOCKSPassword: c.socksPass,
	})
	if err != nil {
		return err
	}

	c.tunnel = engine
	return nil
}

// StopTun2Socks stops packet forwarding. Repeated calls are safe.
func (c *Client) StopTun2Socks() error {
	c.mu.Lock()
	engine := c.tunnel
	c.tunnel = nil
	c.mu.Unlock()

	if engine == nil {
		return nil
	}
	return engine.Stop()
}

// Disconnect stops packet forwarding and closes the active session.
func (c *Client) Disconnect() error {
	tunnelErr := c.StopTun2Socks()
	sessionErr := c.manager.Disconnect()

	c.mu.Lock()
	c.socksAddr = ""
	c.socksUser = ""
	c.socksPass = ""
	c.mu.Unlock()

	return errors.Join(tunnelErr, sessionErr)
}

// SetSessionListener installs a listener that receives a snapshot whenever the
// core session changes state. Passing nil removes the listener.
func (c *Client) SetSessionListener(listener SessionListener) {
	if listener == nil {
		c.manager.SetListener(nil)
		return
	}
	c.manager.SetListener(func(session openrtc.Session) {
		listener.OnSessionUpdate(toSession(session))
	})
}

// Snapshot returns the current session state.
func (c *Client) Snapshot() *Session {
	return toSession(c.manager.Snapshot())
}

func toSession(current openrtc.Session) *Session {
	session := &Session{
		ID:       current.ID,
		State:    string(current.State),
		Error:    current.Error,
		Warnings: strings.Join(current.Warnings, "\n"),
	}
	if !current.StartedAt.IsZero() {
		session.StartedAtMS = current.StartedAt.UnixMilli()
	}
	if !current.UpdatedAt.IsZero() {
		session.UpdatedAtMS = current.UpdatedAt.UnixMilli()
	}
	return session
}

// Stats returns the process-wide tun2socks upload and download counters.
func (c *Client) Stats() *Stats {
	upload, download := tun2socks.Stats()
	return &Stats{
		UploadBytes:   upload,
		DownloadBytes: download,
	}
}

// Check measures RTC startup latency without changing the active session.
func (c *Client) Check(config *ProbeConfig) (*ProbeResult, error) {
	cfg, err := config.openRTC()
	if err != nil {
		return nil, err
	}
	port, err := ensureSOCKSPort(cfg.SOCKSPort)
	if err != nil {
		return nil, fmt.Errorf("mobileapi: choose a SOCKS port: %w", err)
	}
	cfg.SOCKSPort = port

	result, err := c.manager.Check(cfg)
	if err != nil {
		return nil, err
	}

	return &ProbeResult{
		Provider:  result.Provider,
		Transport: result.Transport,
		LatencyMS: result.LatencyMS,
	}, nil
}

// Ping measures HTTP latency through an isolated temporary RTC tunnel.
func (c *Client) Ping(config *ProbeConfig) (*ProbeResult, error) {
	cfg, err := config.openRTC()
	if err != nil {
		return nil, err
	}
	port, err := ensureSOCKSPort(cfg.SOCKSPort)
	if err != nil {
		return nil, fmt.Errorf("mobileapi: choose a SOCKS port: %w", err)
	}
	cfg.SOCKSPort = port

	result, err := c.manager.Ping(cfg)
	if err != nil {
		return nil, err
	}

	return &ProbeResult{
		Provider:  result.Provider,
		Transport: result.Transport,
		LatencyMS: result.LatencyMS,
	}, nil
}
