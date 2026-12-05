package openrtc

import "context"

// Backend represents a pluggable transport engine.
type Backend interface {
	// Name returns the transport implementation name.
	Name() string

	// Connect establishes a transport session.
	Connect(ctx context.Context, config Config) error

	// Close terminates the active transport session.
	Close() error

	// State returns the current transport state.
	State() State
}
