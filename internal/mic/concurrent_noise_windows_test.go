//go:build windows

package mic

import (
	"math"
	"math/rand"
	"os"
	"sort"
	"testing"
	"time"
)

func TestGeneratedSpeechWithFanAndTypingResidual(t *testing.T) {
	fan, typing, speech, voice, quiet := measureConcurrentNoise(t)
	t.Logf("estimated fan reduction %.1f dB, typing reduction %.1f dB, speech gain %.2f, clean voice gain %.2f, quiet noise reduction %.1f dB", fan, typing, speech, voice, quiet)
	if speech < .8 || voice < .8 || typing < 3 || quiet < 40 {
		t.Fatalf("speech/noise regression: fan %.1f dB, typing %.1f dB, speech %.2f, voice %.2f, quiet %.1f dB", fan, typing, speech, voice, quiet)
	}
}

func measureConcurrentNoise(t *testing.T) (float64, float64, float64, float64, float64) {
	return measureConcurrentNoiseWithModel(t, false, false)
}

func TestGeneratedSpeechWithDeepFilterResidual(t *testing.T) {
	if os.Getenv("SENJA_DEEPFILTER_DLL") == "" || os.Getenv("SENJA_DEEPFILTER_MODEL") == "" {
		t.Skip("local DeepFilterNet DLL/model not available")
	}
	fan, typing, speech, voice, quiet := measureConcurrentNoiseWithModel(t, true, false)
	t.Logf("DeepFilterNet: fan %.1f dB, typing %.1f dB, speech %.2f, voice %.2f, quiet %.1f dB", fan, typing, speech, voice, quiet)
	if fan < 3 || typing < 8 || speech < .8 || quiet < 35 {
		t.Fatalf("DeepFilterNet did not improve simultaneous noise safely")
	}
}

func TestDeepFilterBassWithTypingAndFan(t *testing.T) {
	if os.Getenv("SENJA_DEEPFILTER_DLL") == "" || os.Getenv("SENJA_DEEPFILTER_MODEL") == "" {
		t.Skip("local DeepFilterNet DLL/model not available")
	}
	fan, typing, speech, voice, quiet := measureConcurrentNoiseWithModel(t, true, true)
	t.Logf("AI Bass: fan %.1f dB, typing %.1f dB, speech %.2f, voice %.2f, quiet %.1f dB", fan, typing, speech, voice, quiet)
	if fan < 2.5 || typing < 7.5 || speech < .8 || voice < .8 || quiet < 35 {
		t.Fatal("Bass profile degrades AI voice/noise processing")
	}
}

func TestDeepFilterFrameTiming(t *testing.T) {
	if os.Getenv("SENJA_DEEPFILTER_DLL") == "" || os.Getenv("SENJA_DEEPFILTER_MODEL") == "" {
		t.Skip("local DeepFilterNet DLL/model not available")
	}
	model, err := openDeepFilterSuppressor(os.Getenv("SENJA_DEEPFILTER_DLL"), os.Getenv("SENJA_DEEPFILTER_MODEL"))
	if err != nil {
		t.Fatal(err)
	}
	defer model.Close()
	speech := readSpeechFixture(t)
	var durations []time.Duration
	for start := 0; start+480 <= len(speech); start += 480 {
		frame := append([]int16(nil), speech[start:start+480]...)
		begin := time.Now()
		if err := model.Process(frame); err != nil {
			t.Fatal(err)
		}
		if start >= 480*20 {
			durations = append(durations, time.Since(begin))
		}
	}
	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	t.Logf("DeepFilterNet frame timing: median %s, p95 %s, max %s, frames %d", durations[len(durations)/2], durations[len(durations)*95/100], durations[len(durations)-1], len(durations))
}

func TestFullAIPipelineFrameTiming(t *testing.T) {
	if os.Getenv("SENJA_DEEPFILTER_DLL") == "" || os.Getenv("SENJA_DEEPFILTER_MODEL") == "" {
		t.Skip("local DeepFilterNet DLL/model not available")
	}
	model, err := openDeepFilterSuppressor(os.Getenv("SENJA_DEEPFILTER_DLL"), os.Getenv("SENJA_DEEPFILTER_MODEL"))
	if err != nil {
		t.Fatal(err)
	}
	defer model.Close()
	if err := model.SetStrength(80); err != nil {
		t.Fatal(err)
	}
	vad := neuralTestModel(t)
	processor := Processor{Neural: true, Filtered: true, Deep: true, SmartVoice: true, GateDB: -38, InputGain: 1.05}
	speech := readSpeechFixture(t)
	var durations []time.Duration
	var frame, vadFrame [480]int16
	for start := 0; start+480 <= len(speech); start += 480 {
		copy(frame[:], speech[start:start+480])
		begin := time.Now()
		if err := model.Process(frame[:]); err != nil {
			t.Fatal(err)
		}
		copy(vadFrame[:], frame[:])
		processor.SpeechProbability = vad.Process(vadFrame[:])
		processor.Process(frame[:])
		if start >= 480*20 {
			durations = append(durations, time.Since(begin))
		}
	}
	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	p95 := durations[len(durations)*95/100]
	t.Logf("full AI frame timing: median %s, p95 %s, max %s, frames %d", durations[len(durations)/2], p95, durations[len(durations)-1], len(durations))
	if p95 >= 8*time.Millisecond {
		t.Fatalf("full AI pipeline approaches 10ms frame budget: %s", p95)
	}
}

