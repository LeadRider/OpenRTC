package mobileapi

import (
	"context"
	"errors"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/LeadRider/OpenRTC/core/go/openrtc"
	"github.com/LeadRider/OpenRTC/core/go/tun2socks"
)

type fakeBackend struct {
	mu sync.Mutex

	config     openrtc.Config
	state      openrtc.State
	protector  openrtc.SocketProtector
	connectErr error
	closeErr   error
}

func (b *fakeBackend) Name() string {
	return "fake"
}

func (b *fakeBackend) Connect(_ context.Context, config openrtc.Config) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.connectErr != nil {
		return b.connectErr
	}
	b.config = config
	b.state = openrtc.StateConnected
	return nil
}

func (b *fakeBackend) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.state = openrtc.StateIdle
	return b.closeErr
}

func (b *fakeBackend) State() openrtc.State {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.state
}

func (b *fakeBackend) SetProtector(protector openrtc.SocketProtector) {
	b.mu.Lock()
	b.protector = protector
	b.mu.Unlock()
}

func (b *fakeBackend) snapshot() (openrtc.Config, openrtc.State) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.config, b.state
}

type fakeProber struct {
	mu sync.Mutex

	checkConfig  openrtc.ProbeConfig
	pingConfig   openrtc.ProbeConfig
	checkResult  openrtc.ProbeResult
	pingResult   openrtc.ProbeResult
	checkErr     error
	pingErr      error
	protector    openrtc.SocketProtector
	protectCalls int
}

func (p *fakeProber) Check(config openrtc.ProbeConfig) (openrtc.ProbeResult, error) {
	p.mu.Lock()
	p.checkConfig = config
	p.mu.Unlock()
	return p.checkResult, p.checkErr
}

func (p *fakeProber) Ping(config openrtc.ProbeConfig) (openrtc.ProbeResult, error) {
	p.mu.Lock()
	p.pingConfig = config
	p.mu.Unlock()
	return p.pingResult, p.pingErr
}

func (p *fakeProber) SetProtector(protector openrtc.SocketProtector) {
	p.mu.Lock()
	p.protector = protector
	p.protectCalls++
	p.mu.Unlock()
}

func (p *fakeProber) snapshot() (check, ping openrtc.ProbeConfig, protector openrtc.SocketProtector, calls int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.checkConfig, p.pingConfig, p.protector, p.protectCalls
}

type recordingProtector struct {
	fds []int
}

func (p *recordingProtector) Protect(fd int) bool {
	p.fds = append(p.fds, fd)
	return true
}

func TestNewClient(t *testing.T) {
	client, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	if client == nil || client.manager == nil {
		t.Fatal("NewClient returned an incomplete client")
	}
}

func TestClientConnectAndSnapshot(t *testing.T) {
	backend := &fakeBackend{state: openrtc.StateIdle}
	prober := &fakeProber{}
	client, err := newClient(backend, prober)
	if err != nil {
		t.Fatal(err)
	}

	config := &Config{
		Provider:      "jitsi",
		Transport:     "vp8channel",
		Endpoint:      "https://example.test/room",
		KeyHex:        "key",
		FailoverRooms: "room-2\nroom-3",
		Reconnect:     false,
		TimeoutMS:     1500,
	}

	if err := client.Connect(config); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Disconnect() })

	got, state := backend.snapshot()
	if got.Provider != config.Provider ||
		got.Transport != config.Transport ||
		got.Endpoint != config.Endpoint ||
		got.KeyHex != config.KeyHex {
		t.Fatal("backend did not receive the converted config")
	}
	if len(got.FailoverRooms) != 2 || got.Timeout != 1500*time.Millisecond {
		t.Fatalf("backend config = %+v", got)
	}
	if state != openrtc.StateConnected {
		t.Fatalf("backend state = %s, want connected", state)
	}

	session := client.Snapshot()
	if session.State != StateConnected {
		t.Fatalf("session state = %q, want connected", session.State)
	}
	if session.ID == "" {
		t.Fatal("session has no ID")
	}
	if session.StartedAtMS == 0 || session.UpdatedAtMS == 0 {
		t.Fatal("session timestamps were not populated")
	}

	if err := client.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if got := client.Snapshot().State; got != StateIdle {
		t.Fatalf("state after disconnect = %q, want idle", got)
	}
}

