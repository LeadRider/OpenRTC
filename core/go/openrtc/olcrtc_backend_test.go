package openrtc

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/openlibrecommunity/olcrtc/mobile"
)

type fakeOlcRuntime struct {
	provider     string
	transport    string
	room         string
	key          string
	dns          string
	host         string
	port         int
	socksUser    string
	socksPass    string
	socksCalls   int
	udp          bool
	engineName   string
	engineURL    string
	engineToken  string
	engineCalls  int
	protector    mobile.SocketProtector
	protectCalls int
	token        string
	device       string
	channel      string
	failovers    []string

	started bool

	startCalls int

	stopCalls int

	waitStop     chan struct{}
	stopped      bool
	state        string
	waitErr      error
	waitStarted  chan struct{}
	waitRelease  chan struct{}
	startErr     error
	stopErr      error
	providerErr  error
	transportErr error
	roomErr      error
	keyErr       error
	dnsErr       error
	hostErr      error
	portErr      error
	socksErr     error
	failoverErr  error
}

func (f *fakeOlcRuntime) SetProvider(v string) error {
	f.provider = v
	return f.providerErr
}
func (f *fakeOlcRuntime) SetTransport(v string) error {
	f.transport = v
	return f.transportErr
}
func (f *fakeOlcRuntime) SetRoom(v string) error {
	f.room = v
	return f.roomErr
}
func (f *fakeOlcRuntime) SetKey(v string) error {
	f.key = v
	return f.keyErr
}
func (f *fakeOlcRuntime) SetDNS(v string) error {
	f.dns = v
	return f.dnsErr
}
func (f *fakeOlcRuntime) SetSocksListenHost(v string) error {
	f.host = v
	return f.hostErr
}
func (f *fakeOlcRuntime) SetSocksPort(v int) error {
	f.port = v
	return f.portErr
}
func (f *fakeOlcRuntime) SetSocksCredentials(user, password string) error {
	f.socksUser = user
	f.socksPass = password
	f.socksCalls++
	return f.socksErr
}
func (f *fakeOlcRuntime) SetUDP(enabled bool) {
	f.udp = enabled
}
func (f *fakeOlcRuntime) SetEngine(name, serviceURL, token string) {
	f.engineName = name
	f.engineURL = serviceURL
	f.engineToken = token
	f.engineCalls++
}
func (f *fakeOlcRuntime) SetProtector(p mobile.SocketProtector) {
	f.protector = p
	f.protectCalls++
}
func (f *fakeOlcRuntime) SetProviderToken(v string) {
	f.token = v
}
func (f *fakeOlcRuntime) SetDeviceID(v string) {
	f.device = v
}
func (f *fakeOlcRuntime) SetChannel(v string) {
	f.channel = v
}
func (f *fakeOlcRuntime) AddFailoverRoom(v string) error {
	f.failovers = append(f.failovers, v)
	return f.failoverErr
}
func (f *fakeOlcRuntime) Start() error {
	f.started = true
	f.startCalls++
	if f.startErr == nil {
		f.state = "running"
	}
	return f.startErr
}
func (f *fakeOlcRuntime) WaitReady(_ int) error {
	if f.waitStarted != nil {
		close(f.waitStarted)
	}
	if f.waitRelease != nil && f.waitStop != nil {
		select {
		case <-f.waitRelease:
		case <-f.waitStop:
			return errors.New("runtime stopped")
		}
	} else if f.waitRelease != nil {
		<-f.waitRelease
	}
	return f.waitErr
}
func (f *fakeOlcRuntime) Stop(_ int) error {
	f.stopCalls++
	f.stopped = true
	f.state = "stopped"
	if f.waitStop != nil {
		select {
		case <-f.waitStop:
		default:
			close(f.waitStop)
		}
	}
	return f.stopErr
}
func (f *fakeOlcRuntime) State() string {
	return f.state
}

