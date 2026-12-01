//go:build windows

package main

import (
	"errors"
	"samar/internal/mic"
	"strings"
	"testing"
	"time"
)

func TestMeterUsesMonotonicDecibelScale(t *testing.T) {
	previous := 0.
	for _, level := range []float64{0, .01, .1, 1, 5, 10, 20, 50, 100, 150} {
		fraction := micMeterFraction(level)
		if fraction < previous || fraction < 0 || fraction > 1 {
			t.Fatalf("invalid fraction %g for %g", fraction, level)
		}
		previous = fraction
	}
	if micMeterFraction(10) < .6 || micMeterFraction(0) != 0 || micMeterFraction(100) != 1 {
		t.Fatal("meter lost speech dynamic range")
	}
}

func TestMicMeterDoesNotKeepWholePanelAnimating(t *testing.T) {
	n := nativeGlassPanel{}
	start := time.Now()
	n.mic.level.set(0, start, true)
	n.mic.level.set(80, start, false)
	if n.advanceMotion(start.Add(time.Second / 120)) {
		t.Fatal("audio meter keeps the full panel animation loop alive")
	}
}
func TestMicPresetAndOutputDropdownIsolation(t *testing.T) {
	n := nativeGlassPanel{micPage: true, motionChecked: true}
	n.mic.config = mic.ApplyPreset(mic.Config{}, 2)
	n.openMicDropdown(5)
	if n.focus != 58 || len(n.micOptions(5)) != len(mic.Presets) {
		t.Fatal("preset selection missing")
	}
	for _, i := range []int{49, 64, 65, 66, 67, 52} {
		if n.controlEnabled(i) {
			t.Fatal("popup leaked clicks")
		}
	}
	n.closeMicDropdown()
	if !n.controlEnabled(69) {
		t.Fatal("auto voice control unreachable")
	}
	n.mic.config.MonitorVolume = 70
	n.openMicDropdown(7)
	if n.micSelected(7) != 2 || !n.controlEnabled(58) || n.controlEnabled(68) {
		t.Fatal("monitor volume dropdown mismatch")
	}
	n.closeMicDropdown()
	for _, removed := range []int{52, 53, 66, 67} {
		if n.controlEnabled(removed) {
			t.Fatalf("removed control %d remains interactive", removed)
		}
	}
	if len(n.micOptions(6)) != 0 {
		t.Fatal("removed output picker still available")
	}
	if !n.controlEnabled(54) || !n.controlEnabled(65) || !n.controlEnabled(70) {
		t.Fatal("new controls unreachable")
	}
	n.mic.details = true
	if n.controlEnabled(54) || n.controlEnabled(65) || n.controlEnabled(66) || n.controlEnabled(67) || n.controlEnabled(69) {
		t.Fatal("hidden controls active")
	}
}

func TestAutomaticPresetIsVisibleOnItsSelectedPage(t *testing.T) {
	n := nativeGlassPanel{micPage: true, motionChecked: true}
	n.mic.config = mic.ApplyPreset(n.mic.config, 6)
	n.openMicDropdown(5)
	if n.mic.offset != 0 || !n.controlEnabled(56) || !n.controlEnabled(63) {
		t.Fatal("preset menu should show scrollable options")
	}
}

func TestSeventhPresetSelectionAndLiveControl(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	n := nativeGlassPanel{micPage: true, motionChecked: true}
	n.mic.config = mic.ApplyPreset(mic.Config{}, 0)
	n.openMicDropdown(5)
	n.selectMicOption(7) // scroll to page 2
	n.selectMicOption(4) // 7th preset (offset 2 + row 4 = index 6)
	if mic.PresetIndex(n.mic.config) != 6 || n.mic.dropdown != 0 {
		t.Fatal("seventh preset did not select/close")
	}
	if !n.controlEnabled(70) {
		t.Fatal("self-monitor control unreachable")
	}
	n.mic.config.Monitor = true
	for _, v := range n.monitorChoices() {
		if v > 50 {
			t.Fatal("live volume exposes excessive preview gain")
		}
	}
	n.mic.details = true
	if n.controlEnabled(70) {
		t.Fatal("self-monitor hit target active behind details")
	}
}

func TestVirtualRouteControlIsRemoved(t *testing.T) {
	n := nativeGlassPanel{micPage: true, motionChecked: true}
	if n.controlEnabled(71) {
		t.Fatal("removed virtual microphone route control still enabled")
	}
	if got := n.controlAt(testContentX(110), 420); got == 71 {
		t.Fatalf("removed virtual route hit target still active: %d", got)
	}
}

