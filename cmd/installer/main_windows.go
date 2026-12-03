//go:build windows

package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"fmt"
	"image"
	_ "image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"samar/internal/mic"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

//go:embed logo.png
var logoPNG []byte

var buildVersion = "1.3.14"

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	gdiPlus  = syscall.NewLazyDLL("gdiplus.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")

	registerClassExW          = user32.NewProc("RegisterClassExW")
	createWindowExW           = user32.NewProc("CreateWindowExW")
	defWindowProcW            = user32.NewProc("DefWindowProcW")
	destroyWindow             = user32.NewProc("DestroyWindow")
	getMessageW               = user32.NewProc("GetMessageW")
	translateMessage          = user32.NewProc("TranslateMessage")
	dispatchMessageW          = user32.NewProc("DispatchMessageW")
	postQuitMessage           = user32.NewProc("PostQuitMessage")
	postMessageW              = user32.NewProc("PostMessageW")
	showWindow                = user32.NewProc("ShowWindow")
	invalidateRect            = user32.NewProc("InvalidateRect")
	updateLayeredWindow       = user32.NewProc("UpdateLayeredWindow")
	beginPaint                = user32.NewProc("BeginPaint")
	endPaint                  = user32.NewProc("EndPaint")
	setCapture                = user32.NewProc("SetCapture")
	releaseCapture            = user32.NewProc("ReleaseCapture")
	sendMessageW              = user32.NewProc("SendMessageW")
	messageBoxW               = user32.NewProc("MessageBoxW")
	getSystemMetrics          = user32.NewProc("GetSystemMetrics")
	loadCursorW               = user32.NewProc("LoadCursorW")
	loadIconW                 = user32.NewProc("LoadIconW")
	setProcessDpiAwarenessCtx = user32.NewProc("SetProcessDpiAwarenessContext")
	getDpiForWindow           = user32.NewProc("GetDpiForWindow")
	getWindowRect             = user32.NewProc("GetWindowRect")
	setTimer                  = user32.NewProc("SetTimer")
	killTimer                 = user32.NewProc("KillTimer")

	getModuleHandleW     = kernel32.NewProc("GetModuleHandleW")
	createCompatibleDC   = gdi32.NewProc("CreateCompatibleDC")
	deleteDC             = gdi32.NewProc("DeleteDC")
	createDIBSection     = gdi32.NewProc("CreateDIBSection")
	selectObject         = gdi32.NewProc("SelectObject")
	deleteObject         = gdi32.NewProc("DeleteObject")
	shBrowseForFolderW   = shell32.NewProc("SHBrowseForFolderW")
	shGetPathFromIDListW = shell32.NewProc("SHGetPathFromIDListW")
	coTaskMemFree        = ole32.NewProc("CoTaskMemFree")

	regCreateKeyExW = advapi32.NewProc("RegCreateKeyExW")
	regSetValueExW  = advapi32.NewProc("RegSetValueExW")
	regDeleteKeyW   = advapi32.NewProc("RegDeleteKeyW")
	regOpenKeyExW   = advapi32.NewProc("RegOpenKeyExW")
	regDeleteValueW = advapi32.NewProc("RegDeleteValueW")
	regCloseKey     = advapi32.NewProc("RegCloseKey")

	gpProcs = func() map[string]*syscall.LazyProc {
		names := []string{
			"GdiplusStartup", "GdiplusShutdown",
			"GdipCreateBitmapFromScan0", "GdipGetImageGraphicsContext", "GdipDeleteGraphics", "GdipDisposeImage",
			"GdipSetSmoothingMode", "GdipSetTextRenderingHint", "GdipSetInterpolationMode",
			"GdipGraphicsClear", "GdipFlush", "GdipSaveGraphics", "GdipRestoreGraphics", "GdipSetClipRect",
			"GdipCreatePath", "GdipDeletePath", "GdipAddPathArc", "GdipClosePathFigure", "GdipDrawPath", "GdipFillPath",
			"GdipCreatePen1", "GdipDeletePen", "GdipDrawLine",
			"GdipCreateSolidFill", "GdipDeleteBrush", "GdipFillRectangle",
			"GdipCreateFontFamilyFromName", "GdipDeleteFontFamily", "GdipCreateFont", "GdipDeleteFont",
			"GdipCreateStringFormat", "GdipDeleteStringFormat", "GdipSetStringFormatAlign", "GdipSetStringFormatLineAlign",
			"GdipDrawString", "GdipDrawImageRectI",
		}
		m := make(map[string]*syscall.LazyProc, len(names))
		for _, n := range names {
			m[n] = gdiPlus.NewProc(n)
		}
		return m
	}()
)

const (
	panelW = 560
	panelH = 440

	stepTerms    = 0
	stepLocation = 1
	stepInstall  = 2
	stepDone     = 3

	ctrlMin     = 0
	ctrlClose   = 1
	ctrlAgree   = 2
	ctrlBrowse  = 3
	ctrlDesktop = 4
	ctrlStartup = 5
	ctrlLaunch  = 6
	ctrlPrimary = 7
	ctrlBack    = 8
	ctrlVBCable = 9

	hkeyCurrentUser = 0x80000001
	wmApp           = 0x8000
	animTimerID     = 0x7701
)

