package mic

import (
	"math"
	"math/rand"
	"testing"
)

func TestFilteredUnvoicedSoundsStayAudible(t *testing.T) {
	p := Processor{GateDB: -38, SmartVoice: true, Neural: true, Filtered: true, SpeechProbability: .9}
	for i := 0; i < 15; i++ {
		tone(&p, .08, 180)
	}
	p.SpeechProbability = 0
	random := rand.New(rand.NewSource(42))
	var tail float64
	for block := 0; block < 90; block++ {
		frame := make([]int16, 480)
		for i := range frame {
			frame[i] = int16(.026 * 32767 * random.NormFloat64())
		}
		p.Process(frame)
		if block >= 70 {
			for _, sample := range frame {
				tail += float64(sample) * float64(sample)
			}
		}
	}
	if rms := math.Sqrt(tail/(20*480)) / 32768; rms < .01 {
		t.Fatalf("sustained sibilant/cough tail cut: %.4f", rms)
	}
}

func TestFilteredTypingDoesNotHoldGateOpen(t *testing.T) {
	p := Processor{GateDB: -38, SmartVoice: true, Neural: true, Filtered: true, SpeechProbability: .9}
	for i := 0; i < 15; i++ {
		tone(&p, .08, 180)
	}
	p.SpeechProbability = 0
	var tail float64
	for block := 0; block < 90; block++ {
		frame := make([]int16, 480)
		if block%10 == 0 {
			for i := 0; i < 80; i++ {
				frame[i] = int16(.1 * 32767 * math.Exp(-float64(i)/15))
			}
		}
		p.Process(frame)
		if block >= 70 {
			for _, sample := range frame {
				tail += float64(sample) * float64(sample)
			}
		}
	}
	if rms := math.Sqrt(tail/(20*480)) / 32768; rms > .002 {
		t.Fatalf("typing held gate open: %.4f", rms)
	}
}

func TestFilteredLaughterKeepsGateOpen(t *testing.T) {
	p := Processor{GateDB: -38, SmartVoice: true, Neural: true, Filtered: true}
	var tail float64
	for block := 0; block < 80; block++ {
		frame := make([]int16, 480)
		if block%20 < 15 {
			for i := range frame {
				frame[i] = int16(.06 * 32767 * math.Sin(2*math.Pi*180*float64(block*480+i)/48000))
			}
		}
		p.Process(frame)
		if block >= 60 && block%20 < 15 {
			for _, sample := range frame {
				tail += float64(sample) * float64(sample)
			}
		}
	}
	if rms := math.Sqrt(tail/(15*480)) / 32768; rms < .02 {
		t.Fatalf("tonal laugh cut: %.4f", rms)
	}
}

func TestFilteredFanDoesNotOpenGate(t *testing.T) {
	for _, hz := range []float64{110, 160} {
		p := Processor{GateDB: -38, SmartVoice: true, Neural: true, Filtered: true}
		p.SpeechProbability = .9
		for block := 0; block < 15; block++ {
			tone(&p, .08, 180)
		}
		p.SpeechProbability = 0
		var tail float64
		for block := 0; block < 90; block++ {
			frame := make([]int16, 480)
			for i := range frame {
				frame[i] = int16(.016 * 32767 * math.Sin(2*math.Pi*hz*float64(block*480+i)/48000))
			}
			p.Process(frame)
			if block >= 70 {
				for _, sample := range frame {
					tail += float64(sample) * float64(sample)
				}
			}
		}
		if rms := math.Sqrt(tail/(20*480)) / 32768; rms > .002 {
			t.Fatalf("%.0f Hz fan opened gate: %.4f", hz, rms)
		}
	}
}

