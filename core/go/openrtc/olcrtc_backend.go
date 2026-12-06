package openrtc

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/openlibrecommunity/olcrtc/mobile"
)

const (
	defaultReadyTimeout = 15 * time.Second
	defaultStopTimeout  = 2000
)

// olcRTCRuntime is the subset of mobile.Runtime used by this backend.
type olcRTCRuntime interface {
	SetProvider(string) error
	SetTransport(string) error
	SetRoom(string) error
	SetKey(string) error
	SetDNS(string) error
	SetSocksListenHost(string) error
	SetSocksPort(int) error
	SetSocksCredentials(user, password string) error
	SetUDP(bool)
	SetEngine(name, serviceURL, token string)
	SetProtector(mobile.SocketProtector)
	SetProviderToken(string)
	SetDeviceID(string)
	SetChannel(string)
	AddFailoverRoom(string) error

	Start() error
	WaitReady(int) error
	Stop(int) error
	State() string
}

// OlcRTCBackend adapts the upstream mobile Runtime to OpenRTC Backend.
type olcRTCOperation struct {
	stopSignalOnce sync.Once
	stopOnce       sync.Once
	stopRequested  chan struct{}
	stopErr        error
}

type OlcRTCBackend struct {
	mu         sync.RWMutex
	runtime    olcRTCRuntime
	newRuntime func() olcRTCRuntime
	protector  SocketProtector
	active     *olcRTCOperation
	running    bool
}

func stopOlcRTCOperation(op *olcRTCOperation, runtime olcRTCRuntime) error {
	op.stopSignalOnce.Do(func() {
		close(op.stopRequested)
	})
	op.stopOnce.Do(func() {
		op.stopErr = runtime.Stop(defaultStopTimeout)
	})
	return op.stopErr
}

func NewOlcRTCBackend() *OlcRTCBackend {
	return &OlcRTCBackend{
		newRuntime: func() olcRTCRuntime {
			return mobile.New()
		},
	}
}

func newOlcRTCBackend(runtime olcRTCRuntime) *OlcRTCBackend {
	return &OlcRTCBackend{runtime: runtime}
}

func (b *OlcRTCBackend) Name() string {
	return "olcrtc"
}

// SetProtector installs Android VpnService socket protection for the current
// and future runtimes. olcRTC keeps protection process-wide, so diagnostic
// runtimes in the same process inherit it as well. Passing nil clears the
// protector when a runtime is available.
func (b *OlcRTCBackend) SetProtector(protector SocketProtector) {
	b.mu.Lock()
	b.protector = protector
	runtime := b.runtime
	b.mu.Unlock()

	if runtime != nil {
		runtime.SetProtector(protector)
	}
}

func readyTimeoutMillis(timeout time.Duration) (int, error) {
	if timeout <= 0 {
		timeout = defaultReadyTimeout
	}

	ms := timeout / time.Millisecond
	if ms < 1 {
		ms = 1
	}

	maxInt := int(^uint(0) >> 1)
	if int64(ms) > int64(maxInt) {
		return 0, fmt.Errorf(
			"%w: readiness timeout exceeds platform int limit",
			ErrInvalidConfig,
		)
	}

	return int(ms), nil
}

