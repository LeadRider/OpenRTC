package openrtc

import (
	"context"
	"testing"
)

type recordingProtector struct {
	allow bool
	fds   []int
}

func (p *recordingProtector) Protect(fd int) bool {
	p.fds = append(p.fds, fd)
	return p.allow
}

func protectorTestConfig() Config {
	return Config{
		Provider:  "jitsi",
		Transport: "vp8channel",
		KeyHex:    "0000000000000000000000000000000000000000000000000000000000000000",
	}
}

func TestOlcRTCBackendSetProtectorAppliesToActiveRuntime(t *testing.T) {
	runtime := &fakeOlcRuntime{}
	backend := newOlcRTCBackend(runtime)

	if err := backend.Connect(context.Background(), protectorTestConfig()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = backend.Close() })

	protector := &recordingProtector{allow: true}
	backend.SetProtector(protector)

	if runtime.protector != protector {
		t.Fatal("protector was not applied to the active runtime")
	}
	if runtime.protectCalls != 1 {
		t.Fatalf("SetProtector called %d times, want 1", runtime.protectCalls)
	}
	if !protector.Protect(42) {
		t.Fatal("protector returned the wrong result")
	}
	if len(protector.fds) != 1 || protector.fds[0] != 42 {
		t.Fatalf("protected descriptors = %v, want [42]", protector.fds)
	}

	backend.SetProtector(nil)
	if runtime.protector != nil {
		t.Fatal("nil protector did not clear the runtime")
	}
	if runtime.protectCalls != 2 {
		t.Fatalf("SetProtector called %d times, want 2", runtime.protectCalls)
	}
}

func TestOlcRTCBackendProtectorSurvivesFreshRuntimes(t *testing.T) {
	var runtimes []*fakeOlcRuntime

	backend := &OlcRTCBackend{
		newRuntime: func() olcRTCRuntime {
			runtime := &fakeOlcRuntime{}
			runtimes = append(runtimes, runtime)
			return runtime
		},
	}
	protector := &recordingProtector{allow: true}
	backend.SetProtector(protector)

	if len(runtimes) != 0 {
		t.Fatalf("SetProtector created %d runtimes, want 0", len(runtimes))
	}

	for i := 0; i < 2; i++ {
		if err := backend.Connect(context.Background(), protectorTestConfig()); err != nil {
			t.Fatalf("Connect %d: %v", i+1, err)
		}
		if err := backend.Close(); err != nil {
			t.Fatalf("Close %d: %v", i+1, err)
		}
	}

	if len(runtimes) != 2 {
		t.Fatalf("created %d runtimes, want 2", len(runtimes))
	}
	for i, runtime := range runtimes {
		if runtime.protector != protector {
			t.Fatalf("runtime %d did not receive the protector", i+1)
		}
		if runtime.protectCalls != 1 {
			t.Fatalf("runtime %d SetProtector calls = %d, want 1", i+1, runtime.protectCalls)
		}
	}

	backend.SetProtector(nil)
	if len(runtimes) != 2 {
		t.Fatalf("SetProtector(nil) created %d extra runtimes", len(runtimes)-2)
	}
	if runtimes[1].protector != nil {
		t.Fatal("nil protector did not clear the current runtime")
	}
}

func TestOlcRTCProberSetProtector(t *testing.T) {
	runtime := &fakeProbeRuntime{checkMS: 1, pingMS: 1}
	prober := newOlcRTCProber(func() olcRTCProbeRuntime {
		return runtime
	})

	protector := &recordingProtector{allow: true}
	prober.SetProtector(protector)

	cfg := validProbeConfig()
	cfg.PingURL = "https://example.test/ping"

	if _, err := prober.Check(cfg); err != nil {
		t.Fatalf("Check: %v", err)
	}
	if runtime.protector != protector || runtime.protectCalls != 1 {
		t.Fatal("Check did not install the protector")
	}

	if _, err := prober.Ping(cfg); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if runtime.protector != protector || runtime.protectCalls != 2 {
		t.Fatal("Ping did not install the protector")
	}

	prober.SetProtector(nil)
	if _, err := prober.Check(cfg); err != nil {
		t.Fatalf("Check after clearing: %v", err)
	}
	if runtime.protectCalls != 2 {
		t.Fatalf("nil protector called SetProtector again, calls = %d", runtime.protectCalls)
	}
}