func TestQuietNeuralSyllablesSurviveUncertainVAD(t *testing.T) {
	p := Processor{GateDB: -38, SmartVoice: true, Neural: true, SpeechProbability: .04}
	if rms := tone(&p, .008, 180); rms < .005 {
		t.Fatalf("quiet voiced signal chopped: %g", rms)
	}
	p.SpeechProbability = 0
	shortGap := make([]int16, 4800)
	p.Process(shortGap)
	if p.gain < .99 {
		t.Fatalf("short VAD dropout closed gate: %g", p.gain)
	}
}

func TestFilteredQuietPhraseSurvivesVADGap(t *testing.T) {
	p := Processor{GateDB: -38, SmartVoice: true, Neural: true, Filtered: true, SpeechProbability: .9}
	frame := func(amplitude float64, block int) float64 {
		pcm := make([]int16, 480)
		for i := range pcm {
			pcm[i] = int16(amplitude * 32767 * math.Sin(2*math.Pi*180*float64(block*480+i)/48000))
		}
		p.Process(pcm)
		var energy float64
		for _, sample := range pcm {
			energy += float64(sample) * float64(sample)
		}
		return math.Sqrt(energy/480) / 32768
	}
	for i := 0; i < 20; i++ {
		frame(.08, i)
	}
	p.SpeechProbability = 0
	var tail float64
	for i := 20; i < 60; i++ {
		tail = frame(.008, i)
	}
	if tail < .005 {
		t.Fatalf("quiet phrase after 400ms VAD gap was cut: %.4f", tail)
	}
}

func TestFilteredMissedLaughIsNotSilenced(t *testing.T) {
	p := Processor{GateDB: -38, SmartVoice: true, Neural: true, Filtered: true, SpeechProbability: .9}
	for i := 0; i < 20; i++ {
		pcm := make([]int16, 480)
		for j := range pcm {
			pcm[j] = int16(.08 * 32767 * math.Sin(2*math.Pi*180*float64(i*480+j)/48000))
		}
		p.Process(pcm)
	}
	p.SpeechProbability = 0
	for i := 0; i < 120; i++ {
		p.Process(make([]int16, 480))
	}
	var energy float64
	for i := 0; i < 10; i++ {
		pcm := make([]int16, 480)
		for j := range pcm {
			pcm[j] = int16(.02 * 32767 * math.Sin(2*math.Pi*180*float64(i*480+j)/48000))
		}
		p.Process(pcm)
		for _, sample := range pcm {
			energy += float64(sample) * float64(sample)
		}
	}
	if rms := math.Sqrt(energy/(10*480)) / 32768; rms < .001 {
		t.Fatalf("quiet laugh with missed VAD was nearly silenced: %.4f", rms)
	}
}

func TestNeuralAutoClosesResidualNoiseAfterSpeech(t *testing.T) {
	p := Processor{GateDB: -38, SmartVoice: true, Neural: true, SpeechProbability: .9}
	for block := 0; block < 30; block++ {
		tone(&p, .1, 180)
	}
	p.SpeechProbability = 0
	var residual float64
	for block := 0; block < 350; block++ {
		residual = tone(&p, .02, 1000)
	}
	if residual > .001 {
		t.Fatalf("long noise-only tail remains audible: RMS=%g", residual)
	}
}

func TestSingleFalseSpeechFrameDoesNotOpenGateForKeyboard(t *testing.T) {
	p := Processor{GateDB: -38, SmartVoice: true, Neural: true}
	for i := 0; i < 300; i++ {
		p.Process(make([]int16, 480))
	}
	p.SpeechProbability = .9 // one RNNoise false positive on an isolated key click
	click := make([]int16, 480)
	for i := range click {
		click[i] = int16(.025 * 32767 * math.Sin(2*math.Pi*1500*float64(i)/48000))
	}
	p.Process(click)
	var energy float64
	for _, sample := range click {
		energy += float64(sample) * float64(sample)
	}
	if rms := math.Sqrt(energy/float64(len(click))) / 32768; rms > .003 {
		t.Fatalf("one-frame keyboard false positive opened voice gate: RMS=%g", rms)
	}
}

