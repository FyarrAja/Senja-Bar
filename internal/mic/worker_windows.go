//go:build windows

package mic

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type Config struct {
	Input                string
	Deep                 bool
	Gate                 int
	Enabled              bool
	InputGain            int
	Monitor              bool
	Output               string
	NoiseReduction       int
	MonitorVolume        int
	SmartVoice           bool
	HeadsetAuto          bool
	VoiceEffect          string `json:",omitempty"`
	NeuralSuppression    bool
	AIEngine             string
	PreviewSample        bool
	LiveMonitorRequested bool
	Route                bool
	RouteRequested       bool
}
type Status struct {
	Active  bool
	Level   int
	Message string
	Engine  string
	Updated time.Time
}

func directory() string { return filepath.Join(os.Getenv("LOCALAPPDATA"), "Senja") }
func Load() Config {
	c := Config{Gate: -38, InputGain: 100, NoiseReduction: 72, MonitorVolume: 50, SmartVoice: true, NeuralSuppression: true, AIEngine: "auto", HeadsetAuto: true}
	b, err := os.ReadFile(filepath.Join(directory(), "mic.json"))
	if err == nil {
		_ = json.Unmarshal(b, &c)
	}
	if c.Gate < -60 || c.Gate > -20 {
		c.Gate = -38
	}
	if c.InputGain < 25 || c.InputGain > 200 {
		c.InputGain = 100
	}
	c.NoiseReduction = max(0, min(100, c.NoiseReduction))
	c.MonitorVolume = max(0, min(100, c.MonitorVolume))
	if c.AIEngine != "auto" && c.AIEngine != "deepfilter" && c.AIEngine != "rnnoise" {
		c.AIEngine = "auto"
	}
	return c
}
func Save(c Config) error { return writeJSON("mic.json", c) }

// Each new test requires a fresh choice to hear live playback. Never replay a
// persisted monitor setting unexpectedly when the microphone is started again.
func PrepareTest(c Config) Config {
	c.Enabled = true
	c.Monitor = false
	c.PreviewSample = false
	c.LiveMonitorRequested = false
	c.Route, c.RouteRequested = false, false
	return c
}

// ToggleLive owns both capture and playback; turning it off automatically
// returns to virtual microphone routing when VB-CABLE is available.
func ToggleLive(c Config, active bool) Config {
	return toggleLive(c, active, AutoRouteAvailable())
}

func toggleLive(c Config, active, autoRoute bool) Config {
	on := !(active && c.Monitor)
	c.Enabled, c.Monitor, c.LiveMonitorRequested = on, on, on
	c.PreviewSample = false
	if autoRoute {
		c.Enabled, c.Route, c.RouteRequested = true, true, true
	} else {
		c.Route, c.RouteRequested = false, false
	}
	if on {
		c.MonitorVolume = min(50, c.MonitorVolume)
	}
	return c
}

func ToggleRoute(c Config, active bool) Config {
	on := !(active && c.Route)
	c.Enabled, c.Route, c.RouteRequested = on, on, on
	c.Monitor, c.LiveMonitorRequested, c.PreviewSample = false, false, false
	return c
}

func AutoRouteAvailable() bool {
	_, err := routeOutputFrom(Devices(false))
	return err == nil
}

func PickDefaultInput(devices []Device) string {
	for _, d := range devices {
		if DeviceKind(d.Name, true) != "virtual" && strings.Contains(strings.ToLower(d.Name), "rexus") {
			return d.Name
		}
	}
	for _, d := range devices {
		if IsHeadsetDevice(d.Name) {
			return d.Name
		}
	}
	for _, d := range devices {
		if DeviceKind(d.Name, true) != "virtual" {
			return d.Name
		}
	}
	if len(devices) > 0 {
		return devices[0].Name
	}
	return ""
}

func pickDefaultInput(devices []Device) string {
	return PickDefaultInput(devices)
}