var termsLines = []string{
	"SENJA BAR — TERMS OF USE",
	"Version " + buildVersion,
	"",
	"1. License & Usage",
	"Senja Bar is a Windows utility for Liquid Glass taskbar customization,",
	"background RAM & CPU optimization, and local mic/headset audio DSP.",
	"",
	"2. 100% Local Processing & Privacy",
	"All voice processing (DeepFilterNet3 / RNNoise) and process management",
	"run locally on your device. Senja Bar never records or sends your",
	"audio or running app list to any external server.",
	"",
	"3. Optional Network Connections",
	"Internet is only used when checking GitHub Releases for updates,",
	"loading the About profile, or browsing the Anime 4K wallpaper gallery.",
	"",
	"4. Open-Source Components",
	"Includes DeepFilterNet3 (MIT/Apache-2.0), RNNoise (BSD-3-Clause),",
	"and ExplorerTAP. All licenses are included in the install folder.",
	"",
	"5. Agreement",
	"This software is provided \"AS IS\" without warranty. By continuing,",
	"you agree to the terms of use stated above.",
}

type rect struct{ left, top, right, bottom int32 }
type point struct{ x, y int32 }

type motionVal struct {
	val, target float64
	last        time.Time
}

func (m *motionVal) set(target float64, instant bool) {
	m.target = target
	if instant {
		m.val = target
	}
	m.last = time.Now()
}

func (m *motionVal) step(now time.Time, speed float64) bool {
	if m.last.IsZero() {
		m.last = now
	}
	dt := min(0.05, now.Sub(m.last).Seconds())
	m.last = now
	diff := m.target - m.val
	if math.Abs(diff) < 0.004 {
		changed := m.val != m.target
		m.val = m.target
		return changed
	}
	m.val += diff * (1 - math.Exp(-speed*dt))
	return true
}

type glassInstaller struct {
	hwnd       uintptr
	dpi        uint32
	w, h       int32
	bounds     rect
	dc, bitmap uintptr
	oldBmp     uintptr
	pixels     uintptr
	image      uintptr
	graphics   uintptr
	family     uintptr
	logoBmp    uintptr
	logoPixels []byte

	step         int
	agree        bool
	desktop      bool
	startup      bool
	vbCable      bool
	vbCableFound bool
	launch       bool
	installing   bool
	failed       bool
	progress     int
	status       string
	installDir   string
	termsScroll  int

	hoverCtrl int
	pressCtrl int
	closing   bool

	alphaM   motionVal
	slideM   motionVal
	pageM    motionVal
	progM    motionVal
	scrollM  motionVal
	hoverMs  [10]motionVal
	timerOn  bool
	boxes    [10][4]int
}

var gi *glassInstaller

func u16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func gp(name string, args ...uintptr) uintptr {
	r, _, _ := gpProcs[name].Call(args...)
	return r
}

func f32(v float32) uintptr {
	return uintptr(math.Float32bits(v))
}

func scaleA(argb uint32, v float64) uint32 {
	if v >= 1 {
		return argb
	}
	if v <= 0 {
		return argb & 0x00ffffff
	}
	a := uint32(float64(argb>>24) * v)
	return (a << 24) | (argb & 0x00ffffff)
}

func (g *glassInstaller) px(v int32) int32 {
	return v * int32(g.dpi) / 96
}

func defaultInstallDir() string {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		home, _ := os.UserHomeDir()
		local = filepath.Join(home, "AppData", "Local")
	}
	return filepath.Join(local, "Programs", "Senja Bar")
}

func safeEntry(root, name string) (string, error) {
	if strings.HasPrefix(name, "/") || strings.Contains(name, "\\") || strings.Contains(name, ":") {
		return "", fmt.Errorf("invalid archive path: %q", name)
	}
	path := filepath.Join(root, filepath.FromSlash(name))
	rel, err := filepath.Rel(root, path)
	if err != nil || filepath.IsAbs(name) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("archive path escapes destination: %q", name)
	}
	return path, nil
}

func unpackPayload(data []byte, dest string, onProgress func(done, total int)) error {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	total := len(z.File)
	for idx, f := range z.File {
		target, err := safeEntry(dest, f.Name)
		if err != nil {
			return err
		}
		if f.Mode()&os.ModeSymlink != 0 || f.UncompressedSize64 > 128<<20 {
			return fmt.Errorf("unsupported archive entry: %q", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0755)
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, io.LimitReader(rc, int64(f.UncompressedSize64)+1))
		closeErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if onProgress != nil {
			onProgress(idx+1, total)
		}
	}
	return nil
}

func hiddenCmd(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return c
}

func runUninstall(dir string) {
	_ = hiddenCmd("taskkill", "/F", "/IM", "Senja-Fluent.exe").Run()
	_ = hiddenCmd("taskkill", "/F", "/IM", "Senja.exe").Run()
	regDeleteKeyW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(u16(`Software\Microsoft\Windows\CurrentVersion\Uninstall\SenjaBar`))))
	var hk uintptr
	if r, _, _ := regOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(u16(`Software\Microsoft\Windows\CurrentVersion\Run`))), 0, 0x0002, uintptr(unsafe.Pointer(&hk))); r == 0 {
		regDeleteValueW.Call(hk, uintptr(unsafe.Pointer(u16("Senja"))))
		regCloseKey.Call(hk)
	}
	if home, err := os.UserHomeDir(); err == nil {
		_ = os.Remove(filepath.Join(home, "Desktop", "Senja Bar.lnk"))
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		_ = os.Remove(filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Senja Bar.lnk"))
	}
	if dir != "" {
		_ = hiddenCmd("cmd", "/C", fmt.Sprintf(`ping 127.0.0.1 -n 3 > nul & rmdir /S /Q "%s"`, dir)).Start()
	}
	messageBoxW.Call(0, uintptr(unsafe.Pointer(u16("Senja Bar has been removed from your computer."))), uintptr(unsafe.Pointer(u16("Senja Bar Uninstall"))), 0x40)
}

