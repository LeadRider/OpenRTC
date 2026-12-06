package openrtc

import (
	"errors"
	"strings"
	"testing"
)

func TestCheckCompatibilityHardRestrictions(t *testing.T) {
	tests := []struct {
		name      string
		provider  string
		transport string
	}{
		{"DION rejects datachannel", "dion", "datachannel"},
		{"DION rejects seichannel", "dion", "seichannel"},
		{"DION rejects videochannel", "dion", "videochannel"},
		{"KTalk rejects vp8channel", "ktalk", "vp8channel"},
		{"KTalk rejects seichannel", "ktalk", "seichannel"},
		{"KTalk rejects videochannel", "ktalk", "videochannel"},
		{"SaluteJazz rejects video", "salutejazz", "vp8channel"},
		{"MAX rejects video", "max", "videochannel"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := CheckCompatibility(Config{
				Provider:  tt.provider,
				Transport: tt.transport,
			})

			if !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("expected ErrInvalidConfig, got %v", err)
			}
		})
	}
}

func TestCheckCompatibilityAllowed(t *testing.T) {
	tests := []struct {
		provider  string
		transport string
	}{
		{"dion", "vp8channel"},
		{"ktalk", "datachannel"},
		{"salutejazz", "datachannel"},
		{"max", "datachannel"},
		{"jitsi", "datachannel"},
		{"jitsi", "vp8channel"},
		{"vkcalls", "seichannel"},
		{"unknown-provider", "unknown-transport"},
	}

	for _, tt := range tests {
		t.Run(tt.provider+"/"+tt.transport, func(t *testing.T) {
			_, err := CheckCompatibility(Config{
				Provider:  tt.provider,
				Transport: tt.transport,
			})

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestCheckCompatibilityWarnings(t *testing.T) {
	tests := []struct {
		provider  string
		transport string
		want      string
	}{
		{
			"wbstream",
			"datachannel",
			"canPublishData=true",
		},
		{
			"mtslink",
			"seichannel",
			"vp8channel",
		},
		{
			"none",
			"vp8channel",
			"direct engine",
		},
	}

	for _, tt := range tests {
		t.Run(tt.provider+"/"+tt.transport, func(t *testing.T) {
			warnings, err := CheckCompatibility(Config{
				Provider:  tt.provider,
				Transport: tt.transport,
			})

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			found := false
			for _, warning := range warnings {
				if strings.Contains(warning, tt.want) {
					found = true
					break
				}
			}

			if !found {
				t.Fatalf("expected warning containing %q, got %v", tt.want, warnings)
			}
		})
	}
}

func TestCheckCompatibilityEngineSettingsWarning(t *testing.T) {
	warnings, err := CheckCompatibility(Config{
		Provider:    "jitsi",
		Transport:   "vp8channel",
		EngineName:  "livekit",
		EngineURL:   "wss://engine.example.test",
		EngineToken: "token",
	})
	if err != nil {
		t.Fatal(err)
	}

	found := false
	for _, warning := range warnings {
		if strings.Contains(warning, "ignored for provider") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected ignored engine warning, got %v", warnings)
	}

	warnings, err = CheckCompatibility(Config{
		Provider:   "none",
		Transport:  "vp8channel",
		EngineName: "livekit",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, warning := range warnings {
		if strings.Contains(warning, "ignored for provider") {
			t.Fatalf("unexpected engine warning for provider none: %v", warnings)
		}
	}
}

func TestCheckCompatibilityRequiresProviderAndTransport(t *testing.T) {
	_, err := CheckCompatibility(Config{
		Provider: "jitsi",
	})

	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig, got %v", err)
	}
}

func TestOlcRTCBackendRejectsIncompatibleConfigBeforeStart(t *testing.T) {
	runtime := &fakeOlcRuntime{}
	backend := newOlcRTCBackend(runtime)

	err := backend.Connect(nil, Config{
		Provider:  "dion",
		Transport: "datachannel",
		KeyHex:    "0000000000000000000000000000000000000000000000000000000000000000",
	})

	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig, got %v", err)
	}

	if runtime.started {
		t.Fatal("Runtime.Start must not be called for incompatible config")
	}
}
