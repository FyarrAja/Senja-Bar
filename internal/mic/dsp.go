package mic

import "math"

// Processor runs on mono PCM at 48 kHz. Gate attenuates quiet background
// between phrases; it does not promise to separate simultaneous speakers.
type Processor struct {
	Deep                                   bool
	GateDB                                 float64
	InputGain                              float64
	NoiseReduction                         int
	SmartVoice                             bool
	HeadsetMode                            bool
	Neural                                 bool
	Filtered                               bool
	VoiceEffect                            string
	SpeechProbability                      float64
	levelGain, levelTarget                 float64
	noise                                  noiseReducer
	hp, bass, envelope, gain               float64
	hpX1, hpX2, hpY1, hpY2                 float64
	hold                                   int
	vadSamples                             int
	compressionEnvelope, compressionGain   float64
	lowMid, sibLP, sibEnv, bodyEnv         float64
	deEssGain                              float64
	filteredPrev, filteredHP               float64
	gatePrev, gateHP                       float64
	filteredBurst                          int
	quietFloor                             float64
	quietBurst                             int
	quietSteady                            int
	bodyX1, bodyX2, bodyY1, bodyY2         float64
	hsX1, hsX2, hsY1, hsY2                 float64
	hsPresX1, hsPresX2, hsPresY1, hsPresY2 float64
	presX1, presX2, presY1, presY2         float64
	airX1, airX2, airY1, airY2             float64
	mudX1, mudX2, mudY1, mudY2             float64
	clrX1, clrX2, clrY1, clrY2             float64
	pitchBuf                               [2048]float64
	pitchWrite                             int
	pitchPhase                             float64
}

func peakingEQ(centre, quality, gainDB float64) [5]float64 {
	a := math.Pow(10, gainDB/40)
	w := 2 * math.Pi * centre / 48000
	alpha := math.Sin(w) / (2 * quality)
	a0 := 1 + alpha/a
	return [5]float64{(1 + alpha*a) / a0, -2 * math.Cos(w) / a0, (1 - alpha*a) / a0, -2 * math.Cos(w) / a0, (1 - alpha/a) / a0}
}

// Clarity pair for headset voice: cut 320 Hz mud, lift 3.4 kHz intelligibility.
var (
	headsetMudEQ    = peakingEQ(320, 1.0, -2.2)
	headsetClarityEQ = peakingEQ(3000, 1.6, 1.2)
)

func (p *Processor) cutMud(x float64) float64 {
	y := headsetMudEQ[0]*x + headsetMudEQ[1]*p.mudX1 + headsetMudEQ[2]*p.mudX2 - headsetMudEQ[3]*p.mudY1 - headsetMudEQ[4]*p.mudY2
	p.mudX2, p.mudX1 = p.mudX1, x
	p.mudY2, p.mudY1 = p.mudY1, y
	return y
}

func (p *Processor) liftClarity(x float64) float64 {
	y := headsetClarityEQ[0]*x + headsetClarityEQ[1]*p.clrX1 + headsetClarityEQ[2]*p.clrX2 - headsetClarityEQ[3]*p.clrY1 - headsetClarityEQ[4]*p.clrY2
	p.clrX2, p.clrX1 = p.clrX1, x
	p.clrY2, p.clrY1 = p.clrY1, y
	return y
}

// Subtle headset warmth keeps vocal weight natural without close-mic boominess.
var headsetBodyEQ = func() [5]float64 {
	const centre, quality, gainDB = 160., 1.35, 1.75
	a := math.Pow(10, gainDB/40)
	w := 2 * math.Pi * centre / 48000
	alpha := math.Sin(w) / (2 * quality)
	a0 := 1 + alpha/a
	return [5]float64{(1 + alpha*a) / a0, -2 * math.Cos(w) / a0, (1 - alpha*a) / a0, -2 * math.Cos(w) / a0, (1 - alpha/a) / a0}
}()

