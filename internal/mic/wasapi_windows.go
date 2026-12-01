//go:build windows

package mic

import (
	"fmt"
	"golang.org/x/sys/windows"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var audioOLE = windows.NewLazySystemDLL("ole32.dll")

type cableRenderer struct {
	client, render uintptr
	frames         uint32
	primingFrames  uint32
	rate           uint32
	channels       int
	float          bool
	started        bool
}

func audioGUID(value string) windows.GUID {
	id, err := windows.GUIDFromString(value)
	if err != nil {
		panic(err)
	}
	return id
}

func audioCOM(p uintptr, method int, args ...uintptr) error {
	if p == 0 {
		return fmt.Errorf("perangkat audio tidak tersedia")
	}
	fn := *(*uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(p)) + uintptr(method)*unsafe.Sizeof(p)))
	callArgs := append([]uintptr{p}, args...)
	result, _, _ := syscall.SyscallN(fn, callArgs...)
	if int32(result) < 0 {
		return syscall.Errno(uint32(result))
	}
	return nil
}

func audioRelease(p uintptr) {
	if p != 0 {
		_ = audioCOM(p, 2)
	}
}

func openDeviceEnumerator() (uintptr, error) {
	cls := audioGUID("{BCDE0395-E52F-467C-8E3D-C4579291692E}")
	iid := audioGUID("{A95664D2-9614-4F35-A746-DE8DB63617E6}")
	var enumerator uintptr
	result, _, _ := audioOLE.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&cls)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&enumerator)))
	if int32(result) < 0 {
		return 0, syscall.Errno(uint32(result))
	}
	return enumerator, nil
}

func defaultEndpoint() (uintptr, error) {
	enumerator, err := openDeviceEnumerator()
	if err != nil {
		return 0, err
	}
	defer audioRelease(enumerator)
	var device uintptr
	if err := audioCOM(enumerator, 4, 0, 0, uintptr(unsafe.Pointer(&device))); err != nil {
		return 0, err
	}
	if device == 0 {
		return 0, fmt.Errorf("perangkat output default tidak ditemukan")
	}
	return device, nil
}

func cableEndpoint() (uintptr, error) {
	enumerator, err := openDeviceEnumerator()
	if err != nil {
		return 0, err
	}
	defer audioRelease(enumerator)
	var devices uintptr
	if err := audioCOM(enumerator, 3, 0, 1, uintptr(unsafe.Pointer(&devices))); err != nil {
		return 0, err
	}
	defer audioRelease(devices)
	var count uint32
	if err := audioCOM(devices, 3, uintptr(unsafe.Pointer(&count))); err != nil {
		return 0, err
	}
	var selected uintptr
	for i := uint32(0); i < count; i++ {
		var device uintptr
		if err := audioCOM(devices, 4, uintptr(i), uintptr(unsafe.Pointer(&device))); err != nil {
			audioRelease(selected)
			return 0, err
		}
		name, err := endpointFriendlyName(device)
		if err != nil {
			audioRelease(device)
			audioRelease(selected)
			return 0, err
		}
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "cable input (") && strings.Contains(lower, "vb-audio") {
			if selected != 0 {
				audioRelease(device)
				audioRelease(selected)
				return 0, fmt.Errorf("lebih dari satu CABLE Input aktif")
			}
			selected = device
		} else {
			audioRelease(device)
		}
	}
	if selected == 0 {
		return 0, fmt.Errorf("CABLE Input VB-Audio tidak ditemukan")
	}
	return selected, nil
}

func endpointFriendlyName(device uintptr) (string, error) {
	var store uintptr
	if err := audioCOM(device, 4, 0, uintptr(unsafe.Pointer(&store))); err != nil {
		return "", err
	}
	defer audioRelease(store)
	key := struct {
		fmtid windows.GUID
		pid   uint32
	}{audioGUID("{A45C254E-DF1C-4EFD-8020-67D146A850E0}"), 14}
	var value [24]byte
	if err := audioCOM(store, 5, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&value))); err != nil {
		return "", err
	}
	defer audioOLE.NewProc("PropVariantClear").Call(uintptr(unsafe.Pointer(&value)))
	if *(*uint16)(unsafe.Pointer(&value[0])) != 31 {
		return "", fmt.Errorf("nama endpoint audio bukan string")
	}
	ptr := *(*uintptr)(unsafe.Pointer(&value[8]))
	if ptr == 0 {
		return "", fmt.Errorf("nama endpoint audio kosong")
	}
	return windows.UTF16PtrToString((*uint16)(unsafe.Pointer(ptr))), nil
}

func openCableRenderer() (*cableRenderer, error) {
	return openEndpointRenderer(cableEndpoint, 1200000, cablePrimingFrames)
}