func TestOlcRTCBackendConnect(t *testing.T) {
	runtime := &fakeOlcRuntime{}
	backend := newOlcRTCBackend(runtime)

	cfg := Config{
		Provider:      "jitsi",
		Transport:     "vp8channel",
		Endpoint:      "https://example.test/room",
		KeyHex:        "0000000000000000000000000000000000000000000000000000000000000000",
		DeviceID:      "device-test",
		ChannelID:     "channel-test",
		ProviderToken: "test-token",
		DNS:           "1.1.1.1:53",
		SOCKSHost:     "127.0.0.1",
		SOCKSPort:     1081,
		SOCKSUser:     "socks-user",
		SOCKSPassword: "socks-pass",
		FailoverRooms: []string{"room-2", "room-3"},
		Timeout:       5 * time.Second,
	}

	if err := backend.Connect(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}

	if runtime.provider != cfg.Provider ||
		runtime.transport != cfg.Transport ||
		runtime.room != cfg.Endpoint ||
		runtime.key != cfg.KeyHex {
		t.Fatal("basic configuration was not passed to Runtime")
	}

	if runtime.dns != cfg.DNS ||
		runtime.host != cfg.SOCKSHost ||
		runtime.port != cfg.SOCKSPort {
		t.Fatal("network configuration was not passed to Runtime")
	}

	if runtime.socksCalls != 1 ||
		runtime.socksUser != cfg.SOCKSUser ||
		runtime.socksPass != cfg.SOCKSPassword {
		t.Fatal("SOCKS credentials were not passed to Runtime")
	}

	if !runtime.udp {
		t.Fatal("UDP relay was not enabled for the tun2socks packet path")
	}

	if runtime.token != cfg.ProviderToken ||
		runtime.device != cfg.DeviceID ||
		runtime.channel != cfg.ChannelID {
		t.Fatal("identity configuration was not passed to Runtime")
	}

	if len(runtime.failovers) != 2 {
		t.Fatalf("expected 2 failover rooms, got %d", len(runtime.failovers))
	}

	if !runtime.started {
		t.Fatal("Runtime.Start was not called")
	}

	if got := backend.State(); got != StateConnected {
		t.Fatalf("expected connected, got %s", got)
	}
}

func TestOlcRTCBackendSocksCredentialsError(t *testing.T) {
	expected := errors.New("credentials rejected")
	runtime := &fakeOlcRuntime{socksErr: expected}
	backend := newOlcRTCBackend(runtime)

	err := backend.Connect(context.Background(), Config{
		Provider:      "jitsi",
		Transport:     "vp8channel",
		KeyHex:        "0000000000000000000000000000000000000000000000000000000000000000",
		SOCKSUser:     "user",
		SOCKSPassword: "pass",
	})

	if !errors.Is(err, expected) {
		t.Fatalf("expected SOCKS credentials error, got %v", err)
	}
	if runtime.socksCalls != 1 {
		t.Fatalf("SetSocksCredentials called %d times, want 1", runtime.socksCalls)
	}
	if runtime.started {
		t.Fatal("Runtime.Start must not be called after SOCKS credentials error")
	}
}

func TestOlcRTCBackendDoesNotSetEmptyOptionalParameters(t *testing.T) {
	runtime := &fakeOlcRuntime{}
	backend := newOlcRTCBackend(runtime)

	err := backend.Connect(context.Background(), Config{
		Provider:  "jitsi",
		Transport: "vp8channel",
		KeyHex:    "0000000000000000000000000000000000000000000000000000000000000000",
	})
	if err != nil {
		t.Fatal(err)
	}

	if runtime.socksCalls != 0 {
		t.Fatalf("SetSocksCredentials called %d times for empty credentials, want 0", runtime.socksCalls)
	}
	if runtime.engineCalls != 0 {
		t.Fatalf("SetEngine called %d times for empty engine config, want 0", runtime.engineCalls)
	}
}