// Calms nasal 2.55 kHz resonance common on gaming headset boom capsules.
var headsetPresenceEQ = func() [5]float64 {
	const centre, quality, gainDB = 2500., 1.25, -1.45
	a := math.Pow(10, gainDB/40)
	w := 2 * math.Pi * centre / 48000
	alpha := math.Sin(w) / (2 * quality)
	a0 := 1 + alpha/a
	return [5]float64{(1 + alpha*a) / a0, -2 * math.Cos(w) / a0, (1 - alpha*a) / a0, -2 * math.Cos(w) / a0, (1 - alpha/a) / a0}
}()

// A warm, broad low vocal peak adds calm chest weight without boominess.
var bodyEQ = func() [5]float64 {
	const centre, quality, gainDB = 155., 1.45, 2.42
	a := math.Pow(10, gainDB/40)
	w := 2 * math.Pi * centre / 48000
	alpha := math.Sin(w) / (2 * quality)
	a0 := 1 + alpha/a
	return [5]float64{(1 + alpha*a) / a0, -2 * math.Cos(w) / a0, (1 - alpha*a) / a0, -2 * math.Cos(w) / a0, (1 - alpha/a) / a0}
}()

// 2nd-order 75 Hz Butterworth HPF cuts breath pops & rumble while keeping 160-190 Hz warmth full.
var hpEQ = func() [5]float64 {
	const cutoff = 75.
	w := 2 * math.Pi * cutoff / 48000
	c := math.Cos(w)
	alpha := math.Sin(w) / math.Sqrt2
	a0 := 1 + alpha
	return [5]float64{(1 + c) / 2 / a0, -(1 + c) / a0, (1 + c) / 2 / a0, -2 * c / a0, (1 - alpha) / a0}
}()

// A silky presence dip cushions 2.35 kHz headset harshness without dulling air.
var presenceEQ = func() [5]float64 {
	const centre, quality, gainDB = 2350., 1.45, -1.05
	a := math.Pow(10, gainDB/40)
	w := 2 * math.Pi * centre / 48000
	alpha := math.Sin(w) / (2 * quality)
	a0 := 1 + alpha/a
	return [5]float64{(1 + alpha*a) / a0, -2 * math.Cos(w) / a0, (1 - alpha*a) / a0, -2 * math.Cos(w) / a0, (1 - alpha/a) / a0}
}()

// Subtle 10.5 kHz studio high-shelf adds silky breath air above the de-esser band.
var airEQ = func() [5]float64 {
	const centre, slope, gainDB = 9000., .70, .85
	a := math.Pow(10, gainDB/40)
	w := 2 * math.Pi * centre / 48000
	c := math.Cos(w)
	s := math.Sin(w)
	alpha := s / 2 * math.Sqrt((a+1/a)*(1/slope-1)+2)
	sqrtA2 := 2 * math.Sqrt(a) * alpha
	a0 := (a + 1) - (a-1)*c + sqrtA2
	return [5]float64{
		a * ((a + 1) + (a-1)*c + sqrtA2) / a0,
		-2 * a * ((a - 1) + (a+1)*c) / a0,
		a * ((a + 1) + (a-1)*c - sqrtA2) / a0,
		2 * ((a - 1) - (a+1)*c) / a0,
		((a + 1) - (a-1)*c - sqrtA2) / a0,
	}
}()

func (p *Processor) addHeadsetBody(x float64) float64 {
	y := headsetBodyEQ[0]*x + headsetBodyEQ[1]*p.hsX1 + headsetBodyEQ[2]*p.hsX2 - headsetBodyEQ[3]*p.hsY1 - headsetBodyEQ[4]*p.hsY2
	p.hsX2, p.hsX1 = p.hsX1, x
	p.hsY2, p.hsY1 = p.hsY1, y
	return y
}

func (p *Processor) smoothHeadsetPresence(x float64) float64 {
	y := headsetPresenceEQ[0]*x + headsetPresenceEQ[1]*p.hsPresX1 + headsetPresenceEQ[2]*p.hsPresX2 - headsetPresenceEQ[3]*p.hsPresY1 - headsetPresenceEQ[4]*p.hsPresY2
	p.hsPresX2, p.hsPresX1 = p.hsPresX1, x
	p.hsPresY2, p.hsPresY1 = p.hsPresY1, y
	return y
}