func openDefaultRenderer() (*cableRenderer, error) {
	return openEndpointRenderer(defaultEndpoint, 1200000, monitorPrimingFrames)
}

func endpointByName(target string) (uintptr, error) {
	enumerator, err := openDeviceEnumerator()
	if err != nil {
		return 0, err
	}
	defer audioRelease(enumerator)
	var devices uintptr
	if err := audioCOM(enumerator, 3, 0, 1, uintptr(unsafe.Pointer(&devices))); err != nil {
		return 0, err
	}
	defer audioRelease(devices)
	var count uint32
	if err := audioCOM(devices, 3, uintptr(unsafe.Pointer(&count))); err != nil {
		return 0, err
	}
	var prefixMatch uintptr
	lowerTarget := strings.ToLower(target)
	for i := uint32(0); i < count; i++ {
		var device uintptr
		if err := audioCOM(devices, 4, uintptr(i), uintptr(unsafe.Pointer(&device))); err != nil {
			audioRelease(prefixMatch)
			return 0, err
		}
		name, err := endpointFriendlyName(device)
		if err != nil {
			audioRelease(device)
			continue
		}
		lower := strings.ToLower(name)
		if lower == lowerTarget {
			audioRelease(prefixMatch)
			return device, nil
		}
		if prefixMatch == 0 && lowerTarget != "" && strings.HasPrefix(lower, lowerTarget) {
			prefixMatch = device
		} else {
			audioRelease(device)
		}
	}
	if prefixMatch != 0 {
		return prefixMatch, nil
	}
	return 0, fmt.Errorf("perangkat output %q tidak ditemukan", target)
}

func openNamedRenderer(name string) (*cableRenderer, error) {
	return openEndpointRenderer(func() (uintptr, error) {
		return endpointByName(name)
	}, 600000, monitorPrimingFrames)
}

func monitorPrimingFrames(frames uint32) uint32 {
	return min(uint32(1440), max(uint32(480), frames/2))
}

func openEndpointRenderer(selectEndpoint func() (uintptr, error), bufferDuration100ns uintptr, primingFn func(uint32) uint32) (_ *cableRenderer, err error) {
	runtime.LockOSThread()
	initialized := false
	var renderer *cableRenderer
	defer func() {
		if err != nil {
			if renderer != nil {
				audioRelease(renderer.render)
				audioRelease(renderer.client)
			}
			if initialized {
				audioOLE.NewProc("CoUninitialize").Call()
			}
			runtime.UnlockOSThread()
		}
	}()
	result, _, _ := audioOLE.NewProc("CoInitializeEx").Call(0, 0)
	if int32(result) < 0 {
		return nil, syscall.Errno(uint32(result))
	}
	initialized = true
	device, err := selectEndpoint()
	if err != nil {
		return nil, err
	}
	defer audioRelease(device)
	clientID := audioGUID("{1CB9AD4C-DBFA-4C32-B178-C2F568A703B2}")
	renderer = &cableRenderer{}
	if err = audioCOM(device, 3, uintptr(unsafe.Pointer(&clientID)), 1, 0, uintptr(unsafe.Pointer(&renderer.client))); err != nil {
		return nil, err
	}
	var mix uintptr
	if err = audioCOM(renderer.client, 8, uintptr(unsafe.Pointer(&mix))); err != nil {
		return nil, err
	}
	defer audioOLE.NewProc("CoTaskMemFree").Call(mix)
	f := (*format)(unsafe.Pointer(mix))
	renderer.rate, renderer.channels = f.Rate, int(f.Channels)
	renderer.float = f.Tag == 3
	if f.Tag == 0xfffe && f.Extra >= 22 {
		subtype := *(*windows.GUID)(unsafe.Pointer(mix + 24))
		renderer.float = subtype == audioGUID("{00000003-0000-0010-8000-00AA00389B71}")
	}
	if f.Rate != 48000 || f.Channels < 1 || f.Channels > 2 || f.Bits != 32 || f.Align != f.Channels*4 || !renderer.float {
		return nil, fmt.Errorf("format output WASAPI tidak didukung: %d Hz, %d kanal, %d bit", f.Rate, f.Channels, f.Bits)
	}
	if err = audioCOM(renderer.client, 3, 0, 0, bufferDuration100ns, 0, mix, 0); err != nil {
		return nil, fmt.Errorf("WASAPI shared output: %w", err)
	}
	if err = audioCOM(renderer.client, 4, uintptr(unsafe.Pointer(&renderer.frames))); err != nil {
		return nil, err
	}
	renderer.primingFrames = primingFn(renderer.frames)
	renderID := audioGUID("{F294ACFC-3146-4483-A7BF-ADDCA7C260E2}")
	if err = audioCOM(renderer.client, 14, uintptr(unsafe.Pointer(&renderID)), uintptr(unsafe.Pointer(&renderer.render))); err != nil {
		return nil, err
	}
	return renderer, nil
}

