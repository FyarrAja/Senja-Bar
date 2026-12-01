//go:build windows

package mic

import "testing"

func TestResolveMicEngine(t *testing.T) {
	tests := []struct {
		name      string
		config    Config
		available bool
		want      string
		wantError bool
	}{
		{"automatic AI", Config{NeuralSuppression: true, AIEngine: "auto"}, true, "DeepFilterNet3", false},
		{"automatic fallback", Config{NeuralSuppression: true, AIEngine: "auto"}, false, "RNNoise", false},
		{"lite mode", Config{NeuralSuppression: true, AIEngine: "rnnoise"}, true, "RNNoise", false},
		{"explicit missing AI", Config{NeuralSuppression: true, AIEngine: "deepfilter"}, false, "", true},
		{"plain DSP", Config{AIEngine: "deepfilter"}, true, "DSP", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveMicEngine(tt.config, tt.available)
			if got != tt.want || (err != nil) != tt.wantError {
				t.Fatalf("got %q, %v; want %q, error=%v", got, err, tt.want, tt.wantError)
			}
		})
	}
}

func TestToggleAIEngine(t *testing.T) {
	initial := Config{NeuralSuppression: true, AIEngine: "auto"}
	lite, err := ToggleAIEngine(initial, true)
	if err != nil || lite.AIEngine != "rnnoise" {
		t.Fatalf("AI to Lite: %+v, %v", lite, err)
	}
	ai, err := ToggleAIEngine(lite, true)
	if err != nil || ai.AIEngine != "deepfilter" {
		t.Fatalf("Lite to AI: %+v, %v", ai, err)
	}
	missing, err := ToggleAIEngine(lite, false)
	if err == nil || missing.AIEngine != "rnnoise" {
		t.Fatalf("missing model changed config: %+v, %v", missing, err)
	}
}

func TestSessionReportsActiveMicEngine(t *testing.T) {
	s := Session{neural: true}
	if s.Engine() != "RNNoise" {
		t.Fatal("RNNoise mode not reported")
	}
	s.deepFilterActive.Store(true)
	if s.Engine() != "DeepFilterNet3" {
		t.Fatal("AI mode not reported")
	}
	s.neural = false
	if s.Engine() != "DSP" {
		t.Fatal("DSP mode not reported")
	}
}
