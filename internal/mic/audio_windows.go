//go:build windows

package mic

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var mm = syscall.NewLazyDLL("winmm.dll")
var waveInAddBufferProc = mm.NewProc("waveInAddBuffer")
var waveOutWriteProc = mm.NewProc("waveOutWrite")

type Device struct {
	ID   uint32
	Name string
}
type caps struct {
	Manufacturer, Product uint16
	Version               uint32
	Name                  [32]uint16
	Formats               uint32
	Channels, Reserved    uint16
	Support               uint32
}
type format struct {
	Tag, Channels      uint16
	Rate, Bytes        uint32
	Align, Bits, Extra uint16
}
type header struct {
	Data             uintptr
	Length, Recorded uint32
	User             uintptr
	Flags, Loops     uint32
	Next, Reserved   uintptr
}

func Devices(input bool) []Device {
	prefix := "waveOut"
	if input {
		prefix = "waveIn"
	}
	count, _, _ := mm.NewProc(prefix + "GetNumDevs").Call()
	var devices []Device
	for i := uint32(0); i < uint32(count); i++ {
		var c caps
		r, _, _ := mm.NewProc(prefix+"GetDevCapsW").Call(uintptr(i), uintptr(unsafe.Pointer(&c)), unsafe.Sizeof(c))
		if r == 0 {
			devices = append(devices, Device{i, syscall.UTF16ToString(c.Name[:])})
		}
	}
	return devices
}
func check(op string, result uintptr) error {
	if result == 0 {
		return nil
	}
	var message [256]uint16
	mm.NewProc("waveInGetErrorTextW").Call(result, uintptr(unsafe.Pointer(&message[0])), 256)
	return fmt.Errorf("%s: %s (%d)", op, syscall.UTF16ToString(message[:]), result)
}

//go:uintptrescapes
func call(op string, args ...uintptr) error {
	r, _, _ := audioProc(op).Call(args...)
	return check(op, r)
}

func audioProc(op string) *syscall.LazyProc {
	switch op {
	case "waveInAddBuffer":
		return waveInAddBufferProc
	case "waveOutWrite":
		return waveOutWriteProc
	default:
		return mm.NewProc(op)
	}
}

type Session struct {
	captureOnly         bool
	route               bool
	neural              bool
	aiEngine            string
	stop, done          chan struct{}
	once                sync.Once
	peak                atomic.Uint32
	deepFilterActive    atomic.Bool
	mu                  sync.Mutex
	err                 error
	deep                atomic.Bool
	gate                atomic.Int32
	inputGain           atomic.Int32
	noiseReduction      atomic.Int32
	monitorVolume       atomic.Int32
	smartVoice          atomic.Bool
	headsetMode         atomic.Bool
	voiceEffect         atomic.Int32
	samplePreview       bool
	previewStage        atomic.Int32
	playbackSubmissions atomic.Uint32
	desiredMode         atomic.Int32
}

const (
	outputModeCapture = 0
	outputModeMonitor = 1 << 0
	outputModeRoute   = 1 << 1
)

func (s *Session) SetOutputMode(route, monitor bool) {
	mode := int32(outputModeCapture)
	if monitor {
		mode |= outputModeMonitor
	}
	if route {
		mode |= outputModeRoute
	}
	s.desiredMode.Store(mode)
}

type monitorPrefill struct {
	queued int
	paused bool
}

func (p *monitorPrefill) Begin(out uintptr, invoke func(string, ...uintptr) error) error {
	if err := invoke("waveOutPause", out); err != nil {
		return err
	}
	p.paused = true
	return nil
}

func (p *monitorPrefill) Submitted(out uintptr, invoke func(string, ...uintptr) error) error {
	if !p.paused {
		return nil
	}
	p.queued++
	if p.queued < 3 {
		return nil
	}
	if err := invoke("waveOutRestart", out); err != nil {
		return err
	}
	p.paused = false
	return nil
}

