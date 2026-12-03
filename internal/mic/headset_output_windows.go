//go:build windows

package mic

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"golang.org/x/sys/windows"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	IEMBusSetupURL  = "https://download.vb-audio.com/Download_CABLE/VoicemeeterSetup_v1130.zip"
	VBCableSetupURL = "https://download.vb-audio.com/Download_CABLE/VBCABLE_Driver_Pack43.zip"
)

type HeadsetConfig struct {
	Enabled           bool
	Target            string
	Bus               string
	Mode              string
	Strength          int
	Volume            int
	AutoDefault       bool
	PreviousDefaultID string
}

type HeadsetStatus struct {
	Active  bool
	Level   int
	Message string
	Bus     string
	Target  string
	Updated time.Time
}

func LoadHeadset() HeadsetConfig {
	c := HeadsetConfig{
		Mode:        "jernih",
		Strength:    75,
		Volume:      100,
		AutoDefault: true,
	}
	b, err := os.ReadFile(filepath.Join(directory(), "headset.json"))
	if err == nil {
		_ = json.Unmarshal(b, &c)
	}
	if c.Mode != "jernih" && c.Mode != "voice" && c.Mode != "warm" && c.Mode != "natural" {
		c.Mode = "jernih"
	}
	c.Strength = max(25, min(100, c.Strength))
	if c.Volume < 25 || c.Volume > 150 {
		c.Volume = 100
	}
	devices := Devices(false)
	if c.Bus == "" || !deviceExists(devices, c.Bus) {
		if bus, ok := VirtualOutputBusFrom(devices); ok {
			c.Bus = bus.Name
		} else {
			c.Bus = ""
		}
	}
	if c.Target == "" || !deviceExists(devices, c.Target) || isAnyVirtualPlayback(c.Target) {
		if target, ok := PhysicalHeadsetOutputFrom(devices); ok {
			c.Target = target.Name
		} else {
			c.Target = ""
		}
	}
	return c
}

func SaveHeadset(c HeadsetConfig) error { return writeJSON("headset.json", c) }

func ReadHeadsetStatus() HeadsetStatus {
	var s HeadsetStatus
	b, _ := os.ReadFile(filepath.Join(directory(), "headset-status.json"))
	_ = json.Unmarshal(b, &s)
	if time.Since(s.Updated) > 3*time.Second {
		s.Active = false
		s.Level = 0
		if s.Message == "" || strings.HasPrefix(s.Message, "Filter IEM aktif") {
			s.Message = "Filter output IEM belum aktif"
		}
	}
	return s
}

func deviceExists(devices []Device, name string) bool {
	for _, d := range devices {
		if d.Name == name {
			return true
		}
	}
	return false
}

func isMicVirtualCablePlayback(name string) bool {
	s := strings.ToLower(name)
	return strings.HasPrefix(s, "cable input (") ||
		strings.HasPrefix(s, "cable in 16ch (") ||
		strings.Contains(s, "vb-audio virtual")
}

func isSecondaryVirtualBus(name string) bool {
	if isMicVirtualCablePlayback(name) {
		return false
	}
	s := strings.ToLower(name)
	for _, kw := range []string{
		"hi-fi cable input",
		"cable-a input",
		"cable-b input",
		"cable-c input",
		"cable-d input",
		"voicemeeter input",
		"voicemeeter aux input",
		"senja iem",
	} {
		if strings.Contains(s, kw) {
			return true
		}
	}
	return false
}

func isAnyVirtualPlayback(name string) bool {
	if isMicVirtualCablePlayback(name) || isSecondaryVirtualBus(name) {
		return true
	}
	s := strings.ToLower(name)
	return strings.Contains(s, "voicemod") ||
		strings.Contains(s, "virtual") ||
		strings.Contains(s, "vb-audio") ||
		strings.Contains(s, "cable")
}

// VirtualOutputBusFrom picks a secondary virtual playback device (e.g. Hi-Fi Cable)
// and strictly avoids VB-CABLE Input used by Senja's microphone route.
func VirtualOutputBusFrom(devices []Device) (Device, bool) {
	priorities := []string{
		"hi-fi cable input",
		"cable-a input",
		"cable-b input",
		"voicemeeter input",
		"voicemeeter aux input",
		"senja iem",
	}
	for _, p := range priorities {
		for _, d := range devices {
			if isMicVirtualCablePlayback(d.Name) {
				continue
			}
			if strings.Contains(strings.ToLower(d.Name), p) {
				return d, true
			}
		}
	}
	for _, d := range devices {
		if isSecondaryVirtualBus(d.Name) {
			return d, true
		}
	}
	return Device{}, false
}