func TestHeadsetCharacterAndAutoPill(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	n := nativeGlassPanel{micPage: true, motionChecked: true}
	n.mic.config = mic.Config{Deep: true, InputGain: 150, NoiseReduction: 95, MonitorVolume: 85}
	if !n.micAction(812) {
		t.Fatal("auto pill action failed")
	}
	if n.mic.config.Deep || !n.mic.config.SmartVoice || !n.mic.config.HeadsetAuto || n.mic.config.NoiseReduction != 70 || n.mic.config.InputGain != 100 || n.mic.config.MonitorVolume != 50 {
		t.Fatalf("auto pill did not apply headset-safe tuning: %+v", n.mic.config)
	}
	n.openMicDropdown(2)
	if n.micSelected(2) != 1 || len(n.micOptions(2)) != 3 {
		t.Fatalf("headset character option missing: selected=%d opts=%v", n.micSelected(2), n.micOptions(2))
	}
	n.selectMicOption(0)
	if n.mic.config.HeadsetAuto || n.mic.config.Deep {
		t.Fatalf("Natural character did not clear HeadsetAuto/Deep: %+v", n.mic.config)
	}
	n.openMicDropdown(2)
	n.selectMicOption(1)
	if !n.mic.config.HeadsetAuto || n.mic.config.Deep {
		t.Fatalf("Headset jernih character did not set HeadsetAuto: %+v", n.mic.config)
	}
	n.openMicDropdown(2)
	n.selectMicOption(2)
	if !n.mic.config.Deep {
		t.Fatalf("Bass character did not set Deep: %+v", n.mic.config)
	}
}

func TestOutputIEMTabControlsAndDropdowns(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	n := nativeGlassPanel{preview: true, micPage: true, motionChecked: true}
	n.mic.loaded = true
	n.mic.headsetOuts = []mic.Device{{ID: 1, Name: "Speakers (5- Rexus Xora-II Micr"}}
	n.mic.headset = mic.HeadsetConfig{Target: "Speakers (5- Rexus Xora-II Micr", Mode: "jernih", Strength: 75, Volume: 100, AutoDefault: true}
	n.layoutMicControls()
	if !n.controlEnabled(73) || n.controlEnabled(74) || n.controlEnabled(79) {
		t.Fatal("Output IEM controls leaked into Mic tab")
	}
	if !n.micAction(815) || !n.mic.headsetTab {
		t.Fatal("did not switch to Output IEM tab")
	}
	n.layoutMicControls()
	if !n.controlEnabled(73) || !n.controlEnabled(74) || !n.controlEnabled(75) || !n.controlEnabled(76) || !n.controlEnabled(77) || !n.controlEnabled(78) || !n.controlEnabled(79) {
		t.Fatal("Output IEM controls unreachable")
	}
	if n.controlEnabled(49) || n.controlEnabled(54) || n.controlEnabled(65) || n.controlEnabled(70) {
		t.Fatal("Mic controls leaked into Output IEM tab")
	}
	n.openMicDropdown(9)
	if n.micSelected(9) != 0 || len(n.micOptions(9)) != 4 {
		t.Fatalf("IEM mode dropdown mismatch: selected=%d opts=%v", n.micSelected(9), n.micOptions(9))
	}
	n.selectMicOption(2)
	if n.mic.headset.Mode != "warm" || n.mic.dropdown != 0 {
		t.Fatalf("IEM mode selection failed: %+v", n.mic.headset)
	}
	n.openMicDropdown(10)
	n.selectMicOption(2)
	if n.mic.headset.Strength != 90 {
		t.Fatalf("IEM strength selection failed: %d", n.mic.headset.Strength)
	}
	n.openMicDropdown(11)
	n.selectMicOption(1)
	if n.mic.headset.Volume != 85 {
		t.Fatalf("IEM volume selection failed: %d", n.mic.headset.Volume)
	}
}

func TestApplyHeadsetInstallUpdatesState(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	n := nativeGlassPanel{preview: true, micPage: true, motionChecked: true}
	ch := make(chan error, 1)
	ch <- errors.New("izin UAC dibatalkan")
	n.mic.headsetBusy = true
	n.mic.headsetInstallCh = ch
	if !n.applyHeadsetInstall() {
		t.Fatal("expected install error result to be consumed")
	}
	if n.mic.headsetBusy || n.mic.headsetInstallCh != nil || !strings.Contains(n.mic.headsetMsg, "UAC") {
		t.Fatalf("unexpected state after install error: busy=%v ch=%v msg=%q", n.mic.headsetBusy, n.mic.headsetInstallCh, n.mic.headsetMsg)
	}

	ch2 := make(chan error, 1)
	ch2 <- nil
	n.mic.headsetBusy = true
	n.mic.headsetInstallCh = ch2
	if !n.applyHeadsetInstall() {
		t.Fatal("expected install completion result to be consumed")
	}
	if n.mic.headsetBusy || n.mic.headsetInstallCh != nil || n.mic.headsetMsg == "" {
		t.Fatalf("unexpected state after install completion: busy=%v ch=%v msg=%q", n.mic.headsetBusy, n.mic.headsetInstallCh, n.mic.headsetMsg)
	}
}