// ApplyHeadsetAuto configures calm, natural headset tuning without harsh
// sibilance, excessive compression ("borax"), or boosted room rumble.
func ApplyHeadsetAuto(c Config) Config {
	c.Deep = false
	c.SmartVoice = true
	c.HeadsetAuto = true
	c.NeuralSuppression = true
	if c.NoiseReduction < 65 || c.NoiseReduction > 75 {
		c.NoiseReduction = 70
	}
	if c.InputGain < 75 || c.InputGain > 110 {
		c.InputGain = 100
	}
	c.MonitorVolume = min(50, max(25, c.MonitorVolume))
	return c
}

func autoRouteAlreadyRunning(c Config, meterLive bool) bool {
	return meterLive && (c.Monitor || c.PreviewSample || c.Route)
}

func EnsureAutoRoute() error {
	_, _, _ = EnsureSafeDefaultPlayback()
	c := Load()
	_, meterLive := readMeter()
	if autoRouteAlreadyRunning(c, meterLive) {
		return nil
	}
	devices := Devices(true)
	inputFound := false
	for _, d := range devices {
		if d.Name == c.Input {
			inputFound = true
			break
		}
	}
	if c.Input == "" || !inputFound {
		c.Input = PickDefaultInput(devices)
	}
	if c.Input == "" {
		return nil
	}
	if _, err := routeOutputFrom(Devices(false)); err != nil {
		_ = writeJSON("mic-status.json", Status{Message: err.Error(), Updated: time.Now()})
		return err
	}
	c.Enabled = true
	c.Route, c.RouteRequested = true, true
	c.Monitor, c.LiveMonitorRequested, c.PreviewSample = false, false, false
	if err := Save(c); err != nil {
		_ = writeJSON("mic-status.json", Status{Message: err.Error(), Updated: time.Now()})
		return err
	}
	if !meterLive {
		if err := Launch(); err != nil {
			_ = writeJSON("mic-status.json", Status{Message: err.Error(), Updated: time.Now()})
			return err
		}
	}
	return nil
}
func Disable() error {
	c := Load()
	if !c.Enabled {
		return nil
	}
	c.Enabled = false
	c.Monitor, c.PreviewSample, c.LiveMonitorRequested = false, false, false
	c.Route, c.RouteRequested = false, false
	return Save(c)
}