func cablePrimingFrames(frames uint32) uint32 {
	return min(uint32(1440), max(uint32(480), frames/2))
}

func rendererCanAccept(frames, padding, packetFrames uint32) bool {
	return padding <= frames && frames-padding >= packetFrames
}

func fillCableFrames(dst unsafe.Pointer, pcm []int16, channels int, floatOutput bool) error {
	if channels < 1 || channels > 2 || !floatOutput {
		return fmt.Errorf("format keluaran VB-CABLE tidak didukung")
	}
	frames := unsafe.Slice((*float32)(dst), len(pcm)*channels)
	for i, sample := range pcm {
		value := float32(sample) / 32768
		for channel := 0; channel < channels; channel++ {
			frames[i*channels+channel] = value
		}
	}
	return nil
}

func (r *cableRenderer) WriteMonitor(pcm []int16) error {
	return r.writeWithTimeout(pcm, 35*time.Millisecond, true)
}

func (r *cableRenderer) Write(pcm []int16) error {
	return r.writeWithTimeout(pcm, 45*time.Millisecond, true)
}

func (r *cableRenderer) WriteStereoFloat32(stereo []float32) error {
	if len(stereo) < 2 {
		return nil
	}
	numFrames := uint32(len(stereo) / 2)
	if numFrames > r.frames {
		return fmt.Errorf("blok audio melebihi buffer output")
	}
	deadline := time.Now().Add(15 * time.Millisecond)
	var padding uint32
	for {
		padding = 0
		if err := audioCOM(r.client, 6, uintptr(unsafe.Pointer(&padding))); err != nil {
			return err
		}
		if rendererCanAccept(r.frames, padding, numFrames) {
			break
		}
		if time.Now().After(deadline) {
			return nil
		}
		time.Sleep(2 * time.Millisecond)
	}
	var dst uintptr
	if err := audioCOM(r.render, 3, uintptr(numFrames), uintptr(unsafe.Pointer(&dst))); err != nil {
		return err
	}
	if !r.float || (r.channels != 1 && r.channels != 2) {
		_ = audioCOM(r.render, 4, uintptr(numFrames), 2)
		return fmt.Errorf("format keluaran headset tidak didukung")
	}
	out := unsafe.Slice((*float32)(unsafe.Pointer(dst)), int(numFrames)*r.channels)
	if r.channels == 2 {
		copy(out, stereo[:int(numFrames)*2])
	} else {
		for i := 0; i < int(numFrames); i++ {
			out[i] = 0.5 * (stereo[i*2] + stereo[i*2+1])
		}
	}
	if err := audioCOM(r.render, 4, uintptr(numFrames), 0); err != nil {
		return err
	}
	if !r.started && padding+numFrames >= r.primingFrames {
		if err := audioCOM(r.client, 10); err != nil {
			return err
		}
		r.started = true
	}
	return nil
}

func (r *cableRenderer) writeWithTimeout(pcm []int16, timeout time.Duration, dropOnFull bool) error {
	if len(pcm) == 0 {
		return nil
	}
	if uint32(len(pcm)) > r.frames {
		return fmt.Errorf("blok audio melebihi buffer VB-CABLE")
	}
	deadline := time.Now().Add(timeout)
	var padding uint32
	for {
		padding = 0
		if err := audioCOM(r.client, 6, uintptr(unsafe.Pointer(&padding))); err != nil {
			return err
		}
		if rendererCanAccept(r.frames, padding, uint32(len(pcm))) {
			break
		}
		if time.Now().After(deadline) {
			if dropOnFull {
				return nil
			}
			return fmt.Errorf("VB-CABLE tidak menerima audio selama 80 ms")
		}
		time.Sleep(2 * time.Millisecond)
	}
	var dst uintptr
	if err := audioCOM(r.render, 3, uintptr(len(pcm)), uintptr(unsafe.Pointer(&dst))); err != nil {
		return err
	}
	if err := fillCableFrames(unsafe.Pointer(dst), pcm, r.channels, r.float); err != nil {
		_ = audioCOM(r.render, 4, uintptr(len(pcm)), 2)
		return err
	}
	if err := audioCOM(r.render, 4, uintptr(len(pcm)), 0); err != nil {
		return err
	}
	if !r.started && padding+uint32(len(pcm)) >= r.primingFrames {
		if err := audioCOM(r.client, 10); err != nil {
			return err
		}
		r.started = true
	}
	return nil
}

func (r *cableRenderer) Close() {
	if r == nil {
		return
	}
	if r.started {
		_ = audioCOM(r.client, 11)
	}
	audioRelease(r.render)
	audioRelease(r.client)
	audioOLE.NewProc("CoUninitialize").Call()
	runtime.UnlockOSThread()
}
