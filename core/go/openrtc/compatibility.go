package openrtc

import "fmt"

func isVideoTransport(transport string) bool {
	switch transport {
	case "vp8channel", "seichannel", "videochannel":
		return true
	default:
		return false
	}
}

// CheckCompatibility checks known provider/transport restrictions.
//
// It returns warnings for configurations that are not guaranteed to work.
// Unknown combinations are left to upstream validation.
func CheckCompatibility(cfg Config) ([]string, error) {
	provider := cfg.Provider
	transport := cfg.Transport

	if provider == "" || transport == "" {
		return nil, fmt.Errorf("%w: provider and transport are required", ErrInvalidConfig)
	}

	switch provider {
	case "dion":
		if transport != "vp8channel" {
			return nil, fmt.Errorf(
				"%w: dion supports only vp8channel, got %q",
				ErrInvalidConfig, transport,
			)
		}

	case "ktalk":
		if transport != "datachannel" {
			return nil, fmt.Errorf(
				"%w: ktalk supports only datachannel, got %q",
				ErrInvalidConfig, transport,
			)
		}
	}

	if isVideoTransport(transport) {
		switch provider {
		case "salutejazz", "max":
			return nil, fmt.Errorf(
				"%w: provider %q engine does not implement VideoTrackCapable",
				ErrInvalidConfig, provider,
			)
		case "none":
			return []string{
				"video transport compatibility depends on the selected direct engine",
			}, nil
		}
	}

	var warnings []string

	if provider != "none" &&
		(cfg.EngineName != "" || cfg.EngineURL != "" || cfg.EngineToken != "") {
		warnings = append(warnings, fmt.Sprintf(
			"engine settings are ignored for provider %q; upstream uses the provider's engine",
			provider,
		))
	}

	switch {
	case provider == "wbstream" && transport == "datachannel":
		warnings = append(warnings,
			"WB Stream DataChannel requires a token with canPublishData=true; guest tokens may not relay data")

	case provider == "mtslink" && transport != "vp8channel" && isVideoTransport(transport):
		warnings = append(warnings,
			"MTS Link documents vp8channel; this video transport is not confirmed by provider documentation")

	case provider == "max" && transport != "datachannel":
		warnings = append(warnings,
			"MAX documentation describes datachannel; this transport is not documented")
	}

	return warnings, nil
}
