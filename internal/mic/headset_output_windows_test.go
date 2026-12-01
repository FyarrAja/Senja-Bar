//go:build windows

package mic

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestVirtualOutputBusExcludesMicCable(t *testing.T) {
	devices := []Device{
		{ID: 0, Name: "CABLE Input (VB-Audio Virtual C"},
		{ID: 1, Name: "CABLE In 16ch (VB-Audio Virtual"},
		{ID: 2, Name: "Speakers (5- Rexus Xora-II Micr"},
		{ID: 3, Name: "Speakers (Realtek(R) Audio)"},
	}
	if _, ok := VirtualOutputBusFrom(devices); ok {
		t.Fatal("mic VB-CABLE Input must never be picked as IEM output bus")
	}
	withHiFi := append(devices, Device{ID: 4, Name: "Hi-Fi Cable Input (VB-Audio Hi-"})
	bus, ok := VirtualOutputBusFrom(withHiFi)
	if !ok || bus.ID != 4 {
		t.Fatalf("got bus=%+v ok=%v, want Hi-Fi Cable Input", bus, ok)
	}
}

func TestPhysicalHeadsetOutputSkipsAllVirtualBuses(t *testing.T) {
	devices := []Device{
		{ID: 0, Name: "CABLE Input (VB-Audio Virtual C"},
		{ID: 1, Name: "Hi-Fi Cable Input (VB-Audio Hi-"},
		{ID: 2, Name: "Speakers (Realtek(R) Audio)"},
		{ID: 3, Name: "Speakers (5- Rexus Xora-II Micr"},
	}
	got, ok := PhysicalHeadsetOutputFrom(devices)
	if !ok || got.ID != 3 {
		t.Fatalf("got=%+v ok=%v, want Rexus physical output", got, ok)
	}
	noRexus := []Device{
		{ID: 0, Name: "Hi-Fi Cable Input (VB-Audio Hi-"},
		{ID: 1, Name: "Headphones (Polaris)"},
		{ID: 2, Name: "Speakers (Realtek(R) Audio)"},
	}
	got2, ok2 := PhysicalHeadsetOutputFrom(noRexus)
	if !ok2 || got2.ID != 1 {
		t.Fatalf("got2=%+v ok2=%v, want Polaris headset", got2, ok2)
	}
}

func TestStereoResampler44100To48000(t *testing.T) {
	var r stereoResampler
	src := make([]float32, 441*2)
	for i := 0; i < 441; i++ {
		src[i*2] = 0.25
		src[i*2+1] = -0.25
	}
	out := r.convert(src, 44100, 48000, nil)
	if len(out) < 470*2 || len(out) > 490*2 {
		t.Fatalf("unexpected resampled frame count: %d", len(out)/2)
	}
	if out[10] < 0.24 || out[11] > -0.24 {
		t.Fatalf("resampled DC distorted: L=%g R=%g", out[10], out[11])
	}
}

func TestDefaultPlaybackEndpointCOM(t *testing.T) {
	if os.Getenv("SENJA_NATIVE_INTEGRATION") != "1" {
		t.Skip("read-only Windows COM check")
	}
	id, err := DefaultPlaybackEndpointID()
	if err != nil || id == "" {
		t.Fatalf("DefaultPlaybackEndpointID failed: id=%q err=%v", id, err)
	}
	t.Logf("Default playback ID: %s", id)
	if err := SetDefaultPlaybackEndpointID(id); err != nil {
		t.Fatalf("SetDefaultPlaybackEndpointID failed: %v", err)
	}
}

func TestIsMicVirtualCablePlaybackMatches16chAndInputOnly(t *testing.T) {
	for _, name := range []string{
		"CABLE In 16ch (VB-Audio Virtual Cable)",
		"CABLE Input (VB-Audio Virtual Cable)",
		"CABLE Input (VB-Audio Virtual C",
	} {
		if !isMicVirtualCablePlayback(name) {
			t.Fatalf("expected %q to be detected as mic virtual cable playback", name)
		}
	}
	for _, safe := range []string{
		"Hi-Fi Cable Input (VB-Audio Hi-Fi Cable)",
		"Speakers (5- Rexus Xora-II Micr",
		"Speakers (Rexus Xora-II Microphone)",
		"Speakers (Realtek(R) Audio)",
	} {
		if isMicVirtualCablePlayback(safe) {
			t.Fatalf("did not expect %q to be classified as mic virtual cable", safe)
		}
	}
}


func TestVirtualOutputBusSelectsVoicemeeterAndSkipsMicCable(t *testing.T) {
	devices := []Device{
		{ID: 0, Name: "CABLE Input (VB-Audio Virtual Cable)"},
		{ID: 1, Name: "VoiceMeeter Input (VB-Audio VoiceMeeter VAIO)"},
		{ID: 2, Name: "VoiceMeeter Aux Input (VB-Audio VoiceMeeter AUX VAIO)"},
		{ID: 3, Name: "Speakers (5- Rexus Xora-II Micr"},
	}
	for _, vm := range []string{devices[1].Name, devices[2].Name} {
		if isMicVirtualCablePlayback(vm) {
			t.Fatalf("voicemeeter endpoint %q misclassified as mic cable", vm)
		}
		if !isAnyVirtualPlayback(vm) {
			t.Fatalf("voicemeeter endpoint %q must be excluded from physical outputs", vm)
		}
	}
	bus, ok := VirtualOutputBusFrom(devices)
	if !ok || bus.ID != 1 {
		t.Fatalf("got bus=%+v ok=%v, want VoiceMeeter Input", bus, ok)
	}
	phys, pok := PhysicalHeadsetOutputFrom(devices)
	if !pok || phys.ID != 3 {
		t.Fatalf("got phys=%+v ok=%v, want Rexus physical output", phys, pok)
	}
}

func TestExtractInstallerExeHandlesOver20MiB(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("voicemeetersetup.exe")
	if err != nil {
		t.Fatal(err)
	}
	const size = (22 << 20) + 123
	if _, err := w.Write(bytes.Repeat([]byte{'M'}, size)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	exePath, err := extractInstallerExe(buf.Bytes(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(exePath) != "voicemeetersetup.exe" {
		t.Fatalf("unexpected extracted name: %s", exePath)
	}
	info, err := os.Stat(exePath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != size {
		t.Fatalf("extracted installer truncated: got %d want %d", info.Size(), size)
	}
}