// PhysicalHeadsetOutputFrom chooses the physical headset/IEM playback device
// (e.g. Rexus Xora-II) and excludes every virtual audio cable to prevent loops.
func PhysicalHeadsetOutputFrom(devices []Device) (Device, bool) {
	for _, d := range devices {
		if isAnyVirtualPlayback(d.Name) {
			continue
		}
		if strings.Contains(strings.ToLower(d.Name), "rexus") {
			return d, true
		}
	}
	for _, d := range devices {
		if isAnyVirtualPlayback(d.Name) {
			continue
		}
		if IsHeadsetDevice(d.Name) {
			return d, true
		}
	}
	for _, d := range devices {
		if !isAnyVirtualPlayback(d.Name) {
			return d, true
		}
	}
	return Device{}, false
}

func PhysicalOutputs(devices []Device) []Device {
	var out []Device
	for _, d := range devices {
		if !isAnyVirtualPlayback(d.Name) {
			out = append(out, d)
		}
	}
	return out
}

func VirtualOutputBusAvailable() bool {
	_, ok := VirtualOutputBusFrom(Devices(false))
	return ok
}

type shellExecuteInfoW struct {
	cbSize         uint32
	fMask          uint32
	hwnd           uintptr
	lpVerb         *uint16
	lpFile         *uint16
	lpParameters   *uint16
	lpDirectory    *uint16
	nShow          int32
	hInstApp       uintptr
	lpIDList       uintptr
	lpClass        *uint16
	hkeyClass      uintptr
	dwHotKey       uint32
	hIconOrMonitor uintptr
	hProcess       windows.Handle
}

func runElevatedInstaller(exePath, params string, show int32) (uint32, error) {
	const seeMaskNoCloseProcess = 0x00000040
	shell32 := windows.NewLazySystemDLL("shell32.dll")
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, err := syscall.UTF16PtrFromString(exePath)
	if err != nil {
		return 1, err
	}
	var paramsPtr *uint16
	if params != "" {
		paramsPtr, err = syscall.UTF16PtrFromString(params)
		if err != nil {
			return 1, err
		}
	}
	dir, err := syscall.UTF16PtrFromString(filepath.Dir(exePath))
	if err != nil {
		return 1, err
	}
	sei := shellExecuteInfoW{
		cbSize:       uint32(unsafe.Sizeof(shellExecuteInfoW{})),
		fMask:        seeMaskNoCloseProcess,
		lpVerb:       verb,
		lpFile:       file,
		lpParameters: paramsPtr,
		lpDirectory:  dir,
		nShow:        show,
	}
	ok, _, callErr := shell32.NewProc("ShellExecuteExW").Call(uintptr(unsafe.Pointer(&sei)))
	runtime.KeepAlive(verb)
	runtime.KeepAlive(file)
	runtime.KeepAlive(paramsPtr)
	runtime.KeepAlive(dir)
	if ok == 0 {
		if callErr == windows.ERROR_CANCELLED {
			return 1, fmt.Errorf("izin UAC dibatalkan sebelum pemasangan driver selesai")
		}
		return 1, fmt.Errorf("gagal menjalankan installer driver virtual (%w)", callErr)
	}
	if sei.hProcess == 0 {
		return 0, nil
	}
	defer windows.CloseHandle(sei.hProcess)
	_, _ = windows.WaitForSingleObject(sei.hProcess, windows.INFINITE)
	var code uint32
	_ = windows.GetExitCodeProcess(sei.hProcess, &code)
	return code, nil
}

func waitForVirtualOutputBus(attempts int, pause time.Duration) (Device, bool) {
	for i := 0; i < attempts; i++ {
		if bus, ok := VirtualOutputBusFrom(Devices(false)); ok {
			return bus, true
		}
		if i+1 < attempts {
			time.Sleep(pause)
		}
	}
	return Device{}, false
}

