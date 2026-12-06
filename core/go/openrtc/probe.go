package openrtc

import (
	"fmt"
	"sync"
	"time"

	"github.com/openlibrecommunity/olcrtc/mobile"
)

// ProbeConfig contains settings for an isolated diagnostic run.
type ProbeConfig struct {
	Provider      string
	Transport     string
	Room          string
	DeviceID      string
	KeyHex        string
	ProviderToken string
	ChannelID     string

	DNS       string
	SOCKSPort int

	Timeout      time.Duration
	VP8FPS       int
	VP8BatchSize int

	PingURL string
}

// ProbeResult contains the measured latency.
type ProbeResult struct {
	Provider  string
	Transport string
	LatencyMS int64
}

// Prober runs isolated RTC diagnostics.
type Prober interface {
	Check(ProbeConfig) (ProbeResult, error)
	Ping(ProbeConfig) (ProbeResult, error)
}

// olcRTCProbeRuntime is the subset of Runtime used for diagnostics.
type olcRTCProbeRuntime interface {
	SetDNS(string) error
	SetProviderToken(string)
	SetDeviceID(string)
	SetChannel(string)
	SetProtector(mobile.SocketProtector)
	SetVP8Options(int, int) error

	Check(string, string, string, string, string, int, int, int, int) (int64, error)
	Ping(string, string, string, string, string, int, int, string, int, int) (int64, error)
}

// OlcRTCProber runs isolated RTC diagnostics.
type OlcRTCProber struct {
	mu         sync.RWMutex
	newRuntime func() olcRTCProbeRuntime
	protector  SocketProtector
}

// NewOlcRTCProber creates a diagnostic runner.
func NewOlcRTCProber() *OlcRTCProber {
	return &OlcRTCProber{
		newRuntime: func() olcRTCProbeRuntime {
			return mobile.New()
		},
	}
}

func newOlcRTCProber(factory func() olcRTCProbeRuntime) *OlcRTCProber {
	return &OlcRTCProber{newRuntime: factory}
}

// SetProtector installs Android VpnService socket protection for future
// diagnostic runtimes. A nil protector does not clear an existing process-wide
// callback installed by another OpenRTC component.
func (p *OlcRTCProber) SetProtector(protector SocketProtector) {
	p.mu.Lock()
	p.protector = protector
	p.mu.Unlock()
}

func (p *OlcRTCProber) configure(cfg ProbeConfig) (olcRTCProbeRuntime, error) {
	if p == nil || p.newRuntime == nil {
		return nil, fmt.Errorf("olcrtc probe: runtime factory is nil")
	}

	if cfg.Provider == "" || cfg.Transport == "" || cfg.KeyHex == "" {
		return nil, fmt.Errorf("%w: provider, transport and key are required", ErrInvalidConfig)
	}

	if cfg.SOCKSPort < 0 || cfg.SOCKSPort > 65535 {
		return nil, fmt.Errorf("%w: SOCKS port must be between 0 and 65535", ErrInvalidConfig)
	}

	runtime := p.newRuntime()
	if runtime == nil {
		return nil, fmt.Errorf("olcrtc probe: runtime is nil")
	}

	p.mu.RLock()
	protector := p.protector
	p.mu.RUnlock()
	if protector != nil {
		runtime.SetProtector(protector)
	}

	if cfg.DNS != "" {
		if err := runtime.SetDNS(cfg.DNS); err != nil {
			return nil, fmt.Errorf("olcrtc probe: set DNS: %w", err)
		}
	}

	if cfg.ProviderToken != "" {
		runtime.SetProviderToken(cfg.ProviderToken)
	}

	if cfg.DeviceID != "" {
		runtime.SetDeviceID(cfg.DeviceID)
	}

	if cfg.ChannelID != "" {
		runtime.SetChannel(cfg.ChannelID)
	}

	if cfg.VP8FPS != 0 || cfg.VP8BatchSize != 0 {
		if err := runtime.SetVP8Options(cfg.VP8FPS, cfg.VP8BatchSize); err != nil {
			return nil, fmt.Errorf("olcrtc probe: set VP8 options: %w", err)
		}
	}

	return runtime, nil
}

func probeTimeoutMillis(timeout time.Duration) (int, error) {
	return probeTimeoutMillisWithMax(timeout, int64(int(^uint(0)>>1)))
}

func probeTimeoutMillisWithMax(timeout time.Duration, maxInt int64) (int, error) {
	if timeout <= 0 {
		return 0, nil
	}

	ms := int64(timeout / time.Millisecond)
	if ms < 1 {
		ms = 1
	}

	if ms > maxInt {
		return 0, fmt.Errorf("%w: probe timeout exceeds platform int limit", ErrInvalidConfig)
	}

	return int(ms), nil
}

// Check measures RTC startup latency.
func (p *OlcRTCProber) Check(cfg ProbeConfig) (ProbeResult, error) {
	timeoutMillis, err := probeTimeoutMillis(cfg.Timeout)
	if err != nil {
		return ProbeResult{}, err
	}

	runtime, err := p.configure(cfg)
	if err != nil {
		return ProbeResult{}, err
	}

	latency, err := runtime.Check(
		cfg.Provider,
		cfg.Transport,
		cfg.Room,
		cfg.DeviceID,
		cfg.KeyHex,
		cfg.SOCKSPort,
		timeoutMillis,
		cfg.VP8FPS,
		cfg.VP8BatchSize,
	)
	if err != nil {
		return ProbeResult{}, fmt.Errorf("olcrtc probe check: %w", err)
	}

	return ProbeResult{
		Provider:  cfg.Provider,
		Transport: cfg.Transport,
		LatencyMS: latency,
	}, nil
}

// Ping measures HTTP latency through the temporary SOCKS5 tunnel.
func (p *OlcRTCProber) Ping(cfg ProbeConfig) (ProbeResult, error) {
	if cfg.PingURL == "" {
		return ProbeResult{}, fmt.Errorf("%w: ping URL is required", ErrInvalidConfig)
	}

	timeoutMillis, err := probeTimeoutMillis(cfg.Timeout)
	if err != nil {
		return ProbeResult{}, err
	}

	runtime, err := p.configure(cfg)
	if err != nil {
		return ProbeResult{}, err
	}

	latency, err := runtime.Ping(
		cfg.Provider,
		cfg.Transport,
		cfg.Room,
		cfg.DeviceID,
		cfg.KeyHex,
		cfg.SOCKSPort,
		timeoutMillis,
		cfg.PingURL,
		cfg.VP8FPS,
		cfg.VP8BatchSize,
	)
	if err != nil {
		return ProbeResult{}, fmt.Errorf("olcrtc probe ping: %w", err)
	}

	return ProbeResult{
		Provider:  cfg.Provider,
		Transport: cfg.Transport,
		LatencyMS: latency,
	}, nil
}
