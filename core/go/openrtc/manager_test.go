package openrtc

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type mockBackend struct {
	mu sync.Mutex

	connectErr error
	connected  bool
	closed     bool
}

func (b *mockBackend) Name() string {
	return "mock"
}

func (b *mockBackend) Connect(ctx context.Context, config Config) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.connectErr != nil {
		return b.connectErr
	}

	b.connected = true
	return nil
}

func (b *mockBackend) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.closed = true
	b.connected = false
	return nil
}

func (b *mockBackend) State() State {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.connected {
		return StateConnected
	}
	return StateIdle
}

func (b *mockBackend) isConnected() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.connected
}

func (b *mockBackend) isClosed() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.closed
}

func TestNewManager(t *testing.T) {
	_, err := NewManager(nil)
	if err == nil {
		t.Fatal("expected error for nil backend")
	}
}

func TestConnectSuccess(t *testing.T) {
	backend := &mockBackend{}
	manager, err := NewManager(backend)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = manager.Disconnect() })

	config := Config{Transport: "webrtc"}

	if err := manager.Connect(context.Background(), config); err != nil {
		t.Fatal(err)
	}

	session := manager.Snapshot()

	if session.State != StateConnected {
		t.Fatalf("expected connected, got %s", session.State)
	}

	if !backend.isConnected() {
		t.Fatal("backend should be connected")
	}
}

func TestConnectInvalidConfig(t *testing.T) {
	backend := &mockBackend{}
	manager, err := NewManager(backend)
	if err != nil {
		t.Fatal(err)
	}

	err = manager.Connect(context.Background(), Config{})
	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig, got %v", err)
	}

	if manager.Snapshot().State != StateFailed {
		t.Fatal("expected failed state")
	}
}

func TestConnectNilContext(t *testing.T) {
	backend := &mockBackend{}
	manager, err := NewManager(backend)
	if err != nil {
		t.Fatal(err)
	}

	err = manager.Connect(nil, Config{Transport: "webrtc"})
	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig, got %v", err)
	}

	if backend.isConnected() {
		t.Fatal("backend must not connect with a nil context")
	}
	if got := manager.Snapshot().State; got != StateIdle {
		t.Fatalf("state = %s, want idle", got)
	}
}

func TestConnectBackendError(t *testing.T) {
	expectedErr := errors.New("connection failed")
	backend := &mockBackend{connectErr: expectedErr}

	manager, err := NewManager(backend)
	if err != nil {
		t.Fatal(err)
	}

	err = manager.Connect(context.Background(), Config{
		Transport: "webrtc",
	})

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected backend error, got %v", err)
	}

	if manager.Snapshot().State != StateFailed {
		t.Fatal("expected failed state")
	}
}

func TestDisconnect(t *testing.T) {
	backend := &mockBackend{}
	manager, err := NewManager(backend)
	if err != nil {
		t.Fatal(err)
	}

	if err := manager.Connect(context.Background(), Config{
		Transport: "webrtc",
	}); err != nil {
		t.Fatal(err)
	}

	if err := manager.Disconnect(); err != nil {
		t.Fatal(err)
	}

	if manager.Snapshot().State != StateIdle {
		t.Fatal("expected idle state")
	}

	if !backend.isClosed() {
		t.Fatal("backend should be closed")
	}
}

func TestDuplicateConnect(t *testing.T) {
	backend := &mockBackend{}
	manager, err := NewManager(backend)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = manager.Disconnect() })

	config := Config{Transport: "webrtc"}

	if err := manager.Connect(context.Background(), config); err != nil {
		t.Fatal(err)
	}

	if err := manager.Connect(context.Background(), config); err == nil {
		t.Fatal("expected error on duplicate connection")
	}
}

type blockingBackend struct {
	entered chan struct{}
	release chan struct{}
}

func (b *blockingBackend) Name() string {
	return "blocking"
}

