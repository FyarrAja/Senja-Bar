//go:build windows

package main

import (
	"bytes"
	"encoding/binary"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	comdlg32         = syscall.NewLazyDLL("comdlg32.dll")
	getOpenFileNameW = comdlg32.NewProc("GetOpenFileNameW")
	ole32            = syscall.NewLazyDLL("ole32.dll")
	coInitializeEx   = ole32.NewProc("CoInitializeEx")
	coUninitialize   = ole32.NewProc("CoUninitialize")
)

type openFileName struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

const wmBgUpdated = wmApp + 91

var (
	bgMu         sync.Mutex
	bgCachedPath string
	bgBitmap     uintptr
	bgPixels     []byte
	bgPickerOpen bool
)

func pickBackgroundImageFile() string {
	script := `Add-Type -AssemblyName System.Windows.Forms; $f = New-Object System.Windows.Forms.Form; $f.TopMost = $true; $f.StartPosition = 'Manual'; $f.Location = New-Object System.Drawing.Point(-32000, -32000); $f.Size = New-Object System.Drawing.Size(1, 1); $f.ShowInTaskbar = $false; $d = New-Object System.Windows.Forms.OpenFileDialog; $d.Title = 'Pilih foto background Senja Bar'; $d.Filter = 'Gambar (*.png;*.jpg;*.jpeg;*.bmp;*.gif;*.webp)|*.png;*.jpg;*.jpeg;*.bmp;*.gif;*.webp|Semua file (*.*)|*.*'; if ($d.ShowDialog($f) -eq [System.Windows.Forms.DialogResult]::OK) { [Console]::Out.Write($d.FileName) }; $f.Dispose()`
	cmd := exec.Command("powershell", "-NoProfile", "-STA", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		logError("bg_image", "bg picker failed", err)
		return ""
	}
	return strings.TrimSpace(out.String())
}

func bgPanelCachePath() string {
	return filepath.Join(filepath.Dir(configPath()), "bg_panel.raw")
}

func loadBackdropRawCache(path string, targetW, targetH int) (uintptr, []byte) {
	data, err := os.ReadFile(bgPanelCachePath())
	if err != nil || len(data) < 12 {
		return 0, nil
	}
	w := int(binary.LittleEndian.Uint32(data[0:4]))
	h := int(binary.LittleEndian.Uint32(data[4:8]))
	plen := int(binary.LittleEndian.Uint32(data[8:12]))
	expected := 12 + plen + targetW*targetH*4
	if w != targetW || h != targetH || plen <= 0 || len(data) != expected {
		return 0, nil
	}
	if string(data[12:12+plen]) != path {
		return 0, nil
	}
	pix := make([]byte, targetW*targetH*4)
	copy(pix, data[12+plen:])
	var bmp uintptr
	nativeG("GdipCreateBitmapFromScan0", uintptr(targetW), uintptr(targetH), uintptr(targetW*4), 0x26200A, uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&bmp)))
	if bmp != 0 {
		saveBackdropRawCache(path, targetW, targetH, pix)
	}
	return bmp, pix
}

func saveBackdropRawCache(path string, targetW, targetH int, pix []byte) {
	if len(pix) != targetW*targetH*4 || path == "" {
		return
	}
	cacheFile := bgPanelCachePath()
	_ = os.MkdirAll(filepath.Dir(cacheFile), 0o755)
	buf := make([]byte, 12+len(path)+len(pix))
	binary.LittleEndian.PutUint32(buf[0:4], uint32(targetW))
	binary.LittleEndian.PutUint32(buf[4:8], uint32(targetH))
	binary.LittleEndian.PutUint32(buf[8:12], uint32(len(path)))
	copy(buf[12:], path)
	copy(buf[12+len(path):], pix)
	_ = os.WriteFile(cacheFile, buf, 0o644)
}

