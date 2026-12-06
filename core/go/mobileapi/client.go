package mobileapi

import (
	"context"
	"fmt"
	"strings"

	"github.com/LeadRider/OpenRTC/core/go/openrtc"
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

// Client owns one OpenRTC manager for a mobile host.
type Client struct {
	backend protectorBackend
	prober  protectorProber
	manager *openrtc.Manager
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
		backend: backend,
		prober:  prober,
		manager: manager,
	}, nil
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
	return c.manager.Connect(context.Background(), cfg)
}

// Disconnect closes the active session.
func (c *Client) Disconnect() error {
	return c.manager.Disconnect()
}

// Snapshot returns the current session state.
func (c *Client) Snapshot() *Session {
	current := c.manager.Snapshot()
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

// Check measures RTC startup latency without changing the active session.
func (c *Client) Check(config *ProbeConfig) (*ProbeResult, error) {
	cfg, err := config.openRTC()
	if err != nil {
		return nil, err
	}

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