func (p *Processor) addVocalBody(x float64) float64 {
	y := bodyEQ[0]*x + bodyEQ[1]*p.bodyX1 + bodyEQ[2]*p.bodyX2 - bodyEQ[3]*p.bodyY1 - bodyEQ[4]*p.bodyY2
	p.bodyX2, p.bodyX1 = p.bodyX1, x
	p.bodyY2, p.bodyY1 = p.bodyY1, y
	return y
}

func (p *Processor) highPass(x float64) float64 {
	y := hpEQ[0]*x + hpEQ[1]*p.hpX1 + hpEQ[2]*p.hpX2 - hpEQ[3]*p.hpY1 - hpEQ[4]*p.hpY2
	p.hpX2, p.hpX1 = p.hpX1, x
	p.hpY2, p.hpY1 = p.hpY1, y
	return y
}

func (p *Processor) smoothPresence(x float64) float64 {
	y := presenceEQ[0]*x + presenceEQ[1]*p.presX1 + presenceEQ[2]*p.presX2 - presenceEQ[3]*p.presY1 - presenceEQ[4]*p.presY2
	p.presX2, p.presX1 = p.presX1, x
	p.presY2, p.presY1 = p.presY1, y
	return y
}

func (p *Processor) addAir(x float64) float64 {
	y := airEQ[0]*x + airEQ[1]*p.airX1 + airEQ[2]*p.airX2 - airEQ[3]*p.airY1 - airEQ[4]*p.airY2
	p.airX2, p.airX1 = p.airX1, x
	p.airY2, p.airY1 = p.airY1, y
	return y
}

