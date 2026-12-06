package mobileapi

import (
	"fmt"
	"strings"
	"time"

	"github.com/LeadRider/OpenRTC/core/go/openrtc"
)

// Config is the gomobile-friendly session configuration.
//
// FailoverRooms contains one room per line. Empty lines are ignored.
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

	FailoverRooms string

	Reconnect bool
	TimeoutMS int64
}

// ProbeConfig is the gomobile-friendly isolated diagnostic configuration.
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

	TimeoutMS    int64
	VP8FPS       int
	VP8BatchSize int

	PingURL string
}

func durationFromMillis(milliseconds int64) (time.Duration, error) {
	if milliseconds < 0 {
		return 0, fmt.Errorf("%w: timeout must not be negative", openrtc.ErrInvalidConfig)
	}
	if milliseconds == 0 {
		return 0, nil
	}

	const maxDurationMillis = int64(^uint64(0)>>1) / int64(time.Millisecond)
	if milliseconds > maxDurationMillis {
		return 0, fmt.Errorf("%w: timeout is too large", openrtc.ErrInvalidConfig)
	}

	return time.Duration(milliseconds) * time.Millisecond, nil
}

func splitRooms(value string) []string {
	var rooms []string
	for _, line := range strings.Split(value, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			rooms = append(rooms, line)
		}
	}
	return rooms
}

func (c *Config) openRTC() (openrtc.Config, error) {
	if c == nil {
		return openrtc.Config{}, fmt.Errorf("%w: config is nil", openrtc.ErrInvalidConfig)
	}

	timeout, err := durationFromMillis(c.TimeoutMS)
	if err != nil {
		return openrtc.Config{}, err
	}

	return openrtc.Config{
		Provider:      c.Provider,
		Transport:     c.Transport,
		Endpoint:      c.Endpoint,
		KeyHex:        c.KeyHex,
		DeviceID:      c.DeviceID,
		ChannelID:     c.ChannelID,
		ProviderToken: c.ProviderToken,
		DNS:           c.DNS,
		SOCKSHost:     c.SOCKSHost,
		SOCKSPort:     c.SOCKSPort,
		SOCKSUser:     c.SOCKSUser,
		SOCKSPassword: c.SOCKSPassword,
		EngineName:    c.EngineName,
		EngineURL:     c.EngineURL,
		EngineToken:   c.EngineToken,
		FailoverRooms: splitRooms(c.FailoverRooms),
		Reconnect:     c.Reconnect,
		Timeout:       timeout,
	}, nil
}

func (c *ProbeConfig) openRTC() (openrtc.ProbeConfig, error) {
	if c == nil {
		return openrtc.ProbeConfig{}, fmt.Errorf("%w: probe config is nil", openrtc.ErrInvalidConfig)
	}

	timeout, err := durationFromMillis(c.TimeoutMS)
	if err != nil {
		return openrtc.ProbeConfig{}, err
	}

	return openrtc.ProbeConfig{
		Provider:      c.Provider,
		Transport:     c.Transport,
		Room:          c.Room,
		DeviceID:      c.DeviceID,
		KeyHex:        c.KeyHex,
		ProviderToken: c.ProviderToken,
		ChannelID:     c.ChannelID,
		DNS:           c.DNS,
		SOCKSPort:     c.SOCKSPort,
		Timeout:       timeout,
		VP8FPS:        c.VP8FPS,
		VP8BatchSize:  c.VP8BatchSize,
		PingURL:       c.PingURL,
	}, nil
}
