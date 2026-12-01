//go:build windows

package mic

import (
	"math"
	"os"
	"testing"
)

func TestDeepFilterStrengthChangesNoiseAttenuation(t *testing.T) {
	dll, model := os.Getenv("SENJA_DEEPFILTER_DLL"), os.Getenv("SENJA_DEEPFILTER_MODEL")
	if dll == "" || model == "" {
		t.Skip("explicit native model integration")
	}
	energy := func(strength int) float64 {
		filter, err := openDeepFilterSuppressor(dll, model)
		if err != nil {
			t.Fatal(err)
		}
		defer filter.Close()
		if err := filter.SetStrength(strength); err != nil {
			t.Fatal(err)
		}
		var sum float64
		for frame := 0; frame < 100; frame++ {
			pcm := make([]int16, 480)
			for i := range pcm {
				pcm[i] = int16(4500 * math.Sin(2*math.Pi*float64(frame*480+i)*1100/48000))
			}
			if err := filter.Process(pcm); err != nil {
				t.Fatal(err)
			}
			if frame >= 50 {
				for _, sample := range pcm {
					sum += float64(sample) * float64(sample)
				}
			}
		}
		return sum
	}
	weak, strong := energy(0), energy(80)
	if strong >= weak*.8 {
		t.Fatalf("AI strength did not affect steady noise: weak %.0f strong %.0f", weak, strong)
	}
}