func TestConfirmedNeuralSpeechOpensGatePromptly(t *testing.T) {
	p := Processor{GateDB: -38, SmartVoice: true, Neural: true, SpeechProbability: .9}
	for frame := 0; frame < 2; frame++ {
		voice := make([]int16, 480)
		for i := range voice {
			voice[i] = int16(.08 * 32767 * math.Sin(2*math.Pi*180*float64(frame*480+i)/48000))
		}
		p.Process(voice)
	}
	if p.gain < .95 {
		t.Fatalf("confirmed voice did not open promptly: gain=%g", p.gain)
	}
}

func TestDeepBodyDoesNotLiftRumbleAsMuchAsVoice(t *testing.T) {
	ratio := func(hz float64) float64 {
		return tone(&Processor{GateDB: -60, Deep: true}, .08, hz) / tone(&Processor{GateDB: -60}, .08, hz)
	}
	if voice, rumble := ratio(180), ratio(35); voice < 1.10 || voice <= rumble {
		t.Fatalf("voice body=%g rumble=%g", voice, rumble)
	}
}

func TestBassProfileAddsBodyWithoutRumbleOrHiss(t *testing.T) {
	for _, smart := range []bool{false, true} {
		ratio := func(hz float64) float64 {
			bass := tone(&Processor{GateDB: -60, Deep: true, Neural: true, SmartVoice: smart, SpeechProbability: .9}, .08, hz)
			natural := tone(&Processor{GateDB: -60, Neural: true, SmartVoice: smart, SpeechProbability: .9}, .08, hz)
			return bass / natural
		}
		body, higherBody, rumble, mud, nasal, hiss, air := ratio(150), ratio(180), ratio(35), ratio(500), ratio(2500), ratio(3500), ratio(8000)
		t.Logf("Bass auto=%v: 150Hz %.2fx, 180Hz %.2fx, 35Hz %.2fx, 500Hz %.2fx, 2500Hz %.2fx, 3500Hz %.2fx, 8000Hz %.2fx", smart, body, higherBody, rumble, mud, nasal, hiss, air)
		if body < 1.25 || higherBody < 1.10 || rumble > 1.15 || mud > 1.2 || nasal > 1 || hiss > 1 || air < .97 {
			t.Fatalf("Bass auto=%v is weak or lifts rumble/mud/hiss", smart)
		}
	}
}

func TestDeepProfileKeepsVoiceClearWithoutExcessWeight(t *testing.T) {
	ratio := func(hz float64) float64 {
		deep := tone(&Processor{GateDB: -60, Deep: true, Neural: true, SmartVoice: true, SpeechProbability: .9}, .08, hz)
		natural := tone(&Processor{GateDB: -60, Neural: true, SmartVoice: true, SpeechProbability: .9}, .08, hz)
		return deep / natural
	}
	body, clarity, air := ratio(150), ratio(3500), ratio(8000)
	if body < 1.25 || body > 1.35 || clarity < .94 || air < .97 {
		t.Fatalf("deep profile too heavy or dull: body %.2f clarity %.2f air %.2f", body, clarity, air)
	}
}

func TestVoiceCompressorOnlyReducesLoudPeaks(t *testing.T) {
	p := Processor{GateDB: -38, SmartVoice: true, Neural: true, SpeechProbability: .9, Deep: true}
	render := func(amplitude float64) {
		for b := 0; b < 150; b++ {
			s := make([]int16, 480)
			for i := range s {
				s[i] = int16(amplitude * 32767 * math.Sin(2*math.Pi*180*float64(b*480+i)/48000))
			}
			p.Process(s)
		}
	}
	render(.5)
	if p.compressionGain >= .95 || p.compressionGain <= 0 {
		t.Fatalf("loud compression=%g", p.compressionGain)
	}
	render(.02)
	if p.compressionGain < .99 || p.compressionGain > 1.000001 {
		t.Fatalf("quiet recovery=%g", p.compressionGain)
	}
	silence := make([]int16, 48000)
	p.Process(silence)
	for _, s := range silence[len(silence)-480:] {
		if s != 0 {
			t.Fatal("tone leaves delayed voice in silence")
		}
	}
}

