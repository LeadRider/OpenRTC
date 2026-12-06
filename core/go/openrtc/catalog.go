package openrtc

import (
	"fmt"
	"sort"
	"strings"
)

var providerNames = []string{
	"dion",
	"jitsi",
	"ktalk",
	"max",
	"mtslink",
	"none",
	"salutejazz",
	"telemost",
	"vkcalls",
	"wbstream",
}

// providerEngines mirrors the Engine method of upstream auth providers at
// the pinned olcRTC revision. Provider "none" has no fixed engine.
var providerEngines = map[string]string{
	"dion":       "dion",
	"jitsi":      "jitsi",
	"ktalk":      "jitsi",
	"max":        "max",
	"mtslink":    "mtslink",
	"salutejazz": "salutejazz",
	"telemost":   "goolom",
	"vkcalls":    "vkcalls",
	"wbstream":   "livekit",
}

// AvailableTransports returns transports registered in the current build.
// Registration does not guarantee compatibility with every provider.
func AvailableTransports() []TransportInfo {
	names := buildTransportNames()
	result := make([]TransportInfo, 0, len(names))

	for _, name := range names {
		result = append(result, TransportInfo{
			Name:   name,
			Status: SupportUnverified,
		})
	}

	return result
}

// AvailableProviders returns the providers supported by the mobile API.
func AvailableProviders() []ProviderInfo {
	result := make([]ProviderInfo, 0, len(providerNames))

	for _, name := range providerNames {
		info, _ := buildProviderInfo(name)
		result = append(result, info)
	}

	return result
}

// GetProviderInfo returns information about one known provider.
func GetProviderInfo(name string) (ProviderInfo, error) {
	name = strings.TrimSpace(name)

	info, ok := buildProviderInfo(name)
	if !ok {
		return ProviderInfo{}, fmt.Errorf("%w: %q", ErrProviderNotFound, name)
	}

	return info, nil
}

func buildProviderInfo(name string) (ProviderInfo, bool) {
	found := false
	for _, provider := range providerNames {
		if provider == name {
			found = true
			break
		}
	}

	if !found {
		return ProviderInfo{}, false
	}

	transports := buildTransportNames()
	info := ProviderInfo{
		Name:       name,
		Engine:     providerEngines[name],
		Transports: make([]TransportInfo, 0, len(transports)),
	}

	for _, transport := range transports {
		warnings, err := CheckCompatibility(Config{
			Provider:  name,
			Transport: transport,
		})

		status := SupportUnverified
		if err != nil {
			status = SupportUnsupported
		} else if len(warnings) > 0 {
			status = SupportConditional
		}

		info.Transports = append(info.Transports, TransportInfo{
			Name:     transport,
			Status:   status,
			Warnings: append([]string(nil), warnings...),
		})
	}

	sort.Slice(info.Transports, func(i, j int) bool {
		return info.Transports[i].Name < info.Transports[j].Name
	})

	return info, true
}
