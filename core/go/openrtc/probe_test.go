package openrtc

import (
	"errors"
	"testing"
	"time"

	"github.com/openlibrecommunity/olcrtc/mobile"
)

type fakeProbeRuntime struct {
	dns       string
	token     string
	deviceID  string
	channel   string
	fps       int
	batch     int
	checkMS   int64
	pingMS    int64
	checkErr  error
	pingErr   error
	setterErr error

	protector    mobile.SocketProtector
	protectCalls int

	checkArgs []any
	pingArgs  []any
}

func (f *fakeProbeRuntime) SetDNS(v string) error {
	if f.setterErr != nil {
		return f.setterErr
	}
	f.dns = v
	return nil
}

func (f *fakeProbeRuntime) SetProviderToken(v string) { f.token = v }
func (f *fakeProbeRuntime) SetDeviceID(v string)      { f.deviceID = v }
func (f *fakeProbeRuntime) SetChannel(v string)       { f.channel = v }

func (f *fakeProbeRuntime) SetProtector(p mobile.SocketProtector) {
	f.protector = p
	f.protectCalls++
}

func (f *fakeProbeRuntime) SetVP8Options(fps, batch int) error {
	if f.setterErr != nil {
		return f.setterErr
	}
	f.fps = fps
	f.batch = batch
	return nil
}

func (f *fakeProbeRuntime) Check(
	provider, transport, room, device, key string,
	port, timeout, fps, batch int,
) (int64, error) {
	f.checkArgs = []any{
		provider, transport, room, device, key,
		port, timeout, fps, batch,
	}
	return f.checkMS, f.checkErr
}

func (f *fakeProbeRuntime) Ping(
	provider, transport, room, device, key string,
	port, timeout int,
	url string,
	fps, batch int,
) (int64, error) {
	f.pingArgs = []any{
		provider, transport, room, device, key,
		port, timeout, url, fps, batch,
	}
	return f.pingMS, f.pingErr
}

func validProbeConfig() ProbeConfig {
	return ProbeConfig{
		Provider:     "jitsi",
		Transport:    "vp8channel",
		Room:         "https://example.test/room",
		DeviceID:     "test-device",
		KeyHex:       "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		SOCKSPort:    0,
		Timeout:      5_000_000_000,
		VP8FPS:       30,
		VP8BatchSize: 64,
	}
}

func TestOlcRTCProberCheck(t *testing.T) {
	fake := &fakeProbeRuntime{checkMS: 123}
	created := 0

	prober := newOlcRTCProber(func() olcRTCProbeRuntime {
		created++
		return fake
	})

	cfg := validProbeConfig()
	cfg.DNS = "1.1.1.1:53"
	cfg.ProviderToken = "test-token"
	cfg.ChannelID = "test-channel"

	result, err := prober.Check(cfg)
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}

	if result.LatencyMS != 123 {
		t.Fatalf("latency = %d, want 123", result.LatencyMS)
	}
	if result.Provider != cfg.Provider || result.Transport != cfg.Transport {
		t.Fatalf("unexpected result: %+v", result)
	}
	if created != 1 {
		t.Fatalf("runtime factory called %d times, want 1", created)
	}

	if fake.dns != cfg.DNS || fake.token != cfg.ProviderToken ||
		fake.deviceID != cfg.DeviceID || fake.channel != cfg.ChannelID {
		t.Fatal("runtime settings were not applied")
	}
	if fake.fps != cfg.VP8FPS || fake.batch != cfg.VP8BatchSize {
		t.Fatal("VP8 settings were not applied")
	}

	if len(fake.checkArgs) != 9 {
		t.Fatalf("Check arguments = %v", fake.checkArgs)
	}
}

