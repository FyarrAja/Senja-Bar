//go:build windows

package resources

import (
	"encoding/json"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Status struct {
	Message        string    `json:"message"`
	Trimmed        int       `json:"trimmed"`
	WorkingSetDrop uint64    `json:"workingSetDrop"`
	EcoProcesses   int       `json:"ecoProcesses"`
	Failed         int       `json:"failed"`
	Skipped        int       `json:"skipped"`
	Updated        time.Time `json:"updated"`
	LastTrim       string    `json:"lastTrim,omitempty"`
}

func StatusPath() string { return filepath.Join(filepath.Dir(Path()), "resources-status.json") }
func ReadStatus() Status {
	var s Status
	b, _ := os.ReadFile(StatusPath())
	_ = json.Unmarshal(b, &s)
	return s
}
func (s Status) save() {
	s.Updated = time.Now()
	b, _ := json.Marshal(s)
	p := StatusPath() + ".tmp"
	if os.WriteFile(p, b, 0600) == nil {
		_ = os.Rename(p, StatusPath())
	}
}

type observation struct {
	created, trimAttempt, lastBefore, lastAfter, lastSeenWS uint64
	background, lastTrimAt                                  time.Time
	refaultStrikes                                          int
}
type applied struct {
	handle   windows.Handle
	original powerState
	path     string
	created  uint64
}
type request struct {
	config  Config
	manual  bool
	pid     uint32
	created uint64
}
type Manager struct {
	requests      chan request
	wake          chan struct{}
	done, stopped chan struct{}
	once          sync.Once
	active        atomic.Bool
}

func needsPeriodicObservation(cfg Config) bool {
	return (cfg.AllBackground || len(cfg.Paths) > 0) && (cfg.Automatic || cfg.EcoCPU)
}

func Start() *Manager {
	m := &Manager{requests: make(chan request, 8), wake: make(chan struct{}, 1), done: make(chan struct{}), stopped: make(chan struct{})}
	go m.run()
	m.Reload(false)
	return m
}
func (m *Manager) Reload(manual bool) bool {
	return m.enqueue(request{config: Load(), manual: manual})
}

func (m *Manager) TrimApp(pid uint32, created uint64) bool {
	return pid != 0 && created != 0 && m.enqueue(request{config: Load(), manual: true, pid: pid, created: created})
}

func (m *Manager) enqueue(req request) bool {
	if m == nil {
		return false
	}
	select {
	case <-m.done:
		return false
	default:
	}
	select {
	case m.requests <- req:
		return true
	default:
		return false
	}
}
func (m *Manager) Wake() {
	if m != nil && m.active.Load() {
		select {
		case m.wake <- struct{}{}:
		default:
		}
	}
}
func (m *Manager) Close() {
	if m != nil {
		m.once.Do(func() { close(m.done); <-m.stopped })
	}
}

func ProtectedSnapshot() ([]Candidate, bool, bool, error) {
	all, err := Snapshot()
	if err != nil {
		return nil, false, true, err
	}
	// The worker uses a temporary MTA; never change the engine UI's COM model.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := ole.NewProc("CoInitializeEx").Call(0, 0)
	audioOK := int32(hr) >= 0
	seeds := map[uint32]bool{}
	if audioOK {
		audio, e := audioProcesses()
		audioOK = e == nil
		for pid := range audio {
			seeds[pid] = true
		}
		ole.NewProc("CoUninitialize").Call()
	}
	pid, paused := foreground()
	seeds[pid] = true
	for _, p := range all {
		if !p.Minimized {
			seeds[p.PID] = true
		}
	}
	protected := protectedFamily(all, seeds)
	for i := range all {
		if sensitive(all[i].Path) {
			all[i].Protected = "Sistem / game / multimedia"
		} else if protected[all[i].PID] {
			all[i].Protected = "Aktif / audio / proses terkait"
		} else if !all[i].Minimized {
			all[i].Protected = "Jendela masih terbuka"
		} else if !audioOK {
			all[i].Protected = "Pemeriksaan audio belum tersedia"
		}
	}
	return all, audioOK, paused, nil
}

func (m *Manager) run() {
	defer close(m.stopped)
	cfg := Config{}
	history := map[uint32]observation{}
	states := map[uint32]applied{}
	var prevCPU systemCPUTimes
	var hasPrevCPU bool
	lastTrim := ReadStatus().LastTrim
	save := func(s Status) {
		if s.Trimmed > 0 {
			lastTrim = s.Message
		}
		s.LastTrim = lastTrim
		s.save()
	}
	restore := func(pid uint32) bool {
		s := states[pid]
		// Only restore our owned execution-speed bit; preserve unrelated flags and
		// do not overwrite a different policy applied by the app in the meantime.
		current, e := readPower(s.handle)
		if e == nil && current.Control&1 != 0 && current.State&1 != 0 {
			current.Control = (current.Control &^ 1) | (s.original.Control & 1)
			current.State = (current.State &^ 1) | (s.original.State & 1)
			e = writePower(s.handle, current)
		}
		if e != nil {
			var code uint32
			if windows.GetExitCodeProcess(s.handle, &code) == nil && code == 259 {
				return false
			}
		}
		windows.CloseHandle(s.handle)
		delete(states, pid)
		return true
	}
	defer func() {
		for pid := range states {
			restore(pid)
			if s, ok := states[pid]; ok {
				windows.CloseHandle(s.handle)
			}
		}
	}()
	var timer *time.Ticker
	var ticks <-chan time.Time
	var tickInterval time.Duration
	setTickInterval := func(d time.Duration) {
		if d == 0 {
			if timer != nil {
				timer.Stop()
				timer = nil
				ticks = nil
				tickInterval = 0
			}
			return
		}
		if timer != nil && tickInterval == d {
			return
		}
		if timer != nil {
			timer.Stop()
		}
		timer = time.NewTicker(d)
		ticks = timer.C
		tickInterval = d
	}
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	scan := func(req request) {
		manual := req.manual
		fg, fullscreen := foreground()
		path := foregroundPath(fg)
		if reason := trimPauseReason(path, fullscreen, 0); reason != "" {
			if fullscreen && (cfg.Automatic || cfg.EcoCPU) {
				setTickInterval(30 * time.Second)
			}
			for pid := range states {
				restore(pid)
			}
			save(Status{Message: "Dijeda: " + reason + ".", EcoProcesses: len(states)})
			return
		}
		memPercent := systemMemoryPercent()
		if cfg.Automatic || cfg.EcoCPU {
			wantInterval := 15 * time.Second
			if memPercent < 60 && !cfg.EcoCPU && len(states) == 0 {
				wantInterval = 30 * time.Second
			}
			setTickInterval(wantInterval)
		}
		var pauseReason string
		if manual || cfg.Automatic {
			load := -1.0
			if after, ok := readSystemCPUTimes(); ok {
				if hasPrevCPU && !manual {
					load = systemCPULoad(prevCPU, after)
				} else {
					sample := time.NewTimer(200 * time.Millisecond)
					select {
					case <-m.done:
						sample.Stop()
						return
					case <-sample.C:
					}
					if after2, ok2 := readSystemCPUTimes(); ok2 {
						load = systemCPULoad(after, after2)
						after = after2
					}
				}
				prevCPU, hasPrevCPU = after, true
			}
			pauseReason = trimPauseReason(path, false, load)
			if pauseReason != "" && !cfg.EcoCPU && len(states) == 0 {
				save(Status{Message: "Trim dijeda: " + pauseReason + "."})
				return
			}
		}
		now := time.Now()
		all, audioOK, paused, err := ProtectedSnapshot()
		if err != nil {
			for pid := range states {
				restore(pid)
			}
			save(Status{Message: "Tidak dapat memeriksa aplikasi; optimasi dijeda."})
			return
		}
		seen := map[uint32]bool{}
		allowed := map[uint32]bool{}
		status := Status{Message: "Trim otomatis nonaktif."}
		if cfg.Automatic {
			status.Message = "Balanced memantau aplikasi latar."
		}
		if !audioOK {
			status.Message = "Dijeda: pemeriksaan audio tidak tersedia."
		} else if paused {
			status.Message = "Dijeda: aplikasi layar penuh sedang aktif."
		} else if pauseReason != "" {
			status.Message = "Trim dijeda: " + pauseReason + "."
		}
		trimSet := map[uint32]bool{}
		if !manual && pauseReason == "" {
			for _, pid := range balancedTargetsSmart(all, cfg, audioOK, paused, memPercent, func(p Candidate) (uint64, int) {
				old := history[p.PID]
				if old.created != p.Created {
					return 0, 0
				}
				// Grace period (45s) so quick Alt-Tab apps stay warm unless RAM is critical (>=85%).
				if memPercent < 85 && !old.background.IsZero() && now.Sub(old.background) < 45*time.Second {
					return ^uint64(0), 3
				}
				// Skip if the app is already releasing memory on its own (>8 MiB drop since last scan).
				if old.lastSeenWS > 0 && p.WorkingSet+8*MiB < old.lastSeenWS {
					return ^uint64(0), 3
				}
				if old.lastAfter > 0 && !old.lastTrimAt.IsZero() && now.Sub(old.lastTrimAt) < 2*time.Minute && old.lastBefore > 0 && p.WorkingSet >= old.lastBefore*85/100 {
					old.refaultStrikes = min(3, old.refaultStrikes+1)
					history[p.PID] = old
				}
				if old.lastAfter > 0 && !old.lastTrimAt.IsZero() && now.Sub(old.lastTrimAt) >= cfg.TrimWait() {
					return old.lastAfter, old.refaultStrikes
				}
				return old.trimAttempt, old.refaultStrikes
			}) {
				trimSet[pid] = true
			}
		}
		var target string
		if req.pid != 0 {
			for _, p := range all {
				if p.PID == req.pid && p.Created == req.created {
					target = p.Path
					break
				}
			}
		}
		if manual && pauseReason == "" && (req.pid == 0 || target != "") {
			for _, pid := range manualTrimTargets(all, cfg, audioOK, paused, target) {
				trimSet[pid] = true
			}
		}
		var trimFailures int
		var protection string
		for _, p := range all {
			seen[p.PID] = true
			old := history[p.PID]
			if old.created != p.Created {
				old = observation{created: p.Created}
			}
			baseOK := canTrim(p, cfg, audioOK, paused)
			if !baseOK {
				old.background = time.Time{}
			} else if old.background.IsZero() {
				old.background = now
			}
			cpuOK := cfg.EcoCPU && !old.background.IsZero() && eligible(p, cfg, audioOK, paused, now.Sub(old.background))
			old.lastSeenWS = p.WorkingSet
			history[p.PID] = old
			if cpuOK {
				allowed[p.PID] = true
			}
			targetMatch := req.pid == 0 || target != "" && strings.EqualFold(target, p.Path)
			if manual && targetMatch && selected(cfg, p.Path) && !baseOK {
				status.Skipped++
				if p.Protected != "" {
					protection = p.Protected
				}
			}
			if cpuOK {
				if _, exists := states[p.PID]; !exists {
					h, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_SET_INFORMATION|windows.SYNCHRONIZE, false, p.PID)
					if e == nil {
						verified := p
						original, powerErr := readPower(h)
						if processData(h, &verified) && verified.Created == p.Created && powerErr == nil {
							next := original
							next.Control |= 1
							next.State |= 1
							if writePower(h, next) == nil {
								states[p.PID] = applied{h, original, p.Path, p.Created}
								h = 0
							} else {
								status.Failed++
							}
						}
						if h != 0 {
							windows.CloseHandle(h)
						}
					}
				}
			}
			if trimSet[p.PID] {
				h, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_SET_QUOTA, false, p.PID)
				if e != nil {
					trimFailures++
				} else {
					verified := p
					if !processData(h, &verified) || verified.Created != p.Created || verified.WorkingSet == 0 {
						trimFailures++
					} else {
						// Recheck foreground immediately before discarding pages.
						currentFG, full := foreground()
						if currentFG == fg && currentFG != p.PID && !full {
							before := verified.WorkingSet
							old.trimAttempt = max(old.trimAttempt, before)
							r, _, _ := k32.NewProc("K32EmptyWorkingSet").Call(uintptr(h))
							if r != 0 {
								after := memory(h)
								old.lastTrimAt = now
								old.lastBefore = before
								old.lastAfter = after
								if before > after && before-after < 8*MiB {
									old.refaultStrikes = min(3, old.refaultStrikes+1)
								} else if before > after && before-after >= 24*MiB && old.refaultStrikes > 0 {
									old.refaultStrikes--
								}
								status.Trimmed++
								if after > 0 && before > after {
									status.WorkingSetDrop += before - after
								}
							} else {
								trimFailures++
							}
						} else {
							status.Skipped++
							pauseReason = "aplikasi aktif berubah"
							status.Message = "Trim dijeda: " + pauseReason + "."
						}
					}
					windows.CloseHandle(h)
				}
				// Do not retry unchanged processes if Windows rejects the request.
				if trimFailures > 0 {
					old.trimAttempt = max(old.trimAttempt, p.WorkingSet)
				}
				history[p.PID] = old
			}
		}
		for pid := range states {
			if !allowed[pid] || !cfg.EcoCPU {
				if !restore(pid) {
					status.Message = "Pemulihan EcoQoS belum berhasil; akan dicoba lagi."
				}
			}
		}
		for pid := range history {
			if !seen[pid] {
				delete(history, pid)
			}
		}
		status.EcoProcesses = len(states)
		status.Failed += trimFailures
		if status.Trimmed > 0 {
			kind := "Balanced"
			if manual {
				kind = "Trim manual"
			}
			status.Message = fmt.Sprintf("%s: %d proses, RAM turun %.1f MiB sementara.", kind, status.Trimmed, float64(status.WorkingSetDrop)/MiB)
			if trimFailures > 0 || status.Skipped > 0 {
				status.Message += fmt.Sprintf(" %d gagal, %d dilewati.", trimFailures, status.Skipped)
			}
		} else if trimFailures > 0 {
			status.Message = fmt.Sprintf("Windows tidak bisa men-trim %d proses.", trimFailures)
		} else if manual {
			if !audioOK {
				status.Message = "Trim dijeda: perangkat audio belum dapat diperiksa."
			} else if paused {
				status.Message = "Trim dijeda: aplikasi layar penuh aktif."
			} else if pauseReason != "" {
				status.Message = "Trim dijeda: " + pauseReason + "."
			} else if req.pid != 0 && target == "" {
				status.Message = "Aplikasi sudah ditutup atau dimulai ulang. Muat ulang daftar."
			} else if req.pid != 0 && !cfg.Selected(target) {
				status.Message = "Centang aplikasi sebelum menjalankan trim."
			} else if req.pid != 0 && protection != "" {
				status.Message = "Trim dilewati: " + protection + "."
			} else {
				status.Message = "Tidak ada target aman. Pilih dan minimalkan aplikasi tanpa audio aktif."
			}
		}
		save(status)
	}
	for {
		select {
		case <-m.done:
			return
		case req := <-m.requests:
			cfg = req.config
			enabled := needsPeriodicObservation(cfg)
			m.active.Store(enabled)
			if enabled {
				setTickInterval(15 * time.Second)
			} else {
				setTickInterval(0)
			}
			if !enabled {
				for pid := range states {
					restore(pid)
				}
				history = map[uint32]observation{}
			}
			if enabled || req.manual {
				scan(req)
				if !enabled {
					history = map[uint32]observation{}
				}
			} else {
				save(Status{Message: "Optimasi latar nonaktif."})
			}
		case <-ticks:
			scan(request{})
		case <-m.wake:
			// A focus change removes EcoQoS immediately; wait for a fresh, complete
			// sample before applying it again. No need to enumerate every process here.
			for pid := range states {
				restore(pid)
			}
			for pid, o := range history {
				o.background = time.Time{}
				history[pid] = o
			}
		}
	}
}

// A foreground WinEvent hook must be installed on a thread with a message pump.
func (m *Manager) WatchForeground() func() {
	callback := windows.NewCallback(func(h uintptr, event uint32, window uintptr, object, child int32, thread, time uint32) uintptr {
		m.Wake()
		return 0
	})
	h, _, _ := u32.NewProc("SetWinEventHook").Call(3, 3, 0, callback, 0, 0, 0)
	return func() {
		if h != 0 {
			u32.NewProc("UnhookWinEvent").Call(h)
		}
	}
}
