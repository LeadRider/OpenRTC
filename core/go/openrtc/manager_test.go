package openrtc

import (
	"context"
	"errors"
	"testing"
)

type mockBackend struct {
	connectErr error
	connected  bool
	closed     bool
}

func (b *mockBackend) Name() string {
	return "mock"
}

func (b *mockBackend) Connect(ctx context.Context, config Config) error {
	if b.connectErr != nil {
		return b.connectErr
	}

	b.connected = true
	return nil
}

func (b *mockBackend) Close() error {
	b.closed = true
	b.connected = false
	return nil
}

func (b *mockBackend) State() State {
	if b.connected {
		return StateConnected
	}
	return StateIdle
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

	config := Config{Transport: "webrtc"}

	if err := manager.Connect(context.Background(), config); err != nil {
		t.Fatal(err)
	}

	session := manager.Snapshot()

	if session.State != StateConnected {
		t.Fatalf("expected connected, got %s", session.State)
	}

	if !backend.connected {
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

	if !backend.closed {
		t.Fatal("backend should be closed")
	}
}

func TestDuplicateConnect(t *testing.T) {
	backend := &mockBackend{}
	manager, err := NewManager(backend)
	if err != nil {
		t.Fatal(err)
	}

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