func loadScaledBackdrop(path string, targetW, targetH int) (uintptr, []byte) {
	if bmp, pix := loadBackdropRawCache(path, targetW, targetH); bmp != 0 {
		return bmp, pix
	}
	// Fast native C++ GDI+ scaling first (avoids slow Go per-pixel interface calls on 4K/5K photos).
	if bmp, pix := loadScaledBackdropGDIPlus(path, targetW, targetH); bmp != 0 {
		saveBackdropRawCache(path, targetW, targetH, pix)
		return bmp, pix
	}
	f, err := os.Open(path)
	if err != nil {
		logError("bg_image", "bg open failed", err)
		return 0, nil
	}
	src, _, decErr := image.Decode(f)
	_ = f.Close()
	if decErr != nil {
		// Final fallback: convert any Windows-supported image (e.g. WebP/WIC) to cached PNG via PresentationCore.
		if cached := convertImageViaWIC(path); cached != "" {
			if bmp, pix := loadScaledBackdropGDIPlus(cached, targetW, targetH); bmp != 0 {
				saveBackdropRawCache(path, targetW, targetH, pix)
				return bmp, pix
			}
		}
		logError("bg_image", "bg decode failed", decErr)
		return 0, nil
	}
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 {
		return 0, nil
	}
	// Center-crop cover scaling into targetW x targetH premultiplied BGRA.
	scaleX := float64(targetW) / float64(sw)
	scaleY := float64(targetH) / float64(sh)
	scale := scaleX
	if scaleY > scale {
		scale = scaleY
	}
	cropW := float64(targetW) / scale
	cropH := float64(targetH) / scale
	offX := float64(sb.Min.X) + (float64(sw)-cropW)/2
	offY := float64(sb.Min.Y) + (float64(sh)-cropH)/2

	pix := make([]byte, targetW*targetH*4)
	for y := 0; y < targetH; y++ {
		sy := int(offY + (float64(y)+0.5)/scale)
		if sy < sb.Min.Y {
			sy = sb.Min.Y
		} else if sy >= sb.Max.Y {
			sy = sb.Max.Y - 1
		}
		for x := 0; x < targetW; x++ {
			sx := int(offX + (float64(x)+0.5)/scale)
			if sx < sb.Min.X {
				sx = sb.Min.X
			} else if sx >= sb.Max.X {
				sx = sb.Max.X - 1
			}
			r, g, b, _ := src.At(sx, sy).RGBA()
			i := (y*targetW + x) * 4
			// 95% opacity (242/255) without any dark overlay filter.
			const a = 242
			pix[i] = byte(((b >> 8) * a) / 255)
			pix[i+1] = byte(((g >> 8) * a) / 255)
			pix[i+2] = byte(((r >> 8) * a) / 255)
			pix[i+3] = a
		}
	}
	var bmp uintptr
	nativeG("GdipCreateBitmapFromScan0", uintptr(targetW), uintptr(targetH), uintptr(targetW*4), 0x26200A, uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&bmp)))
	if bmp != 0 {
		saveBackdropRawCache(path, targetW, targetH, pix)
	}
	return bmp, pix
}

