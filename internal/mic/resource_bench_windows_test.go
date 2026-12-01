//go:build windows

package mic

import (
	"os"
	"testing"
)

// Run with explicit local DLL, model and speech fixture paths. This measures
// the cost of the actual 10 ms audio pipeline without opening a microphone.
func BenchmarkAudioEngines(b *testing.B) {
	speech := readSpeechFixture(b)
	b.Run("DSP", func(b *testing.B) {
		processor := Processor{Neural: true, Filtered: true, SmartVoice: true, GateDB: -38, InputGain: 1.05, SpeechProbability: .9}
		var frame [480]int16
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			copy(frame[:], speech[(i*480)%(len(speech)-480):])
			processor.Process(frame[:])
		}
	})
	if os.Getenv("SENJA_NEURAL_DLL") == "" {
		b.Skip("explicit native model integration")
	}
	b.Run("RNNoise", func(b *testing.B) {
		vad := neuralTestModel(b)
		var frame [480]int16
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			copy(frame[:], speech[(i*480)%(len(speech)-480):])
			vad.Process(frame[:])
		}
	})
	if os.Getenv("SENJA_DEEPFILTER_DLL") == "" || os.Getenv("SENJA_DEEPFILTER_MODEL") == "" {
		return
	}
	b.Run("DeepFilterNet3", func(b *testing.B) {
		filter, err := openDeepFilterSuppressor(os.Getenv("SENJA_DEEPFILTER_DLL"), os.Getenv("SENJA_DEEPFILTER_MODEL"))
		if err != nil {
			b.Fatal(err)
		}
		defer filter.Close()
		var frame [480]int16
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			copy(frame[:], speech[(i*480)%(len(speech)-480):])
			if err := filter.Process(frame[:]); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("FullAI", func(b *testing.B) {
		vad := neuralTestModel(b)
		filter, err := openDeepFilterSuppressor(os.Getenv("SENJA_DEEPFILTER_DLL"), os.Getenv("SENJA_DEEPFILTER_MODEL"))
		if err != nil {
			b.Fatal(err)
		}
		defer filter.Close()
		processor := Processor{Neural: true, Filtered: true, SmartVoice: true, GateDB: -38, InputGain: 1.05}
		var frame, vadFrame [480]int16
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			copy(frame[:], speech[(i*480)%(len(speech)-480):])
			copy(vadFrame[:], frame[:])
			processor.SpeechProbability = vad.Process(vadFrame[:])
			if err := filter.Process(frame[:]); err != nil {
				b.Fatal(err)
			}
			processor.Process(frame[:])
		}
	})
}