func TestOlcRTCBackendProviderNoneWithoutEndpoint(t *testing.T) {
	runtime := &fakeOlcRuntime{}
	backend := newOlcRTCBackend(runtime)

	err := backend.Connect(context.Background(), Config{
		Provider:    "none",
		Transport:   "vp8channel",
		KeyHex:      "0000000000000000000000000000000000000000000000000000000000000000",
		EngineName:  "livekit",
		EngineURL:   "wss://engine.example.test",
		EngineToken: "engine-token",
	})
	if err != nil {
		t.Fatal(err)
	}

	if runtime.room != "" {
		t.Fatalf("SetRoom called with %q for provider none without endpoint", runtime.room)
	}
	if !runtime.started {
		t.Fatal("Runtime.Start was not called")
	}
	if runtime.engineCalls != 1 ||
		runtime.engineName != "livekit" ||
		runtime.engineURL != "wss://engine.example.test" ||
		runtime.engineToken != "engine-token" {
		t.Fatal("engine configuration was not passed to Runtime")
	}
}

func TestOlcRTCBackendEngineWithPartialConfiguration(t *testing.T) {
	runtime := &fakeOlcRuntime{}
	backend := newOlcRTCBackend(runtime)

	err := backend.Connect(context.Background(), Config{
		Provider:    "none",
		Transport:   "vp8channel",
		KeyHex:      "0000000000000000000000000000000000000000000000000000000000000000",
		EngineToken: "engine-token",
	})
	if err != nil {
		t.Fatal(err)
	}

	if runtime.engineCalls != 1 {
		t.Fatalf("SetEngine called %d times, want 1", runtime.engineCalls)
	}
	if runtime.engineName != "" || runtime.engineURL != "" {
		t.Fatalf("unexpected engine defaults: name=%q url=%q", runtime.engineName, runtime.engineURL)
	}
	if runtime.engineToken != "engine-token" {
		t.Fatalf("engine token = %q, want engine-token", runtime.engineToken)
	}
}

func TestOlcRTCBackendRejectsIncompleteConfig(t *testing.T) {
	runtime := &fakeOlcRuntime{}
	backend := newOlcRTCBackend(runtime)

	err := backend.Connect(context.Background(), Config{
		Provider:  "jitsi",
		Transport: "vp8channel",
	})

	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig, got %v", err)
	}

	if runtime.started {
		t.Fatal("Runtime must not start with incomplete config")
	}
}

func TestOlcRTCBackendSetterError(t *testing.T) {
	expected := errors.New("provider rejected")
	runtime := &fakeOlcRuntime{providerErr: expected}
	backend := newOlcRTCBackend(runtime)

	err := backend.Connect(context.Background(), Config{
		Provider:  "invalid",
		Transport: "vp8channel",
		KeyHex:    "0000000000000000000000000000000000000000000000000000000000000000",
	})

	if !errors.Is(err, expected) {
		t.Fatalf("expected provider error, got %v", err)
	}

	if runtime.started {
		t.Fatal("Runtime must not start after setter error")
	}
}

func TestOlcRTCBackendStartError(t *testing.T) {
	expected := errors.New("start failed")
	runtime := &fakeOlcRuntime{startErr: expected}
	backend := newOlcRTCBackend(runtime)

	err := backend.Connect(context.Background(), Config{
		Provider:  "jitsi",
		Transport: "vp8channel",
		KeyHex:    "0000000000000000000000000000000000000000000000000000000000000000",
	})

	if !errors.Is(err, expected) {
		t.Fatalf("expected start error, got %v", err)
	}
	if runtime.startCalls != 1 {
		t.Fatalf("Runtime.Start called %d times, want 1", runtime.startCalls)
	}

	runtime.startErr = nil
	if err := backend.Connect(context.Background(), Config{
		Provider:  "jitsi",
		Transport: "vp8channel",
		KeyHex:    "0000000000000000000000000000000000000000000000000000000000000000",
	}); err != nil {
		t.Fatalf("Connect after start failure: %v", err)
	}
}