func extractInstallerExe(raw []byte, driverDir string, preferNames ...string) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return "", fmt.Errorf("arsip driver virtual tidak valid: %w", err)
	}
	var fallbackExe, preferredExe string
	bestRank := len(preferNames)
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || strings.Contains(f.Name, "..") {
			continue
		}
		base := filepath.Base(f.Name)
		if base == "." || base == "" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		data, err := io.ReadAll(io.LimitReader(rc, 64<<20))
		rc.Close()
		if err != nil {
			return "", err
		}
		target := filepath.Join(driverDir, base)
		if err := os.WriteFile(target, data, 0700); err != nil {
			return "", err
		}
		if strings.EqualFold(filepath.Ext(base), ".exe") {
			if fallbackExe == "" {
				fallbackExe = target
			}
			for idx, want := range preferNames {
				if idx < bestRank && strings.EqualFold(base, want) {
					preferredExe = target
					bestRank = idx
					break
				}
			}
		}
	}
	if preferredExe != "" {
		return preferredExe, nil
	}
	if fallbackExe != "" {
		return fallbackExe, nil
	}
	return "", fmt.Errorf("installer .exe tidak ditemukan di arsip driver virtual")
}

func downloadDriverPack(rawURL, driverDir, cachedExe, label string, minBytes int64, preferNames ...string) (string, error) {
	if err := os.MkdirAll(driverDir, 0700); err != nil {
		return "", err
	}
	exePath := filepath.Join(driverDir, cachedExe)
	if info, err := os.Stat(exePath); err == nil && info.Size() >= minBytes {
		return exePath, nil
	}
	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Get(rawURL)
	if err != nil {
		return "", fmt.Errorf("gagal mengunduh %s: %w", label, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unduhan %s gagal (%s)", label, resp.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return "", fmt.Errorf("gagal membaca installer %s: %w", label, err)
	}
	return extractInstallerExe(raw, driverDir, preferNames...)
}

// InstallIEMCable downloads VB-Audio Voicemeeter and runs its official installer with UAC.
func InstallIEMCable() error {
	if bus, ok := VirtualOutputBusFrom(Devices(false)); ok {
		c := LoadHeadset()
		c.Bus = bus.Name
		_ = SaveHeadset(c)
		return nil
	}
	driverDir := filepath.Join(directory(), "drivers", "iem-bus")
	exePath, err := downloadDriverPack(IEMBusSetupURL, driverDir, "voicemeetersetup.exe", "driver virtual IEM", 10<<20)
	if err != nil {
		return err
	}
	code, err := runElevatedInstaller(exePath, "-i -h", 0)
	if err != nil {
		return err
	}
	if bus, ok := waitForVirtualOutputBus(6, 500*time.Millisecond); ok {
		c := LoadHeadset()
		c.Bus = bus.Name
		_ = SaveHeadset(c)
		return nil
	}
	if code != 0 {
		if _, err2 := runElevatedInstaller(exePath, "", 1); err2 != nil {
			return err2
		}
		if bus, ok := waitForVirtualOutputBus(6, 500*time.Millisecond); ok {
			c := LoadHeadset()
			c.Bus = bus.Name
			_ = SaveHeadset(c)
			return nil
		}
	}
	return fmt.Errorf("driver VB-Audio Voicemeeter terpasang; restart Windows sekali agar perangkat virtual IEM aktif")
}

func waitForVBCable(attempts int, pause time.Duration) bool {
	for i := 0; i < attempts; i++ {
		if AutoRouteAvailable() {
			return true
		}
		if i+1 < attempts {
			time.Sleep(pause)
		}
	}
	return false
}

// InstallVBCable downloads VB-Audio Virtual Cable and runs its official x64 installer with UAC.
func InstallVBCable() error {
	if AutoRouteAvailable() {
		_ = EnsureAutoRoute()
		return nil
	}
	driverDir := filepath.Join(directory(), "drivers", "vb-cable")
	exePath, err := downloadDriverPack(VBCableSetupURL, driverDir, "VBCABLE_Setup_x64.exe", "driver VB-CABLE", 400<<10, "VBCABLE_Setup_x64.exe", "VBCABLE_Setup.exe")
	if err != nil {
		return err
	}
	code, err := runElevatedInstaller(exePath, "-i -h", 0)
	if err != nil {
		return err
	}
	if waitForVBCable(8, 500*time.Millisecond) {
		_ = EnsureAutoRoute()
		return nil
	}
	if code != 0 {
		if _, err2 := runElevatedInstaller(exePath, "", 1); err2 != nil {
			return err2
		}
		if waitForVBCable(8, 500*time.Millisecond) {
			_ = EnsureAutoRoute()
			return nil
		}
	}
	return fmt.Errorf("driver VB-CABLE terpasang; restart Windows sekali agar perangkat virtual aktif")
}

func DefaultPlaybackEndpointID() (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if res, _, _ := audioOLE.NewProc("CoInitializeEx").Call(0, 0); int32(res) >= 0 {
		defer audioOLE.NewProc("CoUninitialize").Call()
	}
	dev, err := defaultEndpoint()
	if err != nil {
		return "", err
	}
	defer audioRelease(dev)
	return deviceEndpointID(dev)
}

func defaultEndpointForRole(role uintptr) (uintptr, error) {
	enumerator, err := openDeviceEnumerator()
	if err != nil {
		return 0, err
	}
	defer audioRelease(enumerator)
	var device uintptr
	if err := audioCOM(enumerator, 4, 0, role, uintptr(unsafe.Pointer(&device))); err != nil {
		return 0, err
	}
	if device == 0 {
		return 0, fmt.Errorf("perangkat output default tidak ditemukan")
	}
	return device, nil
}

func DefaultPlaybackEndpointName() (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if res, _, _ := audioOLE.NewProc("CoInitializeEx").Call(0, 0); int32(res) >= 0 {
		defer audioOLE.NewProc("CoUninitialize").Call()
	}
	dev, err := defaultEndpointForRole(0)
	if err != nil {
		return "", err
	}
	defer audioRelease(dev)
	return endpointFriendlyName(dev)
}

// EnsureSafeDefaultPlayback prevents Windows system audio (music, browser, games)
// from being routed into VB-CABLE's mic input (CABLE Input / CABLE In 16ch),
// which otherwise mixes desktop audio directly into Discord/FiveM voice input.
func EnsureSafeDefaultPlayback() (bool, string, error) {
	needsFix := false
	func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if res, _, _ := audioOLE.NewProc("CoInitializeEx").Call(0, 0); int32(res) >= 0 {
			defer audioOLE.NewProc("CoUninitialize").Call()
		}
		for role := uintptr(0); role < 3; role++ {
			dev, err := defaultEndpointForRole(role)
			if err != nil {
				continue
			}
			name, nErr := endpointFriendlyName(dev)
			audioRelease(dev)
			if nErr == nil && isMicVirtualCablePlayback(name) {
				needsFix = true
				break
			}
		}
	}()
	if !needsFix {
		return false, "", nil
	}
	targetName := ""
	if hs := LoadHeadset(); hs.Enabled && hs.Bus != "" && !isMicVirtualCablePlayback(hs.Bus) {
		targetName = hs.Bus
	} else if phys, ok := PhysicalHeadsetOutputFrom(Devices(false)); ok {
		targetName = phys.Name
	}
	if targetName == "" {
		return false, "", fmt.Errorf("perangkat output fisik tidak ditemukan")
	}
	id, err := endpointIDByName(targetName)
	if err != nil {
		return false, "", err
	}
	if err := SetDefaultPlaybackEndpointID(id); err != nil {
		return false, "", err
	}
	return true, targetName, nil
}