func regSetSZ(key uintptr, name, value string) {
	v, _ := syscall.UTF16FromString(value)
	regSetValueExW.Call(key, uintptr(unsafe.Pointer(u16(name))), 0, 1, uintptr(unsafe.Pointer(&v[0])), uintptr(len(v)*2))
}

func createShortcut(lnkPath, targetExe, workDir, iconPath string) {
	script := fmt.Sprintf(`$s=(New-Object -ComObject WScript.Shell).CreateShortcut('%s');$s.TargetPath='%s';$s.WorkingDirectory='%s';$s.IconLocation='%s';$s.Save()`,
		strings.ReplaceAll(lnkPath, "'", "''"),
		strings.ReplaceAll(targetExe, "'", "''"),
		strings.ReplaceAll(workDir, "'", "''"),
		strings.ReplaceAll(iconPath, "'", "''"),
	)
	_ = hiddenCmd("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", script).Run()
}

func registerUninstallAndStartup(dir, setupCopy string, addStartup bool) {
	var hk uintptr
	if r, _, _ := regCreateKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(u16(`Software\Microsoft\Windows\CurrentVersion\Uninstall\SenjaBar`))), 0, 0, 0, 0x20006, 0, uintptr(unsafe.Pointer(&hk)), 0); r == 0 {
		regSetSZ(hk, "DisplayName", "Senja Bar")
		regSetSZ(hk, "DisplayVersion", buildVersion)
		regSetSZ(hk, "Publisher", "FyarrAja")
		regSetSZ(hk, "InstallLocation", dir)
		regSetSZ(hk, "DisplayIcon", filepath.Join(dir, "senja.ico"))
		regSetSZ(hk, "UninstallString", fmt.Sprintf(`"%s" --uninstall "%s"`, setupCopy, dir))
		regCloseKey.Call(hk)
	}
	if addStartup {
		var rhk uintptr
		if r, _, _ := regCreateKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(u16(`Software\Microsoft\Windows\CurrentVersion\Run`))), 0, 0, 0, 0x20006, 0, uintptr(unsafe.Pointer(&rhk)), 0); r == 0 {
			regSetSZ(rhk, "Senja", fmt.Sprintf(`"%s"`, filepath.Join(dir, "Senja-Fluent.exe")))
			regCloseKey.Call(rhk)
		}
	}
}

func browseFolder(owner uintptr, title string) string {
	type browseInfo struct {
		hwndOwner      uintptr
		pidlRoot       uintptr
		pszDisplayName *uint16
		lpszTitle      *uint16
		ulFlags        uint32
		lpfn           uintptr
		lParam         uintptr
		iImage         int32
	}
	var buf [260]uint16
	bi := browseInfo{hwndOwner: owner, pszDisplayName: &buf[0], lpszTitle: u16(title), ulFlags: 0x00000041}
	pidl, _, _ := shBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return ""
	}
	defer coTaskMemFree.Call(pidl)
	var out [260]uint16
	if ok, _, _ := shGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&out[0]))); ok != 0 {
		return syscall.UTF16ToString(out[:])
	}
	return ""
}

func (g *glassInstaller) ensureTimer() {
	if !g.timerOn && g.hwnd != 0 {
		setTimer.Call(g.hwnd, animTimerID, 16, 0)
		g.timerOn = true
	}
}

func (g *glassInstaller) setStep(s int) {
	g.step = s
	g.hoverCtrl = -1
	g.boxes = [10][4]int{}
	g.pageM.set(0, true)
	g.pageM.set(1, false)
	g.ensureTimer()
	invalidateRect.Call(g.hwnd, 0, 0)
}

func (g *glassInstaller) loadLogo() {
	img, _, err := image.Decode(bytes.NewReader(logoPNG))
	if err != nil {
		return
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	raw := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, gr, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			off := (y*w + x) * 4
			raw[off+0] = byte(bl >> 8)
			raw[off+1] = byte(gr >> 8)
			raw[off+2] = byte(r >> 8)
			raw[off+3] = byte(a >> 8)
		}
	}
	g.logoPixels = raw
	gp("GdipCreateBitmapFromScan0", uintptr(w), uintptr(h), uintptr(w*4), 0x000e200b, uintptr(unsafe.Pointer(&raw[0])), uintptr(unsafe.Pointer(&g.logoBmp)))
}

func (g *glassInstaller) round(x, y, w, h, r int, color uint32, stroke bool) {
	var path uintptr
	gp("GdipCreatePath", 0, uintptr(unsafe.Pointer(&path)))
	if path == 0 {
		return
	}
	defer gp("GdipDeletePath", path)
	fx, fy, fw, fh, d := float32(x), float32(y), float32(w), float32(h), float32(r*2)
	if d > fw {
		d = fw
	}
	if d > fh {
		d = fh
	}
	gp("GdipAddPathArc", path, f32(fx), f32(fy), f32(d), f32(d), f32(180), f32(90))
	gp("GdipAddPathArc", path, f32(fx+fw-d), f32(fy), f32(d), f32(d), f32(270), f32(90))
	gp("GdipAddPathArc", path, f32(fx+fw-d), f32(fy+fh-d), f32(d), f32(d), f32(0), f32(90))
	gp("GdipAddPathArc", path, f32(fx), f32(fy+fh-d), f32(d), f32(d), f32(90), f32(90))
	gp("GdipClosePathFigure", path)
	if stroke {
		var pen uintptr
		gp("GdipCreatePen1", uintptr(color), f32(1.0), 2, uintptr(unsafe.Pointer(&pen)))
		if pen != 0 {
			gp("GdipDrawPath", g.graphics, pen, path)
			gp("GdipDeletePen", pen)
		}
		return
	}
	var brush uintptr
	gp("GdipCreateSolidFill", uintptr(color), uintptr(unsafe.Pointer(&brush)))
	if brush != 0 {
		gp("GdipFillPath", g.graphics, brush, path)
		gp("GdipDeleteBrush", brush)
	}
}