func (b *blockingBackend) Connect(ctx context.Context, config Config) error {
	close(b.entered)

	select {
	case <-b.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *blockingBackend) Close() error {
	return nil
}

func (b *blockingBackend) State() State {
	return StateConnecting
}

func TestConcurrentConnectRejected(t *testing.T) {
	backend := &blockingBackend{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}

	manager, err := NewManager(backend)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = manager.Disconnect() })

	done := make(chan error, 1)

	go func() {
		done <- manager.Connect(context.Background(), Config{
			Transport: "webrtc",
		})
	}()

	<-backend.entered

	err = manager.Connect(context.Background(), Config{
		Transport: "webrtc",
	})

	if err == nil {
		t.Fatal("expected concurrent connection to be rejected")
	}

	close(backend.release)

	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestDisconnectDuringConnectRejected(t *testing.T) {
	backend := &blockingBackend{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}

	manager, err := NewManager(backend)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = manager.Disconnect() })

	done := make(chan error, 1)

	go func() {
		done <- manager.Connect(context.Background(), Config{
			Transport: "webrtc",
		})
	}()

	<-backend.entered

	if err := manager.Disconnect(); err == nil {
		t.Fatal("expected disconnect during connect to be rejected")
	}

	close(backend.release)

	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

type mockProber struct {
	checkConfig ProbeConfig
	pingConfig  ProbeConfig
	checkResult ProbeResult
	pingResult  ProbeResult
	checkErr    error
	pingErr     error
	checkCalls  int
	pingCalls   int
}

func (p *mockProber) Check(cfg ProbeConfig) (ProbeResult, error) {
	p.checkCalls++
	p.checkConfig = cfg
	return p.checkResult, p.checkErr
}

func (p *mockProber) Ping(cfg ProbeConfig) (ProbeResult, error) {
	p.pingCalls++
	p.pingConfig = cfg
	return p.pingResult, p.pingErr
}

func TestManagerCheck(t *testing.T) {
	prober := &mockProber{
		checkResult: ProbeResult{
			Provider:  "dion",
			Transport: "vp8channel",
			LatencyMS: 125,
		},
	}

	manager, err := NewManagerWithProber(&mockBackend{}, prober)
	if err != nil {
		t.Fatal(err)
	}

	cfg := ProbeConfig{
		Provider:  "dion",
		Transport: "vp8channel",
		Room:      "room-1",
		KeyHex:    "abcd",
		Timeout:   5 * time.Second,
	}

	got, err := manager.Check(cfg)
	if err != nil {
		t.Fatal(err)
	}

	if got != prober.checkResult {
		t.Fatalf("unexpected result: got %+v, want %+v", got, prober.checkResult)
	}
	if prober.checkCalls != 1 || prober.checkConfig != cfg {
		t.Fatalf("Check did not receive expected config: %+v", prober.checkConfig)
	}
	if manager.Snapshot().State != StateIdle {
		t.Fatal("Check must not change session state")
	}
}

func TestManagerPing(t *testing.T) {
	prober := &mockProber{
		pingResult: ProbeResult{
			Provider:  "ktalk",
			Transport: "datachannel",
			LatencyMS: 42,
		},
	}

	manager, err := NewManagerWithProber(&mockBackend{}, prober)
	if err != nil {
		t.Fatal(err)
	}

	cfg := ProbeConfig{
		Provider:  "ktalk",
		Transport: "datachannel",
		Room:      "room-2",
		KeyHex:    "1234",
		PingURL:   "https://example.com",
	}

	got, err := manager.Ping(cfg)
	if err != nil {
		t.Fatal(err)
	}

	if got != prober.pingResult {
		t.Fatalf("unexpected result: got %+v, want %+v", got, prober.pingResult)
	}
	if prober.pingCalls != 1 || prober.pingConfig != cfg {
		t.Fatalf("Ping did not receive expected config: %+v", prober.pingConfig)
	}
	if manager.Snapshot().State != StateIdle {
		t.Fatal("Ping must not change session state")
	}
}

func TestManagerProbeErrors(t *testing.T) {
	expectedErr := errors.New("probe failed")
	prober := &mockProber{
		checkErr: expectedErr,
		pingErr:  expectedErr,
	}

	manager, err := NewManagerWithProber(&mockBackend{}, prober)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := manager.Check(ProbeConfig{}); !errors.Is(err, expectedErr) {
		t.Fatalf("Check: expected probe error, got %v", err)
	}

	if _, err := manager.Ping(ProbeConfig{}); !errors.Is(err, expectedErr) {
		t.Fatalf("Ping: expected probe error, got %v", err)
	}
}