func deviceEndpointID(dev uintptr) (string, error) {
	var idPtr uintptr
	if err := audioCOM(dev, 5, uintptr(unsafe.Pointer(&idPtr))); err != nil {
		return "", err
	}
	if idPtr == 0 {
		return "", fmt.Errorf("ID endpoint kosong")
	}
	defer audioOLE.NewProc("CoTaskMemFree").Call(idPtr)
	return windows.UTF16PtrToString((*uint16)(unsafe.Pointer(idPtr))), nil
}

func endpointIDByName(target string) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if res, _, _ := audioOLE.NewProc("CoInitializeEx").Call(0, 0); int32(res) >= 0 {
		defer audioOLE.NewProc("CoUninitialize").Call()
	}
	dev, err := endpointByName(target)
	if err != nil {
		return "", err
	}
	defer audioRelease(dev)
	return deviceEndpointID(dev)
}

func SetDefaultPlaybackEndpointID(endpointID string) error {
	if endpointID == "" {
		return fmt.Errorf("ID endpoint kosong")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if res, _, _ := audioOLE.NewProc("CoInitializeEx").Call(0, 0); int32(res) >= 0 {
		defer audioOLE.NewProc("CoUninitialize").Call()
	}
	clsid := audioGUID("{870af99c-171d-4f9e-af0d-e63df40c2bc9}")
	var policy uintptr
	for _, iidStr := range []string{
		"{f8679f50-850a-41cf-9c72-430f290290c8}",
		"{568b9108-44bf-40b4-9006-86afe5b5a620}",
	} {
		iid := audioGUID(iidStr)
		res, _, _ := audioOLE.NewProc("CoCreateInstance").Call(
			uintptr(unsafe.Pointer(&clsid)), 0, 1,
			uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&policy)),
		)
		if int32(res) >= 0 && policy != 0 {
			break
		}
	}
	if policy == 0 {
		return fmt.Errorf("IPolicyConfig Windows tidak tersedia")
	}
	defer audioRelease(policy)
	idUTF16, err := syscall.UTF16PtrFromString(endpointID)
	if err != nil {
		return err
	}
	for role := uintptr(0); role < 3; role++ {
		if err := audioCOM(policy, 13, uintptr(unsafe.Pointer(idUTF16)), role); err != nil {
			return err
		}
	}
	runtime.KeepAlive(idUTF16)
	return nil
}