func TestClientConnectPicksEphemeralSOCKSPort(t *testing.T) {
	backend := &fakeBackend{state: openrtc.StateIdle}
	client, err := newClient(backend, &fakeProber{})
	if err != nil {
		t.Fatal(err)
	}

	if err := client.Connect(&Config{
		Provider:  "jitsi",
		Transport: "vp8channel",
		KeyHex:    "key",
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Disconnect() })

	got, _ := backend.snapshot()
	if got.SOCKSPort == 0 {
		t.Fatal("Connect did not choose an ephemeral SOCKS port")
	}

	client.mu.Lock()
	address := client.socksAddr
	client.mu.Unlock()
	want := net.JoinHostPort("127.0.0.1", strconv.Itoa(got.SOCKSPort))
	if address != want {
		t.Fatalf("socks address = %q, want %q", address, want)
	}
}

func TestClientRejectsNilConfig(t *testing.T) {
	client, err := newClient(&fakeBackend{state: openrtc.StateIdle}, &fakeProber{})
	if err != nil {
		t.Fatal(err)
	}

	if err := client.Connect(nil); !errors.Is(err, openrtc.ErrInvalidConfig) {
		t.Fatalf("Connect(nil) error = %v, want ErrInvalidConfig", err)
	}
	if _, err := client.Check(nil); !errors.Is(err, openrtc.ErrInvalidConfig) {
		t.Fatalf("Check(nil) error = %v, want ErrInvalidConfig", err)
	}
	if _, err := client.Ping(nil); !errors.Is(err, openrtc.ErrInvalidConfig) {
		t.Fatalf("Ping(nil) error = %v, want ErrInvalidConfig", err)
	}
}

func TestClientSetProtector(t *testing.T) {
	backend := &fakeBackend{state: openrtc.StateIdle}
	prober := &fakeProber{}
	client, err := newClient(backend, prober)
	if err != nil {
		t.Fatal(err)
	}

	protector := &recordingProtector{}
	client.SetProtector(protector)

	_, _, backendProtector, _ := prober.snapshot()
	if backendProtector == nil {
		t.Fatal("prober did not receive the protector")
	}
	if !backendProtector.Protect(7) {
		t.Fatal("protector adapter returned the wrong result")
	}
	if len(protector.fds) != 1 || protector.fds[0] != 7 {
		t.Fatalf("protected descriptors = %v, want [7]", protector.fds)
	}

	backend.mu.Lock()
	installed := backend.protector
	backend.mu.Unlock()
	if installed != backendProtector {
		t.Fatal("backend and prober received different protectors")
	}

	client.SetProtector(nil)
	_, _, backendProtector, _ = prober.snapshot()
	if backendProtector != nil {
		t.Fatal("nil protector was not propagated to the prober")
	}
}

