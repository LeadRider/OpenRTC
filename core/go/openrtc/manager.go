package openrtc

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

const (
	defaultMonitorPollInterval = 500 * time.Millisecond
	defaultReconnectMinDelay   = time.Second
	defaultReconnectMaxDelay   = 30 * time.Second
)

type monitorOperation struct {
	config       Config
	reconnect    bool
	cancel       context.CancelFunc
	done         chan struct{}
	pollInterval time.Duration
	minDelay     time.Duration
	maxDelay     time.Duration
}

// SessionListener receives a copy of the session whenever the manager changes
// it. The callback runs on the goroutine that caused the change and must
// return promptly. It may call Snapshot, but must not start a new Connect or
// Disconnect from the same goroutine.
type SessionListener func(Session)

type Manager struct {
	mu       sync.RWMutex
	backend  Backend
	prober   Prober
	session  Session
	busy     bool
	listener SessionListener

	monitor             *monitorOperation
	monitorPollInterval time.Duration
	monitorMinDelay     time.Duration
	monitorMaxDelay     time.Duration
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
		backend:             backend,
		prober:              prober,
		monitorPollInterval: defaultMonitorPollInterval,
		monitorMinDelay:     defaultReconnectMinDelay,
		monitorMaxDelay:     defaultReconnectMaxDelay,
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

	if m.busy || m.monitor != nil ||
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
	m.publish()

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
	m.publish()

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
	m.startMonitorLocked(config)
	m.mu.Unlock()
	m.publish()

	return nil
}

func (m *Manager) Disconnect() error {
	m.mu.Lock()

	if m.busy {
		m.mu.Unlock()
		return fmt.Errorf("openrtc: session operation is in progress")
	}

	monitor := m.monitor
	if m.session.State == StateIdle && monitor == nil {
		m.mu.Unlock()
		return nil
	}

	m.busy = true
	m.session.State = StateStopping
	m.session.UpdatedAt = time.Now()
	m.monitor = nil
	if monitor != nil {
		monitor.cancel()
	}
	m.mu.Unlock()
	m.publish()

	defer func() {
		m.mu.Lock()
		m.busy = false
		m.mu.Unlock()
	}()

	if monitor != nil {
		<-monitor.done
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
	m.publish()

	return nil
}

func (m *Manager) startMonitorLocked(config Config) {
	pollInterval := m.monitorPollInterval
	if pollInterval <= 0 {
		pollInterval = defaultMonitorPollInterval
	}

	minDelay := m.monitorMinDelay
	if minDelay <= 0 {
		minDelay = defaultReconnectMinDelay
	}

	maxDelay := m.monitorMaxDelay
	if maxDelay < minDelay {
		maxDelay = minDelay
	}

	ctx, cancel := context.WithCancel(context.Background())
	op := &monitorOperation{
		config:       config,
		reconnect:    config.Reconnect,
		cancel:       cancel,
		done:         make(chan struct{}),
		pollInterval: pollInterval,
		minDelay:     minDelay,
		maxDelay:     maxDelay,
	}
	m.monitor = op
	go m.monitorLoop(ctx, op)
}

func (m *Manager) monitorLoop(ctx context.Context, op *monitorOperation) {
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

		if !op.reconnect {
			m.markStopped(op)
			return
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

func (m *Manager) markReconnecting(op *monitorOperation) bool {
	m.mu.Lock()

	if m.monitor != op {
		m.mu.Unlock()
		return false
	}

	m.session.State = StateReconnecting
	m.session.Error = ""
	m.session.UpdatedAt = time.Now()
	m.mu.Unlock()

	m.publish()
	return true
}

func (m *Manager) markReconnected(op *monitorOperation, warning error) bool {
	m.mu.Lock()

	if m.monitor != op {
		m.mu.Unlock()
		return false
	}

	m.session.State = StateConnected
	m.session.Error = ""
	m.session.UpdatedAt = time.Now()
	if warning != nil {
		m.session.Warnings = append(m.session.Warnings,
			fmt.Sprintf("reconnect cleanup: %v", warning))
	}
	m.mu.Unlock()

	m.publish()
	return true
}

func (m *Manager) markReconnectFailure(op *monitorOperation, err error) {
	m.mu.Lock()

	if m.monitor != op {
		m.mu.Unlock()
		return
	}

	m.session.State = StateReconnecting
	m.session.Error = err.Error()
	m.session.UpdatedAt = time.Now()
	m.mu.Unlock()

	m.publish()
}

func (m *Manager) markStopped(op *monitorOperation) {
	closeErr := m.backend.Close()

	m.mu.Lock()

	if m.monitor != op {
		m.mu.Unlock()
		return
	}

	m.monitor = nil
	m.session.State = StateFailed
	m.session.UpdatedAt = time.Now()

	message := "openrtc: backend stopped unexpectedly"
	if closeErr != nil {
		message = fmt.Sprintf("%s: %v", message, closeErr)
	}
	m.session.Error = message
	m.mu.Unlock()

	m.publish()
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

// SetListener installs a session listener and immediately publishes the
// current snapshot to it. Passing nil removes the listener.
func (m *Manager) SetListener(listener SessionListener) {
	m.mu.Lock()
	m.listener = listener
	m.mu.Unlock()

	if listener != nil {
		m.publish()
	}
}

// publish delivers the current snapshot without holding the manager lock, so a
// listener may safely call back into Snapshot.
func (m *Manager) publish() {
	m.mu.RLock()
	listener := m.listener
	snapshot := m.session
	m.mu.RUnlock()

	if listener != nil {
		listener(snapshot)
	}
}

func (m *Manager) setState(state State, message string) {
	m.mu.Lock()
	m.session.State = state
	m.session.Error = message
	m.session.UpdatedAt = time.Now()
	m.mu.Unlock()

	m.publish()
}
