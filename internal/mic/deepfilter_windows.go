//go:build windows

package mic

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

// deepFilterSuppressor wraps the isolated Rust/DeepFilterNet3 PCM bridge.
// The DLL and model are optional in local builds; official RNNoise builds
// continue to work when either file is absent.
type deepFilterSuppressor struct {
	dll                           *syscall.DLL
	state                         uintptr
	process, destroy, setStrength *syscall.Proc
}

func localDeepFilterPaths() (string, string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", "", err
	}
	dir := filepath.Dir(executable)
	dll := filepath.Join(dir, "SenjaDeepFilter.dll")
	model := filepath.Join(dir, "DeepFilterNet3_onnx.tar.gz")
	return dll, model, nil
}

func DeepFilterAvailable() bool {
	dll, model, err := localDeepFilterPaths()
	if err != nil {
		return false
	}
	if _, err := os.Stat(dll); err != nil {
		return false
	}
	if _, err := os.Stat(model); err != nil {
		return false
	}
	return true
}

func openLocalDeepFilterSuppressor(choice string) (*deepFilterSuppressor, error) {
	engine, err := ResolveMicEngine(Config{NeuralSuppression: true, AIEngine: choice}, DeepFilterAvailable())
	if err != nil {
		return nil, err
	}
	if engine != "DeepFilterNet3" {
		return nil, nil
	}
	dll, model, err := localDeepFilterPaths()
	if err != nil {
		return nil, err
	}
	return openDeepFilterSuppressor(dll, model)
}

func openDeepFilterSuppressor(dllPath, modelPath string) (*deepFilterSuppressor, error) {
	path, err := filepath.Abs(dllPath)
	if err != nil {
		return nil, err
	}
	modelPath, err = filepath.Abs(modelPath)
	if err != nil {
		return nil, err
	}
	dll, err := syscall.LoadDLL(path)
	if err != nil {
		return nil, fmt.Errorf("mesin DeepFilterNet3 tidak tersedia: %w", err)
	}
	fail := func(err error) (*deepFilterSuppressor, error) { _ = dll.Release(); return nil, err }
	create, err := dll.FindProc("senja_df_create")
	if err != nil {
		return fail(err)
	}
	frameLength, err := dll.FindProc("senja_df_frame_length")
	if err != nil {
		return fail(err)
	}
	process, err := dll.FindProc("senja_df_process")
	if err != nil {
		return fail(err)
	}
	destroy, err := dll.FindProc("senja_df_destroy")
	if err != nil {
		return fail(err)
	}
	setStrength, err := dll.FindProc("senja_df_set_strength")
	if err != nil {
		return fail(fmt.Errorf("mesin DeepFilterNet3 perlu diperbarui: %w", err))
	}
	model, err := syscall.BytePtrFromString(modelPath)
	if err != nil {
		return fail(err)
	}
	state, _, _ := create.Call(uintptr(unsafe.Pointer(model)))
	runtime.KeepAlive(model)
	if state == 0 {
		return fail(fmt.Errorf("model DeepFilterNet3 gagal dimuat"))
	}
	frame, _, _ := frameLength.Call(state)
	if frame != 480 {
		destroy.Call(state)
		return fail(fmt.Errorf("ukuran frame DeepFilterNet3 tidak cocok: %d", frame))
	}
	return &deepFilterSuppressor{dll: dll, state: state, process: process, destroy: destroy, setStrength: setStrength}, nil
}

func (d *deepFilterSuppressor) SetStrength(strength int) error {
	if d == nil || d.state == 0 || strength < 0 || strength > 100 {
		return fmt.Errorf("kekuatan AI harus 0–100")
	}
	// Cap spectral attenuation to keep human voice warm and natural instead of
	// hollow/robotic (-100 dB); idle noise is gated cleanly afterward.
	mapped := 0
	if strength > 0 {
		mapped = min(28, 8+strength*20/100)
	}
	status, _, _ := d.setStrength.Call(d.state, uintptr(mapped))
	if status != 0 {
		return fmt.Errorf("kekuatan DeepFilterNet3 gagal diterapkan")
	}
	return nil
}

func (d *deepFilterSuppressor) Process(samples []int16) error {
	if d == nil || d.state == 0 || len(samples) != 480 {
		return fmt.Errorf("frame DeepFilterNet3 tidak valid")
	}
	status, _, _ := d.process.Call(d.state, uintptr(unsafe.Pointer(&samples[0])), uintptr(len(samples)))
	runtime.KeepAlive(samples)
	if status != 0 {
		return fmt.Errorf("pemrosesan DeepFilterNet3 gagal")
	}
	return nil
}

func (d *deepFilterSuppressor) Close() {
	if d == nil || d.state == 0 {
		return
	}
	d.destroy.Call(d.state)
	d.state = 0
	_ = d.dll.Release()
}
