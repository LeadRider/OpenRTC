package mobileapi

import (
	"errors"
	"testing"
	"time"

	"github.com/LeadRider/OpenRTC/core/go/openrtc"
)

func TestConfigConvertsToOpenRTC(t *testing.T) {
	config := &Config{
		Provider:      "jitsi",
		Transport:     "vp8channel",
		Endpoint:      "https://example.test/room-1",
		KeyHex:        "key",
		DeviceID:      "device",
		ChannelID:     "channel",
		ProviderToken: "token",
		DNS:           "1.1.1.1:53",
		SOCKSHost:     "127.0.0.1",
		SOCKSPort:     1081,
		SOCKSUser:     "user",
		SOCKSPassword: "pass",
		EngineName:    "livekit",
		EngineURL:     "wss://engine.example.test",
		EngineToken:   "engine-token",
		FailoverRooms: " room-2 \n\n room-3 \n",
		Reconnect:     true,
		TimeoutMS:     1500,
	}

	got, err := config.openRTC()
	if err != nil {
		t.Fatal(err)
	}

	if got.Provider != config.Provider ||
		got.Transport != config.Transport ||
		got.Endpoint != config.Endpoint ||
		got.KeyHex != config.KeyHex ||
		got.DeviceID != config.DeviceID ||
		got.ChannelID != config.ChannelID ||
		got.ProviderToken != config.ProviderToken {
		t.Fatal("basic configuration was not converted")
	}
	if got.DNS != config.DNS ||
		got.SOCKSHost != config.SOCKSHost ||
		got.SOCKSPort != config.SOCKSPort ||
		got.SOCKSUser != config.SOCKSUser ||
		got.SOCKSPassword != config.SOCKSPassword {
		t.Fatal("network configuration was not converted")
	}
	if got.EngineName != config.EngineName ||
		got.EngineURL != config.EngineURL ||
		got.EngineToken != config.EngineToken {
		t.Fatal("engine configuration was not converted")
	}
	if len(got.FailoverRooms) != 2 ||
		got.FailoverRooms[0] != "room-2" ||
		got.FailoverRooms[1] != "room-3" {
		t.Fatalf("failover rooms = %v", got.FailoverRooms)
	}
	if !got.Reconnect {
		t.Fatal("Reconnect was not converted")
	}
	if got.Timeout != 1500*time.Millisecond {
		t.Fatalf("timeout = %s, want 1.5s", got.Timeout)
	}
}

func TestConfigRejectsInvalidTimeout(t *testing.T) {
	tests := []struct {
		name      string
		timeoutMS int64
	}{
		{name: "negative", timeoutMS: -1},
		{name: "overflow", timeoutMS: int64(^uint64(0) >> 1)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := (&Config{TimeoutMS: tt.timeoutMS}).openRTC()
			if !errors.Is(err, openrtc.ErrInvalidConfig) {
				t.Fatalf("error = %v, want ErrInvalidConfig", err)
			}
		})
	}
}

func TestNilConfigRejected(t *testing.T) {
	var config *Config
	if _, err := config.openRTC(); !errors.Is(err, openrtc.ErrInvalidConfig) {
		t.Fatalf("Config error = %v, want ErrInvalidConfig", err)
	}

	var probe *ProbeConfig
	if _, err := probe.openRTC(); !errors.Is(err, openrtc.ErrInvalidConfig) {
		t.Fatalf("ProbeConfig error = %v, want ErrInvalidConfig", err)
	}
}

func TestProbeConfigConvertsToOpenRTC(t *testing.T) {
	config := &ProbeConfig{
		Provider:      "ktalk",
		Transport:     "datachannel",
		Room:          "room-1",
		DeviceID:      "device",
		KeyHex:        "key",
		ProviderToken: "token",
		ChannelID:     "channel",
		DNS:           "8.8.8.8:53",
		SOCKSPort:     1080,
		TimeoutMS:     2500,
		VP8FPS:        30,
		VP8BatchSize:  64,
		PingURL:       "https://example.test/ping",
	}

	got, err := config.openRTC()
	if err != nil {
		t.Fatal(err)
	}

	if got.Provider != config.Provider ||
		got.Transport != config.Transport ||
		got.Room != config.Room ||
		got.DeviceID != config.DeviceID ||
		got.KeyHex != config.KeyHex ||
		got.ProviderToken != config.ProviderToken ||
		got.ChannelID != config.ChannelID ||
		got.DNS != config.DNS ||
		got.SOCKSPort != config.SOCKSPort ||
		got.VP8FPS != config.VP8FPS ||
		got.VP8BatchSize != config.VP8BatchSize ||
		got.PingURL != config.PingURL {
		t.Fatal("probe configuration was not converted")
	}
	if got.Timeout != 2500*time.Millisecond {
		t.Fatalf("timeout = %s, want 2.5s", got.Timeout)
	}
}
