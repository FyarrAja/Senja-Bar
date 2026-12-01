package mic

import "strings"

// WinMM supplies endpoint names rather than form factors. Prefer explicit names
// and retain an honest generic fallback instead of inventing hardware identity.
func DeviceKind(name string, input bool) string {
	s := strings.ToLower(name)
	for _, word := range []string{"voicemod", "virtual", "vb-audio", "cable", "stereo mix", "stereomix"} {
		if strings.Contains(s, word) {
			return "virtual"
		}
	}
	for _, word := range []string{"headset", "headphone", "earphone", "hands-free", "handsfree", "polaris"} {
		if strings.Contains(s, word) {
			return "headset"
		}
	}
	if strings.Contains(s, "speaker") || strings.Contains(s, "loudspeaker") {
		return "speaker"
	}
	if input {
		return "mic"
	}
	return "output"
}

// IsHeadsetDevice identifies physical headset/earphone endpoints while excluding
// virtual audio cables so automatic headset tuning never targets loopback drivers.
func IsHeadsetDevice(name string) bool {
	if DeviceKind(name, true) == "virtual" {
		return false
	}
	if DeviceKind(name, true) == "headset" {
		return true
	}
	s := strings.ToLower(name)
	for _, word := range []string{
		"rexus", "hyperx", "logitech", "razer", "steelseries", "fantech",
		"corsair", "arctis", "kraken", "blackshark", "barracuda", "cloud",
		"sennheiser", "audio-technica", "jbl", "earbud", "tws", "buds",
		"airpods", "bluetooth",
	} {
		if strings.Contains(s, word) {
			return true
		}
	}
	return false
}