func TestOlcRTCBackendWaitReadyErrorStopsRuntime(t *testing.T) {
	expected := errors.New("not ready")
	runtime := &fakeOlcRuntime{waitErr: expected}
	backend := newOlcRTCBackend(runtime)

	err := backend.Connect(context.Background(), Config{
		Provider:  "jitsi",
		Transport: "vp8channel",
		KeyHex:    "0000000000000000000000000000000000000000000000000000000000000000",
	})

	if !errors.Is(err, expected) {
		t.Fatalf("expected readiness error, got %v", err)
	}

	if !runtime.stopped {
		t.Fatal("Runtime must be stopped after readiness failure")
	}
}

func TestOlcRTCBackendWaitReadyAndStopErrors(t *testing.T) {
	waitErr := errors.New("readiness failed")
	stopErr := errors.New("stop failed")

	runtime := &fakeOlcRuntime{
		waitErr: waitErr,
		stopErr: stopErr,
	}
	backend := newOlcRTCBackend(runtime)

	err := backend.Connect(context.Background(), Config{
		Provider:  "jitsi",
		Transport: "vp8channel",
		KeyHex:    "0000000000000000000000000000000000000000000000000000000000000000",
	})

	if !errors.Is(err, waitErr) {
		t.Fatalf("expected readiness error, got %v", err)
	}

	if !errors.Is(err, stopErr) {
		t.Fatalf("expected stop error, got %v", err)
	}

	if !runtime.stopped {
		t.Fatal("Runtime must be stopped after readiness failure")
	}
}

func TestOlcRTCBackendClose(t *testing.T) {
	runtime := &fakeOlcRuntime{state: "running"}
	backend := newOlcRTCBackend(runtime)

	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}

	if !runtime.stopped {
		t.Fatal("Runtime.Stop was not called")
	}

	if got := backend.State(); got != StateIdle {
		t.Fatalf("expected idle, got %s", got)
	}
}