func TestClientCheckAndPing(t *testing.T) {
	backend := &fakeBackend{state: openrtc.StateIdle}
	prober := &fakeProber{
		checkResult: openrtc.ProbeResult{
			Provider:  "jitsi",
			Transport: "vp8channel",
			LatencyMS: 123,
		},
		pingResult: openrtc.ProbeResult{
			Provider:  "ktalk",
			Transport: "datachannel",
			LatencyMS: 45,
		},
	}
	client, err := newClient(backend, prober)
	if err != nil {
		t.Fatal(err)
	}

	checkConfig := &ProbeConfig{
		Provider:     "jitsi",
		Transport:    "vp8channel",
		Room:         "room-1",
		KeyHex:       "key",
		TimeoutMS:    2000,
		VP8FPS:       30,
		VP8BatchSize: 64,
	}
	result, err := client.Check(checkConfig)
	if err != nil {
		t.Fatal(err)
	}
	if result.LatencyMS != 123 || result.Provider != "jitsi" {
		t.Fatalf("Check result = %+v", result)
	}

	check, ping, _, _ := prober.snapshot()
	if check.Timeout != 2*time.Second ||
		check.VP8FPS != 30 ||
		check.VP8BatchSize != 64 ||
		check.Room != "room-1" {
		t.Fatalf("Check config = %+v", check)
	}
	if check.SOCKSPort == 0 {
		t.Fatal("Check did not choose an ephemeral SOCKS port")
	}

	pingConfig := &ProbeConfig{
		Provider:  "ktalk",
		Transport: "datachannel",
		Room:      "room-2",
		KeyHex:    "key",
		PingURL:   "https://example.test/ping",
	}
	result, err = client.Ping(pingConfig)
	if err != nil {
		t.Fatal(err)
	}
	if result.LatencyMS != 45 || result.Provider != "ktalk" {
		t.Fatalf("Ping result = %+v", result)
	}

	check, ping, _, _ = prober.snapshot()
	if ping.PingURL != pingConfig.PingURL {
		t.Fatalf("Ping config = %+v", ping)
	}
	if ping.SOCKSPort == 0 {
		t.Fatal("Ping did not choose an ephemeral SOCKS port")
	}
	if check.Timeout != 2*time.Second {
		t.Fatal("Ping changed the previous Check config")
	}
}

func TestClientPropagatesProbeErrors(t *testing.T) {
	expected := errors.New("probe failed")
	prober := &fakeProber{checkErr: expected, pingErr: expected}
	client, err := newClient(&fakeBackend{state: openrtc.StateIdle}, prober)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := client.Check(&ProbeConfig{}); !errors.Is(err, expected) {
		t.Fatalf("Check error = %v", err)
	}
	if _, err := client.Ping(&ProbeConfig{}); !errors.Is(err, expected) {
		t.Fatalf("Ping error = %v", err)
	}
}

type fakeTunnel struct {
	mu      sync.Mutex
	stopped bool
	stopErr error
}

func (t *fakeTunnel) Stop() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.stopped = true
	return t.stopErr
}

func (t *fakeTunnel) isStopped() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.stopped
}

func TestClientStartTun2SocksUsesActiveSOCKSEndpoint(t *testing.T) {
	backend := &fakeBackend{state: openrtc.StateIdle}
	client, err := newClient(backend, &fakeProber{})
	if err != nil {
		t.Fatal(err)
	}

	tunnel := &fakeTunnel{}
	var got tun2socks.Config
	client.startTunnel = func(cfg tun2socks.Config) (tun2socksEngine, error) {
		got = cfg
		return tunnel, nil
	}

	if err := client.Connect(&Config{
		Provider:      "jitsi",
		Transport:     "vp8channel",
		KeyHex:        "key",
		SOCKSHost:     "127.0.0.1",
		SOCKSPort:     1081,
		SOCKSUser:     "user",
		SOCKSPassword: "pass",
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Disconnect() })

	if err := client.StartTun2Socks(7, 1400); err != nil {
		t.Fatal(err)
	}

	if got.FD != 7 || got.MTU != 1400 {
		t.Fatalf("tun2socks config = %+v", got)
	}
	if got.SOCKSAddr != "127.0.0.1:1081" ||
		got.SOCKSUser != "user" ||
		got.SOCKSPassword != "pass" {
		t.Fatalf("SOCKS settings were not forwarded: %+v", got)
	}

	if err := client.StartTun2Socks(8, 1500); err == nil {
		t.Fatal("expected duplicate StartTun2Socks to fail")
	}

	if err := client.StopTun2Socks(); err != nil {
		t.Fatal(err)
	}
	if !tunnel.isStopped() {
		t.Fatal("tunnel was not stopped")
	}
	if err := client.StopTun2Socks(); err != nil {
		t.Fatalf("second StopTun2Socks: %v", err)
	}
}

func TestClientStartTun2SocksRequiresConnect(t *testing.T) {
	client, err := newClient(&fakeBackend{state: openrtc.StateIdle}, &fakeProber{})
	if err != nil {
		t.Fatal(err)
	}
	client.startTunnel = func(tun2socks.Config) (tun2socksEngine, error) {
		t.Fatal("starter must not be called before Connect")
		return nil, nil
	}

	if err := client.StartTun2Socks(3, 1500); err == nil {
		t.Fatal("expected StartTun2Socks before Connect to fail")
	}
}

