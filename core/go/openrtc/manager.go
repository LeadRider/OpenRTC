package openrtc

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

const (
	defaultReconnectPollInterval = 500 * time.Millisecond
	defaultReconnectMinDelay     = time.Second
	defaultReconnectMaxDelay     = 30 * time.Second
)

type reconnectOperation struct {
	config       Config
	cancel       context.CancelFunc
	done         chan struct{}
	pollInterval time.Duration
	minDelay     time.Duration
	maxDelay     time.Duration
}

type Manager struct {
	mu      sync.RWMutex
	backend Backend
	prober  Prober
	session Session
	busy    bool

	reconnect             *reconnectOperation
	reconnectPollInterval time.Duration
	reconnectMinDelay     time.Duration
	reconnectMaxDelay     time.Duration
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
		backend:               backend,
		prober:                prober,
		reconnectPollInterval: defaultReconnectPollInterval,
		reconnectMinDelay:     defaultReconnectMinDelay,
		reconnectMaxDelay:     defaultReconnectMaxDelay,
		session: Session{
			State:     StateIdle,
			UpdatedAt: time.Now(),
		},
	}, nil
}

func (m *Manager) Connect(ctx context.Context, config Config) error {
	if ctx == nil {
		return fmt.Errorf("%w: context is nil", ErrInvalidConfig)
	}

	m.mu.Lock()

	if m.busy || m.reconnect != nil ||
		(m.session.State != StateIdle && m.session.State != StateFailed) {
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
	if config.Reconnect {
		m.startReconnectLocked(config)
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

	reconnect := m.reconnect
	if m.session.State == StateIdle && reconnect == nil {
		m.mu.Unlock()
		return nil
	}

	m.busy = true
	m.session.State = StateStopping
	m.session.UpdatedAt = time.Now()
	m.reconnect = nil
	if reconnect != nil {
		reconnect.cancel()
	}
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		m.busy = false
		m.mu.Unlock()
	}()

	if reconnect != nil {
		<-reconnect.done
	}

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

func (m *Manager) startReconnectLocked(config Config) {
	pollInterval := m.reconnectPollInterval
	if pollInterval <= 0 {
		pollInterval = defaultReconnectPollInterval
	}

	minDelay := m.reconnectMinDelay
	if minDelay <= 0 {
		minDelay = defaultReconnectMinDelay
	}

	maxDelay := m.reconnectMaxDelay
	if maxDelay < minDelay {
		maxDelay = minDelay
	}

	ctx, cancel := context.WithCancel(context.Background())
	op := &reconnectOperation{
		config:       config,
		cancel:       cancel,
		done:         make(chan struct{}),
		pollInterval: pollInterval,
		minDelay:     minDelay,
		maxDelay:     maxDelay,
	}
	m.reconnect = op
	go m.reconnectLoop(ctx, op)
}

func (m *Manager) reconnectLoop(ctx context.Context, op *reconnectOperation) {
	defer close(op.done)

	ticker := time.NewTicker(op.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		state := m.backend.State()
		if state != StateIdle && state != StateFailed {
			continue
		}

		if !m.markReconnecting(op) {
			return
		}

		delay := op.minDelay
		for {
			if ctx.Err() != nil {
				return
			}

			closeErr := m.backend.Close()
			if ctx.Err() != nil {
				return
			}

			connectErr := m.backend.Connect(ctx, op.config)
			if connectErr == nil {
				if !m.markReconnected(op, closeErr) {
					return
				}
				break
			}
			if ctx.Err() != nil {
				return
			}

			if closeErr != nil {
				connectErr = errors.Join(closeErr, connectErr)
			}
			m.markReconnectFailure(op, connectErr)

			if !waitForReconnect(ctx, delay) {
				return
			}
			delay = nextReconnectDelay(delay, op.maxDelay)
		}
	}
}

func (m *Manager) markReconnecting(op *reconnectOperation) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.reconnect != op {
		return false
	}

	m.session.State = StateReconnecting
	m.session.Error = ""
	m.session.UpdatedAt = time.Now()
	return true
}

func (m *Manager) markReconnected(op *reconnectOperation, warning error) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.reconnect != op {
		return false
	}

	m.session.State = StateConnected
	m.session.Error = ""
	m.session.UpdatedAt = time.Now()
	if warning != nil {
		m.session.Warnings = append(m.session.Warnings,
			fmt.Sprintf("reconnect cleanup: %v", warning))
	}
	return true
}

func (m *Manager) markReconnectFailure(op *reconnectOperation, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.reconnect != op {
		return
	}

	m.session.State = StateReconnecting
	m.session.Error = err.Error()
	m.session.UpdatedAt = time.Now()
}

func waitForReconnect(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		delay = time.Millisecond
	}

	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func nextReconnectDelay(delay, maxDelay time.Duration) time.Duration {
	if delay <= 0 {
		return time.Millisecond
	}
	if maxDelay <= 0 || delay >= maxDelay || delay > maxDelay/2 {
		return maxDelay
	}
	return delay * 2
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
