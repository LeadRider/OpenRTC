package openrtc

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type reconnectBackend struct {
	mu sync.Mutex

	state        State
	connectCalls int
	closeCalls   int
	failNext     int
	failErr      error

	blockReconnect bool
	blockEntered   chan struct{}
	blockOnce      sync.Once
}

func newReconnectBackend() *reconnectBackend {
	return &reconnectBackend{
		state:   StateIdle,
		failErr: errors.New("reconnect failed"),
	}
}

func (b *reconnectBackend) Name() string {
	return "reconnect"
}

func (b *reconnectBackend) Connect(ctx context.Context, _ Config) error {
	b.mu.Lock()
	b.connectCalls++
	call := b.connectCalls
	fail := b.failNext > 0
	if fail {
		b.failNext--
	}
	block := b.blockReconnect && call > 1
	err := b.failErr
	b.mu.Unlock()

	if block {
		b.blockOnce.Do(func() {
			close(b.blockEntered)
		})
		<-ctx.Done()
		return ctx.Err()
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	if fail {
		return err
	}

	b.mu.Lock()
	b.state = StateConnected
	b.mu.Unlock()
	return nil
}

func (b *reconnectBackend) Close() error {
	b.mu.Lock()
	b.closeCalls++
	b.state = StateIdle
	b.mu.Unlock()
	return nil
}

func (b *reconnectBackend) State() State {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.state
}

func (b *reconnectBackend) simulateStop() {
	b.mu.Lock()
	b.state = StateIdle
	b.mu.Unlock()
}

func (b *reconnectBackend) setFailureCount(count int) {
	b.mu.Lock()
	b.failNext = count
	b.mu.Unlock()
}

func (b *reconnectBackend) stats() (connects, closes int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.connectCalls, b.closeCalls
}

func newTestReconnectManager(t *testing.T, backend Backend) *Manager {
	t.Helper()

	manager, err := NewManager(backend)
	if err != nil {
		t.Fatal(err)
	}

	manager.monitorPollInterval = 5 * time.Millisecond
	manager.monitorMinDelay = 5 * time.Millisecond
	manager.monitorMaxDelay = 20 * time.Millisecond
	return manager
}

func waitForCondition(t *testing.T, timeout time.Duration, condition func() bool) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("condition was not met before timeout")
}

func reconnectConfig(reconnect bool) Config {
	return Config{
		Provider:  "jitsi",
		Transport: "vp8channel",
		Reconnect: reconnect,
	}
}

func TestManagerReconnectsAfterBackendStops(t *testing.T) {
	backend := newReconnectBackend()
	manager := newTestReconnectManager(t, backend)

	if err := manager.Connect(context.Background(), reconnectConfig(true)); err != nil {
		t.Fatal(err)
	}
	initial := manager.Snapshot()

	backend.simulateStop()

	waitForCondition(t, 2*time.Second, func() bool {
		connects, _ := backend.stats()
		return connects >= 2 && manager.Snapshot().State == StateConnected
	})

	reconnected := manager.Snapshot()
	if reconnected.ID != initial.ID || !reconnected.StartedAt.Equal(initial.StartedAt) {
		t.Fatal("reconnect must preserve the session identity")
	}
	if reconnected.Error != "" {
		t.Fatalf("unexpected reconnect error: %s", reconnected.Error)
	}

	if err := manager.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if got := manager.Snapshot().State; got != StateIdle {
		t.Fatalf("state after disconnect = %s, want idle", got)
	}
}

func TestManagerReconnectRetriesFailedAttempts(t *testing.T) {
	backend := newReconnectBackend()
	manager := newTestReconnectManager(t, backend)

	if err := manager.Connect(context.Background(), reconnectConfig(true)); err != nil {
		t.Fatal(err)
	}

	backend.setFailureCount(1)
	backend.simulateStop()

	waitForCondition(t, 2*time.Second, func() bool {
		connects, _ := backend.stats()
		session := manager.Snapshot()
		return connects >= 3 && session.State == StateConnected && session.Error == ""
	})

	connects, _ := backend.stats()
	if connects != 3 {
		t.Fatalf("Connect called %d times, want 3", connects)
	}

	if err := manager.Disconnect(); err != nil {
		t.Fatal(err)
	}
}