type loopbackCapture struct {
	client, capture uintptr
	rate            int
	channels        int
	float           bool
	bits            int
	started         bool
}

func openLoopbackCapture(busName string) (_ *loopbackCapture, err error) {
	runtime.LockOSThread()
	initialized := false
	var capObj *loopbackCapture
	defer func() {
		if err != nil {
			if capObj != nil {
				audioRelease(capObj.capture)
				audioRelease(capObj.client)
			}
			if initialized {
				audioOLE.NewProc("CoUninitialize").Call()
			}
			runtime.UnlockOSThread()
		}
	}()
	if res, _, _ := audioOLE.NewProc("CoInitializeEx").Call(0, 0); int32(res) < 0 {
		return nil, syscall.Errno(uint32(res))
	}
	initialized = true
	dev, err := endpointByName(busName)
	if err != nil {
		return nil, err
	}
	defer audioRelease(dev)
	clientID := audioGUID("{1CB9AD4C-DBFA-4C32-B178-C2F568A703B2}")
	capObj = &loopbackCapture{}
	if err = audioCOM(dev, 3, uintptr(unsafe.Pointer(&clientID)), 1, 0, uintptr(unsafe.Pointer(&capObj.client))); err != nil {
		return nil, err
	}
	var mix uintptr
	if err = audioCOM(capObj.client, 8, uintptr(unsafe.Pointer(&mix))); err != nil {
		return nil, err
	}
	defer audioOLE.NewProc("CoTaskMemFree").Call(mix)
	f := (*format)(unsafe.Pointer(mix))
	capObj.rate = int(f.Rate)
	capObj.channels = int(f.Channels)
	capObj.bits = int(f.Bits)
	capObj.float = f.Tag == 3
	if f.Tag == 0xfffe && f.Extra >= 22 {
		subtype := *(*windows.GUID)(unsafe.Pointer(mix + 24))
		capObj.float = subtype == audioGUID("{00000003-0000-0010-8000-00AA00389B71}")
	}
	if capObj.rate < 8000 || capObj.channels < 1 || (!capObj.float && capObj.bits != 16 && capObj.bits != 32) {
		return nil, fmt.Errorf("format loopback %q tidak didukung: %d Hz %d ch %d bit", busName, capObj.rate, capObj.channels, capObj.bits)
	}
	const loopbackFlag = 0x00020000
	if err = audioCOM(capObj.client, 3, 0, loopbackFlag, 400000, 0, mix, 0); err != nil {
		return nil, fmt.Errorf("WASAPI loopback: %w", err)
	}
	capID := audioGUID("{C8ADBD64-E71E-48a0-A4DE-185C395CD317}")
	if err = audioCOM(capObj.client, 14, uintptr(unsafe.Pointer(&capID)), uintptr(unsafe.Pointer(&capObj.capture))); err != nil {
		return nil, err
	}
	if err = audioCOM(capObj.client, 10); err != nil {
		return nil, err
	}
	capObj.started = true
	return capObj, nil
}

func (c *loopbackCapture) Close() {
	if c == nil {
		return
	}
	if c.started {
		_ = audioCOM(c.client, 11)
	}
	audioRelease(c.capture)
	audioRelease(c.client)
	audioOLE.NewProc("CoUninitialize").Call()
	runtime.UnlockOSThread()
}

