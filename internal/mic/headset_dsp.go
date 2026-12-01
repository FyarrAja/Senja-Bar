package mic

import "math"

// StereoIEMProcessor shapes stereo 48 kHz playback audio for IEMs and headsets:
// tightens low-end ("anti-borax"), clears congested 340 Hz mud ("anti-berantakan"),
// softens 2.6-4.9 kHz ear-gain glare, preserves crisp air, and applies
// stereo-linked sibilance control and transparent peak limiting.
type StereoIEMProcessor struct {
	Mode           string
	Strength       int
	Gain           float64
	SmoothDynamics bool

	initialized bool
	hpfCoeff    [5]float64
	bassCoeff   [5]float64
	mudCoeff    [5]float64
	pinnaCoeff  [5]float64
	glareCoeff  [5]float64
	airCoeff    [5]float64
	lastMode    string
	lastStr     int

	l, r [6]biquadState

	sibLPL, sibLPR float64
	sibEnv         float64
	bodyEnv        float64
	deEssGain      float64
	compEnv        float64
	compGain       float64
}

type biquadState struct {
	x1, x2, y1, y2 float64
}

func (s *biquadState) step(c [5]float64, x float64) float64 {
	y := c[0]*x + c[1]*s.x1 + c[2]*s.x2 - c[3]*s.y1 - c[4]*s.y2
	s.x2, s.x1 = s.x1, x
	s.y2, s.y1 = s.y1, y
	return y
}

func biquadHPF(cutoff, rate float64) [5]float64 {
	w := 2 * math.Pi * cutoff / rate
	c := math.Cos(w)
	alpha := math.Sin(w) / math.Sqrt2
	a0 := 1 + alpha
	return [5]float64{(1 + c) / 2 / a0, -(1 + c) / a0, (1 + c) / 2 / a0, -2 * c / a0, (1 - alpha) / a0}
}

func biquadPeak(centre, quality, gainDB, rate float64) [5]float64 {
	if math.Abs(gainDB) < 1e-4 {
		return [5]float64{1, 0, 0, 0, 0}
	}
	a := math.Pow(10, gainDB/40)
	w := 2 * math.Pi * centre / rate
	alpha := math.Sin(w) / (2 * quality)
	a0 := 1 + alpha/a
	return [5]float64{(1 + alpha*a) / a0, -2 * math.Cos(w) / a0, (1 - alpha*a) / a0, -2 * math.Cos(w) / a0, (1 - alpha/a) / a0}
}

func biquadHighShelf(centre, slope, gainDB, rate float64) [5]float64 {
	if math.Abs(gainDB) < 1e-4 {
		return [5]float64{1, 0, 0, 0, 0}
	}
	a := math.Pow(10, gainDB/40)
	w := 2 * math.Pi * centre / rate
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
}

func (p *StereoIEMProcessor) ensureFilters() {
	mode := p.Mode
	if mode == "" {
		mode = "jernih"
	}
	str := p.Strength
	if str <= 0 {
		str = 75
	}
	if str > 100 {
		str = 100
	}
	if p.initialized && p.lastMode == mode && p.lastStr == str {
		return
	}
	p.initialized = true
	p.lastMode = mode
	p.lastStr = str

	scale := 0.35 + 0.65*float64(str)/100
	const rate = 48000.0
	switch mode {
	case "voice":
		p.hpfCoeff = biquadHPF(85, rate)
		p.bassCoeff = biquadPeak(120, 0.95, -2.2*scale, rate)
		p.mudCoeff = biquadPeak(340, 1.10, -2.2*scale, rate)
		p.pinnaCoeff = biquadPeak(2650, 1.25, -1.0*scale, rate)
		p.glareCoeff = biquadPeak(4900, 1.40, -0.9*scale, rate)
		p.airCoeff = biquadHighShelf(10500, 0.70, 1.0*scale, rate)
	case "warm":
		p.hpfCoeff = biquadHPF(28, rate)
		p.bassCoeff = biquadPeak(95, 0.90, 0.7*scale, rate)
		p.mudCoeff = biquadPeak(340, 1.10, -1.6*scale, rate)
		p.pinnaCoeff = biquadPeak(2750, 1.20, -2.3*scale, rate)
		p.glareCoeff = biquadPeak(4900, 1.35, -1.8*scale, rate)
		p.airCoeff = biquadHighShelf(10500, 0.70, 0.25*scale, rate)
	case "natural":
		p.hpfCoeff = biquadHPF(26, rate)
		p.bassCoeff = biquadPeak(115, 0.95, -0.5*scale, rate)
		p.mudCoeff = biquadPeak(340, 1.10, -0.7*scale, rate)
		p.pinnaCoeff = biquadPeak(2650, 1.25, -0.5*scale, rate)
		p.glareCoeff = biquadPeak(4900, 1.40, -0.4*scale, rate)
		p.airCoeff = biquadHighShelf(10500, 0.70, 0.3*scale, rate)
	default: // "jernih"
		p.hpfCoeff = biquadHPF(28, rate)
		p.bassCoeff = biquadPeak(115, 0.95, -1.6*scale, rate)
		p.mudCoeff = biquadPeak(340, 1.10, -1.9*scale, rate)
		p.pinnaCoeff = biquadPeak(2650, 1.25, -1.7*scale, rate)
		p.glareCoeff = biquadPeak(4900, 1.40, -1.1*scale, rate)
		p.airCoeff = biquadHighShelf(10500, 0.70, 0.85*scale, rate)
	}
}