func TestManagerConnectAfterStoppedBackendWithoutReconnect(t *testing.T) {
	backend := newReconnectBackend()
	manager := newTestReconnectManager(t, backend)

	if err := manager.Connect(context.Background(), reconnectConfig(false)); err != nil {
		t.Fatal(err)
	}

	backend.simulateStop()
	waitForCondition(t, 2*time.Second, func() bool {
		return manager.Snapshot().State == StateFailed
	})

	if err := manager.Connect(context.Background(), reconnectConfig(false)); err != nil {
		t.Fatalf("Connect after stopped backend: %v", err)
	}
	if got := manager.Snapshot().State; got != StateConnected {
		t.Fatalf("state after reconnect = %s, want connected", got)
	}

	connects, _ := backend.stats()
	if connects != 2 {
		t.Fatalf("Connect called %d times, want 2", connects)
	}

	if err := manager.Disconnect(); err != nil {
		t.Fatal(err)
	}
}

func TestManagerDoesNotReconnectWhenDisabled(t *testing.T) {
	backend := newReconnectBackend()
	manager := newTestReconnectManager(t, backend)

	if err := manager.Connect(context.Background(), reconnectConfig(false)); err != nil {
		t.Fatal(err)
	}

	backend.simulateStop()

	waitForCondition(t, 2*time.Second, func() bool {
		session := manager.Snapshot()
		return session.State == StateFailed && session.Error != ""
	})

	connects, _ := backend.stats()
	if connects != 1 {
		t.Fatalf("Connect called %d times with reconnect disabled, want 1", connects)
	}

	if err := manager.Disconnect(); err != nil {
		t.Fatal(err)
	}
}

func TestManagerDisconnectStopsReconnectLoop(t *testing.T) {
	backend := newReconnectBackend()
	manager := newTestReconnectManager(t, backend)

	if err := manager.Connect(context.Background(), reconnectConfig(true)); err != nil {
		t.Fatal(err)
	}
	if err := manager.Disconnect(); err != nil {
		t.Fatal(err)
	}

	connectsBefore, _ := backend.stats()
	backend.simulateStop()
	time.Sleep(50 * time.Millisecond)

	connectsAfter, _ := backend.stats()
	if connectsAfter != connectsBefore {
		t.Fatalf("Connect called %d times after disconnect, want %d", connectsAfter, connectsBefore)
	}
}

func TestManagerConnectAgainAfterDisconnectWithReconnect(t *testing.T) {
	backend := newReconnectBackend()
	manager := newTestReconnectManager(t, backend)

	if err := manager.Connect(context.Background(), reconnectConfig(true)); err != nil {
		t.Fatal(err)
	}
	first := manager.Snapshot()

	if err := manager.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if err := manager.Connect(context.Background(), reconnectConfig(true)); err != nil {
		t.Fatalf("second Connect: %v", err)
	}

	second := manager.Snapshot()
	if second.State != StateConnected {
		t.Fatalf("state after second Connect = %s, want connected", second.State)
	}
	if second.ID == first.ID {
		t.Fatal("second Connect must create a new session")
	}

	connects, _ := backend.stats()
	if connects != 2 {
		t.Fatalf("Connect called %d times, want 2", connects)
	}

	if err := manager.Disconnect(); err != nil {
		t.Fatal(err)
	}
}

func TestManagerDisconnectCancelsReconnectAttempt(t *testing.T) {
	backend := newReconnectBackend()
	backend.blockReconnect = true
	backend.blockEntered = make(chan struct{})
	manager := newTestReconnectManager(t, backend)

	if err := manager.Connect(context.Background(), reconnectConfig(true)); err != nil {
		t.Fatal(err)
	}

	backend.simulateStop()

	select {
	case <-backend.blockEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("reconnect attempt did not start")
	}

	if got := manager.Snapshot().State; got != StateReconnecting {
		t.Fatalf("state during reconnect = %s, want reconnecting", got)
	}

	done := make(chan error, 1)
	go func() {
		done <- manager.Disconnect()
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Disconnect failed: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Disconnect did not stop the reconnect attempt")
	}

	if got := manager.Snapshot().State; got != StateIdle {
		t.Fatalf("state after disconnect = %s, want idle", got)
	}
}

func TestNextReconnectDelay(t *testing.T) {
	if got := nextReconnectDelay(5*time.Millisecond, 50*time.Millisecond); got != 10*time.Millisecond {
		t.Fatalf("delay = %s, want 10ms", got)
	}
	if got := nextReconnectDelay(40*time.Millisecond, 50*time.Millisecond); got != 50*time.Millisecond {
		t.Fatalf("delay = %s, want 50ms", got)
	}
	if got := nextReconnectDelay(50*time.Millisecond, 50*time.Millisecond); got != 50*time.Millisecond {
		t.Fatalf("delay = %s, want 50ms", got)
	}
}