func TestClientStartTun2SocksPropagatesError(t *testing.T) {
	client, err := newClient(&fakeBackend{state: openrtc.StateIdle}, &fakeProber{})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Connect(&Config{
		Provider:  "jitsi",
		Transport: "vp8channel",
		KeyHex:    "key",
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Disconnect() })

	expected := errors.New("start failed")
	client.startTunnel = func(tun2socks.Config) (tun2socksEngine, error) {
		return nil, expected
	}

	if err := client.StartTun2Socks(3, 1500); !errors.Is(err, expected) {
		t.Fatalf("error = %v, want %v", err, expected)
	}
}

func TestClientDisconnectStopsTun2Socks(t *testing.T) {
	backend := &fakeBackend{state: openrtc.StateIdle}
	client, err := newClient(backend, &fakeProber{})
	if err != nil {
		t.Fatal(err)
	}

	tunnel := &fakeTunnel{}
	client.startTunnel = func(tun2socks.Config) (tun2socksEngine, error) {
		return tunnel, nil
	}

	if err := client.Connect(&Config{
		Provider:  "jitsi",
		Transport: "vp8channel",
		KeyHex:    "key",
	}); err != nil {
		t.Fatal(err)
	}
	if err := client.StartTun2Socks(9, 1500); err != nil {
		t.Fatal(err)
	}
	if err := client.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if !tunnel.isStopped() {
		t.Fatal("Disconnect did not stop tun2socks")
	}
	if got := client.Snapshot().State; got != StateIdle {
		t.Fatalf("state = %q, want idle", got)
	}
}

func TestDefaultSOCKSEndpoint(t *testing.T) {
	host, port := defaultSOCKSEndpoint(openrtc.Config{})
	if host != "127.0.0.1" || port != 1080 {
		t.Fatalf("defaults = %s:%d", host, port)
	}
}

func TestClientStats(t *testing.T) {
	client, err := newClient(&fakeBackend{}, &fakeProber{})
	if err != nil {
		t.Fatal(err)
	}

	stats := client.Stats()
	if stats == nil {
		t.Fatal("Stats returned nil")
	}
	if stats.UploadBytes < 0 || stats.DownloadBytes < 0 {
		t.Fatalf(
			"negative stats: upload=%d download=%d",
			stats.UploadBytes,
			stats.DownloadBytes,
		)
	}
}

type recordingSessionListener struct {
	sessions chan *Session
}

func (l *recordingSessionListener) OnSessionUpdate(session *Session) {
	select {
	case l.sessions <- session:
	default:
	}
}

func TestClientPushesSessionUpdates(t *testing.T) {
	client, err := newClient(
		&fakeBackend{state: openrtc.StateIdle},
		&fakeProber{},
	)
	if err != nil {
		t.Fatal(err)
	}

	listener := &recordingSessionListener{sessions: make(chan *Session, 16)}
	client.SetSessionListener(listener)

	if got := <-listener.sessions; got == nil || got.State != StateIdle {
		t.Fatalf("initial push = %+v, want idle", got)
	}

	if err := client.Connect(&Config{
		Provider:  "jitsi",
		Transport: "vp8channel",
		KeyHex:    "key",
	}); err != nil {
		t.Fatal(err)
	}

	waitForPushedSession(t, listener.sessions, StateConnected)

	if err := client.Disconnect(); err != nil {
		t.Fatal(err)
	}
	waitForPushedSession(t, listener.sessions, StateIdle)
}

func waitForPushedSession(t *testing.T, sessions <-chan *Session, want string) {
	t.Helper()

	deadline := time.After(2 * time.Second)
	for {
		select {
		case session := <-sessions:
			if session != nil && session.State == want {
				return
			}
		case <-deadline:
			t.Fatalf("timed out waiting for pushed session state %s", want)
		}
	}
}