func TestManagerWithoutProber(t *testing.T) {
	manager, err := NewManager(&mockBackend{})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := manager.Check(ProbeConfig{}); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("Check: expected ErrNotImplemented, got %v", err)
	}

	if _, err := manager.Ping(ProbeConfig{}); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("Ping: expected ErrNotImplemented, got %v", err)
	}
}

func TestNewManagerWithNilProber(t *testing.T) {
	_, err := NewManagerWithProber(&mockBackend{}, nil)
	if err == nil {
		t.Fatal("expected error for nil prober")
	}
}

type blockingProber struct {
	entered chan string
	release chan struct{}
}

func (p *blockingProber) Check(ProbeConfig) (ProbeResult, error) {
	p.entered <- "check"
	<-p.release
	return ProbeResult{LatencyMS: 10}, nil
}

func (p *blockingProber) Ping(ProbeConfig) (ProbeResult, error) {
	p.entered <- "ping"
	<-p.release
	return ProbeResult{LatencyMS: 20}, nil
}

func TestManagerConcurrentProbes(t *testing.T) {
	prober := &blockingProber{
		entered: make(chan string, 2),
		release: make(chan struct{}),
	}

	manager, err := NewManagerWithProber(&mockBackend{}, prober)
	if err != nil {
		t.Fatal(err)
	}

	results := make(chan error, 2)

	go func() {
		_, err := manager.Check(ProbeConfig{})
		results <- err
	}()

	go func() {
		_, err := manager.Ping(ProbeConfig{})
		results <- err
	}()

	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		select {
		case name := <-prober.entered:
			seen[name] = true
		case <-time.After(time.Second):
			close(prober.release)
			t.Fatal("diagnostic calls blocked each other")
		}
	}

	close(prober.release)

	for i := 0; i < 2; i++ {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}

	if !seen["check"] || !seen["ping"] {
		t.Fatalf("both probes must start concurrently, got %+v", seen)
	}

	if manager.Snapshot().State != StateIdle {
		t.Fatal("concurrent probes must not change session state")
	}
}

func TestManagerPushesSessionUpdates(t *testing.T) {
	backend := &mockBackend{}
	manager, err := NewManager(backend)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = manager.Disconnect() })

	states := make(chan State, 16)
	manager.SetListener(func(session Session) {
		select {
		case states <- session.State:
		default:
		}
	})

	if got := <-states; got != StateIdle {
		t.Fatalf("initial push = %s, want idle", got)
	}

	if err := manager.Connect(context.Background(), Config{Transport: "webrtc"}); err != nil {
		t.Fatal(err)
	}
	waitForPushedState(t, states, StateConnected)

	if !backend.isConnected() {
		t.Fatal("backend should be connected")
	}

	if err := manager.Disconnect(); err != nil {
		t.Fatal(err)
	}
	waitForPushedState(t, states, StateIdle)
}

func TestManagerListenerRemoval(t *testing.T) {
	backend := &mockBackend{}
	manager, err := NewManager(backend)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = manager.Disconnect() })

	calls := make(chan struct{}, 4)
	manager.SetListener(func(Session) {
		select {
		case calls <- struct{}{}:
		default:
		}
	})
	<-calls // initial snapshot
	manager.SetListener(nil)

	if err := manager.Connect(context.Background(), Config{Transport: "webrtc"}); err != nil {
		t.Fatal(err)
	}

	select {
	case <-calls:
		t.Fatal("listener was called after removal")
	case <-time.After(100 * time.Millisecond):
	}
}

func waitForPushedState(t *testing.T, states <-chan State, want State) {
	t.Helper()

	deadline := time.After(2 * time.Second)
	for {
		select {
		case got := <-states:
			if got == want {
				return
			}
		case <-deadline:
			t.Fatalf("timed out waiting for pushed state %s", want)
		}
	}
}