func (g *glassInstaller) drawCard(x, y, w, h, r int, fill, edge uint32) {
	g.round(x, y, w, h, r, fill, false)
	if edge != 0 {
		g.round(x, y, w, h, r, edge, true)
	}
}

func (g *glassInstaller) line(x1, y1, x2, y2 float32, color uint32, width float32) {
	var pen uintptr
	gp("GdipCreatePen1", uintptr(color), f32(width), 2, uintptr(unsafe.Pointer(&pen)))
	if pen != 0 {
		gp("GdipDrawLine", g.graphics, pen, f32(x1), f32(y1), f32(x2), f32(y2))
		gp("GdipDeletePen", pen)
	}
}

func (g *glassInstaller) text(s string, x, y, w, h int, size float32, bold bool, color uint32, center bool) {
	if g.family == 0 {
		return
	}
	style := uintptr(0)
	if bold {
		style = 1
	}
	var font, sf, brush uintptr
	gp("GdipCreateFont", g.family, f32(size), style, 2, uintptr(unsafe.Pointer(&font)))
	gp("GdipCreateStringFormat", 0, 0, uintptr(unsafe.Pointer(&sf)))
	gp("GdipCreateSolidFill", uintptr(color), uintptr(unsafe.Pointer(&brush)))
	if font != 0 && sf != 0 && brush != 0 {
		if center {
			gp("GdipSetStringFormatAlign", sf, 1)
			gp("GdipSetStringFormatLineAlign", sf, 1)
		} else {
			gp("GdipSetStringFormatAlign", sf, 0)
			gp("GdipSetStringFormatLineAlign", sf, 0)
		}
		box := struct{ x, y, w, h float32 }{float32(x), float32(y), float32(w), float32(h)}
		u := syscall.StringToUTF16(s)
		gp("GdipDrawString", g.graphics, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), font, uintptr(unsafe.Pointer(&box)), sf, brush)
	}
	if brush != 0 {
		gp("GdipDeleteBrush", brush)
	}
	if sf != 0 {
		gp("GdipDeleteStringFormat", sf)
	}
	if font != 0 {
		gp("GdipDeleteFont", font)
	}
}

func (g *glassInstaller) drawCheck(id, x, y, w int, checked bool, label string, alpha float64) {
	g.boxes[id] = [4]int{x, y, w, 26}
	hv := g.hoverMs[id].val
	boxFill, boxEdge := uint32(0x18ffffff), uint32(0x3affffff)
	if hv > 0.01 {
		boxFill = 0x18ffffff + uint32(0x14*hv)<<24
		boxEdge = 0x3affffff + uint32(0x20*hv)<<24
	}
	if checked {
		boxFill, boxEdge = 0x46ffffff, 0x82ffffff
	}
	g.drawCard(x, y+3, 19, 19, 6, scaleA(boxFill, alpha), scaleA(boxEdge, alpha))
	if checked {
		g.line(float32(x+5), float32(y+12), float32(x+8), float32(y+16), scaleA(0xffffffff, alpha), 1.9)
		g.line(float32(x+8), float32(y+16), float32(x+14), float32(y+8), scaleA(0xffffffff, alpha), 1.9)
	}
	g.text(label, x+28, y+3, w-28, 22, 11.5, false, scaleA(0xf4ffffff, alpha), false)
}

func (g *glassInstaller) drawButton(id, x, y, w, h int, label string, primary, enabled bool, alpha float64) {
	g.boxes[id] = [4]int{x, y, w, h}
	hv := g.hoverMs[id].val
	fill, edge, ink := uint32(0x14ffffff), uint32(0x2affffff), uint32(0xf0ffffff)
	if primary {
		if enabled {
			fill, edge, ink = 0x3affffff, 0x6cffffff, 0xffffffff
			if hv > 0.01 {
				fill = 0x3affffff + uint32(0x18*hv)<<24
				edge = 0x6cffffff + uint32(0x24*hv)<<24
			}
		} else {
			fill, edge, ink = 0x10ffffff, 0x1cffffff, 0x66ffffff
		}
	} else if enabled && hv > 0.01 {
		fill = 0x14ffffff + uint32(0x12*hv)<<24
		edge = 0x2affffff + uint32(0x22*hv)<<24
	}
	g.drawCard(x, y, w, h, 10, scaleA(fill, alpha), scaleA(edge, alpha))
	g.text(label, x, y, w, h, 11.5, true, scaleA(ink, alpha), true)
}