func TestOlcRTCBackendStateMapping(t *testing.T) {
	tests := []struct {
		runtimeState string
		want         State
	}{
		{"idle", StateIdle},
		{"stopped", StateIdle},
		{"starting", StateConnecting},
		{"running", StateConnected},
		{"stopping", StateStopping},
		{"unknown", StateFailed},
	}

	for _, tt := range tests {
		t.Run(tt.runtimeState, func(t *testing.T) {
			backend := newOlcRTCBackend(&fakeOlcRuntime{
				state: tt.runtimeState,
			})

			if got := backend.State(); got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestOlcRTCBackendRejectsInvalidNetworkConfig(t *testing.T) {
	tests := []struct {
		name string
		edit func(*Config)
	}{
		{
			name: "negative SOCKS port",
			edit: func(c *Config) { c.SOCKSPort = -1 },
		},
		{
			name: "SOCKS port above maximum",
			edit: func(c *Config) { c.SOCKSPort = 65536 },
		},
		{
			name: "empty failover room",
			edit: func(c *Config) { c.FailoverRooms = []string{"room-2", ""} },
		},
		{
			name: "whitespace failover room",
			edit: func(c *Config) { c.FailoverRooms = []string{"room-2", "   "} },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runtime := &fakeOlcRuntime{}
			backend := newOlcRTCBackend(runtime)

			cfg := Config{
				Provider:  "jitsi",
				Transport: "vp8channel",
				KeyHex:    "0000000000000000000000000000000000000000000000000000000000000000",
			}
			tt.edit(&cfg)

			err := backend.Connect(context.Background(), cfg)
			if !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("expected ErrInvalidConfig, got %v", err)
			}
			if runtime.started {
				t.Fatal("Runtime must not start with invalid config")
			}
			if runtime.provider != "" {
				t.Fatal("Runtime setters must not be called with invalid config")
			}
		})
	}
}

func TestOlcRTCBackendPropagatesSetterErrors(t *testing.T) {
	tests := []struct {
		name    string
		runtime *fakeOlcRuntime
	}{
		{"transport", &fakeOlcRuntime{transportErr: errors.New("transport rejected")}},
		{"room", &fakeOlcRuntime{roomErr: errors.New("room rejected")}},
		{"key", &fakeOlcRuntime{keyErr: errors.New("key rejected")}},
		{"dns", &fakeOlcRuntime{dnsErr: errors.New("dns rejected")}},
		{"socks host", &fakeOlcRuntime{hostErr: errors.New("host rejected")}},
		{"socks port", &fakeOlcRuntime{portErr: errors.New("port rejected")}},
		{"failover room", &fakeOlcRuntime{failoverErr: errors.New("failover rejected")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			backend := newOlcRTCBackend(tt.runtime)

			cfg := Config{
				Provider:      "jitsi",
				Transport:     "vp8channel",
				Endpoint:      "https://example.test/room",
				KeyHex:        "0000000000000000000000000000000000000000000000000000000000000000",
				DNS:           "1.1.1.1:53",
				SOCKSHost:     "127.0.0.1",
				SOCKSPort:     1081,
				FailoverRooms: []string{"room-2"},
			}

			err := backend.Connect(context.Background(), cfg)
			if err == nil {
				t.Fatal("expected setter error, got nil")
			}

			if tt.runtime.started {
				t.Fatal("Runtime.Start must not be called after setter error")
			}
		})
	}
}

func TestOlcRTCBackendRejectsCanceledContext(t *testing.T) {
	runtime := &fakeOlcRuntime{}
	backend := newOlcRTCBackend(runtime)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := backend.Connect(ctx, Config{
		Provider:  "jitsi",
		Transport: "vp8channel",
		KeyHex:    "0000000000000000000000000000000000000000000000000000000000000000",
	})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	if runtime.started {
		t.Fatal("Runtime.Start must not be called with canceled context")
	}
}

func TestOlcRTCBackendClosePropagatesStopError(t *testing.T) {
	expected := errors.New("stop failed")
	runtime := &fakeOlcRuntime{
		state:   "running",
		stopErr: expected,
	}
	backend := newOlcRTCBackend(runtime)

	err := backend.Close()
	if !errors.Is(err, expected) {
		t.Fatalf("expected stop error, got %v", err)
	}

	if !runtime.stopped {
		t.Fatal("Runtime.Stop was not called")
	}
}

func TestOlcRTCBackendCloseCanBeCalledRepeatedly(t *testing.T) {
	runtime := &fakeOlcRuntime{state: "running"}
	backend := newOlcRTCBackend(runtime)

	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}

	if err := backend.Close(); err != nil {
		t.Fatalf("second Close failed: %v", err)
	}

	if runtime.stopCalls != 1 {
		t.Fatalf("Runtime.Stop called %d times, want 1", runtime.stopCalls)
	}
}

func TestOlcRTCBackendRejectsSecondConnectWhileRunning(t *testing.T) {
	runtime := &fakeOlcRuntime{}
	backend := newOlcRTCBackend(runtime)

	cfg := Config{
		Provider:  "jitsi",
		Transport: "vp8channel",
		KeyHex:    "0000000000000000000000000000000000000000000000000000000000000000",
	}

	if err := backend.Connect(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}

	err := backend.Connect(context.Background(), cfg)
	if err == nil {
		t.Fatal("second Connect should be rejected while Runtime is running")
	}
	if !strings.Contains(err.Error(), "connection is already active") {
		t.Fatalf("unexpected second Connect error: %v", err)
	}
	if runtime.startCalls != 1 {
		t.Fatalf("Runtime.Start called %d times, want 1", runtime.startCalls)
	}

	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestOlcRTCBackendCreatesFreshRuntimePerConnection(t *testing.T) {
	var runtimes []*fakeOlcRuntime

	backend := &OlcRTCBackend{
		newRuntime: func() olcRTCRuntime {
			runtime := &fakeOlcRuntime{}
			runtimes = append(runtimes, runtime)
			return runtime
		},
	}

	first := Config{
		Provider:      "jitsi",
		Transport:     "vp8channel",
		Endpoint:      "https://example.test/room-1",
		KeyHex:        "0000000000000000000000000000000000000000000000000000000000000000",
		SOCKSHost:     "127.0.0.1",
		SOCKSPort:     1081,
		SOCKSUser:     "user",
		SOCKSPassword: "pass",
		FailoverRooms: []string{"room-2"},
	}

	if err := backend.Connect(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}

	second := Config{
		Provider:  "jitsi",
		Transport: "vp8channel",
		Endpoint:  "https://example.test/room-2",
		KeyHex:    "0000000000000000000000000000000000000000000000000000000000000000",
	}

	if err := backend.Connect(context.Background(), second); err != nil {
		t.Fatal(err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}

	if len(runtimes) != 2 {
		t.Fatalf("created %d runtimes, want 2", len(runtimes))
	}
	if runtimes[0].socksCalls != 1 || len(runtimes[0].failovers) != 1 {
		t.Fatal("first connection did not receive its configuration")
	}
	if runtimes[1].socksCalls != 0 || len(runtimes[1].failovers) != 0 {
		t.Fatal("second connection inherited configuration from the first runtime")
	}
	if runtimes[1].room != second.Endpoint {
		t.Fatalf("second room = %q, want %q", runtimes[1].room, second.Endpoint)
	}
}

func TestOlcRTCBackendCloseAfterRuntimeStopped(t *testing.T) {
	runtime := &fakeOlcRuntime{}
	backend := newOlcRTCBackend(runtime)

	cfg := Config{
		Provider:  "jitsi",
		Transport: "vp8channel",
		KeyHex:    "0000000000000000000000000000000000000000000000000000000000000000",
	}

	if err := backend.Connect(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}

	runtime.state = "stopped"

	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	if runtime.stopCalls != 0 {
		t.Fatalf("Runtime.Stop called %d times for an already stopped Runtime", runtime.stopCalls)
	}

	if err := backend.Connect(context.Background(), cfg); err != nil {
		t.Fatalf("Connect after unexpected stop: %v", err)
	}
	if runtime.startCalls != 2 {
		t.Fatalf("Runtime.Start called %d times, want 2", runtime.startCalls)
	}
}

func TestOlcRTCBackendConnectAfterClose(t *testing.T) {
	runtime := &fakeOlcRuntime{}
	backend := newOlcRTCBackend(runtime)

	cfg := Config{
		Provider:  "jitsi",
		Transport: "vp8channel",
		KeyHex:    "0000000000000000000000000000000000000000000000000000000000000000",
	}

	if err := backend.Connect(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	if err := backend.Connect(context.Background(), cfg); err != nil {
		t.Fatalf("Connect after Close: %v", err)
	}

	if runtime.startCalls != 2 {
		t.Fatalf("Runtime.Start called %d times, want 2", runtime.startCalls)
	}
	if runtime.stopCalls != 1 {
		t.Fatalf("Runtime.Stop called %d times, want 1", runtime.stopCalls)
	}
}

func TestOlcRTCBackendCancellationDuringWaitReady(t *testing.T) {
	runtime := &fakeOlcRuntime{
		waitStarted: make(chan struct{}),
		waitRelease: make(chan struct{}),
	}
	backend := newOlcRTCBackend(runtime)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	result := make(chan error, 1)
	go func() {
		result <- backend.Connect(ctx, Config{
			Provider:  "jitsi",
			Transport: "vp8channel",
			KeyHex:    "0000000000000000000000000000000000000000000000000000000000000000",
		})
	}()

	<-runtime.waitStarted
	cancel()

	err := <-result
	close(runtime.waitRelease)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	if !runtime.stopped {
		t.Fatal("Runtime.Stop must be called after context cancellation")
	}
}

func TestOlcRTCBackendCancellationPropagatesStopError(t *testing.T) {
	stopErr := errors.New("stop after cancellation failed")
	runtime := &fakeOlcRuntime{
		waitStarted: make(chan struct{}),
		waitRelease: make(chan struct{}),
		stopErr:     stopErr,
	}
	backend := newOlcRTCBackend(runtime)

	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)

	go func() {
		result <- backend.Connect(ctx, Config{
			Provider:  "jitsi",
			Transport: "vp8channel",
			KeyHex:    "0000000000000000000000000000000000000000000000000000000000000000",
		})
	}()

	<-runtime.waitStarted
	cancel()

	err := <-result
	close(runtime.waitRelease)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	if !errors.Is(err, stopErr) {
		t.Fatalf("expected stop error, got %v", err)
	}
}

func TestOlcRTCBackendConcurrentStateAndClose(t *testing.T) {
	runtime := &fakeOlcRuntime{state: "running"}
	backend := newOlcRTCBackend(runtime)

	var wg sync.WaitGroup

	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = backend.State()
		}()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = backend.Close()
	}()

	wg.Wait()

	if !runtime.stopped {
		t.Fatal("Runtime.Stop was not called")
	}
}

func TestReadyTimeoutMillis(t *testing.T) {
	got, err := readyTimeoutMillis(0)
	if err != nil {
		t.Fatalf("unexpected error for default timeout: %v", err)
	}

	want := int(defaultReadyTimeout / time.Millisecond)
	if got != want {
		t.Fatalf("default timeout: got %d, want %d", got, want)
	}

	got, err = readyTimeoutMillis(time.Nanosecond)
	if err != nil {
		t.Fatalf("unexpected error for sub-millisecond timeout: %v", err)
	}
	if got != 1 {
		t.Fatalf("sub-millisecond timeout: got %d, want 1", got)
	}

	maxInt := int64(int(^uint(0) >> 1))
	if maxInt < int64(^uint64(0)>>1) {
		tooLarge := time.Duration(maxInt+1) * time.Millisecond
		_, err := readyTimeoutMillis(tooLarge)
		if !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("expected ErrInvalidConfig for oversized timeout, got %v", err)
		}
	}
}