// EnsureStartupAudio restores active mic and headset workers on boot without
// overwriting user preferences if endpoints are still enumerating.
func EnsureStartupAudio() {
	c := Load()
	if c.Enabled && (c.Route || c.Monitor) {
		if !autoRouteAlreadyRunning(c, ReadStatus().Active) {
			_ = Launch()
		}
	} else {
		_ = EnsureAutoRoute()
	}
	if hc := LoadHeadset(); hc.Enabled && !ReadHeadsetStatus().Active {
		_ = LaunchHeadset()
	}
}
func writeJSON(name string, v any) error {
	if err := os.MkdirAll(directory(), 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(directory(), name)
	if err = os.WriteFile(path+".tmp", b, 0600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
func ReadStatus() Status {
	if s, ok := readMeter(); ok {
		return s
	}
	return readStatusFile()
}
func readStatusFile() Status {
	var s Status
	b, _ := os.ReadFile(filepath.Join(directory(), "mic-status.json"))
	_ = json.Unmarshal(b, &s)
	if time.Since(s.Updated) > 3*time.Second {
		s.Active = false
		s.Level = 0
		if s.Message == "" || strings.HasPrefix(s.Message, "Aktif") || strings.HasPrefix(s.Message, "Uji mic aktif") {
			s.Message = "Mikrofon belum aktif"
		}
	}
	return s
}
func openParentWatchdog() func() bool {
	raw := os.Getenv("SENJA_PARENT_PID")
	if raw == "" {
		return func() bool { return false }
	}
	pid, err := strconv.Atoi(raw)
	if err != nil || pid <= 0 {
		return func() bool { return false }
	}
	k := syscall.NewLazyDLL("kernel32.dll")
	const synchronize = 0x00100000
	h, _, _ := k.NewProc("OpenProcess").Call(synchronize, 0, uintptr(pid))
	if h == 0 {
		return func() bool { return true }
	}
	wait := k.NewProc("WaitForSingleObject")
	return func() bool {
		r, _, _ := wait.Call(h, 0)
		return r == 0
	}
}

func Launch() error {
	path, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(path, "--mic-engine")
	cmd.Env = append(os.Environ(), fmt.Sprintf("SENJA_PARENT_PID=%d", os.Getpid()))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err = cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
func RunWorker() {
	debug.SetGCPercent(50)
	parentExited := openParentWatchdog()
	if parentExited() {
		return
	}
	k := syscall.NewLazyDLL("kernel32.dll")
	name, _ := syscall.UTF16PtrFromString("Local\\SenjaMicWorker")
	h, _, e := k.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return
	}
	defer k.NewProc("CloseHandle").Call(h)
	if e == syscall.Errno(183) {
		return
	}
	c := Load()
	if !c.Enabled {
		return
	}
	if !c.PreviewSample {
		liveRequested := c.LiveMonitorRequested
		routeRequested := c.RouteRequested
		c = PrepareTest(c)
		c.Monitor = liveRequested
		c.Route = routeRequested
	}
	if c.Route {
		_, _, _ = EnsureSafeDefaultPlayback()
	}
	if err := Save(c); err != nil {
		_ = writeJSON("mic-status.json", Status{Message: err.Error(), Updated: time.Now()})
		return
	}
	session, err := startConfigured(c)
	if err != nil {
		_ = writeJSON("mic-status.json", Status{Message: err.Error(), Updated: time.Now()})
		return
	}
	defer func() { session.Stop() }()
	session.SetInputGain(c.InputGain)
	session.SetNoiseReduction(c.NoiseReduction)
	session.SetMonitorVolume(c.MonitorVolume)
	session.SetSmartVoice(c.SmartVoice)
	session.SetHeadsetMode(c.HeadsetAuto)
	session.SetVoiceEffect(c.VoiceEffect)
	meter := openMeter(true)
	defer meter.close()
	defer func() { meter.publish(Status{Updated: time.Now()}) }()
	ticker := time.NewTicker(80 * time.Millisecond)
	defer ticker.Stop()
	lastConfig := time.Time{}
	lastJSON := time.Time{}
	lastMeter := time.Time{}
	var lastPublished Status
	lastMessage := ""
	lastPlaybackGuard := time.Now()
	lastParentCheck := time.Now()
	lastConfigMod := time.Time{}
	configPath := filepath.Join(directory(), "mic.json")
	for {
		now := time.Now()
		s := Status{Active: session.Active(), Level: session.Level(), Message: "Uji mic aktif · pemrosesan lokal Senja", Engine: session.Engine(), Updated: now}
		if c.Route && c.Monitor {
			s.Message = "Dengar sendiri & kirim ke semua aplikasi aktif"
		} else if c.Monitor {
			s.Message = "Dengar langsung aktif · gunakan headset"
		} else if c.Route {
			s.Message = "Kirim ke input virtual aktif · pilih CABLE Output di aplikasi suara/game"
		}
		if c.PreviewSample {
			switch session.previewStage.Load() {
			case 0:
				s.Message = "Menyiapkan mic · tunggu sebentar"
			case 1:
				s.Message = "Bicara 3 detik · contoh hanya di RAM"
			case 2:
				s.Message = "Memutar sekali · tangkapan mic dihentikan"
			}
		}
		if !s.Active {
			if err := session.Error(); err != nil {
				s.Message = err.Error()
			} else {
				s.Message = "Mikrofon dihentikan"
				if c.PreviewSample {
					s.Message = "Contoh selesai · tidak ada file disimpan"
				}
			}
		}
		if !s.Active || s.Active != lastPublished.Active || s.Level != lastPublished.Level || s.Message != lastPublished.Message || s.Engine != lastPublished.Engine || now.Sub(lastMeter) >= 250*time.Millisecond {
			meter.publish(s)
			lastPublished = s
			lastMeter = now
		}
		if !s.Active || s.Message != lastMessage || now.Sub(lastJSON) >= 3*time.Second {
			_ = writeJSON("mic-status.json", s)
			lastJSON = now
			lastMessage = s.Message
		}
		if !s.Active {
			current := Load()
			current.Enabled, current.Monitor, current.PreviewSample, current.LiveMonitorRequested = false, false, false, false
			current.Route, current.RouteRequested = false, false
			_ = Save(current)
			return
		}
		<-ticker.C
		if time.Since(lastParentCheck) >= 2*time.Second {
			lastParentCheck = time.Now()
			if parentExited() {
				session.Stop()
				_ = writeJSON("mic-status.json", Status{Message: "Mikrofon dihentikan", Updated: time.Now()})
				return
			}
		}
		if time.Since(lastConfig) < 120*time.Millisecond {
			continue
		}
		if c.Route && time.Since(lastPlaybackGuard) >= 30*time.Second {
			_, _, _ = EnsureSafeDefaultPlayback()
			lastPlaybackGuard = time.Now()
		}
		lastConfig = time.Now()
		if info, statErr := os.Stat(configPath); statErr == nil {
			if info.ModTime().Equal(lastConfigMod) {
				continue
			}
			lastConfigMod = info.ModTime()
		}
		next := Load()
		if next.LiveMonitorRequested {
			next.LiveMonitorRequested = false
			_ = Save(next)
		}
		if next.RouteRequested {
			next.RouteRequested = false
			_ = Save(next)
		}
		if !next.Enabled {
			session.Stop()
			_ = writeJSON("mic-status.json", Status{Message: "Mikrofon dihentikan", Updated: time.Now()})
			return
		}
		if next.Input != c.Input || next.NeuralSuppression != c.NeuralSuppression || next.AIEngine != c.AIEngine || next.PreviewSample != c.PreviewSample {
			session.Stop()
			replacement, err := startConfigured(next)
			if err != nil {
				_ = writeJSON("mic-status.json", Status{Message: err.Error(), Updated: time.Now()})
				return
			}
			session = replacement
			c = next
		} else if next.Monitor != c.Monitor || next.Route != c.Route {
			if next.Route && !c.Route {
				_, _, _ = EnsureSafeDefaultPlayback()
				lastPlaybackGuard = time.Now()
			}
			session.SetOutputMode(next.Route, next.Monitor)
			c = next
		}
		session.Configure(next.Deep, next.Gate)
		session.SetInputGain(next.InputGain)
		session.SetNoiseReduction(next.NoiseReduction)
		session.SetMonitorVolume(next.MonitorVolume)
		session.SetSmartVoice(next.SmartVoice)
		session.SetHeadsetMode(next.HeadsetAuto)
		session.SetVoiceEffect(next.VoiceEffect)
	}
}

func startConfigured(c Config) (*Session, error) {
	var input Device
	found := false
	for _, d := range Devices(true) {
		if d.Name == c.Input {
			input = d
			found = true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("mikrofon tidak ditemukan; muat ulang perangkat")
	}
	if c.Route {
		output, err := routeOutputFrom(Devices(false))
		if err != nil {
			return nil, err
		}
		return startSessionWithConfig(input, &output, c.Deep, c.Gate, c.NeuralSuppression, &c)
	}
	if !c.Monitor && !c.PreviewSample {
		return startSessionWithConfig(input, nil, c.Deep, c.Gate, c.NeuralSuppression, &c)
	}
	// WAVE_MAPPER resolves the current Windows preferred playback device.
	// Old per-PC output names in migrated profiles are deliberately ignored.
	output := defaultPreviewOutput()
	return startSessionWithConfig(input, &output, c.Deep, c.Gate, c.NeuralSuppression, &c)
}

func routeOutputFrom(devices []Device) (Device, error) {
	var found Device
	for _, d := range devices {
		name := strings.ToLower(d.Name)
		if !strings.HasPrefix(name, "cable input (") || !strings.Contains(name, "vb-audio") {
			continue
		}
		if found.Name != "" {
			return Device{}, fmt.Errorf("lebih dari satu CABLE Input; pilih perangkat virtual secara manual")
		}
		found = d
	}
	if found.Name == "" {
		return Device{}, fmt.Errorf("VB-CABLE Input tidak ditemukan; periksa instalasi VB-CABLE")
	}
	return found, nil
}

func defaultPreviewOutput() Device {
	return Device{ID: ^uint32(0), Name: "Output default Windows"}
}