type stereoResampler struct {
	pos          float64
	lastL, lastR float32
	hasLast      bool
}

func (r *stereoResampler) convert(src []float32, srcRate, dstRate int, dst []float32) []float32 {
	if len(src) < 2 {
		return dst[:0]
	}
	if srcRate == dstRate {
		dst = append(dst[:0], src...)
		return dst
	}
	srcFrames := len(src) / 2
	step := float64(srcRate) / float64(dstRate)
	dst = dst[:0]
	if !r.hasLast {
		r.lastL, r.lastR = src[0], src[1]
		r.hasLast = true
	}
	pos := r.pos
	for pos < float64(srcFrames-1) {
		idx := int(pos)
		frac := float32(pos - float64(idx))
		var l0, r0, l1, r1 float32
		if idx < 0 {
			l0, r0 = r.lastL, r.lastR
			l1, r1 = src[0], src[1]
		} else {
			l0, r0 = src[idx*2], src[idx*2+1]
			l1, r1 = src[(idx+1)*2], src[(idx+1)*2+1]
		}
		dst = append(dst, l0+(l1-l0)*frac, r0+(r1-r0)*frac)
		pos += step
	}
	r.lastL, r.lastR = src[(srcFrames-1)*2], src[(srcFrames-1)*2+1]
	r.pos = pos - float64(srcFrames)
	return dst
}

func extractStereoFloat32(ptr uintptr, frames, channels, bits int, isFloat, silent bool, dst []float32) []float32 {
	dst = dst[:0]
	if frames <= 0 {
		return dst
	}
	if silent {
		needed := frames * 2
		if cap(dst) < needed {
			dst = make([]float32, needed)
		} else {
			dst = dst[:needed]
			clear(dst)
		}
		return dst
	}
	if isFloat {
		raw := unsafe.Slice((*float32)(unsafe.Pointer(ptr)), frames*channels)
		for i := 0; i < frames; i++ {
			base := i * channels
			l := raw[base]
			r := l
			if channels >= 2 {
				r = raw[base+1]
			}
			dst = append(dst, l, r)
		}
		return dst
	}
	if bits == 16 {
		raw := unsafe.Slice((*int16)(unsafe.Pointer(ptr)), frames*channels)
		for i := 0; i < frames; i++ {
			base := i * channels
			l := float32(raw[base]) / 32768
			r := l
			if channels >= 2 {
				r = float32(raw[base+1]) / 32768
			}
			dst = append(dst, l, r)
		}
		return dst
	}
	raw := unsafe.Slice((*int32)(unsafe.Pointer(ptr)), frames*channels)
	for i := 0; i < frames; i++ {
		base := i * channels
		l := float32(float64(raw[base]) / 2147483648)
		r := l
		if channels >= 2 {
			r = float32(float64(raw[base+1]) / 2147483648)
		}
		dst = append(dst, l, r)
	}
	return dst
}

type HeadsetSession struct {
	stop, done chan struct{}
	once       sync.Once
	peak       atomic.Uint32
	strength   atomic.Int32
	volume     atomic.Int32
	mode       atomic.Value
	mu         sync.Mutex
	err        error
}