func (g *glassInstaller) paint() {
	gp("GdipGraphicsClear", g.graphics, 0x00000000)

	// Crisp Liquid Glass backdrop: high readability without background text bleed-through
	g.drawCard(0, 0, panelW, panelH, 18, 0xfa121318, 0x38ffffff)
	g.round(1, 1, panelW-2, panelH-2, 17, 0x14ffffff, true)

	// Header
	if g.logoBmp != 0 {
		gp("GdipDrawImageRectI", g.graphics, g.logoBmp, 24, 18, 36, 36)
	}
	g.text("Senja Bar Setup", 70, 18, 280, 24, 15.5, true, 0xffffffff, false)
	g.text("v"+buildVersion+"  ·  Liquid Glass Installer", 70, 41, 280, 18, 10.5, false, 0xa8ffffff, false)

	g.boxes[ctrlMin] = [4]int{panelW - 92, 18, 34, 28}
	g.boxes[ctrlClose] = [4]int{panelW - 52, 18, 34, 28}
	for _, cid := range []int{ctrlMin, ctrlClose} {
		b := g.boxes[cid]
		hv := g.hoverMs[cid].val
		fill, edge := uint32(0x10ffffff), uint32(0x1effffff)
		if hv > 0.01 {
			fill, edge = 0x28ffffff, 0x48ffffff
			if cid == ctrlClose {
				fill = 0x99d13438
			}
		}
		g.drawCard(b[0], b[1], b[2], b[3], 8, fill, edge)
		lbl := "—"
		if cid == ctrlClose {
			lbl = "✕"
		}
		g.text(lbl, b[0], b[1], b[2], b[3], 11, false, 0xf2ffffff, true)
	}

	// Step Indicator Pills (1. Terms  2. Location  3. Install  4. Finish)
	stepNames := [4]string{"1. Terms", "2. Location", "3. Install", "4. Finish"}
	pillW := (panelW - 48 - 24) / 4
	for i, name := range stepNames {
		px := 24 + i*(pillW+8)
		pFill, pEdge, pInk := uint32(0x0dffffff), uint32(0x18ffffff), uint32(0x88ffffff)
		if i == g.step {
			pFill, pEdge, pInk = 0x2affffff, 0x56ffffff, 0xffffffff
		} else if i < g.step {
			pFill, pEdge, pInk = 0x18ffffff, 0x2cffffff, 0xd0ffffff
		}
		g.drawCard(px, 66, pillW, 26, 8, pFill, pEdge)
		g.text(name, px, 66, pillW, 26, 10.5, i == g.step, pInk, true)
	}

	// Animated page slide + fade
	pv := g.pageM.val
	dy := int(math.Round((1 - pv) * 14))
	pa := pv

	switch g.step {
	case stepTerms:
		g.text("Terms of Use & Privacy", 24, 108+dy, 340, 20, 12.5, true, scaleA(0xffffffff, pa), false)
		g.drawCard(24, 134+dy, panelW-48, 196, 12, scaleA(0xeb1b1c22, pa), scaleA(0x2cffffff, pa))
		var saved uint32
		gp("GdipSaveGraphics", g.graphics, uintptr(unsafe.Pointer(&saved)))
		gp("GdipSetClipRect", g.graphics, f32(32), f32(float32(142+dy)), f32(float32(panelW-74)), f32(180), 1)
		scrollPx := int(math.Round(g.scrollM.val))
		for i, ln := range termsLines {
			ly := 144 + dy + i*20 - scrollPx
			if ly >= 122+dy && ly <= 326+dy {
				bold := i == 0 || strings.HasPrefix(ln, "1.") || strings.HasPrefix(ln, "2.") || strings.HasPrefix(ln, "3.") || strings.HasPrefix(ln, "4.") || strings.HasPrefix(ln, "5.")
				col := uint32(0xdcffffff)
				if bold {
					col = 0xffffffff
				}
				g.text(ln, 38, ly, panelW-86, 20, 11, bold, scaleA(col, pa), false)
			}
		}
		gp("GdipRestoreGraphics", g.graphics, uintptr(saved))

		maxScroll := max(1, len(termsLines)*20-176)
		thumbH := 42
		thumbY := 144 + dy + (176-thumbH)*scrollPx/maxScroll
		g.round(panelW-36, thumbY, 4, thumbH, 2, scaleA(0x58ffffff, pa), false)

		g.drawCheck(ctrlAgree, 24, 342+dy, 480, g.agree, "I agree to the Terms of Use & local processing above", pa)
		g.drawButton(ctrlBack, panelW-226, 386, 94, 36, "Cancel", false, true, 1)
		g.drawButton(ctrlPrimary, panelW-122, 386, 98, 36, "Next", true, g.agree, 1)

	case stepLocation:
		g.text("Choose Install Location", 24, 110+dy, 320, 22, 13, true, scaleA(0xffffffff, pa), false)
		g.text("Requires ~65 MB of free local storage.", 24, 134+dy, 440, 18, 11, false, scaleA(0xc8ffffff, pa), false)

		g.drawCard(24, 168+dy, panelW-48, 86, 12, scaleA(0xeb1b1c22, pa), scaleA(0x2cffffff, pa))
		g.text("Destination folder", 38, 180+dy, 200, 18, 11, true, scaleA(0xf8ffffff, pa), false)
		g.drawCard(38, 204+dy, panelW-176, 36, 9, scaleA(0xf2131419, pa), scaleA(0x36ffffff, pa))
		g.text(g.installDir, 50, 212+dy, panelW-200, 22, 11, false, scaleA(0xffffffff, pa), false)
		g.drawButton(ctrlBrowse, panelW-130, 204+dy, 92, 36, "Browse...", false, true, pa)

		g.drawCard(24, 260+dy, panelW-48, 114, 12, scaleA(0xeb1b1c22, pa), scaleA(0x2cffffff, pa))
		g.drawCheck(ctrlDesktop, 38, 270+dy, 440, g.desktop, "Create Desktop shortcut", pa)
		g.drawCheck(ctrlStartup, 38, 302+dy, 440, g.startup, "Launch Senja Bar when Windows starts", pa)
		vbLabel := "Install VB-CABLE virtual mic driver (Discord/FiveM)"
		if g.vbCableFound {
			vbLabel = "VB-CABLE virtual mic driver (already installed)"
		}
		g.drawCheck(ctrlVBCable, 38, 334+dy, 460, g.vbCable, vbLabel, pa)

		g.drawButton(ctrlBack, panelW-226, 386, 94, 36, "Back", false, true, 1)
		g.drawButton(ctrlPrimary, panelW-122, 386, 98, 36, "Install", true, true, 1)

	case stepInstall:
		g.text("Installing Senja Bar...", 24, 124+dy, 320, 24, 14, true, scaleA(0xffffffff, pa), false)
		g.text("Copying application, AI Voice modules, & taskbar components.", 24, 152+dy, 480, 20, 11, false, scaleA(0xc8ffffff, pa), false)

		g.drawCard(24, 194+dy, panelW-48, 116, 14, scaleA(0xeb1b1c22, pa), scaleA(0x2cffffff, pa))
		pct := int(math.Round(g.progM.val))
		g.text(fmt.Sprintf("%d%%", pct), 42, 212+dy, 120, 32, 22, true, scaleA(0xffffffff, pa), false)
		g.text(g.status, 42, 248+dy, panelW-84, 20, 11, false, scaleA(0xe0ffffff, pa), false)

		g.drawCard(42, 278+dy, panelW-84, 10, 5, scaleA(0x20ffffff, pa), scaleA(0x2cffffff, pa))
		if g.progM.val > 0.5 {
			pw := max(10, int(math.Round(float64(panelW-84)*g.progM.val/100)))
			g.round(42, 278+dy, pw, 10, 5, scaleA(0xf0ffffff, pa), false)
		}
		g.drawButton(ctrlPrimary, panelW-122, 386, 98, 36, fmt.Sprintf("%d%%", pct), true, false, 1)

	case stepDone:
		g.drawCard(24, 118+dy, panelW-48, 190, 14, scaleA(0xeb1b1c22, pa), scaleA(0x2cffffff, pa))
		g.drawCard(44, 140+dy, 44, 44, 22, scaleA(0x384ade80, pa), scaleA(0x784ade80, pa))
		g.line(float32(57), float32(162+dy), float32(63), float32(169+dy), scaleA(0xffffffff, pa), 2.3)
		g.line(float32(63), float32(169+dy), float32(75), float32(155+dy), scaleA(0xffffffff, pa), 2.3)

		title := "Senja Bar is Ready!"
		sub := "Installed to " + g.installDir
		if g.failed {
			title = "Installation Failed"
			sub = "Please check folder permissions and try again."
		}
		g.text(title, 102, 140+dy, 400, 24, 15, true, scaleA(0xffffffff, pa), false)
		g.text(sub, 102, 168+dy, 410, 36, 11, false, scaleA(0xd8ffffff, pa), false)

		if !g.failed {
			g.drawCheck(ctrlLaunch, 44, 248+dy, 360, g.launch, "Launch Senja Bar now", pa)
		}
		g.drawButton(ctrlPrimary, panelW-122, 386, 98, 36, "Finish", true, true, 1)
	}

	var ps [64]byte
	beginPaint.Call(g.hwnd, uintptr(unsafe.Pointer(&ps[0])))
	endPaint.Call(g.hwnd, uintptr(unsafe.Pointer(&ps[0])))
	gp("GdipFlush", g.graphics, 0)

	dst := point{g.bounds.left, g.bounds.top + g.px(int32(math.Round(g.slideM.val)))}
	sz := point{g.w, g.h}
	org := point{}
	blend := struct{ Operation, Flags, Alpha, Format byte }{Alpha: byte(g.alphaM.val + 0.5), Format: 1}
	updateLayeredWindow.Call(g.hwnd, 0, uintptr(unsafe.Pointer(&dst)), uintptr(unsafe.Pointer(&sz)), g.dc, uintptr(unsafe.Pointer(&org)), 0, uintptr(unsafe.Pointer(&blend)), 2)
}