func (b *OlcRTCBackend) Connect(ctx context.Context, cfg Config) error {
	if ctx == nil {
		return fmt.Errorf("%w: context is nil", ErrInvalidConfig)
	}

	b.mu.Lock()

	if b.runtime == nil && b.newRuntime == nil {
		b.mu.Unlock()
		return fmt.Errorf("olcrtc: runtime is nil")
	}
	if b.active != nil || b.running {
		b.mu.Unlock()
		return fmt.Errorf("olcrtc: connection is already active")
	}
	if err := ctx.Err(); err != nil {
		b.mu.Unlock()
		return err
	}

	if cfg.Provider == "" || cfg.Transport == "" || cfg.KeyHex == "" {
		b.mu.Unlock()
		return fmt.Errorf("%w: provider, transport and key are required", ErrInvalidConfig)
	}
	if cfg.SOCKSPort < 0 || cfg.SOCKSPort > 65535 {
		b.mu.Unlock()
		return fmt.Errorf("%w: SOCKS port must be between 0 and 65535", ErrInvalidConfig)
	}
	for i, room := range cfg.FailoverRooms {
		if strings.TrimSpace(room) == "" {
			b.mu.Unlock()
			return fmt.Errorf("%w: failover room at index %d is empty", ErrInvalidConfig, i)
		}
	}
	if _, err := CheckCompatibility(cfg); err != nil {
		b.mu.Unlock()
		return err
	}

	timeoutMillis, err := readyTimeoutMillis(cfg.Timeout)
	if err != nil {
		b.mu.Unlock()
		return err
	}

	runtime := b.runtime
	if b.newRuntime != nil {
		runtime = b.newRuntime()
	}
	if runtime == nil {
		b.mu.Unlock()
		return fmt.Errorf("olcrtc: runtime factory returned nil")
	}
	b.runtime = runtime
	if b.protector != nil {
		runtime.SetProtector(b.protector)
	}

	setters := []struct {
		name string
		fn   func() error
	}{
		{"provider", func() error { return b.runtime.SetProvider(cfg.Provider) }},
		{"transport", func() error { return b.runtime.SetTransport(cfg.Transport) }},
		{"key", func() error { return b.runtime.SetKey(cfg.KeyHex) }},
	}
	for _, setter := range setters {
		if err := setter.fn(); err != nil {
			b.mu.Unlock()
			return fmt.Errorf("olcrtc: set %s: %w", setter.name, err)
		}
	}

	if cfg.Endpoint != "" {
		if err := b.runtime.SetRoom(cfg.Endpoint); err != nil {
			b.mu.Unlock()
			return fmt.Errorf("olcrtc: set room: %w", err)
		}
	}
	if cfg.DNS != "" {
		if err := b.runtime.SetDNS(cfg.DNS); err != nil {
			b.mu.Unlock()
			return fmt.Errorf("olcrtc: set DNS: %w", err)
		}
	}
	if cfg.SOCKSHost != "" {
		if err := b.runtime.SetSocksListenHost(cfg.SOCKSHost); err != nil {
			b.mu.Unlock()
			return fmt.Errorf("olcrtc: set SOCKS host: %w", err)
		}
	}
	if cfg.SOCKSPort > 0 {
		if err := b.runtime.SetSocksPort(cfg.SOCKSPort); err != nil {
			b.mu.Unlock()
			return fmt.Errorf("olcrtc: set SOCKS port: %w", err)
		}
	}
	if cfg.SOCKSUser != "" || cfg.SOCKSPassword != "" {
		if err := b.runtime.SetSocksCredentials(cfg.SOCKSUser, cfg.SOCKSPassword); err != nil {
			b.mu.Unlock()
			return fmt.Errorf("olcrtc: set SOCKS credentials: %w", err)
		}
	}
	// tun2socks sends DNS and other UDP flows through the SOCKS5 listener.
	// Upstream keeps the UDP relay off by default.
	b.runtime.SetUDP(true)
	if cfg.EngineName != "" || cfg.EngineURL != "" || cfg.EngineToken != "" {
		b.runtime.SetEngine(cfg.EngineName, cfg.EngineURL, cfg.EngineToken)
	}
	if cfg.ProviderToken != "" {
		b.runtime.SetProviderToken(cfg.ProviderToken)
	}
	if cfg.DeviceID != "" {
		b.runtime.SetDeviceID(cfg.DeviceID)
	}
	if cfg.ChannelID != "" {
		b.runtime.SetChannel(cfg.ChannelID)
	}
	for _, room := range cfg.FailoverRooms {
		if err := b.runtime.AddFailoverRoom(room); err != nil {
			b.mu.Unlock()
			return fmt.Errorf("olcrtc: add failover room: %w", err)
		}
	}

	if err := ctx.Err(); err != nil {
		b.mu.Unlock()
		return err
	}
	if err := b.runtime.Start(); err != nil {
		b.mu.Unlock()
		return fmt.Errorf("olcrtc: start: %w", err)
	}

	op := &olcRTCOperation{stopRequested: make(chan struct{})}
	b.active = op
	b.mu.Unlock()

	defer func() {
		b.mu.Lock()
		if b.active == op {
			b.active = nil
		}
		b.mu.Unlock()
	}()

	ready := make(chan error, 1)
	go func() {
		ready <- runtime.WaitReady(timeoutMillis)
	}()

	select {
	case err := <-ready:
		if err != nil {
			stopErr := stopOlcRTCOperation(op, runtime)
			waitErr := fmt.Errorf("olcrtc: wait for readiness: %w", err)
			if stopErr != nil {
				return errors.Join(waitErr, fmt.Errorf("olcrtc: stop after readiness failure: %w", stopErr))
			}
			return waitErr
		}

		b.mu.Lock()
		stopped := false
		if b.active == op {
			select {
			case <-op.stopRequested:
				stopped = true
			default:
				b.active = nil
				b.running = true
			}
		} else {
			stopped = true
		}
		b.mu.Unlock()

		if stopped {
			stopErr := stopOlcRTCOperation(op, runtime)
			closeErr := fmt.Errorf("olcrtc: connection closed during readiness wait")
			if stopErr != nil {
				return errors.Join(closeErr, fmt.Errorf("olcrtc: stop: %w", stopErr))
			}
			return closeErr
		}
		return nil

	case <-ctx.Done():
		stopErr := stopOlcRTCOperation(op, runtime)
		if stopErr != nil {
			return errors.Join(ctx.Err(), fmt.Errorf("olcrtc: stop after cancellation: %w", stopErr))
		}
		return ctx.Err()

	case <-op.stopRequested:
		stopErr := stopOlcRTCOperation(op, runtime)
		closeErr := fmt.Errorf("olcrtc: connection closed during readiness wait")
		if stopErr != nil {
			return errors.Join(closeErr, fmt.Errorf("olcrtc: stop: %w", stopErr))
		}
		return closeErr
	}
}

func (b *OlcRTCBackend) Close() error {
	b.mu.Lock()

	if b.runtime == nil {
		b.mu.Unlock()
		return nil
	}

	op := b.active
	runtime := b.runtime

	if op == nil {
		if !olcRuntimeActive(runtime.State()) {
			b.running = false
			b.mu.Unlock()
			return nil
		}

		err := runtime.Stop(defaultStopTimeout)
		b.running = false
		b.mu.Unlock()
		if err != nil {
			return fmt.Errorf("olcrtc: stop: %w", err)
		}
		return nil
	}

	op.stopSignalOnce.Do(func() {
		close(op.stopRequested)
	})
	b.mu.Unlock()

	err := stopOlcRTCOperation(op, runtime)

	b.mu.Lock()
	b.running = false
	b.mu.Unlock()

	if err != nil {
		return fmt.Errorf("olcrtc: stop: %w", err)
	}
	return nil
}

func olcRuntimeActive(state string) bool {
	switch state {
	case "starting", "running", "stopping":
		return true
	default:
		return false
	}
}

func (b *OlcRTCBackend) State() State {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if b.runtime == nil {
		return StateIdle
	}

	switch b.runtime.State() {
	case "starting":
		return StateConnecting
	case "running":
		return StateConnected
	case "stopping":
		return StateStopping
	case "idle", "stopped":
		return StateIdle
	default:
		return StateFailed
	}
}
