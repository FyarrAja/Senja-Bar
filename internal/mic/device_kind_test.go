package mic

import "testing"

func TestDeviceKindHonestFallback(t *testing.T) {
	for _, c := range []struct {
		name  string
		input bool
		want  string
	}{
		{"Microphone (Rexus Xora-II)", true, "mic"},
		{"Headset Microphone", true, "headset"},
		{"Speakers (Realtek)", false, "speaker"},
		{"Microphone (Voicemod)", true, "virtual"},
		{"Senja Microphone (VB-Audio Virt", true, "virtual"},
		{"Virtual Headset", true, "virtual"},
		{"Headphones (Polaris)", false, "headset"},
		{"Unknown endpoint", false, "output"},
	} {
		if got := DeviceKind(c.name, c.input); got != c.want {
			t.Fatalf("%s: %s", c.name, got)
		}
	}
}

func TestVirtualCaptureCannotStartSenjaMic(t *testing.T) {
	_, err := startSessionWithConfig(Device{ID: 1, Name: "Senja Microphone (VB-Audio Virt"}, nil, false, -38, false, nil)
	if err == nil {
		t.Fatal("virtual capture source accepted; may create an audio loop")
	}
}

func TestIsHeadsetDeviceExcludesVirtual(t *testing.T) {
	for _, c := range []struct {
		name string
		want bool
	}{
		{"Microphone (Rexus Xora-II)", true},
		{"Headset Microphone (Realtek)", true},
		{"Microphone (HyperX Cloud II)", true},
		{"Logitech G435 Wireless", true},
		{"Headphones (Polaris)", true},
		{"Senja Microphone (VB-Audio Virt", false},
		{"Virtual Headset", false},
		{"CABLE Output (VB-Audio Virtual", false},
		{"Microphone (Voicemod)", false},
		{"USB Condenser Mic", false},
	} {
		if got := IsHeadsetDevice(c.name); got != c.want {
			t.Fatalf("IsHeadsetDevice(%q) = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestPickDefaultInputPrefersPhysicalHeadset(t *testing.T) {
	virtualRexus := []Device{
		{ID: 0, Name: "Virtual Rexus Cable"},
		{ID: 1, Name: "Microphone (HyperX Cloud II)"},
		{ID: 2, Name: "USB Mic"},
	}
	if got := PickDefaultInput(virtualRexus); got != "Microphone (HyperX Cloud II)" {
		t.Fatalf("PickDefaultInput = %q, want HyperX headset", got)
	}
	physicalOnly := []Device{
		{ID: 0, Name: "CABLE Output (VB-Audio Virtual"},
		{ID: 1, Name: "USB Condenser Mic"},
	}
	if got := PickDefaultInput(physicalOnly); got != "USB Condenser Mic" {
		t.Fatalf("PickDefaultInput = %q, want physical mic", got)
	}
	withRexus := []Device{
		{ID: 0, Name: "Microphone (HyperX Cloud II)"},
		{ID: 1, Name: "Microphone (Rexus Xora-II)"},
	}
	if got := PickDefaultInput(withRexus); got != "Microphone (Rexus Xora-II)" {
		t.Fatalf("PickDefaultInput = %q, want Rexus", got)
	}
}

func TestApplyHeadsetAutoKeepsCalmNaturalBounds(t *testing.T) {
	over := Config{Deep: true, InputGain: 150, NoiseReduction: 95, MonitorVolume: 100, SmartVoice: false, HeadsetAuto: false, NeuralSuppression: false}
	got := ApplyHeadsetAuto(over)
	if got.Deep || !got.SmartVoice || !got.HeadsetAuto || !got.NeuralSuppression {
		t.Fatalf("headset auto flags not normalized: %+v", got)
	}
	if got.InputGain != 100 || got.NoiseReduction != 70 || got.MonitorVolume != 50 {
		t.Fatalf("headset auto bounds not normalized: %+v", got)
	}
	balanced := Config{InputGain: 100, NoiseReduction: 75, MonitorVolume: 35}
	got2 := ApplyHeadsetAuto(balanced)
	if got2.InputGain != 100 || got2.NoiseReduction != 75 || got2.MonitorVolume != 35 {
		t.Fatalf("balanced headset values overwritten: %+v", got2)
	}
}
