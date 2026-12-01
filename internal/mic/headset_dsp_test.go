package mic

import (
	"math"
	"testing"
)

func stereoBandGain(mode string, str int, amp, hz float64) float64 {
	p := StereoIEMProcessor{Mode: mode, Strength: str, Gain: 1, SmoothDynamics: true}
	const rate = 48000.0
	var last []float32
	for b := 0; b < 80; b++ {
		buf := make([]float32, 960*2)
		for i := 0; i < 960; i++ {
			v := float32(amp * math.Sin(2*math.Pi*hz*float64(b*960+i)/rate))
			buf[i*2] = v
			buf[i*2+1] = v
		}
		p.ProcessStereo(buf)
		if b == 79 {
			last = buf
		}
	}
	var sum float64
	for i := 0; i < len(last); i += 2 {
		sum += float64(last[i]) * float64(last[i])
	}
	outRMS := math.Sqrt(sum / float64(len(last)/2))
	inRMS := amp / math.Sqrt2
	return outRMS / inRMS
}

func TestStereoIEMProcessorJernihTamesBoraxMudAndHarshness(t *testing.T) {
	sub := stereoBandGain("jernih", 75, .10, 20)
	boomy := stereoBandGain("jernih", 75, .10, 115)
	mud := stereoBandGain("jernih", 75, .10, 340)
	mid := stereoBandGain("jernih", 75, .10, 1000)
	pinna := stereoBandGain("jernih", 75, .10, 2650)
	air := stereoBandGain("jernih", 75, .02, 10500)
	t.Logf("IEM jernih: 20Hz %.2fx, 115Hz %.2fx, 340Hz %.2fx, 1kHz %.2fx, 2.65kHz %.2fx, 10.5kHz %.2fx", sub, boomy, mud, mid, pinna, air)
	if sub > .65 {
		t.Fatalf("subsonic rumble not trimmed: %.2fx", sub)
	}
	if boomy > .92 || mud > .90 {
		t.Fatalf("borax bass or mud not trimmed: 115Hz=%.2fx 340Hz=%.2fx", boomy, mud)
	}
	if mid < .94 || mid > 1.03 {
		t.Fatalf("core midrange distorted: 1kHz=%.2fx", mid)
	}
	if pinna > .90 {
		t.Fatalf("IEM pinna harshness not smoothed: 2.65kHz=%.2fx", pinna)
	}
	if air < 1.02 {
		t.Fatalf("IEM air clarity lost: 10.5kHz=%.2fx", air)
	}
}

func TestStereoIEMProcessorPreservesStereoBalance(t *testing.T) {
	p := StereoIEMProcessor{Mode: "jernih", Strength: 80, Gain: 1, SmoothDynamics: true}
	buf := make([]float32, 960*2)
	for i := 0; i < 960; i++ {
		buf[i*2] = float32(0.2 * math.Sin(2*math.Pi*1000*float64(i)/48000))
		buf[i*2+1] = float32(0.05 * math.Sin(2*math.Pi*1000*float64(i)/48000))
	}
	p.ProcessStereo(buf)
	var lEnergy, rEnergy float64
	for i := 480; i < 960; i++ {
		lEnergy += float64(buf[i*2]) * float64(buf[i*2])
		rEnergy += float64(buf[i*2+1]) * float64(buf[i*2+1])
	}
	ratio := math.Sqrt(lEnergy / rEnergy)
	if ratio < 3.7 || ratio > 4.3 {
		t.Fatalf("stereo L/R balance warped: got %.2fx, want ~4.0x", ratio)
	}
}
