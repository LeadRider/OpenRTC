package openrtc

import (
	"errors"
	"time"
)

var ErrProviderNotFound = errors.New("openrtc: provider not found")

type SupportStatus string

const (
	SupportUnsupported SupportStatus = "unsupported"
	SupportConditional SupportStatus = "conditional"
	SupportUnverified  SupportStatus = "unverified"
)

type TransportInfo struct {
	Name     string
	Status   SupportStatus
	Warnings []string
}

type ProviderInfo struct {
	Name string
	// Engine is the upstream engine selected by an auth-backed provider.
	// It is empty for provider "none", where the caller selects the engine.
	Engine     string
	Transports []TransportInfo
}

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
	Provider      string
	Transport     string
	Endpoint      string
	KeyHex        string
	DeviceID      string
	ChannelID     string
	ProviderToken string

	DNS           string
	SOCKSHost     string
	SOCKSPort     int
	SOCKSUser     string
	SOCKSPassword string

	EngineName  string
	EngineURL   string
	EngineToken string

	FailoverRooms []string

	Reconnect bool
	Timeout   time.Duration

	// Metadata is application-level annotation data. It is not forwarded to
	// the OlcRTC Runtime, which has no equivalent configuration field.
	Metadata map[string]string
}

type Session struct {
	ID        string
	State     State
	StartedAt time.Time
	UpdatedAt time.Time
	Error     string
	Warnings  []string
}

type SessionInfo struct {
	ID        string
	State     State
	Transport string
	StartedAt time.Time
	UpdatedAt time.Time
}
