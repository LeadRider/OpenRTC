package openrtc

import (
	"context"
	"strings"
	"testing"
)

func TestManagerSnapshotContainsCompatibilityWarnings(t *testing.T) {
	tests := []struct {
		name      string
		provider  string
		transport string
		want      string
	}{
		{
			name:      "WB Stream DataChannel",
			provider:  "wbstream",
			transport: "datachannel",
			want:      "canPublishData=true",
		},
		{
			name:      "MTS Link SEI",
			provider:  "mtslink",
			transport: "seichannel",
			want:      "vp8channel",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			backend := &mockBackend{}
			manager, err := NewManager(backend)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = manager.Disconnect() })

			err = manager.Connect(context.Background(), Config{
				Provider:  tt.provider,
				Transport: tt.transport,
			})
			if err != nil {
				t.Fatalf("Connect() error: %v", err)
			}

			session := manager.Snapshot()

			if session.State != StateConnected {
				t.Fatalf("expected connected, got %s", session.State)
			}

			found := false
			for _, warning := range session.Warnings {
				if strings.Contains(warning, tt.want) {
					found = true
					break
				}
			}

			if !found {
				t.Fatalf("warning containing %q not found: %v", tt.want, session.Warnings)
			}
		})
	}
}

func TestManagerRejectsIncompatibleConfigBeforeBackendConnect(t *testing.T) {
	backend := &mockBackend{}
	manager, err := NewManager(backend)
	if err != nil {
		t.Fatal(err)
	}

	err = manager.Connect(context.Background(), Config{
		Provider:  "dion",
		Transport: "datachannel",
	})

	if err == nil {
		t.Fatal("expected incompatible configuration error")
	}

	if backend.isConnected() {
		t.Fatal("backend must not connect")
	}

	session := manager.Snapshot()
	if session.State != StateFailed {
		t.Fatalf("expected failed state, got %s", session.State)
	}
}
