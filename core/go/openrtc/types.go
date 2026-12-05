package openrtc

import (
	"errors"
	"time"
)

type State string

const (
	StateIdle         State = "idle"
	StatePreparing    State = "preparing"
	StateConnecting   State = "connecting"
	StateConnected    State = "connected"
	StateReconnecting State = "reconnecting"
	StateStopping     State = "stopping"
	StateFailed       State = "failed"
)

var (
	ErrNotImplemented = errors.New("openrtc: feature not implemented")
	ErrInvalidConfig  = errors.New("openrtc: invalid configuration")
)

type Config struct {
	Transport string
	Endpoint  string

	Reconnect bool
	Timeout   time.Duration

	Metadata map[string]string
}

type Session struct {
	ID        string
	State     State
	StartedAt time.Time
	UpdatedAt time.Time
	Error     string
}

type SessionInfo struct {
	ID        string
	State     State
	Transport string
	StartedAt time.Time
	UpdatedAt time.Time
}
