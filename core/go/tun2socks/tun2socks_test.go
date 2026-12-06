package tun2socks

import (
	"errors"
	"testing"
	"time"
)

func TestNormalizeSOCKSAddr(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "host and port", input: "127.0.0.1:1080", want: "127.0.0.1:1080"},
		{name: "bare port", input: "1080", want: "127.0.0.1:1080"},
		{name: "trimmed", input: " 127.0.0.1:9050 ", want: "127.0.0.1:9050"},
		{name: "ipv6", input: "[::1]:1080", want: "[::1]:1080"},
		{name: "missing port", input: "127.0.0.1", wantErr: true},
		{name: "empty", input: "   ", wantErr: true},
		{name: "port zero", input: "127.0.0.1:0", wantErr: true},
		{name: "port too large", input: "127.0.0.1:70000", wantErr: true},
		{name: "empty host", input: ":1080", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeSOCKSAddr(tt.input)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidConfig) {
					t.Fatalf("error = %v, want ErrInvalidConfig", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestStartRejectsInvalidConfig(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
	}{
		{name: "negative fd", cfg: Config{FD: -1, SOCKSAddr: "127.0.0.1:1080"}},
		{name: "mtu too small", cfg: Config{FD: 1, MTU: MinMTU - 1, SOCKSAddr: "127.0.0.1:1080"}},
		{name: "mtu too large", cfg: Config{FD: 1, MTU: MaxMTU + 1, SOCKSAddr: "127.0.0.1:1080"}},
		{name: "empty socks", cfg: Config{FD: 1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine, err := Start(tt.cfg)
			if !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("error = %v, want ErrInvalidConfig", err)
			}
			if engine != nil {
				t.Fatal("Start returned an engine for an invalid config")
			}
		})
	}
}

func TestNilEngineStop(t *testing.T) {
	var engine *Engine
	if err := engine.Stop(); err != nil {
		t.Fatalf("nil engine Stop: %v", err)
	}
}

func TestStatsDoesNotPanic(t *testing.T) {
	upload, download := Stats()
	if upload < 0 || download < 0 {
		t.Fatalf("negative stats: upload=%d download=%d", upload, download)
	}
}

func TestDefaultUDPTimeout(t *testing.T) {
	if DefaultUDPTimeout != time.Minute {
		t.Fatalf("DefaultUDPTimeout = %s, want 1m", DefaultUDPTimeout)
	}
}
