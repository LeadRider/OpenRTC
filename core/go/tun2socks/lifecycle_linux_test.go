//go:build linux

package tun2socks

import (
	"testing"

	"golang.org/x/sys/unix"
)

func TestEngineLifecycle(t *testing.T) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fds[1])

	engine, err := Start(Config{
		FD:        fds[0],
		MTU:       1500,
		SOCKSAddr: "127.0.0.1:1080",
	})
	if err != nil {
		unix.Close(fds[0])
		t.Fatalf("Start: %v", err)
	}

	if err := engine.Stop(); err != nil {
		t.Fatalf("first Stop: %v", err)
	}
	if err := engine.Stop(); err != nil {
		t.Fatalf("second Stop: %v", err)
	}
}