func convertImageViaWIC(srcPath string) string {
	dst := filepath.Join(filepath.Dir(configPath()), "bg_cached.png")
	_ = os.MkdirAll(filepath.Dir(dst), 0o755)
	escSrc := strings.ReplaceAll(srcPath, "'", "''")
	escDst := strings.ReplaceAll(dst, "'", "''")
	script := "Add-Type -AssemblyName PresentationCore; $s = [System.IO.File]::OpenRead('" + escSrc + "'); try { $dec = [System.Windows.Media.Imaging.BitmapDecoder]::Create($s, [System.Windows.Media.Imaging.BitmapCreateOptions]::PreservePixelFormat, [System.Windows.Media.Imaging.BitmapCacheOption]::OnLoad); $enc = New-Object System.Windows.Media.Imaging.PngBitmapEncoder; $enc.Frames.Add($dec.Frames[0]); $out = [System.IO.File]::Create('" + escDst + "'); try { $enc.Save($out) } finally { $out.Dispose() } } finally { $s.Dispose() }"
	cmd := exec.Command("powershell", "-NoProfile", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if err := cmd.Run(); err != nil {
		return ""
	}
	return dst
}

func loadScaledBackdropGDIPlus(path string, targetW, targetH int) (uintptr, []byte) {
	p16, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, nil
	}
	var srcBmp uintptr
	if st := nativeG("GdipLoadImageFromFile", uintptr(unsafe.Pointer(p16)), uintptr(unsafe.Pointer(&srcBmp))); st != 0 || srcBmp == 0 {
		return 0, nil
	}
	defer nativeG("GdipDisposeImage", srcBmp)
	var sw, sh uint32
	nativeG("GdipGetImageWidth", srcBmp, uintptr(unsafe.Pointer(&sw)))
	nativeG("GdipGetImageHeight", srcBmp, uintptr(unsafe.Pointer(&sh)))
	if sw == 0 || sh == 0 {
		return 0, nil
	}
	pix := make([]byte, targetW*targetH*4)
	var dstBmp uintptr
	if st := nativeG("GdipCreateBitmapFromScan0", uintptr(targetW), uintptr(targetH), uintptr(targetW*4), 0x26200A, uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&dstBmp))); st != 0 || dstBmp == 0 {
		return 0, nil
	}
	var g uintptr
	if st := nativeG("GdipGetImageGraphicsContext", dstBmp, uintptr(unsafe.Pointer(&g))); st != 0 || g == 0 {
		nativeG("GdipDisposeImage", dstBmp)
		return 0, nil
	}
	nativeG("GdipSetInterpolationMode", g, 7) // HighQualityBicubic
	scaleX := float64(targetW) / float64(sw)
	scaleY := float64(targetH) / float64(sh)
	scale := scaleX
	if scaleY > scale {
		scale = scaleY
	}
	cropW := int(float64(targetW) / scale)
	cropH := int(float64(targetH) / scale)
	offX := (int(sw) - cropW) / 2
	offY := (int(sh) - cropH) / 2
	nativeG("GdipDrawImageRectRectI", g, srcBmp, 0, 0, uintptr(targetW), uintptr(targetH), uintptr(offX), uintptr(offY), uintptr(cropW), uintptr(cropH), 2, 0, 0, 0)
	nativeG("GdipDeleteGraphics", g)
	// Keep 95% opacity (242/255) consistent with Go decoder path.
	for i := 0; i < len(pix); i += 4 {
		pix[i] = byte(int(pix[i]) * 242 / 255)
		pix[i+1] = byte(int(pix[i+1]) * 242 / 255)
		pix[i+2] = byte(int(pix[i+2]) * 242 / 255)
		pix[i+3] = byte(int(pix[i+3]) * 242 / 255)
	}
	return dstBmp, pix
}

func (n *nativeGlassPanel) currentBgImagePath() string {
	if p := strings.TrimSpace(loadConfig().bgImage); p != "" {
		return p
	}
	bgMu.Lock()
	p := bgCachedPath
	bgMu.Unlock()
	return p
}

func (n *nativeGlassPanel) drawCustomBackdrop(panelWidth int) bool {
	if n.graphics == 0 {
		return false
	}
	path := n.bgImagePath
	if path == "" {
		return false
	}
	bgMu.Lock()
	if bgCachedPath != path {
		if bgBitmap != 0 {
			nativeG("GdipDisposeImage", bgBitmap)
			bgBitmap = 0
			bgPixels = nil
		}
		bgCachedPath = path
		bgBitmap, bgPixels = loadScaledBackdrop(path, panelWidth, nativePanelHeight)
	}
	bmp := bgBitmap
	bgMu.Unlock()
	if bmp == 0 {
		return false
	}
	// Solid opaque backing so text/windows behind Senja never bleed through the 95% photo.
	n.round(0, 0, panelWidth-1, nativePanelHeight-1, nativePanelRadius, 0xff0e0e11, false)
	nativeG("GdipDrawImageRectI", n.graphics, bmp, 0, 0, uintptr(panelWidth), uintptr(nativePanelHeight))
	return true
}

