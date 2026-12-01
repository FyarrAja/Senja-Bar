//go:build windows

package mic

import "fmt"

// ResolveMicEngine chooses a real available processor and reports an explicit
// AI request that cannot run instead of silently playing untreated audio.
func ResolveMicEngine(c Config, deepFilterAvailable bool) (string, error) {
	if !c.NeuralSuppression {
		return "DSP", nil
	}
	if c.AIEngine == "rnnoise" {
		return "RNNoise", nil
	}
	if deepFilterAvailable {
		return "DeepFilterNet3", nil
	}
	if c.AIEngine == "deepfilter" {
		return "", fmt.Errorf("model AI DeepFilterNet3 tidak ada di folder Senja; pilih Lite atau pulihkan file model")
	}
	return "RNNoise", nil
}

func ToggleAIEngine(c Config, deepFilterAvailable bool) (Config, error) {
	if !deepFilterAvailable {
		return c, fmt.Errorf("model AI DeepFilterNet3 belum ada di folder Senja")
	}
	c.NeuralSuppression = true
	if c.AIEngine == "rnnoise" {
		c.AIEngine = "deepfilter"
	} else {
		c.AIEngine = "rnnoise"
	}
	return c, nil
}