func (g *glassInstaller) hitTest(x, y int) int {
	for i, b := range g.boxes {
		if b[2] > 0 && x >= b[0] && x < b[0]+b[2] && y >= b[1] && y < b[1]+b[3] {
			return i
		}
	}
	return -1
}

func (g *glassInstaller) startClose() {
	if g.installing || g.closing {
		return
	}
	g.closing = true
	g.alphaM.set(0, false)
	g.slideM.set(14, false)
	g.ensureTimer()
}

func (g *glassInstaller) startInstall() {
	g.installing = true
	g.failed = false
	g.progress = 4
	g.progM.set(4, true)
	g.status = "Preparing installation folder..."
	g.setStep(stepInstall)

	dir := g.installDir
	makeDesktop := g.desktop
	makeStartup := g.startup
	installVBCable := g.vbCable && !g.vbCableFound
	go func() {
		_ = hiddenCmd("taskkill", "/F", "/IM", "Senja-Fluent.exe").Run()
		_ = hiddenCmd("taskkill", "/F", "/IM", "Senja.exe").Run()
		err := unpackPayload(payloadZip, dir, func(done, total int) {
			pct := 100
			if total > 0 {
				pct = done * 100 / total
			}
			postMessageW.Call(g.hwnd, wmApp+1, uintptr(pct), 0)
		})
		if err == nil {
			exePath := filepath.Join(dir, "Senja-Fluent.exe")
			icoPath := filepath.Join(dir, "senja.ico")
			if makeDesktop {
				if home, e := os.UserHomeDir(); e == nil {
					createShortcut(filepath.Join(home, "Desktop", "Senja Bar.lnk"), exePath, dir, icoPath)
				}
			}
			if appData := os.Getenv("APPDATA"); appData != "" {
				createShortcut(filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Senja Bar.lnk"), exePath, dir, icoPath)
			}
			selfExe, _ := os.Executable()
			registerUninstallAndStartup(dir, selfExe, makeStartup)
			if installVBCable {
				postMessageW.Call(g.hwnd, wmApp+3, 0, 0)
				_ = mic.InstallVBCable()
			}
		}
		var errFlag uintptr
		if err != nil {
			errFlag = 1
		}
		postMessageW.Call(g.hwnd, wmApp+2, errFlag, 0)
	}()
}

func wndProc(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	g := gi
	if g == nil {
		r, _, _ := defWindowProcW.Call(hwnd, uintptr(msg), w, l)
		return r
	}
	switch msg {
	case 0x0014: // WM_ERASEBKGND
		return 1
	case 0x000F: // WM_PAINT
		if g.graphics != 0 {
			g.paint()
		}
		return 0
	case 0x0113: // WM_TIMER
		if w == animTimerID {
			now := time.Now()
			active := g.alphaM.step(now, 16)
			active = g.slideM.step(now, 16) || active
			active = g.pageM.step(now, 15) || active
			active = g.progM.step(now, 14) || active
			active = g.scrollM.step(now, 14) || active
			for i := range g.hoverMs {
				active = g.hoverMs[i].step(now, 22) || active
			}
			invalidateRect.Call(hwnd, 0, 0)
			if !active {
				killTimer.Call(hwnd, animTimerID)
				g.timerOn = false
				if g.closing {
					destroyWindow.Call(hwnd)
				}
			}
			return 0
		}
	case 0x020A: // WM_MOUSEWHEEL
		if g.step == stepTerms {
			delta := int(int16(uint16(w >> 16)))
			maxScroll := max(0, len(termsLines)*20-176)
			step := 56
			if delta > 0 {
				step = -56
			}
			g.termsScroll = max(0, min(maxScroll, g.termsScroll+step))
			g.scrollM.set(float64(g.termsScroll), false)
			g.ensureTimer()
		}
		return 0
	case 0x0200: // WM_MOUSEMOVE
		x := int(int16(l&0xffff)) * 96 / int(g.dpi)
		y := int(int16(l>>16)) * 96 / int(g.dpi)
		hit := g.hitTest(x, y)
		if hit != g.hoverCtrl {
			if g.hoverCtrl >= 0 && g.hoverCtrl < len(g.hoverMs) {
				g.hoverMs[g.hoverCtrl].set(0, false)
			}
			g.hoverCtrl = hit
			if hit >= 0 && hit < len(g.hoverMs) {
				g.hoverMs[hit].set(1, false)
			}
			g.ensureTimer()
		}
		return 0
	case 0x0201: // WM_LBUTTONDOWN
		x := int(int16(l&0xffff)) * 96 / int(g.dpi)
		y := int(int16(l>>16)) * 96 / int(g.dpi)
		hit := g.hitTest(x, y)
		if hit < 0 {
			if !(g.step == stepTerms && y >= 134 && y <= 330) {
				releaseCapture.Call()
				sendMessageW.Call(hwnd, 0x00A1, 2, 0)
			}
			return 0
		}
		g.pressCtrl = hit
		setCapture.Call(hwnd)
		return 0
	case 0x0202: // WM_LBUTTONUP
		if g.pressCtrl < 0 {
			return 0
		}
		releaseCapture.Call()
		x := int(int16(l&0xffff)) * 96 / int(g.dpi)
		y := int(int16(l>>16)) * 96 / int(g.dpi)
		hit := g.hitTest(x, y)
		pressed := g.pressCtrl
		g.pressCtrl = -1
		if hit != pressed {
			return 0
		}
		switch hit {
		case ctrlMin:
			showWindow.Call(hwnd, 6)
		case ctrlClose:
			g.startClose()
		case ctrlBack:
			switch g.step {
			case stepTerms:
				g.startClose()
			case stepLocation:
				g.setStep(stepTerms)
			}
		case ctrlAgree:
			if g.step == stepTerms {
				g.agree = !g.agree
			}
		case ctrlDesktop:
			if g.step == stepLocation {
				g.desktop = !g.desktop
			}
		case ctrlStartup:
			if g.step == stepLocation {
				g.startup = !g.startup
			}
		case ctrlVBCable:
			if g.step == stepLocation && !g.vbCableFound {
				g.vbCable = !g.vbCable
			}
		case ctrlLaunch:
			if g.step == stepDone {
				g.launch = !g.launch
			}
		case ctrlBrowse:
			if g.step == stepLocation {
				if chosen := browseFolder(hwnd, "Choose Senja Bar install folder"); chosen != "" {
					g.installDir = filepath.Join(chosen, "Senja Bar")
				}
			}
		case ctrlPrimary:
			switch g.step {
			case stepTerms:
				if g.agree {
					g.setStep(stepLocation)
				}
			case stepLocation:
				g.startInstall()
			case stepDone:
				if g.launch && !g.failed {
					_ = exec.Command(filepath.Join(g.installDir, "Senja-Fluent.exe")).Start()
				}
				g.startClose()
			}
		}
		invalidateRect.Call(hwnd, 0, 0)
		return 0
	case 0x0003: // WM_MOVE
		var r rect
		getWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
		g.bounds = r
		return 0
	case wmApp + 1:
		g.progress = int(w)
		g.progM.set(float64(g.progress), false)
		g.status = fmt.Sprintf("Copying files & AI modules... %d%%", g.progress)
		g.ensureTimer()
		return 0
	case wmApp + 3:
		g.status = "Downloading & installing VB-CABLE virtual mic driver..."
		invalidateRect.Call(hwnd, 0, 0)
		return 0
	case wmApp + 2:
		g.installing = false
		if w != 0 {
			g.failed = true
			g.setStep(stepDone)
			return 0
		}
		g.progress = 100
		g.progM.set(100, true)
		g.setStep(stepDone)
		return 0
	case 0x0002: // WM_DESTROY
		if g.timerOn {
			killTimer.Call(hwnd, animTimerID)
			g.timerOn = false
		}
		postQuitMessage.Call(0)
		return 0
	}
	r, _, _ := defWindowProcW.Call(hwnd, uintptr(msg), w, l)
	return r
}

func main() {
	runtime.LockOSThread()
	if len(os.Args) >= 2 && os.Args[1] == "--uninstall" {
		dir := ""
		if len(os.Args) >= 3 {
			dir = os.Args[2]
		}
		runUninstall(dir)
		return
	}
	setProcessDpiAwarenessCtx.Call(^uintptr(3))

	var gpToken uintptr
	gpInput := struct {
		ver  uint32
		cb   uintptr
		bg   uint32
		ext  uint32
	}{ver: 1}
	gp("GdiplusStartup", uintptr(unsafe.Pointer(&gpToken)), uintptr(unsafe.Pointer(&gpInput)), 0)
	defer gp("GdiplusShutdown", gpToken)

	vbFound := mic.AutoRouteAvailable()
	gi = &glassInstaller{
		dpi:          96,
		step:         stepTerms,
		desktop:      true,
		startup:      true,
		vbCable:      true,
		vbCableFound: vbFound,
		launch:       true,
		status:       "Preparing installation...",
		installDir: defaultInstallDir(),
		hoverCtrl:  -1,
		pressCtrl:  -1,
	}
	gi.alphaM.set(0, true)
	gi.slideM.set(14, true)
	gi.pageM.set(0, true)
	gi.loadLogo()
	defer func() {
		if gi.logoBmp != 0 {
			gp("GdipDisposeImage", gi.logoBmp)
		}
	}()

	mod, _, _ := getModuleHandleW.Call(0)
	cls := u16("SenjaBarLiquidInstaller")
	ico, _, _ := loadIconW.Call(mod, 1)
	cur, _, _ := loadCursorW.Call(0, 32512)
	type wndClassEx struct {
		cbSize        uint32
		style         uint32
		lpfnWndProc   uintptr
		cbClsExtra    int32
		cbWndExtra    int32
		hInstance     uintptr
		hIcon         uintptr
		hCursor       uintptr
		hbrBackground uintptr
		lpszMenuName  *uint16
		lpszClassName *uint16
		hIconSm       uintptr
	}
	wc := wndClassEx{
		cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     mod,
		hIcon:         ico,
		hIconSm:       ico,
		hCursor:       cur,
		lpszClassName: cls,
	}
	registerClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	sw, _, _ := getSystemMetrics.Call(0)
	sh, _, _ := getSystemMetrics.Call(1)
	gi.hwnd, _, _ = createWindowExW.Call(0x00080000, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16("Senja Bar Setup"))), 0x80000000, 0, 0, 10, 10, 0, 0, mod, 0)
	if d, _, _ := getDpiForWindow.Call(gi.hwnd); d != 0 {
		gi.dpi = uint32(d)
	}
	gi.w, gi.h = gi.px(panelW), gi.px(panelH)
	x := (int32(sw) - gi.w) / 2
	y := (int32(sh) - gi.h) / 2
	gi.bounds = rect{x, y, x + gi.w, y + gi.h}
	user32.NewProc("MoveWindow").Call(gi.hwnd, uintptr(x), uintptr(y), uintptr(gi.w), uintptr(gi.h), 0)

	gi.dc, _, _ = createCompatibleDC.Call(0)
	header := struct {
		Size, W, H             int32
		Planes, Bits           uint16
		Compression, ImageSize uint32
		X, Y                   int32
		Used, Important        uint32
	}{Size: 40, W: gi.w, H: -gi.h, Planes: 1, Bits: 32}
	gi.bitmap, _, _ = createDIBSection.Call(gi.dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&gi.pixels)), 0, 0)
	gi.oldBmp, _, _ = selectObject.Call(gi.dc, gi.bitmap)
	gp("GdipCreateBitmapFromScan0", uintptr(gi.w), uintptr(gi.h), uintptr(gi.w*4), 0x000e200b, gi.pixels, uintptr(unsafe.Pointer(&gi.image)))
	gp("GdipGetImageGraphicsContext", gi.image, uintptr(unsafe.Pointer(&gi.graphics)))
	gp("GdipSetSmoothingMode", gi.graphics, 4)
	gp("GdipSetTextRenderingHint", gi.graphics, 3) // AntiAliasGridFit: crisp & sharp UI text
	gp("GdipSetInterpolationMode", gi.graphics, 3)
	scale := float32(gi.dpi) / 96
	gdiPlus.NewProc("GdipScaleWorldTransform").Call(gi.graphics, f32(scale), f32(scale), 0)
	gp("GdipCreateFontFamilyFromName", uintptr(unsafe.Pointer(u16("Segoe UI Variable Text"))), 0, uintptr(unsafe.Pointer(&gi.family)))
	if gi.family == 0 {
		gp("GdipCreateFontFamilyFromName", uintptr(unsafe.Pointer(u16("Segoe UI"))), 0, uintptr(unsafe.Pointer(&gi.family)))
	}

	gi.paint()
	showWindow.Call(gi.hwnd, 5)
	gi.alphaM.set(255, false)
	gi.slideM.set(0, false)
	gi.pageM.set(1, false)
	gi.ensureTimer()

	var msg struct {
		hwnd    uintptr
		message uint32
		wParam  uintptr
		lParam  uintptr
		time    uint32
		pt      struct{ x, y int32 }
	}
	for {
		r, _, _ := getMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		dispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}

	gp("GdipDeleteFontFamily", gi.family)
	gp("GdipDeleteGraphics", gi.graphics)
	gp("GdipDisposeImage", gi.image)
	selectObject.Call(gi.dc, gi.oldBmp)
	deleteObject.Call(gi.bitmap)
	deleteDC.Call(gi.dc)
}