func TestFilteredIdleRoomNoiseDoesNotLeakToDiscord(t *testing.T) {
	p := Processor{GateDB: -38, SmartVoice: true, Neural: true, Filtered: true, Deep: true, InputGain: 1.05}
	random := rand.New(rand.NewSource(99))
	// Let adaptive quiet floor settle on subtle idle room/fan residual.
	for block := 0; block < 80; block++ {
		frame := make([]int16, 480)
		for i := range frame {
			frame[i] = int16((.004*math.Sin(2*math.Pi*120*float64(block*480+i)/48000) + .002*random.NormFloat64()) * 32767)
		}
		p.SpeechProbability = 0
		if block%15 == 0 {
			p.SpeechProbability = .10
		}
		p.Process(frame)
	}
	var energy float64
	for block := 0; block < 40; block++ {
		frame := make([]int16, 480)
		for i := range frame {
			frame[i] = int16((.004*math.Sin(2*math.Pi*120*float64(block*480+i)/48000) + .002*random.NormFloat64()) * 32767)
		}
		p.SpeechProbability = 0
		if block%10 == 0 {
			p.SpeechProbability = .12
		}
		p.Process(frame)
		for _, sample := range frame {
			energy += float64(sample) * float64(sample)
		}
	}
	if rms := math.Sqrt(energy/(40*480)) / 32768; rms > .00005 {
		t.Fatalf("idle residual leaked past AI gate: RMS=%g", rms)
	}
}
func TestFanPlusTypingAndMouseClicksStaySilent(t *testing.T) {
	p := Processor{GateDB: -38, SmartVoice: true, Neural: true, Filtered: true, Deep: true, InputGain: 1.05}
	random := rand.New(rand.NewSource(77))
	// Warm up on fan (55Hz buffeting + 120Hz hum) + intermittent keyboard/mouse spikes.
	for block := 0; block < 100; block++ {
		frame := make([]int16, 480)
		for i := range frame {
			fan := .018*math.Sin(2*math.Pi*55*float64(block*480+i)/48000) + .005*math.Sin(2*math.Pi*120*float64(block*480+i)/48000)
			click := 0.
			if block%8 == 0 && i < 120 {
				click = .04 * random.NormFloat64() * math.Exp(-float64(i)/25)
			}
			frame[i] = int16(max(-.99, min(.99, fan+click+.002*random.NormFloat64())) * 32767)
		}
		p.SpeechProbability = 0
		if block%8 == 0 {
			p.SpeechProbability = .22
		}
		p.Process(frame)
	}
	var energy float64
	for block := 0; block < 80; block++ {
		frame := make([]int16, 480)
		for i := range frame {
			fan := .018*math.Sin(2*math.Pi*55*float64(block*480+i)/48000) + .005*math.Sin(2*math.Pi*120*float64(block*480+i)/48000)
			click := 0.
			if block%6 == 0 && i < 120 {
				click = .04 * random.NormFloat64() * math.Exp(-float64(i)/25)
			}
			frame[i] = int16(max(-.99, min(.99, fan+click+.002*random.NormFloat64())) * 32767)
		}
		p.SpeechProbability = 0
		if block%6 == 0 {
			p.SpeechProbability = .25
		}
		p.Process(frame)
		for _, sample := range frame {
			energy += float64(sample) * float64(sample)
		}
	}
	if rms := math.Sqrt(energy/(80*480)) / 32768; rms > .00005 {
		t.Fatalf("fan + keyboard/mouse clicks opened gate: RMS=%g", rms)
	}
}