func TestOlcRTCProberPing(t *testing.T) {
	fake := &fakeProbeRuntime{pingMS: 456}
	prober := newOlcRTCProber(func() olcRTCProbeRuntime {
		return fake
	})

	cfg := validProbeConfig()
	cfg.PingURL = "https://example.com/"

	result, err := prober.Ping(cfg)
	if err != nil {
		t.Fatalf("Ping() error = %v", err)
	}

	if result.LatencyMS != 456 {
		t.Fatalf("latency = %d, want 456", result.LatencyMS)
	}
	if len(fake.pingArgs) != 10 {
		t.Fatalf("Ping arguments = %v", fake.pingArgs)
	}
}

func TestOlcRTCProberRejectsInvalidConfig(t *testing.T) {
	prober := NewOlcRTCProber()

	tests := []struct {
		name string
		edit func(*ProbeConfig)
	}{
		{"missing provider", func(c *ProbeConfig) { c.Provider = "" }},
		{"missing transport", func(c *ProbeConfig) { c.Transport = "" }},
		{"missing key", func(c *ProbeConfig) { c.KeyHex = "" }},
		{"invalid port", func(c *ProbeConfig) { c.SOCKSPort = 70000 }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validProbeConfig()
			tt.edit(&cfg)

			if _, err := prober.Check(cfg); !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("Check() error = %v, want ErrInvalidConfig", err)
			}
		})
	}
}

func TestOlcRTCProberPingRequiresURL(t *testing.T) {
	prober := NewOlcRTCProber()

	_, err := prober.Ping(validProbeConfig())
	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("Ping() error = %v, want ErrInvalidConfig", err)
	}
}

func TestOlcRTCProberPropagatesErrors(t *testing.T) {
	expected := errors.New("probe failed")
	fake := &fakeProbeRuntime{checkErr: expected}

	prober := newOlcRTCProber(func() olcRTCProbeRuntime {
		return fake
	})

	_, err := prober.Check(validProbeConfig())
	if !errors.Is(err, expected) {
		t.Fatalf("Check() error = %v, want wrapped probe error", err)
	}
}

func TestOlcRTCProberSetterError(t *testing.T) {
	expected := errors.New("DNS setter failed")
	fake := &fakeProbeRuntime{setterErr: expected}

	prober := newOlcRTCProber(func() olcRTCProbeRuntime {
		return fake
	})

	cfg := validProbeConfig()
	cfg.DNS = "1.1.1.1:53"

	_, err := prober.Check(cfg)
	if !errors.Is(err, expected) {
		t.Fatalf("Check() error = %v, want setter error", err)
	}
}

func TestOlcRTCProberCreatesSeparateRuntime(t *testing.T) {
	created := 0

	prober := newOlcRTCProber(func() olcRTCProbeRuntime {
		created++
		return &fakeProbeRuntime{checkMS: int64(created)}
	})

	cfg := validProbeConfig()

	first, err := prober.Check(cfg)
	if err != nil {
		t.Fatal(err)
	}

	second, err := prober.Check(cfg)
	if err != nil {
		t.Fatal(err)
	}

	if created != 2 {
		t.Fatalf("created %d runtimes, want 2", created)
	}
	if first.LatencyMS == second.LatencyMS {
		t.Fatal("expected independent runtime results")
	}
}

func TestProbeTimeoutMillis(t *testing.T) {
	tests := []struct {
		name    string
		timeout time.Duration
		maxInt  int64
		want    int
		wantErr bool
	}{
		{"negative", -time.Second, 1000, 0, false},
		{"zero", 0, 1000, 0, false},
		{"sub millisecond", time.Microsecond, 1000, 1, false},
		{"one millisecond", time.Millisecond, 1000, 1, false},
		{"normal", 5 * time.Second, 10000, 5000, false},
		{"maximum", time.Second, 1000, 1000, false},
		{"overflow", 1001 * time.Millisecond, 1000, 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := probeTimeoutMillisWithMax(tt.timeout, tt.maxInt)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("got %d, want %d", got, tt.want)
			}
			if tt.wantErr && !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("error = %v, want ErrInvalidConfig", err)
			}
		})
	}
}