func (s *Session) Stop() { s.once.Do(func() { close(s.stop) }); <-s.done }
func (s *Session) Active() bool {
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}
func (s *Session) Engine() string {
	if !s.neural {
		return "DSP"
	}
	if s.deepFilterActive.Load() {
		return "DeepFilterNet3"
	}
	return "RNNoise"
}
func (s *Session) Error() error                  { s.mu.Lock(); defer s.mu.Unlock(); return s.err }
func (s *Session) Level() int                    { return int(s.peak.Load()) }
func (s *Session) Configure(deep bool, gate int) { s.deep.Store(deep); s.gate.Store(int32(gate)) }
func (s *Session) SetInputGain(gain int)         { s.inputGain.Store(int32(gain)) }
func (s *Session) SetNoiseReduction(strength int) {
	s.noiseReduction.Store(int32(max(0, min(100, strength))))
}
func (s *Session) SetMonitorVolume(volume int) {
	if !s.captureOnly && !s.samplePreview {
		volume = min(volume, 50)
	}
	s.monitorVolume.Store(int32(max(0, min(100, volume))))
}
func (s *Session) SetVoiceEffect(effect string) {
	switch effect {
	case "cewe":
		s.voiceEffect.Store(1)
	case "banana":
		s.voiceEffect.Store(2)
	default:
		s.voiceEffect.Store(0)
	}
}
func (s *Session) playbackScale() float64 {
	mode := s.desiredMode.Load()
	if (mode&outputModeRoute != 0 && mode&outputModeMonitor == 0) || (mode == outputModeCapture && s.route) {
		return 1
	}
	return float64(s.monitorVolume.Load()) / 100
}
func (s *Session) SetSmartVoice(enabled bool)  { s.smartVoice.Store(enabled) }
func (s *Session) SetHeadsetMode(enabled bool) { s.headsetMode.Store(enabled) }

// StartCapture processes the microphone locally; no audio is recorded or sent to another application.
func StartCapture(input Device, deep bool, gate int) (*Session, error) {
	return startSession(input, nil, deep, gate, false)
}