func TestFilteredSoftSpeechOpensWithinTwentyMilliseconds(t *testing.T) {
	p := Processor{GateDB: -38, SmartVoice: true, Neural: true, Filtered: true, Deep: true, InputGain: 1.05}
	var outputEnergy float64
	for block := 0; block < 2; block++ {
		frame := make([]int16, 480)
		for i := range frame {
			sample := .008 * math.Sin(2*math.Pi*190*float64(block*480+i)/48000)
			frame[i] = int16(sample * 32767)
		}
		p.SpeechProbability = .22
		p.Process(frame)
		if block == 1 {
			for _, sample := range frame {
				outputEnergy += float64(sample) * float64(sample)
			}
		}
	}
	if rms := math.Sqrt(outputEnergy/480) / 32768; rms < .002 {
		t.Fatalf("soft speech remained gated after 20 ms: RMS=%g", rms)
	}
}

func TestSoftSpokenLevelIsNotOverdriven(t *testing.T) {
	const amp = .08
	inRMS := amp / math.Sqrt2
	outRMS := tone(&Processor{GateDB: -38, SmartVoice: true, Neural: true, Filtered: true, Deep: true, InputGain: 1.05, SpeechProbability: .9}, amp, 1000)
	gain := outRMS / inRMS
	if gain > 1.25 {
		t.Fatalf("voice gain too loud/aggressive for soft-spoken delivery: %.3fx", gain)
	}
	if gain < .95 {
		t.Fatalf("voice gain too weak: %.3fx", gain)
	}
}

func TestNormalVoiceHasNoTanhHarmonicDistortion(t *testing.T) {
	p := Processor{GateDB: -60, SmartVoice: true, Neural: true, SpeechProbability: .9}
	const rate = 48000.0
	const hz = 1000.0
	const amp = .20
	var last []int16
	for block := 0; block < 120; block++ {
		frame := make([]int16, 960)
		for i := range frame {
			frame[i] = int16(amp * 32767 * math.Sin(2*math.Pi*hz*float64(block*960+i)/rate))
		}
		p.Process(frame)
		if block == 119 {
			last = frame
		}
	}
	proj := func(freq float64) float64 {
		var re, im float64
		for i, s := range last {
			ang := 2 * math.Pi * freq * float64(i) / rate
			v := float64(s) / 32768
			re += v * math.Cos(ang)
			im += v * math.Sin(ang)
		}
		return math.Hypot(re, im)
	}
	f1, f3 := proj(1000), proj(3000)
	thd3 := f3 / max(1e-9, f1)
	if thd3 > .001 {
		t.Fatalf("normal speech has excess 3rd-harmonic saturation: %.4f%%", thd3*100)
	}
}

func TestDeepProfileSmoothsHarshPresenceWithoutDullingAir(t *testing.T) {
	ratio := func(hz float64) float64 {
		deep := tone(&Processor{GateDB: -60, Deep: true, Neural: true, SmartVoice: true, SpeechProbability: .9}, .08, hz)
		natural := tone(&Processor{GateDB: -60, Neural: true, SmartVoice: true, SpeechProbability: .9}, .08, hz)
		return deep / natural
	}
	warmHigh, harshMid, air := ratio(180), ratio(2200), ratio(8000)
	t.Logf("Deep soft-spoken: 180Hz %.2fx, 2200Hz %.2fx, 8000Hz %.2fx", warmHigh, harshMid, air)
	if warmHigh < 1.15 || harshMid > .94 || air < .97 {
		t.Fatalf("deep profile not smooth/warm enough: 180Hz=%.2fx 2200Hz=%.2fx 8000Hz=%.2fx", warmHigh, harshMid, air)
	}
}

