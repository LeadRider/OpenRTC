package openrtc

import "context"

// Backend represents a pluggable transport engine.
type Backend interface {
	// Name returns the transport implementation name.
	Name() string

	// Connect establishes a transport session. It must return when ctx is
	// canceled, including while waiting for the session to become ready.
	Connect(ctx context.Context, config Config) error

	// Close terminates the active transport session. Repeated calls must be
	// safe and must not stop an already stopped session again.
	Close() error

	// State returns the current transport state. It must be safe to call
	// concurrently with Connect and Close. A session that stops unexpectedly
	// must eventually report StateIdle or StateFailed so the Manager can
	// detect the transition.
	State() State
}