// StartMonitor plays the processed signal to an explicitly selected local output.
func StartMonitor(input, output Device, deep bool, gate int) (*Session, error) {
	found := false
	for _, d := range Devices(false) {
		if d == output {
			found = true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("output tidak ditemukan; pilih headset atau speaker lagi")
	}
	return startSession(input, &output, deep, gate, false)
}
func startSession(input Device, output *Device, deep bool, gate int, neural bool) (*Session, error) {
	return startSessionWithConfig(input, output, deep, gate, neural, nil)
}

func startSessionWithConfig(input Device, output *Device, deep bool, gate int, neural bool, config *Config) (*Session, error) {
	if DeviceKind(input.Name, true) == "virtual" {
		return nil, fmt.Errorf("pilih mikrofon fisik sebagai sumber")
	}
	found := false
	for _, d := range Devices(true) {
		if d == input {
			found = true
		}
	}
	if !found {
		return nil, fmt.Errorf("mikrofon terputus; muat ulang perangkat")
	}
	s := &Session{stop: make(chan struct{}), done: make(chan struct{}), captureOnly: true}
	s.neural = neural
	s.aiEngine = "auto"
	if config != nil {
		s.route = config.Route
		s.aiEngine = config.AIEngine
	}
	outputID := ^uint32(0)
	if output != nil {
		s.captureOnly = false
		outputID = output.ID
	}
	monitorActive := !s.captureOnly && !s.route
	if config != nil {
		monitorActive = config.Monitor || config.PreviewSample
	}
	s.SetOutputMode(s.route, monitorActive)
	s.Configure(deep, gate)
	s.SetMonitorVolume(70)
	if config != nil {
		s.samplePreview = config.PreviewSample
		s.SetInputGain(config.InputGain)
		s.SetNoiseReduction(config.NoiseReduction)
		s.SetMonitorVolume(config.MonitorVolume)
		s.SetSmartVoice(config.SmartVoice)
		s.SetHeadsetMode(config.HeadsetAuto)
	} else {
		s.SetHeadsetMode(IsHeadsetDevice(input.Name))
	}
	ready := make(chan error, 1)
	go func() {
		err := s.run(input.ID, outputID, ready)
		s.mu.Lock()
		s.err = err
		s.mu.Unlock()
		close(s.done)
	}()
	if err := <-ready; err != nil {
		<-s.done
		return nil, err
	}
	return s, nil
}
func (s *Session) run(input, output uint32, ready chan<- error) (err error) {
	if endAudioThread, priorityErr := beginAudioThread(); priorityErr == nil {
		defer endAudioThread()
	}
	signaled := false
	defer func() {
		if !signaled {
			ready <- err
		}
	}()
	var neural *neuralSuppressor
	var deepFilter *deepFilterSuppressor
	if s.neural {
		neural, err = openNeuralSuppressor()
		if err != nil {
			return
		}
		defer neural.Close()
		deepFilter, err = openLocalDeepFilterSuppressor(s.aiEngine)
		if err != nil {
			return
		}
		if deepFilter != nil {
			s.deepFilterActive.Store(true)
			defer deepFilter.Close()
		}
	}
	var in, out uintptr
	var cableOut, monitorWasapi *cableRenderer
	var monitorStart monitorPrefill
	kernel := syscall.NewLazyDLL("kernel32.dll")
	event, _, eventErr := kernel.NewProc("CreateEventW").Call(0, 1, 0, 0)
	if event == 0 {
		return fmt.Errorf("audio event: %w", eventErr)
	}
	defer kernel.NewProc("CloseHandle").Call(event)
	f := format{Tag: 1, Channels: 1, Rate: 48000, Bytes: 96000, Align: 2, Bits: 16}
	// Pinned Go storage remains valid while the Windows driver owns each header.
	// 10ms capture/playback blocks reduce delayed self-monitoring.
	const blockSamples = 480
	// Sample preview can tolerate a larger capture reserve while a game
	// briefly occupies the CPU; playback is queued as one complete sample.
	var inputData [24][blockSamples]int16
	var outputData [8][blockSamples]int16
	var processBuf [blockSamples]int16
	var inputs [24]header
	var outputs [8]header
	var pin runtime.Pinner
	defer pin.Unpin()
	preparedIn, preparedOut := 0, 0
	for i := range outputs {
		pin.Pin(&outputData[i][0])
		pin.Pin(&outputs[i])
		outputs[i] = header{Data: uintptr(unsafe.Pointer(&outputData[i][0])), Length: blockSamples * 2}
	}
	closeCable := func() {
		if cableOut != nil {
			cableOut.Close()
			cableOut = nil
		}
	}
	closeMonitor := func() {
		if monitorWasapi != nil {
			monitorWasapi.Close()
			monitorWasapi = nil
		}
		if out != 0 {
			mm.NewProc("waveOutReset").Call(out)
			for i := 0; i < preparedOut; i++ {
				mm.NewProc("waveOutUnprepareHeader").Call(out, uintptr(unsafe.Pointer(&outputs[i])), unsafe.Sizeof(header{}))
			}
			preparedOut = 0
			mm.NewProc("waveOutClose").Call(out)
			out = 0
		}
		monitorStart = monitorPrefill{}
	}
	openCable := func() error {
		if cableOut != nil {
			return nil
		}
		r, openErr := openCableRenderer()
		if openErr != nil {
			return openErr
		}
		cableOut = r
		return nil
	}
	openMonitor := func() error {
		if monitorWasapi != nil || out != 0 {
			return nil
		}
		if !s.samplePreview {
			if r, openErr := openDefaultRenderer(); openErr == nil {
				monitorWasapi = r
				return nil
			}
		}
		monitorDev := ^uint32(0)
		if !s.route && output != ^uint32(0) {
			monitorDev = output
		}
		if openErr := call("waveOutOpen", uintptr(unsafe.Pointer(&out)), uintptr(monitorDev), uintptr(unsafe.Pointer(&f)), event, 0, 0x50000); openErr != nil {
			return openErr
		}
		if !s.samplePreview {
			for i := range outputs {
				outputs[i] = header{Data: uintptr(unsafe.Pointer(&outputData[i][0])), Length: blockSamples * 2}
				if prepErr := call("waveOutPrepareHeader", out, uintptr(unsafe.Pointer(&outputs[i])), unsafe.Sizeof(header{})); prepErr != nil {
					closeMonitor()
					return prepErr
				}
				preparedOut++
			}
			if beginErr := monitorStart.Begin(out, call); beginErr != nil {
				closeMonitor()
				return beginErr
			}
		}
		return nil
	}
	currentMode := s.desiredMode.Load()
	if currentMode&outputModeRoute != 0 {
		if err = openCable(); err != nil {
			closeCable()
			return
		}
	}
	if currentMode&outputModeMonitor != 0 {
		if monErr := openMonitor(); monErr != nil {
			if cableOut == nil {
				closeCable()
				closeMonitor()
				return monErr
			}
		}
	}
	defer func() {
		closeCable()
		closeMonitor()
	}()
	if err = call("waveInOpen", uintptr(unsafe.Pointer(&in)), uintptr(input), uintptr(unsafe.Pointer(&f)), event, 0, 0x50000); err != nil {
		return
	}
	defer mm.NewProc("waveInClose").Call(in)
	defer func() {
		mm.NewProc("waveInReset").Call(in)
		for i := 0; i < preparedIn; i++ {
			mm.NewProc("waveInUnprepareHeader").Call(in, uintptr(unsafe.Pointer(&inputs[i])), unsafe.Sizeof(header{}))
		}
	}()
	for i := range inputs {
		pin.Pin(&inputData[i][0])
		pin.Pin(&inputs[i])
		inputs[i] = header{Data: uintptr(unsafe.Pointer(&inputData[i][0])), Length: blockSamples * 2}
		if err = call("waveInPrepareHeader", in, uintptr(unsafe.Pointer(&inputs[i])), unsafe.Sizeof(header{})); err != nil {
			return
		}
		preparedIn++
		if err = call("waveInAddBuffer", in, uintptr(unsafe.Pointer(&inputs[i])), unsafe.Sizeof(header{})); err != nil {
			return
		}
	}
	if err = call("waveInStart", in); err != nil {
		return
	}
	ready <- nil
	signaled = true
	p := Processor{}
	p.Neural = s.neural
	p.Filtered = deepFilter != nil
	lastAIStrength := -1
	var vadInput [480]int16
	// Wake on driver completion, rather than relying on Go timer polling
	// while a game is loading. Timeout keeps stop/device-loss checks bounded.
	wait := kernel.NewProc("WaitForSingleObject")
	resetEvent := kernel.NewProc("ResetEvent")
	cableFade, monitorFade := 0.0, 0.0
	var previewPCM []int16
	previewWarmup := 9600
	if s.samplePreview {
		previewPCM = make([]int16, 0, 3*48000)
		s.previewStage.Store(0)
		defer func() { clear(previewPCM) }()
	}
	lastInput := time.Now()
	var outputBlocked time.Time
	warmupBlocks := 0
	if !s.samplePreview {
		warmupBlocks = 2
	}
	monitorWarmup := 0
	silentFrames := 0
	next := 0
	for {
		select {
		case <-s.stop:
			return nil
		default:
		}
		if !s.samplePreview {
			if desired := s.desiredMode.Load(); desired != currentMode {
				if desired&outputModeRoute == 0 && currentMode&outputModeRoute != 0 {
					closeCable()
				}
				if desired&outputModeRoute != 0 && currentMode&outputModeRoute == 0 {
					if err = openCable(); err != nil {
						if monitorWasapi == nil && out == 0 {
							return
						}
					}
					cableFade = 0
				}
				if desired&outputModeMonitor == 0 && currentMode&outputModeMonitor != 0 {
					closeMonitor()
					monitorWarmup = 0
				}
				if desired&outputModeMonitor != 0 && currentMode&outputModeMonitor == 0 {
					if monErr := openMonitor(); monErr != nil && cableOut == nil {
						return monErr
					}
					monitorFade = 0
					monitorWarmup = 2
				}
				currentMode = desired
			}
		}
		if result, _, waitErr := wait.Call(event, 10); result == 0xffffffff {
			return fmt.Errorf("audio event wait: %w", waitErr)
		}
		// Reset before inspecting all headers, so a completion racing with
		// the reset is still observed in the header flags.
		resetEvent.Call(event)
		// Consume capture headers in order, including after a scheduling stall.
		for consumed := 0; consumed < len(inputs); consumed++ {
			i := next
			if atomic.LoadUint32(&inputs[i].Flags)&1 == 0 {
				break
			}
			lastInput = time.Now()
			next = (next + 1) % len(inputs)
			n := int(inputs[i].Recorded / 2)
			if n > blockSamples {
				n = blockSamples
			}
			copy(processBuf[:n], inputData[i][:n])
			var maxAbs int32
			for k := 0; k < n; k++ {
				v := int32(processBuf[k])
				if v < 0 {
					v = -v
				}
				if v > maxAbs {
					maxAbs = v
				}
			}
			// When the gate is closed, monitor with lightweight RNNoise VAD (<0.5% CPU)
			// and only wake heavy DeepFilterNet3 inference when speech/signal rises.
			roomCeiling := max(int32(48), min(int32(160), int32(p.quietFloor*32768*1.5)))
			if maxAbs >= roomCeiling || p.hold > 0 {
				silentFrames = 0
			} else if silentFrames < 1000 {
				silentFrames++
			}
			idleGateClosed := silentFrames >= 40 && p.hold == 0 && p.gain < 0.015
			if deepFilter != nil && !idleGateClosed {
				strength := int(s.noiseReduction.Load())
				if strength != lastAIStrength {
					if err = deepFilter.SetStrength(strength); err != nil {
						return
					}
					lastAIStrength = strength
				}
			}
			smartVoice := s.smartVoice.Load()
			if idleGateClosed && neural != nil {
				// Lightweight VAD probe on copy so processBuf stays clean if speech starts next frame.
				copy(vadInput[:], processBuf[:n])
				prob := neural.Process(vadInput[:])
				p.SpeechProbability = prob
				if prob >= 0.08 && deepFilter != nil && n == len(vadInput) {
					silentFrames = 0
					if err = deepFilter.Process(processBuf[:n]); err != nil {
						return
					}
				}
			} else if neural != nil {
				if deepFilter != nil && n == len(vadInput) {
					if err = deepFilter.Process(processBuf[:n]); err != nil {
						return
					}
					if smartVoice {
						copy(vadInput[:], processBuf[:n])
						p.SpeechProbability = neural.Process(vadInput[:])
					} else {
						p.SpeechProbability = 1
					}
				} else {
					p.SpeechProbability = neural.Process(processBuf[:n])
				}
			}
			p.Deep = s.deep.Load()
			p.GateDB = float64(s.gate.Load())
			p.InputGain = float64(s.inputGain.Load()) / 100
			p.NoiseReduction = int(s.noiseReduction.Load())
			p.SmartVoice = smartVoice
			p.HeadsetMode = s.headsetMode.Load()
			switch s.voiceEffect.Load() {
			case 1:
				p.VoiceEffect = "cewe"
			case 2:
				p.VoiceEffect = "banana"
			default:
				p.VoiceEffect = ""
			}
			s.peak.Store(uint32(p.Process(processBuf[:n]) * 100))
			if s.samplePreview {
				skip := min(previewWarmup, n)
				previewWarmup -= skip
				if previewWarmup == 0 {
					s.previewStage.Store(1)
				}
				previewPCM = append(previewPCM, processBuf[skip:skip+min(n-skip, cap(previewPCM)-len(previewPCM))]...)
				if len(previewPCM) == cap(previewPCM) {
					// Break the acoustic feedback loop BEFORE any sample is played.
					if err = call("waveInStop", in); err != nil {
						return
					}
					if err = call("waveInReset", in); err != nil {
						return
					}
					s.previewStage.Store(2)
					return s.playSample(out, event, previewPCM)
				}
			} else if warmupBlocks > 0 {
				warmupBlocks--
			} else if n > 0 {
				if cableOut != nil {
					var cableBuf [blockSamples]int16
					for k := 0; k < n; k++ {
						cableFade = min(1, cableFade+1.0/1440)
						cableBuf[k] = int16(float64(processBuf[k]) * cableFade)
					}
					if cableErr := cableOut.Write(cableBuf[:n]); cableErr != nil {
						closeCable()
						if monitorWasapi == nil && out == 0 {
							return cableErr
						}
					}
				}
				if monitorWarmup > 0 {
					monitorWarmup--
				} else if monitorWasapi != nil {
					var monBuf [blockSamples]int16
					monScale := float64(s.monitorVolume.Load()) / 100
					for k := 0; k < n; k++ {
						monitorFade = min(1, monitorFade+1.0/1440)
						monBuf[k] = int16(float64(processBuf[k]) * monScale * monitorFade)
					}
					if monErr := monitorWasapi.WriteMonitor(monBuf[:n]); monErr != nil {
						closeMonitor()
						if cableOut == nil {
							return monErr
						}
					}
				} else if out != 0 {
					j := -1
					for k := range outputs {
						if atomic.LoadUint32(&outputs[k].Flags)&16 == 0 {
							j = k
							break
						}
					}
					if j < 0 {
						if cableOut == nil {
							if outputBlocked.IsZero() {
								outputBlocked = time.Now()
							}
							if time.Since(outputBlocked) > time.Second {
								return fmt.Errorf("output audio tidak merespons; pilih ulang headset")
							}
						}
					} else {
						outputBlocked = time.Time{}
						monScale := float64(s.monitorVolume.Load()) / 100
						for k := 0; k < n; k++ {
							monitorFade = min(1, monitorFade+1.0/1440)
							outputData[j][k] = int16(float64(processBuf[k]) * monScale * monitorFade)
						}
						outputs[j].Length = uint32(n * 2)
						if monErr := call("waveOutWrite", out, uintptr(unsafe.Pointer(&outputs[j])), unsafe.Sizeof(header{})); monErr != nil {
							closeMonitor()
							if cableOut == nil {
								return monErr
							}
						} else if monErr = monitorStart.Submitted(out, call); monErr != nil {
							closeMonitor()
							if cableOut == nil {
								return monErr
							}
						}
					}
				}
			}
			inputs[i].Recorded = 0
			if err = call("waveInAddBuffer", in, uintptr(unsafe.Pointer(&inputs[i])), unsafe.Sizeof(header{})); err != nil {
				return
			}
		}
		if time.Since(lastInput) > 3*time.Second {
			return fmt.Errorf("tidak ada data mikrofon; periksa koneksi dan izin mikrofon Windows")
		}
	}
}
