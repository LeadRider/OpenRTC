//go:build olcrtc_lean

package openrtc

func buildTransportNames() []string {
	return []string{
		"datachannel",
		"seichannel",
		"vp8channel",
	}
}
