package openrtc

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type Manager struct {
	mu      sync.RWMutex
	backend Backend
	prober  Prober
	session Session
	busy    bool
}

func NewManager(backend Backend) (*Manager, error) {
	return newManager(backend, nil)
}

// NewManagerWithProber creates a manager with diagnostic support.
func NewManagerWithProber(backend Backend, prober Prober) (*Manager, error) {
	if prober == nil {
		return nil, fmt.Errorf("openrtc: prober is nil")
	}
	return newManager(backend, prober)
}

func newManager(backend Backend, prober Prober) (*Manager, error) {
	if backend == nil {
		return nil, fmt.Errorf("openrtc: backend is nil")
	}

	return &Manager{
		backend: backend,
		prober:  prober,
		session: Session{
			State:     StateIdle,
			UpdatedAt: time.Now(),
		},
	}, nil
}

func (m *Manager) Connect(ctx context.Context, config Config) error {
	m.mu.Lock()

	if m.busy || (m.session.State != StateIdle && m.session.State != StateFailed) {
		m.mu.Unlock()
		return fmt.Errorf("openrtc: session is busy or already active")
	}

	m.busy = true
	m.session.State = StatePreparing
	m.session.Error = ""
	m.session.Warnings = nil
	m.session.UpdatedAt = time.Now()
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		m.busy = false
		m.mu.Unlock()
	}()

	if err := ctx.Err(); err != nil {
		m.setState(StateFailed, err.Error())
		return err
	}

	if config.Transport == "" {
		m.setState(StateFailed, "transport is required")
		return ErrInvalidConfig
	}
	var warnings []string

	if config.Provider != "" {
		var compatErr error
		warnings, compatErr = CheckCompatibility(config)
		if compatErr != nil {
			m.setState(StateFailed, compatErr.Error())
			return compatErr
		}
	}

	m.mu.Lock()
	m.session.Warnings = warnings
	m.session.UpdatedAt = time.Now()
	m.mu.Unlock()

	m.setState(StateConnecting, "")

	if err := m.backend.Connect(ctx, config); err != nil {
		m.setState(StateFailed, err.Error())
		return err
	}

	now := time.Now()

	m.mu.Lock()
	m.session = Session{
		ID:        fmt.Sprintf("session-%d", now.UnixNano()),
		State:     StateConnected,
		StartedAt: now,
		UpdatedAt: now,
		Warnings:  warnings,
	}
	m.mu.Unlock()

	return nil
}

func (m *Manager) Disconnect() error {
	m.mu.Lock()

	if m.busy {
		m.mu.Unlock()
		return fmt.Errorf("openrtc: session operation is in progress")
	}

	if m.session.State == StateIdle {
		m.mu.Unlock()
		return nil
	}

	m.busy = true
	m.session.State = StateStopping
	m.session.UpdatedAt = time.Now()
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		m.busy = false
		m.mu.Unlock()
	}()

	if err := m.backend.Close(); err != nil {
		m.setState(StateFailed, err.Error())
		return err
	}

	m.mu.Lock()
	m.session = Session{
		State:     StateIdle,
		UpdatedAt: time.Now(),
	}
	m.mu.Unlock()

	return nil
}

// Check measures RTC startup latency without changing the active session.
func (m *Manager) Check(cfg ProbeConfig) (ProbeResult, error) {
	m.mu.RLock()
	prober := m.prober
	m.mu.RUnlock()

	if prober == nil {
		return ProbeResult{}, fmt.Errorf("%w: diagnostic prober is not configured", ErrNotImplemented)
	}
	return prober.Check(cfg)
}

// Ping measures HTTP latency through an isolated temporary RTC tunnel.
func (m *Manager) Ping(cfg ProbeConfig) (ProbeResult, error) {
	m.mu.RLock()
	prober := m.prober
	m.mu.RUnlock()

	if prober == nil {
		return ProbeResult{}, fmt.Errorf("%w: diagnostic prober is not configured", ErrNotImplemented)
	}
	return prober.Ping(cfg)
}

func (m *Manager) Snapshot() Session {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.session
}

func (m *Manager) setState(state State, message string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.session.State = state
	m.session.Error = message
	m.session.UpdatedAt = time.Now()
}