func (p *Processor) Process(samples []int16) float64 {
	threshold := math.Pow(10, p.GateDB/20)
	inputGain := p.InputGain
	if inputGain <= 0 {
		inputGain = 1
	}
	if p.NoiseReduction > 0 && !p.Neural {
		p.noise.Smart = p.SmartVoice
		p.noise.Process(samples, p.NoiseReduction, min(.02, threshold/inputGain))
	} else if p.noise.ready {
		p.noise = noiseReducer{}
	}
	if p.SmartVoice && !p.Neural {
		// Follow the learned room floor instead of forcing soft speech over a
		// fixed high threshold. Keyboard rejection happens before this gate.
		threshold = max(.004, min(threshold, p.noise.floorRMS*inputGain*.9))
	}
	if p.Neural && p.SmartVoice {
		var energy, highEnergy, framePeak float64
		for _, sample := range samples {
			x := float64(sample) / 32768
			if p.Filtered {
				// Strip low-frequency fan buffeting (<90 Hz) before VAD/gate energy checks.
				p.gateHP = .988 * (p.gateHP + x - p.gatePrev)
				p.gatePrev = x
				energy += p.gateHP * p.gateHP
				framePeak = math.Max(framePeak, math.Abs(p.gateHP))
				p.filteredHP = .8 * (p.filteredHP + x - p.filteredPrev)
				p.filteredPrev = x
				highEnergy += p.filteredHP * p.filteredHP
			} else {
				energy += x * x
				framePeak = math.Max(framePeak, math.Abs(x))
			}
		}
		frameRMS := 0.0
		tonal := true
		if len(samples) > 0 {
			frameRMS = math.Sqrt(energy / float64(len(samples)))
			if p.Filtered {
				highRMS := math.Sqrt(highEnergy / float64(len(samples)))
				crest := framePeak / max(1e-6, frameRMS)
				highRatio := highRMS / max(1e-6, frameRMS)
				tonal = highRatio < .52 && crest < 6.2
				burstThresh := .018
				if p.hold > 0 {
					burstThresh = .014
				}
				if highRMS >= burstThresh {
					p.filteredBurst = min(5, p.filteredBurst+1)
				} else {
					p.filteredBurst = 0
				}
				if frameRMS > 0 && frameRMS < .030 && p.SpeechProbability < .08 && highRatio < .45 && crest < 3.4 {
					p.quietSteady = min(20, p.quietSteady+1)
				} else {
					p.quietSteady = 0
				}
				if p.quietSteady >= 15 || (p.hold > 0 && frameRMS > 0 && frameRMS < .030 && p.SpeechProbability < .08 && tonal) {
					p.quietFloor += .04 * (frameRMS - p.quietFloor)
					p.quietBurst = 0
				} else if p.hold == 0 && p.SpeechProbability < .15 {
					if tonal && frameRMS > max(.0118, p.quietFloor*2.5) {
						p.quietBurst = min(4, p.quietBurst+1)
					} else {
						p.quietBurst = 0
						if tonal || frameRMS <= .0118 {
							p.quietFloor += .02 * (frameRMS - p.quietFloor)
						}
					}
				} else {
					p.quietBurst = 0
				}
			}
		}
		var voiced bool
		if p.Filtered {
			if p.hold > 0 {
				voiced = (p.SpeechProbability >= .04 && frameRMS >= .0012) || (p.SpeechProbability >= .02 && frameRMS >= .0026)
			} else if tonal {
				// Soft-spoken vocal onsets, hums ("hmmm"), and laughs open reliably without feeling heavy.
				voiced = (p.SpeechProbability >= .06 && frameRMS >= .0024) || (p.SpeechProbability >= .03 && frameRMS >= .0045)
			} else {
				voiced = p.SpeechProbability >= .22 && frameRMS >= .0030
			}
		} else {
			voiced = p.SpeechProbability >= .15 || (p.SpeechProbability > .03 && frameRMS > .002)
		}
		if voiced {
			p.vadSamples = min(1920, p.vadSamples+len(samples))
		} else if p.Filtered && (p.SpeechProbability >= .05 || (tonal && frameRMS >= .002) || p.hold > 0) {
			p.vadSamples = max(0, p.vadSamples-len(samples)/2)
		} else {
			p.vadSamples = 0
		}
	}
	// Fixed makeup replaces syllable-chasing AGC. It never ramps up in a gap.
	p.levelTarget = 1
	if p.SmartVoice {
		p.levelTarget = 1.18
		if p.HeadsetMode {
			p.levelTarget = 1.15
		}
	} else if p.HeadsetMode {
		p.levelTarget = 1.10
	}
	if p.levelGain == 0 {
		p.levelGain = 1
	}
	var peak float64
	for i, sample := range samples {
		x := float64(sample) / 32768 * inputGain
		p.hp = p.highPass(x)
		p.envelope = math.Max(math.Abs(p.hp), p.envelope*.999)
		open := p.envelope > threshold
		if p.Neural && p.SmartVoice {
			if p.Filtered {
				if p.hold > 0 {
					open = p.vadSamples >= 480 || p.filteredBurst >= 3 || p.quietBurst >= 3
				} else {
					open = p.vadSamples >= 960 || p.quietBurst >= 4
				}
			} else {
				open = p.vadSamples >= 960
			}
		}
		if open {
			p.hold = 2880
			if p.Neural {
				p.hold = 11520
				if p.Filtered {
					p.hold = 17280
				}
			}
		}
		target := .015
		if p.Filtered {
			// Keep idle floor virtually silent (-60 dB) so voice/gaming
			// activation does not trigger during room silence.
			target = .001
		}
		if p.hold > 0 {
			target = 1
			p.hold--
		}
		coefficient := .0015
		if p.Neural {
			coefficient = .00012
		}
		if target > p.gain {
			coefficient = .024
		}
		p.gain += coefficient * (target - p.gain)
		p.bass += .0335 * (p.hp - p.bass)
		p.lowMid += .0815 * (p.hp - p.lowMid)
		x = p.hp
		if p.Deep {
			x = p.addVocalBody(x)
			x = p.smoothPresence(x)
			x = p.addAir(x)
			// Trim boxy low-mid buildup while keeping warm chest weight.
			x -= .25 * (p.lowMid - p.bass)
		} else if p.HeadsetMode {
			// Deep chest body plus a gentle presence dip: warm, soft-spoken, never thin.
			x = p.addVocalBody(x)
			x = p.smoothHeadsetPresence(x)
			x = p.cutMud(x)
			x = p.addAir(x)
			x -= .22 * (p.lowMid - p.bass)
		}
		switch p.VoiceEffect {
		case "cewe":
			x -= .18 * p.bass
			x = p.addAir(x)
			x = p.shiftPitch(x, 1.38)
		case "banana":
			x -= .32 * p.bass
			x += .18 * (p.lowMid - p.bass)
			x = p.shiftPitch(x, 1.62)
		}
		p.levelGain += .00015 * (p.levelTarget - p.levelGain)
		x *= p.gain * 1.04 * p.levelGain
		// Dynamic de-esser (>4.8 kHz) tames piercing "s/sh" bursts without dulling gentle air.
		p.sibLP += .36 * (x - p.sibLP)
		sib := x - p.sibLP
		sibC := .0005
		if math.Abs(sib) > p.sibEnv {
			sibC = .008
		}
		p.sibEnv += sibC * (math.Abs(sib) - p.sibEnv)
		p.bodyEnv += .001 * (math.Abs(p.lowMid) - p.bodyEnv)
		sibThresh := max(.030, p.bodyEnv*.40)
		if p.HeadsetMode {
			sibThresh = max(.021, p.bodyEnv*.30)
		}
		wantedDeEss := 1.0
		if p.sibEnv > sibThresh {
			floor := .38
			if p.HeadsetMode {
				floor = .30
			}
			wantedDeEss = max(floor, sibThresh/p.sibEnv)
		}
		if p.deEssGain == 0 {
			p.deEssGain = 1
		}
		p.deEssGain += .004 * (wantedDeEss - p.deEssGain)
		x = p.sibLP + sib*p.deEssGain
		// Gentle opto-style downward leveling preserves soft-spoken dynamics.
		c := .00008 // ~260ms smooth release
		if p.HeadsetMode {
			c = .000065 // ~320ms extra-smooth release to avoid pumping
		}
		if math.Abs(x) > p.compressionEnvelope {
			c = .0014 // ~15ms smooth attack
		}
		p.compressionEnvelope += c * (math.Abs(x) - p.compressionEnvelope)
		wanted := 1.0
		if p.HeadsetMode && p.compressionEnvelope > .18 {
			wanted = math.Pow(.18/p.compressionEnvelope, .28)
		} else if !p.HeadsetMode && p.SmartVoice && p.compressionEnvelope > .16 {
			wanted = math.Pow(.16/p.compressionEnvelope, .24)
		}
		if p.compressionGain == 0 {
			p.compressionGain = 1
		}
		p.compressionGain += .0007 * (wanted - p.compressionGain)
		x *= p.compressionGain
		// Linear through normal speech; soft-clip only near peak to avoid grit.
		x = softLimit(x)
		peak = math.Max(peak, math.Abs(x))
		samples[i] = int16(math.Round(x * 32767))
	}
	return peak
}