func isBgPickerOpen() bool {
	bgMu.Lock()
	open := bgPickerOpen
	bgMu.Unlock()
	return open
}

func (n *nativeGlassPanel) openBackgroundPicker() {
	bgMu.Lock()
	if bgPickerOpen {
		bgMu.Unlock()
		return
	}
	bgPickerOpen = true
	bgMu.Unlock()
	hwnd := n.hwnd
	go func() {
		defer func() {
			bgMu.Lock()
			bgPickerOpen = false
			bgMu.Unlock()
		}()
		path := pickBackgroundImageFile()
		if path == "" {
			return
		}
		cfg := loadConfig()
		cfg.bgImage = path
		_ = saveConfig(cfg)

		bmp, pix := loadScaledBackdrop(path, nativePanelWidth, nativePanelHeight)
		bgMu.Lock()
		if bgBitmap != 0 {
			nativeG("GdipDisposeImage", bgBitmap)
		}
		bgCachedPath = path
		bgBitmap = bmp
		bgPixels = pix
		bgMu.Unlock()

		n.bgImagePath = path
		n.bgImageLoaded = true
		if hwnd != 0 {
			postMessageW.Call(hwnd, wmBgUpdated, 0, 0)
			setForegroundWindow.Call(hwnd)
		}
	}()
}

func (n *nativeGlassPanel) clearBackgroundImage() {
	cfg := loadConfig()
	cfg.bgImage = ""
	_ = saveConfig(cfg)
	n.bgImagePath = ""
	bgMu.Lock()
	if bgBitmap != 0 {
		nativeG("GdipDisposeImage", bgBitmap)
		bgBitmap = 0
		bgPixels = nil
	}
	bgCachedPath = ""
	bgMu.Unlock()
	_ = os.Remove(bgPanelCachePath())
	if n.hwnd != 0 {
		user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
	}
}

func (n *nativeGlassPanel) drawBgPreviewThumb(x, y, w, h int) {
	if n.graphics == 0 || n.bgImagePath == "" {
		return
	}
	bgMu.Lock()
	bmp := bgBitmap
	bgMu.Unlock()
	if bmp != 0 {
		var saved uint32
		nativeG("GdipSaveGraphics", n.graphics, uintptr(unsafe.Pointer(&saved)))
		var path uintptr
		nativeG("GdipCreatePath", 0, uintptr(unsafe.Pointer(&path)))
		fx, fy, fw, fh, d := float32(x), float32(y), float32(w), float32(h), float32(20)
		for _, a := range [][6]float32{
			{fx, fy, d, d, 180, 90},
			{fx + fw - d, fy, d, d, 270, 90},
			{fx + fw - d, fy + fh - d, d, d, 0, 90},
			{fx, fy + fh - d, d, d, 90, 90},
		} {
			nativeG("GdipAddPathArc", path, nativeF(a[0]), nativeF(a[1]), nativeF(a[2]), nativeF(a[3]), nativeF(a[4]), nativeF(a[5]))
		}
		nativeG("GdipClosePathFigure", path)
		nativeG("GdipSetClipPath", n.graphics, path, 1) // CombineModeIntersect
		nativeG("GdipDeletePath", path)
		nativeG("GdipDrawImageRectI", n.graphics, bmp, uintptr(x), uintptr(y), uintptr(w), uintptr(h))
		nativeG("GdipRestoreGraphics", n.graphics, uintptr(saved))
	}
}

func bgImageLabel(path string) string {
	if strings.TrimSpace(path) == "" {
		return "Default (kaca transparan)"
	}
	return filepath.Base(path)
}