func StartHeadsetSession(c HeadsetConfig) (*HeadsetSession, error) {
	if c.Bus == "" {
		return nil, fmt.Errorf("kabel virtual IEM belum terpasang; pasang driver bus virtual IEM terlebih dahulu")
	}
	if c.Target == "" || isAnyVirtualPlayback(c.Target) {
		return nil, fmt.Errorf("target headset fisik tidak valid")
	}
	s := &HeadsetSession{stop: make(chan struct{}), done: make(chan struct{})}
	s.mode.Store(c.Mode)
	s.strength.Store(int32(c.Strength))
	s.volume.Store(int32(c.Volume))
	ready := make(chan error, 1)
	go func() {
		err := s.run(c.Bus, c.Target, ready)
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

func (s *HeadsetSession) Stop()        { s.once.Do(func() { close(s.stop) }); <-s.done }
func (s *HeadsetSession) Level() int   { return int(s.peak.Load()) }
func (s *HeadsetSession) Error() error { s.mu.Lock(); defer s.mu.Unlock(); return s.err }
func (s *HeadsetSession) Active() bool {
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}
func (s *HeadsetSession) Configure(mode string, strength, volume int) {
	s.mode.Store(mode)
	s.strength.Store(int32(max(25, min(100, strength))))
	s.volume.Store(int32(max(25, min(150, volume))))
}

func (s *HeadsetSession) run(busName, targetName string, ready chan<- error) (err error) {
	if endAudioThread, prioErr := beginAudioThread(); prioErr == nil {
		defer endAudioThread()
	}
	signaled := false
	defer func() {
		if !signaled {
			ready <- err
		}
	}()
	capStream, err := openLoopbackCapture(busName)
	if err != nil {
		return err
	}
	defer capStream.Close()
	outStream, err := openNamedRenderer(targetName)
	if err != nil {
		return err
	}
	defer outStream.Close()
	ready <- nil
	signaled = true

	dsp := StereoIEMProcessor{SmoothDynamics: true}
	var resampler stereoResampler
	var rawStereo, outStereo []float32
	for {
		select {
		case <-s.stop:
			return nil
		default:
		}
		var packetFrames uint32
		if err = audioCOM(capStream.capture, 5, uintptr(unsafe.Pointer(&packetFrames))); err != nil {
			return err
		}
		if packetFrames == 0 {
			s.peak.Store(0)
			time.Sleep(5 * time.Millisecond)
			continue
		}
		processedAny := false
		for packetFrames > 0 {
			var dataPtr uintptr
			var framesRead uint32
			var flags uint32
			if err = audioCOM(capStream.capture, 3, uintptr(unsafe.Pointer(&dataPtr)), uintptr(unsafe.Pointer(&framesRead)), uintptr(unsafe.Pointer(&flags)), 0, 0); err != nil {
				return err
			}
			silent := (flags & 2) != 0
			rawStereo = extractStereoFloat32(dataPtr, int(framesRead), capStream.channels, capStream.bits, capStream.float, silent, rawStereo)
			if relErr := audioCOM(capStream.capture, 4, uintptr(framesRead)); relErr != nil {
				return relErr
			}
			outStereo = resampler.convert(rawStereo, capStream.rate, int(outStream.rate), outStereo)
			if len(outStereo) >= 2 {
				mode, _ := s.mode.Load().(string)
				dsp.Mode = mode
				dsp.Strength = int(s.strength.Load())
				dsp.Gain = float64(s.volume.Load()) / 100
				peak := dsp.ProcessStereo(outStereo)
				s.peak.Store(uint32(peak * 100))
				processedAny = true
				const maxChunk = 480 * 2
				for off := 0; off < len(outStereo); off += maxChunk {
					end := min(len(outStereo), off+maxChunk)
					if wErr := outStream.WriteStereoFloat32(outStereo[off:end]); wErr != nil {
						return wErr
					}
				}
			}
			packetFrames = 0
			if err = audioCOM(capStream.capture, 5, uintptr(unsafe.Pointer(&packetFrames))); err != nil {
				return err
			}
		}
		if !processedAny {
			time.Sleep(3 * time.Millisecond)
		}
	}
}

func LaunchHeadset() error {
	path, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(path, "--headset-engine")
	cmd.Env = append(os.Environ(), fmt.Sprintf("SENJA_PARENT_PID=%d", os.Getpid()))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err = cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func DisableHeadset() error {
	c := LoadHeadset()
	prev := c.PreviousDefaultID
	if prev != "" {
		_ = SetDefaultPlaybackEndpointID(prev)
		c.PreviousDefaultID = ""
	}
	_, _, _ = EnsureSafeDefaultPlayback()
	if !c.Enabled && prev == "" {
		return nil
	}
	c.Enabled = false
	return SaveHeadset(c)
}

// RestoreDefaultPlaybackForShutdown restores Windows default playback on OS
// shutdown/restart while keeping HeadsetConfig.Enabled intact for next boot.
func RestoreDefaultPlaybackForShutdown() {
	c := LoadHeadset()
	if prev := c.PreviousDefaultID; prev != "" {
		_ = SetDefaultPlaybackEndpointID(prev)
	}
	_, _, _ = EnsureSafeDefaultPlayback()
}

func RunHeadsetWorker() {
	debug.SetGCPercent(50)
	parentExited := openParentWatchdog()
	if parentExited() {
		return
	}
	k := syscall.NewLazyDLL("kernel32.dll")
	name, _ := syscall.UTF16PtrFromString("Local\\SenjaHeadsetWorker")
	h, _, e := k.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return
	}
	defer k.NewProc("CloseHandle").Call(h)
	if e == syscall.Errno(183) {
		return
	}
	c := LoadHeadset()
	if !c.Enabled {
		return
	}
	if c.Bus == "" {
		_ = writeJSON("headset-status.json", HeadsetStatus{Message: "Pasang Hi-Fi Cable agar semua output IEM bisa disaring", Updated: time.Now()})
		c.Enabled = false
		_ = SaveHeadset(c)
		return
	}
	busID, busErr := endpointIDByName(c.Bus)
	if c.AutoDefault && busErr == nil {
		if curID, err := DefaultPlaybackEndpointID(); err == nil && curID != "" && curID != busID {
			if curName, nErr := DefaultPlaybackEndpointName(); nErr == nil && isMicVirtualCablePlayback(curName) {
				if targetID, tErr := endpointIDByName(c.Target); tErr == nil {
					curID = targetID
				}
			}
			c.PreviousDefaultID = curID
			_ = SaveHeadset(c)
		}
		_ = SetDefaultPlaybackEndpointID(busID)
	}
	restoreDefault := func() {
		cur := LoadHeadset()
		restoreID := cur.PreviousDefaultID
		if restoreID == "" && cur.Target != "" {
			if id, err := endpointIDByName(cur.Target); err == nil {
				restoreID = id
			}
		}
		if restoreID != "" {
			_ = SetDefaultPlaybackEndpointID(restoreID)
		}
	}
	defer restoreDefault()

	session, err := StartHeadsetSession(c)
	if err != nil {
		_ = writeJSON("headset-status.json", HeadsetStatus{Message: err.Error(), Bus: c.Bus, Target: c.Target, Updated: time.Now()})
		c.Enabled = false
		_ = SaveHeadset(c)
		return
	}
	defer session.Stop()

	ticker := time.NewTicker(80 * time.Millisecond)
	defer ticker.Stop()
	lastJSON := time.Time{}
	lastMessage := ""
	lastLevel := -1
	lastParentCheck := time.Now()
	lastConfigMod := time.Time{}
	configPath := filepath.Join(directory(), "headset.json")

	for {
		s := HeadsetStatus{
			Active:  session.Active(),
			Level:   session.Level(),
			Message: fmt.Sprintf("Filter IEM aktif · %s → %s", c.Bus, c.Target),
			Bus:     c.Bus,
			Target:  c.Target,
			Updated: time.Now(),
		}
		if !s.Active {
			if err := session.Error(); err != nil {
				s.Message = err.Error()
			} else {
				s.Message = "Filter output IEM dihentikan"
			}
		}
		if !s.Active || s.Message != lastMessage || s.Level != lastLevel || time.Since(lastJSON) >= 1500*time.Millisecond {
			_ = writeJSON("headset-status.json", s)
			lastJSON = time.Now()
			lastMessage = s.Message
			lastLevel = s.Level
		}
		if !s.Active {
			cur := LoadHeadset()
			cur.Enabled = false
			_ = SaveHeadset(cur)
			return
		}
		<-ticker.C
		if time.Since(lastParentCheck) >= 2*time.Second {
			lastParentCheck = time.Now()
			if parentExited() {
				session.Stop()
				_ = writeJSON("headset-status.json", HeadsetStatus{Message: "Filter output IEM dihentikan", Updated: time.Now()})
				return
			}
		}
		if info, statErr := os.Stat(configPath); statErr == nil {
			if info.ModTime().Equal(lastConfigMod) {
				continue
			}
			lastConfigMod = info.ModTime()
		}
		next := LoadHeadset()
		if !next.Enabled {
			session.Stop()
			_ = writeJSON("headset-status.json", HeadsetStatus{Message: "Filter output IEM dihentikan", Updated: time.Now()})
			return
		}
		if next.Bus != c.Bus || next.Target != c.Target {
			session.Stop()
			rep, err := StartHeadsetSession(next)
			if err != nil {
				_ = writeJSON("headset-status.json", HeadsetStatus{Message: err.Error(), Updated: time.Now()})
				return
			}
			session = rep
			c = next
		} else {
			session.Configure(next.Mode, next.Strength, next.Volume)
			c = next
		}
	}
}