func TestLocalDeepFilterAssetsLoad(t *testing.T) {
	lite, err := openLocalDeepFilterSuppressor("rnnoise")
	if err != nil || lite != nil {
		t.Fatalf("Lite unexpectedly loaded DeepFilterNet: %v, %v", lite, err)
	}
	model, err := openLocalDeepFilterSuppressor("auto")
	if err != nil {
		t.Fatal(err)
	}
	if model == nil {
		t.Skip("no optional local DeepFilterNet assets")
	}
	defer model.Close()
	frame := make([]int16, 480)
	if err := model.Process(frame); err != nil {
		t.Fatal(err)
	}
}

func TestDeepFilterStreamingSpeechContinuity(t *testing.T) {
	if os.Getenv("SENJA_DEEPFILTER_DLL") == "" || os.Getenv("SENJA_DEEPFILTER_MODEL") == "" {
		t.Skip("local DeepFilterNet DLL/model not available")
	}
	speech := readSpeechFixture(t)
	model, err := openDeepFilterSuppressor(os.Getenv("SENJA_DEEPFILTER_DLL"), os.Getenv("SENJA_DEEPFILTER_MODEL"))
	if err != nil {
		t.Fatal(err)
	}
	defer model.Close()
	if err := model.SetStrength(80); err != nil {
		t.Fatal(err)
	}
	vad := neuralTestModel(t)
	processor := Processor{Neural: true, Filtered: true, SmartVoice: true, Deep: true, GateDB: -38, InputGain: 1.05}
	output := make([]int16, len(speech))
	for start := 0; start+480 <= len(speech); start += 480 {
		frame := append([]int16(nil), speech[start:start+480]...)
		vadFrame := append([]int16(nil), frame...)
		if err := model.Process(frame); err != nil {
			t.Fatal(err)
		}
		copy(vadFrame, frame)
		processor.SpeechProbability = vad.Process(vadFrame)
		processor.Process(frame)
		copy(output[start:], frame)
	}
	const delay = 1440
	active, weak, run, longest := 0, 0, 0, 0
	for start := 0; start+delay+480 <= len(speech); start += 480 {
		var inputEnergy, outputEnergy float64
		for i := 0; i < 480; i++ {
			inputEnergy += float64(speech[start+i]) * float64(speech[start+i])
			outputEnergy += float64(output[start+delay+i]) * float64(output[start+delay+i])
		}
		if math.Sqrt(inputEnergy/480)/32768 <= .008 {
			run = 0
			continue
		}
		active++
		if math.Sqrt(outputEnergy/max(1, inputEnergy)) < .25 {
			weak++
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	t.Logf("DeepFilterNet speech active=%d weak=%d longest weak run=%d ms", active, weak, longest*10)
	if longest > 5 || weak > active/20 {
		t.Fatalf("DeepFilterNet cuts generated speech")
	}
}

func measureConcurrentNoiseWithModel(t *testing.T, deepFilter, deepTone bool) (float64, float64, float64, float64, float64) {
	t.Helper()
	speech := readSpeechFixture(t)
	cleanModel, mixedModel := neuralTestModel(t), neuralTestModel(t)
	var cleanDF, mixedDF *deepFilterSuppressor
	if deepFilter {
		var err error
		cleanDF, err = openDeepFilterSuppressor(os.Getenv("SENJA_DEEPFILTER_DLL"), os.Getenv("SENJA_DEEPFILTER_MODEL"))
		if err != nil {
			t.Fatal(err)
		}
		defer cleanDF.Close()
		mixedDF, err = openDeepFilterSuppressor(os.Getenv("SENJA_DEEPFILTER_DLL"), os.Getenv("SENJA_DEEPFILTER_MODEL"))
		if err != nil {
			t.Fatal(err)
		}
		defer mixedDF.Close()
	}
	cleanDSP := Processor{Neural: true, SmartVoice: true, GateDB: -38, InputGain: 1.05}
	mixedDSP := Processor{Neural: true, SmartVoice: true, GateDB: -38, InputGain: 1.05}
	cleanDSP.Deep, mixedDSP.Deep = deepTone, deepTone
	cleanDSP.Filtered, mixedDSP.Filtered = deepFilter, deepFilter
	const warmup, frame = 48000, 480
	delay := 1440
	length := warmup + len(speech) + warmup
	cleanOut, mixedOut := make([]int16, length), make([]int16, length)
	cleanInput, mixedInput := make([]int16, length), make([]int16, length)
	random := rand.New(rand.NewSource(314))
	fanState := 0.
	for i := 0; i < length; i++ {
		voice := 0.
		if i >= warmup && i < warmup+len(speech) {
			voice = .7 * float64(speech[i-warmup])
		}
		fanState = .975*fanState + .025*random.NormFloat64()
		fan := 32767 * (.018*math.Sin(2*math.Pi*110*float64(i)/48000) + .015*fanState)
		click := 0.
		position := i % 7200
		if position < 160 {
			click = 7000 * random.NormFloat64() * math.Exp(-float64(position)/25)
		}
		cleanInput[i] = int16(max(-32768, min(32767, voice)))
		mixedInput[i] = int16(max(-32768, min(32767, voice+fan+click)))
	}
	for start := 0; start+frame <= length; start += frame {
		clean := append([]int16(nil), cleanInput[start:start+frame]...)
		mixed := append([]int16(nil), mixedInput[start:start+frame]...)
		if deepFilter {
			if err := cleanDF.Process(clean); err != nil {
				t.Fatal(err)
			}
			if err := mixedDF.Process(mixed); err != nil {
				t.Fatal(err)
			}
			cleanVad := append([]int16(nil), clean...)
			mixedVad := append([]int16(nil), mixed...)
			cleanDSP.SpeechProbability = cleanModel.Process(cleanVad)
			mixedDSP.SpeechProbability = mixedModel.Process(mixedVad)
		} else {
			cleanDSP.SpeechProbability = cleanModel.Process(clean)
			mixedDSP.SpeechProbability = mixedModel.Process(mixed)
		}
		cleanDSP.Process(clean)
		mixedDSP.Process(mixed)
		copy(cleanOut[start:], clean)
		copy(mixedOut[start:], mixed)
	}
	if deepFilter {
		best, bestDelay := -1., 0
		for candidate := 0; candidate <= 4800; candidate += 24 {
			var cross, srcEnergy, outEnergy float64
			for i := warmup; i+candidate < warmup+len(speech); i += 48 {
				a, b := float64(cleanInput[i]), float64(cleanOut[i+candidate])
				cross += a * b
				srcEnergy += a * a
				outEnergy += b * b
			}
			score := cross / math.Sqrt(max(1, srcEnergy*outEnergy))
			if score > best {
				best, bestDelay = score, candidate
			}
		}
		delay = bestDelay
		t.Logf("DeepFilterNet measured stream lag %d samples (%.1f ms), correlation %.3f", delay, float64(delay)/48, best)
	}
	var cross, cleanEnergy, sourceCross, sourceEnergy float64
	for i := warmup + delay; i < warmup+len(speech); i++ {
		cross += float64(cleanOut[i]) * float64(mixedOut[i])
		cleanEnergy += float64(cleanOut[i]) * float64(cleanOut[i])
		sourceCross += float64(cleanInput[i-delay]) * float64(cleanOut[i])
		sourceEnergy += float64(cleanInput[i-delay]) * float64(cleanInput[i-delay])
	}
	speechGain := cross / max(1, cleanEnergy)
	voiceGain := sourceCross / max(1, sourceEnergy)
	var inputFan, inputClicks, outputFan, outputClicks float64
	for i := warmup + delay; i < warmup+len(speech); i++ {
		inputResidual := float64(mixedInput[i-delay]) - float64(cleanInput[i-delay])
		outputResidual := float64(mixedOut[i]) - speechGain*float64(cleanOut[i])
		if (i-delay)%7200 < 300 {
			inputClicks += inputResidual * inputResidual
			outputClicks += outputResidual * outputResidual
		} else {
			inputFan += inputResidual * inputResidual
			outputFan += outputResidual * outputResidual
		}
	}
	var quietInput, quietOutput float64
	for i := warmup + len(speech) + 4800; i < length; i++ {
		input := float64(mixedInput[i-delay])
		output := float64(mixedOut[i])
		quietInput += input * input
		quietOutput += output * output
	}
	return 10 * math.Log10(max(1, inputFan)/max(1, outputFan)), 10 * math.Log10(max(1, inputClicks)/max(1, outputClicks)), speechGain, voiceGain, 10 * math.Log10(max(1, quietInput)/max(1, quietOutput))
}