func (p *Processor) shiftPitch(x, ratio float64) float64 {
	const win = len(p.pitchBuf)
	p.pitchBuf[p.pitchWrite] = x
	readTap := func(phase float64) float64 {
		delay := phase * float64(win-4)
		pos := float64(p.pitchWrite) - delay
		for pos < 0 {
			pos += float64(win)
		}
		idx := int(pos) % win
		next := (idx + 1) % win
		frac := pos - math.Floor(pos)
		return p.pitchBuf[idx]*(1-frac) + p.pitchBuf[next]*frac
	}
	p1 := p.pitchPhase
	p2 := p1 + 0.5
	if p2 >= 1 {
		p2 -= 1
	}
	w1 := 0.5 * (1 - math.Cos(2*math.Pi*p1))
	w2 := 1 - w1
	out := readTap(p1)*w1 + readTap(p2)*w2
	p.pitchWrite = (p.pitchWrite + 1) % win
	p.pitchPhase += (1.0 - ratio) / float64(win)
	for p.pitchPhase < 0 {
		p.pitchPhase += 1
	}
	for p.pitchPhase >= 1 {
		p.pitchPhase -= 1
	}
	return out
}

func softLimit(x float64) float64 {
	const knee = .72
	ax := math.Abs(x)
	if ax <= knee {
		return x
	}
	limited := knee + (1-knee)*math.Tanh((ax-knee)/(1-knee))
	if x < 0 {
		return -limited
	}
	return limited
}