func TestDynamicDeEsserTamesSharpSibilanceWithoutDullingQuietAir(t *testing.T) {
	// Gentle upper air should pass cleanly without being dulled.
	gentleAirIn := .015 / math.Sqrt2
	gentleAirOut := tone(&Processor{GateDB: -60, Deep: true, SmartVoice: true, Neural: true, SpeechProbability: .9}, .015, 8000)
	if gentleAirOut/gentleAirIn < .95 {
		t.Fatalf("gentle air dulled by de-esser: %.3fx", gentleAirOut/gentleAirIn)
	}

	// Sharp 6.5 kHz sibilance burst ("sss") should be tamed smoothly.
	sibIn := .12 / math.Sqrt2
	sibOut := tone(&Processor{GateDB: -60, Deep: true, SmartVoice: true, Neural: true, SpeechProbability: .9}, .12, 6500)
	if sibOut/sibIn > .82 {
		t.Fatalf("sharp sibilance not tamed enough: %.3fx", sibOut/sibIn)
	}
}

func TestSoftSpokenContourIsSmoothAcrossPresenceBand(t *testing.T) {
	ratio := func(hz float64) float64 {
		deep := tone(&Processor{GateDB: -60, Deep: true, Neural: true, SmartVoice: true, SpeechProbability: .9}, .08, hz)
		natural := tone(&Processor{GateDB: -60, Neural: true, SmartVoice: true, SpeechProbability: .9}, .08, hz)
		return deep / natural
	}
	warm, presence, air := ratio(180), ratio(2400), ratio(8000)
	t.Logf("Silky contour: 180Hz %.2fx, 2400Hz %.2fx, 8000Hz %.2fx", warm, presence, air)
	if warm < 1.20 || presence > .91 || air < .97 {
		t.Fatalf("presence contour not silky enough: 180Hz=%.2fx 2400Hz=%.2fx 8000Hz=%.2fx", warm, presence, air)
	}
}

func TestSubsonicPlosiveRumbleCutMoreCleanlyThanWarmth(t *testing.T) {
	rumbleIn := .08 / math.Sqrt2
	rumbleOut := tone(&Processor{GateDB: -60}, .08, 40)
	warmIn := .08 / math.Sqrt2
	warmOut := tone(&Processor{GateDB: -60}, .08, 180)
	// Account for 1.04x base gain in Natural mode.
	rumbleGain := rumbleOut / rumbleIn
	warmGain := warmOut / warmIn
	if rumbleGain > .30 || warmGain < .98 {
		t.Fatalf("subsonic HPF not steep/clean enough: 40Hz=%.3fx 180Hz=%.3fx", rumbleGain, warmGain)
	}
}

func TestDeepProfileHasSilkyAirAndCleanLowMids(t *testing.T) {
	ratio := func(hz float64) float64 {
		deep := tone(&Processor{GateDB: -60, Deep: true, Neural: true, SmartVoice: true, SpeechProbability: .9}, .08, hz)
		natural := tone(&Processor{GateDB: -60, Neural: true, SmartVoice: true, SpeechProbability: .9}, .08, hz)
		return deep / natural
	}
	warm, boxy, harsh, air := ratio(180), ratio(500), ratio(2400), ratio(8000)
	t.Logf("Studio soft-spoken: 180Hz %.2fx, 500Hz %.2fx, 2400Hz %.2fx, 8000Hz %.2fx", warm, boxy, harsh, air)
	if warm < 1.20 || boxy > .92 || harsh > .91 || air < 1.00 {
		t.Fatalf("studio contour out of target: 180Hz=%.2fx 500Hz=%.2fx 2400Hz=%.2fx 8000Hz=%.2fx", warm, boxy, harsh, air)
	}
}

func TestContinuousFanAndRapidKeyboardMouseStaySilent(t *testing.T) {
	p := Processor{GateDB: -38, SmartVoice: true, Neural: true, Filtered: true, Deep: true, InputGain: 1.05}
	random := rand.New(rand.NewSource(123))
	for block := 0; block < 200; block++ {
		frame := make([]int16, 480)
		for i := range frame {
			fan := .026*math.Sin(2*math.Pi*120*float64(block*480+i)/48000) + .004*random.NormFloat64()
			click := 0.
			if block%4 == 0 && i < 90 {
				click = .09 * random.NormFloat64() * math.Exp(-float64(i)/18)
			}
			frame[i] = int16(max(-.99, min(.99, fan+click)) * 32767)
		}
		p.SpeechProbability = 0
		if block%4 == 0 {
			p.SpeechProbability = .22
		}
		p.Process(frame)
		if block >= 135 {
			var energy float64
			for _, sample := range frame {
				energy += float64(sample) * float64(sample)
			}
			if rms := math.Sqrt(energy/480) / 32768; rms > .0002 {
				t.Fatalf("block %d leaked fan/click past adaptive gate: RMS=%g", block, rms)
			}
		}
	}
}