// ProcessStereo filters interleaved 48 kHz stereo float32 PCM in-place and returns peak [0, 1].
func (p *StereoIEMProcessor) ProcessStereo(samples []float32) float64 {
	p.ensureFilters()
	gain := p.Gain
	if gain <= 0 {
		gain = 1
	}
	if p.deEssGain == 0 {
		p.deEssGain = 1
	}
	if p.compGain == 0 {
		p.compGain = 1
	}
	var peak float64
	for i := 0; i+1 < len(samples); i += 2 {
		l := float64(samples[i]) * gain
		r := float64(samples[i+1]) * gain

		l = p.l[0].step(p.hpfCoeff, l)
		r = p.r[0].step(p.hpfCoeff, r)
		l = p.l[1].step(p.bassCoeff, l)
		r = p.r[1].step(p.bassCoeff, r)
		l = p.l[2].step(p.mudCoeff, l)
		r = p.r[2].step(p.mudCoeff, r)
		l = p.l[3].step(p.pinnaCoeff, l)
		r = p.r[3].step(p.pinnaCoeff, r)
		l = p.l[4].step(p.glareCoeff, l)
		r = p.r[4].step(p.glareCoeff, r)
		l = p.l[5].step(p.airCoeff, l)
		r = p.r[5].step(p.airCoeff, r)

		if p.SmoothDynamics {
			// Stereo-linked de-esser (>5.2 kHz) prevents sharp cymbals/sibilance without tilting stereo image.
			p.sibLPL += .34 * (l - p.sibLPL)
			p.sibLPR += .34 * (r - p.sibLPR)
			sibL := l - p.sibLPL
			sibR := r - p.sibLPR
			sibMag := math.Max(math.Abs(sibL), math.Abs(sibR))
			sibC := .0005
			if sibMag > p.sibEnv {
				sibC = .008
			}
			p.sibEnv += sibC * (sibMag - p.sibEnv)
			bodyMag := math.Max(math.Abs(p.sibLPL), math.Abs(p.sibLPR))
			p.bodyEnv += .001 * (bodyMag - p.bodyEnv)
			sibThresh := math.Max(.04, p.bodyEnv*.38)
			wantedDeEss := 1.0
			if p.sibEnv > sibThresh {
				wantedDeEss = math.Max(.45, sibThresh/p.sibEnv)
			}
			p.deEssGain += .004 * (wantedDeEss - p.deEssGain)
			l = p.sibLPL + sibL*p.deEssGain
			r = p.sibLPR + sibR*p.deEssGain

			// Transparent stereo-linked leveler tames loud bursts cleanly.
			mag := math.Max(math.Abs(l), math.Abs(r))
			c := .000075
			if mag > p.compEnv {
				c = .0018
			}
			p.compEnv += c * (mag - p.compEnv)
			wanted := 1.0
			if p.compEnv > .48 {
				wanted = math.Pow(.48/p.compEnv, .26)
			}
			p.compGain += .0008 * (wanted - p.compGain)
			l *= p.compGain
			r *= p.compGain
		}

		l = softLimit(l)
		r = softLimit(r)
		if al := math.Abs(l); al > peak {
			peak = al
		}
		if ar := math.Abs(r); ar > peak {
			peak = ar
		}
		samples[i] = float32(l)
		samples[i+1] = float32(r)
	}
	return peak
}