func TestOlcRTCBackendCloseDuringWaitReady(t *testing.T) {
	runtime := &fakeOlcRuntime{
		waitStarted: make(chan struct{}),
		waitRelease: make(chan struct{}),
		waitStop:    make(chan struct{}),
	}
	backend := newOlcRTCBackend(runtime)

	result := make(chan error, 1)
	go func() {
		result <- backend.Connect(context.Background(), Config{
			Provider:  "jitsi",
			Transport: "vp8channel",
			KeyHex:    "0000000000000000000000000000000000000000000000000000000000000000",
		})
	}()

	<-runtime.waitStarted

	if err := backend.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	select {
	case err := <-result:
		if err == nil {
			t.Fatal("Connect must fail after Close during readiness wait")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Connect did not return after Close")
	}

	if !runtime.stopped {
		t.Fatal("Runtime.Stop was not called")
	}
	if runtime.stopCalls != 1 {
		t.Fatalf("Runtime.Stop called %d times, want 1", runtime.stopCalls)
	}
}

func TestOlcRTCBackendRejectsSecondConnectWhileActive(t *testing.T) {
	runtime := &fakeOlcRuntime{
		waitStarted: make(chan struct{}),
		waitRelease: make(chan struct{}),
	}
	backend := newOlcRTCBackend(runtime)

	cfg := Config{
		Provider:  "jitsi",
		Transport: "vp8channel",
		KeyHex:    "0000000000000000000000000000000000000000000000000000000000000000",
	}

	firstResult := make(chan error, 1)
	go func() {
		firstResult <- backend.Connect(context.Background(), cfg)
	}()

	<-runtime.waitStarted

	err := backend.Connect(context.Background(), cfg)
	if err == nil {
		t.Fatal("second Connect should be rejected")
	}
	if !strings.Contains(err.Error(), "connection is already active") {
		t.Fatalf("unexpected second Connect error: %v", err)
	}
	if runtime.startCalls != 1 {
		t.Fatalf("Runtime.Start called %d times, want 1", runtime.startCalls)
	}

	close(runtime.waitRelease)

	select {
	case err := <-firstResult:
		if err != nil {
			t.Fatalf("first Connect failed: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first Connect did not finish")
	}
}