func TestHeadsetModeTamesHarshnessAndBoxinessWithoutOverdrive(t *testing.T) {
	band := func(hz float64) float64 {
		return tone(&Processor{GateDB: -60, HeadsetMode: true, SmartVoice: true, Neural: true, SpeechProbability: .9}, .08, hz) / (.08 / math.Sqrt2)
	}
	warm, boxy, mid, harsh := band(150), band(500), band(1000), band(2550)
	air := tone(&Processor{GateDB: -60, HeadsetMode: true, SmartVoice: true, Neural: true, SpeechProbability: .9}, .015, 9000) / (.015 / math.Sqrt2)
	t.Logf("Headset mode vs input: 150Hz %.2fx, 500Hz %.2fx, 1000Hz %.2fx, 2550Hz %.2fx, 9000Hz %.2fx", warm, boxy, mid, harsh, air)
	if warm < 1.30 || warm > 1.50 || warm <= mid*1.15 {
		t.Fatalf("headset warmth out of calm range: 150Hz=%.2fx 1000Hz=%.2fx", warm, mid)
	}
	if boxy > mid*1.03 || harsh > .96 || harsh < .85 || air < 1.05 || air > 1.32 {
		t.Fatalf("headset mode contour mismatch: 500Hz=%.2fx 1000Hz=%.2fx 2550Hz=%.2fx 9000Hz=%.2fx", boxy, mid, harsh, air)
	}
	hsOut := tone(&Processor{GateDB: -60, HeadsetMode: true, SmartVoice: true, Neural: true, Filtered: true, SpeechProbability: .9}, .08, 1000)
	hsIn := .08 / math.Sqrt2
	if gain := hsOut / hsIn; gain < 1.05 || gain > 1.22 {
		t.Fatalf("headset level overdriven or weak: %.3fx", gain)
	}
	sibIn := .12 / math.Sqrt2
	sibOut := tone(&Processor{GateDB: -60, HeadsetMode: true, SmartVoice: true, Neural: true, SpeechProbability: .9}, .12, 6500)
	if sibOut/sibIn > .82 {
		t.Fatalf("headset de-esser did not tame close-mic sibilance: %.3fx", sibOut/sibIn)
	}
}


func TestFilteredSoftSpokenHighCrestSpeechDoesNotChop(t *testing.T) {
	p := Processor{GateDB: -38, SmartVoice: true, Neural: true, Filtered: true, Deep: true, InputGain: 1.0}
	var energy float64
	for block := 0; block < 40; block++ {
		frame := make([]int16, 480)
		for i := range frame {
			time := float64(block*480+i) / 48000
			// Natural glottal-like vocal harmonics have higher crest factor (>4.0) than pure sine waves.
			wave := .0035 * (math.Sin(2*math.Pi*145*time) + .9*math.Sin(2*math.Pi*290*time) + .6*math.Sin(2*math.Pi*435*time) + .35*math.Sin(2*math.Pi*580*time))
			frame[i] = int16(max(-.99, min(.99, wave)) * 32767)
		}
		p.SpeechProbability = .15
		p.Process(frame)
		if block >= 8 {
			for _, sample := range frame {
				energy += float64(sample) * float64(sample)
			}
		}
	}
	if rms := math.Sqrt(energy/(32*480)) / 32768; rms < .0025 {
		t.Fatalf("soft-spoken high-crest voice was chopped: RMS=%g", rms)
	}
}
