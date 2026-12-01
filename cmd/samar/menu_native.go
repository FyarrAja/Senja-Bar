//go:build windows

package main

// The native panel presents premultiplied per-pixel alpha without a WebView
// canvas or a backdrop surface that can become opaque. Preview is isolated.
import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"runtime"
	"samar/internal/mic"
	"samar/internal/resources"
	"samar/internal/updatestate"
	"strconv"
	"syscall"
	"time"
	"unsafe"
)

var nativeGP = syscall.NewLazyDLL("gdiplus.dll")
var nativeGPProcs = func() map[string]*syscall.LazyProc {
	names := []string{
		"GdiplusStartup", "GdiplusShutdown",
		"GdipCreateBitmapFromScan0", "GdipGetImageGraphicsContext", "GdipDeleteGraphics", "GdipDisposeImage",
		"GdipSetSmoothingMode", "GdipSetTextRenderingHint", "GdipSetInterpolationMode", "GdipScaleWorldTransform", "GdipTranslateWorldTransform",
		"GdipRotateWorldTransform", "GdipSaveGraphics", "GdipRestoreGraphics", "GdipSetClipRect", "GdipSetClipPath",
		"GdipResetClip", "GdipGraphicsClear", "GdipFlush",
		"GdipCreatePath", "GdipDeletePath", "GdipAddPathArc", "GdipAddPathArcI", "GdipAddPathLine", "GdipClosePathFigure", "GdipDrawPath", "GdipFillPath",
		"GdipCreatePen1", "GdipDeletePen", "GdipSetPenStartCap", "GdipSetPenEndCap", "GdipDrawLineI", "GdipDrawEllipse", "GdipDrawArc",
		"GdipCreateSolidFill", "GdipSetSolidFillColor", "GdipDeleteBrush", "GdipFillRectangle", "GdipFillEllipse",
		"GdipCreateFontFamilyFromName", "GdipDeleteFontFamily", "GdipCreateFont", "GdipDeleteFont",
		"GdipCreateStringFormat", "GdipDeleteStringFormat", "GdipSetStringFormatFlags", "GdipSetStringFormatTrimming",
		"GdipSetStringFormatAlign", "GdipSetStringFormatLineAlign", "GdipDrawString", "GdipMeasureString", "GdipDrawImageRectI", "GdipDrawImageRectRectI",
	}
	procs := make(map[string]*syscall.LazyProc, len(names))
	for _, name := range names {
		procs[name] = nativeGP.NewProc(name)
	}
	return procs
}()
var nativePanel *nativeGlassPanel

type nativeFloatRect struct{ x, y, w, h float32 }
type nativeGlassPanel struct {
	backdrop                                                   nativeLiveBackdrop
	activePage                                                 int
	bgImagePath                                                string
	bgImageLoaded                                              bool
	bgGalleryOpen                                              bool
	bgGalleryFavTab                                            bool
	bgGalleryOffset                                            int
	bgGallerySelected                                          int
	bgGalleryTarget                                            float64
	bgGalleryScroll                                            nativeMotion
	bgGallerySlots                                             [4]int
	resourceTarget                                             float64
	resourceScroll                                             nativeMotion
	aboutTarget                                                float64
	aboutScroll                                                nativeMotion
	langCode                                                   string
	langDropdownOpen                                           bool
	langOffset                                                 int
	simUpdateActive                                            bool
	closePromptOpen                                            bool
	closePromptMotion                                          nativeMotion
	resourcePage                                               bool
	micPage                                                    bool
	mic                                                        nativeMic
	system                                                     nativeSystem
	resources                                                  nativeResources
	localResources                                             *resources.Manager
	preview                                                    bool
	keyboardFocus                                              bool
	projected                                                  bool
	parent                                                     uintptr
	actual, desired                                            cssState
	busy                                                       uint32
	actions                                                    []uint32
	focus                                                      int
	light                                                      bool
	darkMode, themeChecked                                     bool
	pixels                                                     uintptr
	checked                                                    bool
	updatePhase                                                uint32
	updateAvailable                                            bool
	readyDismissed                                             bool
	commandError                                               bool
	noticeStarted                                              time.Time
	updateProgress                                             uint64
	downloadStarted                                            time.Time
	downloadMotion                                             nativeDownloadMotion
	arrowCursor, handCursor                                    uintptr
	hwnd, dc, bitmap, oldBitmap, graphics, image, family       uintptr
	fonts                                                      map[int]uintptr
	strFormats                                                 [3]uintptr
	bounds                                                     rect
	w, h                                                       int32
	state                                                      cssState
	plateX, plateY, plateFromX, plateFromY, plateToX, plateToY float64
	switches, switchFrom, switchTo                             [5]float64
	alpha, alphaFrom, alphaTo                                  float64
	slide, slideFrom, slideTo                                  float64
	started                                                    time.Time
	stop                                                       chan struct{}
	queued                                                     chan struct{}
	closing                                                    bool
	presses                                                    [nativeControlCount]nativePress
	navMotion, tabMotion, pageReveal                           nativeMotion
	motionChecked, motionReduced                               bool
	hovers                                                     [nativeControlCount]nativeMotion
	hoverTracking                                              bool
	pressed, keyPressed                                        int
}

func nativeStateCommand(actual, desired cssState) uint32 {
	if actual.Style != desired.Style {
		return uint32(desired.Style + 99)
	}
	if actual.Rounded != desired.Rounded {
		return cmdRounded
	}
	if actual.Startup != desired.Startup {
		return cmdStartup
	}
	if actual.AutoInstall != desired.AutoInstall {
		return cmdAutoInstall
	}
	return 0
}
func (n *nativeGlassPanel) pump() {
	if n.preview || n.busy != 0 || n.closing {
		return
	}
	command := nativeStateCommand(n.actual, n.desired)
	if command == 0 && len(n.actions) > 0 {
		command = n.actions[0]
		n.actions = n.actions[1:]
	}
	if command == 0 {
		return
	}
	n.busy = command
	cssCommandGrace = time.Now().Add(750 * time.Millisecond)
	if ok, _, _ := postMessageW.Call(n.parent, wmCSSCommand, uintptr(command), n.hwnd); ok == 0 {
		n.busy = 0
		n.desired = n.actual
		n.state = n.actual
		n.animate(false)
	}
}
func (n *nativeGlassPanel) choose(command uint32) {
	if n.closing {
		return
	}
	n.updateHover(-1)
	if n.micAction(command) {
		return
	}
	if n.resourceAction(command) {
		return
	}
	if command == cmdRefresh && n.showReadyPrompt() {
		n.readyDismissed = true
		user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
		return
	}
	if command == cmdCheckUpdates && !n.controlEnabled(7) {
		return
	}
	if command == cmdMinimizeWin {
		if n.hwnd != 0 {
			user32.NewProc("ShowWindow").Call(n.hwnd, 6)
		}
		return
	}
	if command == cmdPickBg {
		n.openBackgroundPicker()
		return
	}
	if command == cmdClearBg {
		n.clearBackgroundImage()
		return
	}
	if command == cmdOnlineBg {
		n.bgGalleryOpen = true
		n.bgGalleryFavTab = false
		n.bgGalleryOffset = 0
		n.bgGallerySelected = -1
		n.bgGalleryTarget = 0
		n.bgGalleryScroll.set(0, time.Now(), true)
		n.ensureGalleryLoaded(false)
		n.triggerPageReveal()
		if n.hwnd != 0 {
			user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
		}
		return
	}
	if command == cmdGalleryBack {
		n.bgGalleryOpen = false
		n.bgGallerySelected = -1
		n.triggerPageReveal()
		if n.hwnd != 0 {
			user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
		}
		return
	}
	if command == cmdGalleryRefresh {
		n.bgGalleryOffset = 0
		n.bgGallerySelected = -1
		n.bgGalleryTarget = 0
		n.bgGalleryScroll.set(0, time.Now(), true)
		n.ensureGalleryLoaded(true)
		return
	}
	if command == cmdGalleryTabAll {
		n.bgGalleryFavTab = false
		n.bgGalleryOffset = 0
		n.bgGallerySelected = -1
		n.bgGalleryTarget = 0
		n.bgGalleryScroll.set(0, time.Now(), true)
		n.triggerPageReveal()
		if n.hwnd != 0 {
			user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
		}
		return
	}
	if command == cmdGalleryTabFav {
		n.bgGalleryFavTab = true
		n.bgGalleryOffset = 0
		n.bgGallerySelected = -1
		n.bgGalleryTarget = 0
		n.bgGalleryScroll.set(0, time.Now(), true)
		n.triggerPageReveal()
		if n.hwnd != 0 {
			user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
		}
		return
	}
	if command >= cmdGalleryCard0 && command < cmdGalleryCard0+4 {
		idx := n.bgGallerySlots[command-cmdGalleryCard0]
		if n.bgGallerySelected == idx {
			n.bgGallerySelected = -1
		} else {
			n.bgGallerySelected = idx
		}
		if n.hwnd != 0 {
			user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
		}
		return
	}
	if command == cmdGalleryApply {
		n.applyGalleryItem(n.bgGallerySelected)
		return
	}
	if command == cmdGallerySave {
		n.saveGalleryItem(n.bgGallerySelected)
		return
	}
	if command == cmdGalleryFav {
		n.toggleGalleryFavorite(n.bgGallerySelected)
		return
	}
	if command == cmdHeadsetPage {
		n.activePage = pageHeadset
		n.micPage = true
		n.resourcePage = false
		n.mic.headsetTab = true
		n.mic.dropdown = 0
		n.resources.optionOpen = 0
		n.focus = -1
		n.triggerPageReveal()
		if !n.mic.loaded {
			n.loadMic()
		}
		user32.NewProc("SetTimer").Call(n.hwnd, 0x534d, micPollIntervalMS, 0)
		user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
		n.animate(false)
		return
	}
	if command == cmdSettingsPage || command == cmdAboutPage || command == cmdUpdatePage {
		switch command {
		case cmdSettingsPage:
			n.activePage = pageSettings
		case cmdAboutPage:
			n.activePage = pageAbout
		case cmdUpdatePage:
			n.activePage = pageUpdate
		}
		n.micPage = false
		n.resourcePage = false
		n.mic.headsetTab = false
		n.mic.dropdown = 0
		n.resources.optionOpen = 0
		n.focus = -1
		n.triggerPageReveal()
		user32.NewProc("KillTimer").Call(n.hwnd, 0x5253)
		n.syncResourceLoader()
		user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
		n.animate(false)
		return
	}
	if command == cmdExit {
		n.closePromptOpen = true
		n.closePromptMotion.set(0, time.Now(), true)
		n.move(&n.closePromptMotion, 1)
		n.pressed = -1
		n.updateHover(-1)
		if n.hwnd != 0 {
			user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
		}
		return
	}
	if command == cmdCloseBg {
		n.closePromptOpen = false
		n.closePromptMotion.set(0, time.Now(), true)
		n.animate(true)
		return
	}
	if command == cmdCloseAll {
		n.closePromptOpen = false
		n.closePromptMotion.set(0, time.Now(), true)
		if !n.preview {
			_ = mic.Disable()
			_ = mic.DisableHeadset()
			postMessageW.Call(n.parent, wmCSSCommand, uintptr(cmdExit), n.hwnd)
		}
		n.animate(true)
		return
	}
	if command == cmdCloseCancel {
		n.closePromptOpen = false
		n.move(&n.closePromptMotion, 0)
		if n.hwnd != 0 {
			user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
		}
		return
	}
	if command == cmdOpenGithub {
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", "https://github.com/"+githubRepository).Start()
		return
	}
	if command == cmdOpenProfile {
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", "https://github.com/FyarrAja").Start()
		return
	}
	if command == cmdSimUpdate {
		n.startUpdateSimulation()
		return
	}
	if n.simUpdateActive && (command == cmdRefresh || command == cmdCheckUpdates) {
		n.simUpdateActive = false
		n.updatePhase = 0
		n.updateAvailable = false
		if n.hwnd != 0 {
			user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
		}
		return
	}
	if command == cmdLangDropdown {
		n.langDropdownOpen = !n.langDropdownOpen
		if n.hwnd != 0 {
			user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
		}
		return
	}
	if command >= cmdLangPick0 && command < cmdLangPick0+8 {
		idx := int(command - cmdLangPick0)
		if idx >= 0 && idx < len(supportedLanguages) {
			n.langCode = supportedLanguages[idx].Code
			cfg := loadConfig()
			cfg.language = n.langCode
			_ = saveConfig(cfg)
		}
		n.langDropdownOpen = false
		if n.hwnd != 0 {
			user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
		}
		return
	}
	switch command {
	case cmdStyleGlass, cmdStyleAcrylic, cmdStyleClear, cmdStyleSolid:
		n.desired.Style = int(command) - 99
	case cmdRounded:
		n.desired.Rounded = !n.desired.Rounded
	case cmdStartup:
		n.desired.Startup = !n.desired.Startup
	case cmdAutoInstall:
		n.desired.AutoInstall = !n.desired.AutoInstall
	case cmdRefresh, cmdCheckUpdates:
		found := false
		for _, c := range n.actions {
			if c == command {
				found = true
			}
		}
		if !found {
			n.actions = append(n.actions, command)
		}
	}
	n.state = n.desired
	n.animate(false)
	if n.preview {
		n.actual = n.desired
		return
	}
	n.pump()
}
func nativeCommandAt(x, y int) uint32 {
	if i := nativeControlAt(x, y); i >= 0 {
		return nativeControlCommands[i]
	}
	return 0
}

func (n *nativeGlassPanel) updateContrast() bool {
	dc, _, _ := user32.NewProc("GetDC").Call(0)
	if dc == 0 {
		return false
	}
	defer user32.NewProc("ReleaseDC").Call(0, dc)
	var sum, count uint32
	for _, p := range []point{{n.bounds.left + 1, n.bounds.top + 1}, {n.bounds.right - 2, n.bounds.top + 1}, {n.bounds.left + 1, n.bounds.bottom - 2}, {n.bounds.right - 2, n.bounds.bottom - 2}} {
		value, _, _ := gdi32.NewProc("GetPixel").Call(dc, uintptr(p.x), uintptr(p.y))
		if uint32(value) == 0xffffffff {
			continue
		}
		c := uint32(value)
		sum += (2126*(c&255) + 7152*((c>>8)&255) + 722*((c>>16)&255)) / 10000
		count++
	}
	if count == 0 {
		return false
	}
	light := n.light
	if !light && sum/count > 165 {
		light = true
	}
	if light && sum/count < 125 {
		light = false
	}
	changed := light != n.light
	n.light = light
	return changed
}

func nativeF(v float32) uintptr { return uintptr(math.Float32bits(v)) }

// Pointer arguments must remain pinned across the wrapper, just as with Proc.Call.
//
//go:uintptrescapes
func nativeG(name string, args ...uintptr) uintptr {
	proc := nativeGPProcs[name]
	if proc == nil {
		proc = nativeGP.NewProc(name)
	}
	r, _, _ := proc.Call(args...)
	return r
}
func (n *nativeGlassPanel) round(x, y, w, h, r int, color uint32, stroke bool) {
	n.roundFloat(float32(x), float32(y), float32(w), float32(h), float32(r), color, stroke, 1)
}
func (n *nativeGlassPanel) roundFloat(x, y, w, h, r float32, color uint32, stroke bool, width float32) {
	w = n.projectX(x+w) - n.projectX(x)
	x = n.projectX(x)
	var path, brush uintptr
	nativeG("GdipCreatePath", 0, uintptr(unsafe.Pointer(&path)))
	defer nativeG("GdipDeletePath", path)
	d := 2 * r
	for _, a := range [][6]float32{{x, y, d, d, 180, 90}, {x + w - d, y, d, d, 270, 90}, {x + w - d, y + h - d, d, d, 0, 90}, {x, y + h - d, d, d, 90, 90}} {
		nativeG("GdipAddPathArc", path, nativeF(a[0]), nativeF(a[1]), nativeF(a[2]), nativeF(a[3]), nativeF(a[4]), nativeF(a[5]))
	}
	nativeG("GdipClosePathFigure", path)
	if stroke {
		nativeG("GdipCreatePen1", uintptr(color), nativeF(width), 2, uintptr(unsafe.Pointer(&brush)))
		nativeG("GdipDrawPath", n.graphics, brush, path)
		nativeG("GdipDeletePen", brush)
	} else {
		nativeG("GdipCreateSolidFill", uintptr(color), uintptr(unsafe.Pointer(&brush)))
		nativeG("GdipFillPath", n.graphics, brush, path)
		nativeG("GdipDeleteBrush", brush)
	}
}
func (n *nativeGlassPanel) line(x, y, x2, y2 int, color uint32, width float32) {
	x = int(n.projectX(float32(x)))
	x2 = int(n.projectX(float32(x2)))
	var pen uintptr
	nativeG("GdipCreatePen1", uintptr(color), nativeF(width), 2, uintptr(unsafe.Pointer(&pen)))
	nativeG("GdipSetPenStartCap", pen, 2)
	nativeG("GdipSetPenEndCap", pen, 2)
	nativeG("GdipDrawLineI", n.graphics, pen, uintptr(x), uintptr(y), uintptr(x2), uintptr(y2))
	nativeG("GdipDeletePen", pen)
}

// Draw action icons as vectors so they keep the same stroke at every DPI.
func (n *nativeGlassPanel) powerIcon(x, y int, color uint32) {
	x = int(n.projectX(float32(x)))
	projection := n.projected
	n.projected = false
	defer func() { n.projected = projection }()
	var path, pen uintptr
	nativeG("GdipCreatePath", 0, uintptr(unsafe.Pointer(&path)))
	defer nativeG("GdipDeletePath", path)
	nativeG("GdipAddPathArcI", path, uintptr(x), uintptr(y+2), 12, 12, nativeF(-50), nativeF(280))
	nativeG("GdipCreatePen1", uintptr(color), nativeF(1.5), 2, uintptr(unsafe.Pointer(&pen)))
	defer nativeG("GdipDeletePen", pen)
	nativeG("GdipSetPenStartCap", pen, 2)
	nativeG("GdipSetPenEndCap", pen, 2)
	nativeG("GdipDrawPath", n.graphics, pen, path)
	n.line(x+6, y, x+6, y+7, color, 1.5)
}
func (n *nativeGlassPanel) updateIcon(x, y int, color uint32) {
	x = int(n.projectX(float32(x)))
	projection := n.projected
	n.projected = false
	defer func() { n.projected = projection }()
	n.line(x+7, y, x+7, y+9, color, 1.5)
	n.line(x+3, y+5, x+7, y+9, color, 1.5)
	n.line(x+7, y+9, x+11, y+5, color, 1.5)
	n.line(x+1, y+10, x+1, y+13, color, 1.5)
	n.line(x+1, y+13, x+13, y+13, color, 1.5)
	n.line(x+13, y+13, x+13, y+10, color, 1.5)
}
func (n *nativeGlassPanel) text(s string, x, y, w, h, size int, bold bool, color uint32) {
	n.drawText(s, x, y, w, h, size, bold, color, false)
}
func (n *nativeGlassPanel) stringFormat(centered, single bool) uintptr {
	idx := -1
	if centered {
		idx = 0
	} else if single {
		idx = 1
	}
	if centered && single {
		idx = 2
	}
	if idx < 0 {
		return 0
	}
	if n.strFormats[idx] == 0 {
		var format uintptr
		nativeG("GdipCreateStringFormat", 0, 0, uintptr(unsafe.Pointer(&format)))
		if format != 0 {
			if single {
				nativeG("GdipSetStringFormatFlags", format, 0x1000)
				nativeG("GdipSetStringFormatTrimming", format, 3)
			}
			if centered {
				nativeG("GdipSetStringFormatAlign", format, 1)
				nativeG("GdipSetStringFormatLineAlign", format, 1)
			}
			n.strFormats[idx] = format
		}
	}
	return n.strFormats[idx]
}

func (n *nativeGlassPanel) drawText(s string, x, y, w, h, size int, bold bool, color uint32, centered bool, singleLine ...bool) {
	if n.fonts == nil {
		n.fonts = make(map[int]uintptr)
	}
	key := size * 2
	if bold {
		key++
	}
	font := n.fonts[key]
	if font == 0 {
		style := uintptr(0)
		if bold {
			style = 1
		}
		nativeG("GdipCreateFont", n.family, nativeF(float32(size)), style, 2, uintptr(unsafe.Pointer(&font)))
		n.fonts[key] = font
	}
	var brush uintptr
	nativeG("GdipCreateSolidFill", uintptr(color), uintptr(unsafe.Pointer(&brush)))
	bounds := nativeFloatRect{n.projectX(float32(x)), float32(y), n.projectX(float32(x+w)) - n.projectX(float32(x)), float32(h)}
	text := syscall.StringToUTF16(s)
	format := n.stringFormat(centered, len(singleLine) > 0 && singleLine[0])
	nativeG("GdipDrawString", n.graphics, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)-1), font, uintptr(unsafe.Pointer(&bounds)), format, brush)
	nativeG("GdipDeleteBrush", brush)
}
func (n *nativeGlassPanel) icon(index, x, y int, color uint32) {
	x = int(n.projectX(float32(x)))
	projection := n.projected
	n.projected = false
	defer func() { n.projected = projection }()
	if index == 3 {
		for _, p := range [][2]int{{0, 0}, {10, 0}, {0, 10}, {10, 10}} {
			n.round(x+p[0], y+p[1], 7, 7, 2, color, true)
		}
		return
	}
	n.round(x, y+2, 20, 15, 4, color, true)
	switch index {
	case 0:
		n.line(x+5, y+13, x+10, y+6, color, 1.7)
		n.line(x+11, y+13, x+16, y+6, color, 1.7)
	case 1:
		for k := 0; k < 3; k++ {
			n.line(x+5, y+6+k*3+k/2, x+15, y+6+k*3+k/2, color, 1.5)
		}
	case 2:
		n.line(x+5, y+7, x+9, y+7, color, 1.7)
		n.line(x+5, y+12, x+14, y+12, color, 1.7)
	}
}
func (n *nativeGlassPanel) drawTaskbarSelectionCheck(x, y int, t fluentTokens) {
	projectedX, _ := n.fixedHorizontalBounds(float32(x), 14)
	projection := n.projected
	n.projected = false
	defer func() { n.projected = projection }()
	x = int(projectedX + .5)
	n.round(x, y, 14, 14, 7, t.accent, false)
	n.line(x+3, y+7, x+6, y+10, t.accentInkOnFill, 1.5)
	n.line(x+6, y+10, x+11, y+4, t.accentInkOnFill, 1.5)
}

func (n *nativeGlassPanel) drawPanelContents() {
	nativeG("GdipGraphicsClear", n.graphics, 0)
	t := n.tokens()
	ink, muted, card, edge, exitInk := t.ink, t.muted, t.card, t.line, t.danger
	panelWidth := int(n.w) * 96 / int(menuDPI)
	n.clipPanelRounded(panelWidth, nativePanelRadius)
	if !n.bgImageLoaded && !n.preview {
		n.bgImagePath = n.currentBgImagePath()
		n.bgImageLoaded = true
	}
	if !n.drawCustomBackdrop(panelWidth) {
		n.round(0, 0, panelWidth-1, nativePanelHeight-1, nativePanelRadius, t.canvas, false)
	}
	n.drawTitleBar()
	var contentTransform uint32
	nativeG("GdipSaveGraphics", n.graphics, uintptr(unsafe.Pointer(&contentTransform)))
	nativeG(
		"GdipTranslateWorldTransform",
		n.graphics,
		nativeF(float32(n.sidebarWidth())),
		nativeF(float32(nativeTitleBarHeight)),
		0,
	)
	n.projected = true
	n.drawSidebar(ink, muted, card)
	if !n.pageReveal.ready {
		n.pageReveal.set(1, time.Now(), true)
	}
	var pageTransform uint32
	if n.pageReveal.value < 0.995 {
		dy := float32((1.0 - n.pageReveal.value) * 22.0)
		nativeG("GdipSaveGraphics", n.graphics, uintptr(unsafe.Pointer(&pageTransform)))
		nativeG("GdipTranslateWorldTransform", n.graphics, nativeF(0), nativeF(dy), 0)
	}
	switch n.currentPage() {
	case pageMic:
		n.mic.headsetTab = false
		n.drawMic(ink, muted, card, card)
	case pageHeadset:
		n.mic.headsetTab = true
		n.drawHeadsetTab(ink, muted, card)
	case pageResources:
		n.drawResources(ink, muted, card, card)
	case pageSettings:
		n.drawSettingsPage(ink, muted, card, edge)
	case pageAbout:
		n.drawAboutPage(ink, muted, card, edge)
	case pageUpdate:
		n.drawUpdatePage(ink, muted, card, edge)
	default:
		n.ensureTaskbarPlate()
		subtitle := ""
		subtitleInk := muted
		if n.commandError {
			subtitle = "Perubahan belum diterapkan"
			subtitleInk = exitInk
		}
		n.drawFluentHero(n.tr("Taskbar"), subtitle, ink, subtitleInk, false)
		labels := []string{n.tr("Kaca"), n.tr("Akrilik"), n.tr("Bening"), n.tr("Solid")}
		descriptions := []string{
			n.tr("desc_glass"),
			n.tr("desc_acrylic"),
			n.tr("desc_clear"),
			n.tr("desc_solid"),
		}
		for i := 0; i < 4; i++ {
			nativeControlBoxes[i] = [4]int{24 + (i%2)*354, 82 + (i/2)*168, 336, 152}
			b := nativeControlBoxes[i]
			x, y := b[0], b[1]
			saved := n.beginPress(i)
			n.drawFluentCard(x, y, b[2], b[3], 12, card, edge)
			n.endPress(saved)
		}
		// Sliding glass selection plate for Taskbar style cards.
		n.roundFloat(float32(n.plateX), float32(n.plateY), 336, 152, 12, t.accentSoft, false, 0)
		n.roundFloat(float32(n.plateX), float32(n.plateY), 336, 152, 12, 0x78ffffff, true, 1.2)
		for i := 0; i < 4; i++ {
			b := nativeControlBoxes[i]
			x, y := b[0], b[1]
			active := n.state.Style == i+1
			saved := n.beginPress(i)
			iconInk := muted
			border := edge
			if active {
				iconInk = t.accentText
				border = 0x78ffffff
			}
			n.round(x+20, y+20, 32, 32, 8, t.subtle, false)
			n.round(x+20, y+20, 32, 32, 8, border, true)
			ix, iy := x+26, y+27
			if i == 3 {
				ix, iy = x+27, y+27
			}
			n.icon(i, ix, iy, iconInk)
			n.text(labels[i], x+20, y+60, b[2]-40, 24, 15, true, ink)
			n.text(descriptions[i], x+20, y+90, b[2]-40, 44, 11, false, t.ink2)
			if active {
				n.drawTaskbarSelectionCheck(x+b[2]-28, y+28, t)
			}
			n.endPress(saved)
		}
	}
	if pageTransform != 0 {
		nativeG("GdipRestoreGraphics", n.graphics, uintptr(pageTransform))
	}
	if n.keyboardFocus && n.focus >= 0 && n.focus != 25 && (n.focus < 30 || n.focus > 34) {
		b := nativeControlBoxes[n.focus]
		saved := n.beginPress(n.focus)
		n.roundFloat(float32(b[0]+1), float32(b[1]+1), float32(b[2]-2), float32(b[3]-2), 8, t.accent, true, 1.5)
		n.endPress(saved)
	}
	n.drawHover()
	if n.closePromptOpen || n.closePromptMotion.value > 0.02 {
		n.drawClosePromptModal(ink, muted, card, edge)
	}
	nativeG("GdipRestoreGraphics", n.graphics, uintptr(contentTransform))
	n.projected = false
	n.resetPanelClip()
	// Outer window border.
	n.roundFloat(1, 1, float32(panelWidth-3), nativePanelHeight-3, nativePanelRadius-1, t.lineStrong, true, 1.1)
}

func (n *nativeGlassPanel) drawFrostedModalBlur(x, y, w, h int, radius float32) {
	if n.graphics == 0 || n.image == 0 || w <= 0 || h <= 0 {
		return
	}
	nativeG("GdipFlush", n.graphics, 1)
	sx := menuPx(int32(x + n.sidebarWidth()))
	sy := menuPx(int32(y + nativeTitleBarHeight))
	sw := menuPx(int32(w))
	sh := menuPx(int32(h))
	if sx < 0 {
		sx = 0
	}
	if sy < 0 {
		sy = 0
	}
	bw, bh := max(18, w/14), max(10, h/14)
	pix := make([]byte, bw*bh*4)
	var smallBmp uintptr
	if st := nativeG("GdipCreateBitmapFromScan0", uintptr(bw), uintptr(bh), uintptr(bw*4), 0x26200A, uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&smallBmp))); st != 0 || smallBmp == 0 {
		return
	}
	defer nativeG("GdipDisposeImage", smallBmp)
	var sg uintptr
	if st := nativeG("GdipGetImageGraphicsContext", smallBmp, uintptr(unsafe.Pointer(&sg))); st != 0 || sg == 0 {
		return
	}
	nativeG("GdipSetInterpolationMode", sg, 7)
	nativeG("GdipDrawImageRectRectI", sg, n.image, 0, 0, uintptr(bw), uintptr(bh), uintptr(sx), uintptr(sy), uintptr(sw), uintptr(sh), 2, 0, 0, 0)
	nativeG("GdipDeleteGraphics", sg)

	var saved uint32
	nativeG("GdipSaveGraphics", n.graphics, uintptr(unsafe.Pointer(&saved)))
	var path uintptr
	nativeG("GdipCreatePath", 0, uintptr(unsafe.Pointer(&path)))
	fx, fy, fw, fh, d := float32(x), float32(y), float32(w), float32(h), 2*radius
	for _, a := range [][6]float32{
		{fx, fy, d, d, 180, 90},
		{fx + fw - d, fy, d, d, 270, 90},
		{fx + fw - d, fy + fh - d, d, d, 0, 90},
		{fx, fy + fh - d, d, d, 90, 90},
	} {
		nativeG("GdipAddPathArc", path, nativeF(a[0]), nativeF(a[1]), nativeF(a[2]), nativeF(a[3]), nativeF(a[4]), nativeF(a[5]))
	}
	nativeG("GdipClosePathFigure", path)
	nativeG("GdipSetClipPath", n.graphics, path, 1)
	nativeG("GdipDeletePath", path)
	nativeG("GdipSetInterpolationMode", n.graphics, 7)
	nativeG("GdipDrawImageRectI", n.graphics, smallBmp, uintptr(x), uintptr(y), uintptr(w), uintptr(h))
	nativeG("GdipRestoreGraphics", n.graphics, uintptr(saved))
}

func (n *nativeGlassPanel) drawClosePromptModal(ink, muted, card, edge uint32) {
	t := n.tokens()
	v := max(0., min(1., n.closePromptMotion.value))
	dimAlpha := uint32(72 * v)
	n.round(-n.sidebarWidth(), -nativeTitleBarHeight, nativeContentWidth+n.sidebarWidth(), nativePanelHeight, nativePanelRadius, dimAlpha<<24|0x08080c, false)

	mw, mh := 424, 180
	mx := (nativeContentWidth-n.sidebarWidth()-mw)/2 + 12
	my := (nativePanelHeight-nativeTitleBarHeight-mh)/2 - 12 + int((1-v)*16)
	fadeColor := func(c uint32) uint32 {
		a := uint32(float64(c>>24) * v)
		return (a << 24) | (c & 0x00ffffff)
	}
	if v > 0.15 {
		n.drawFrostedModalBlur(mx, my, mw, mh, 16)
	}
	n.drawFluentCard(mx, my, mw, mh, 16, fadeColor(0x8a1e1e24), fadeColor(0x48ffffff))
	n.text(n.tr("Tutup Senja Bar?"), mx+24, my+20, mw-48, 26, 15, true, fadeColor(ink))
	n.drawText(n.tr("close_desc"), mx+24, my+50, mw-48, 42, 11, false, fadeColor(t.ink2), false, false)

	nativeControlBoxes[103] = [4]int{mx + 24, my + mh - 52, 156, 34}
	nativeControlCommands[103] = cmdCloseBg
	nativeControlBoxes[104] = [4]int{mx + 190, my + mh - 52, 120, 34}
	nativeControlCommands[104] = cmdCloseAll
	nativeControlBoxes[105] = [4]int{mx + 320, my + mh - 52, 80, 34}
	nativeControlCommands[105] = cmdCloseCancel

	b103 := nativeControlBoxes[103]
	saved := n.beginPress(103)
	n.drawFluentCard(b103[0], b103[1], b103[2], b103[3], 8, fadeColor(0x36ffffff), fadeColor(0x52ffffff))
	n.drawText(n.tr("Jalan di background"), b103[0], b103[1], b103[2], b103[3], 11, true, fadeColor(ink), true)
	n.endPress(saved)

	b104 := nativeControlBoxes[104]
	saved = n.beginPress(104)
	n.drawFluentCard(b104[0], b104[1], b104[2], b104[3], 8, fadeColor(0x20ffffff), fadeColor(0x38ffffff))
	n.drawText(n.tr("Keluar semua"), b104[0], b104[1], b104[2], b104[3], 11, true, fadeColor(ink), true)
	n.endPress(saved)

	b105 := nativeControlBoxes[105]
	saved = n.beginPress(105)
	n.drawFluentCard(b105[0], b105[1], b105[2], b105[3], 8, fadeColor(0x18ffffff), fadeColor(0x30ffffff))
	n.drawText(n.tr("Batal"), b105[0], b105[1], b105[2], b105[3], 11, true, fadeColor(t.ink2), true)
	n.endPress(saved)
}

func (n *nativeGlassPanel) triggerPageReveal() {
	n.pageReveal.set(0, time.Now(), true)
	n.move(&n.pageReveal, 1.0)
}

func (n *nativeGlassPanel) drawSettingsPage(ink, muted, card, edge uint32) {
	if n.bgGalleryOpen {
		n.drawBgGalleryPage(ink, muted, card, edge)
		return
	}
	t := n.tokens()
	n.drawFluentHero(n.tr("Settings"), "", ink, muted, false)

	// Top card: Background aplikasi + Pilih foto + Random Anime + Reset (rapi dalam 1 kartu)
	bgCard := [4]int{24, 76, 690, 74}
	nativeControlBoxes[89] = [4]int{bgCard[0] + bgCard[2] - 294, bgCard[1] + 20, 92, 34}
	nativeControlCommands[89] = cmdPickBg
	nativeControlBoxes[91] = [4]int{bgCard[0] + bgCard[2] - 194, bgCard[1] + 20, 112, 34}
	nativeControlCommands[91] = cmdOnlineBg
	nativeControlBoxes[90] = [4]int{bgCard[0] + bgCard[2] - 74, bgCard[1] + 20, 60, 34}
	nativeControlCommands[90] = cmdClearBg

	n.drawFluentCard(bgCard[0], bgCard[1], bgCard[2], bgCard[3], 12, card, edge)
	thumbX, thumbY, thumbW, thumbH := bgCard[0]+16, bgCard[1]+13, 76, 48
	n.round(thumbX, thumbY, thumbW, thumbH, 8, t.well, false)
	n.drawBgPreviewThumb(thumbX, thumbY, thumbW, thumbH)
	n.round(thumbX, thumbY, thumbW, thumbH, 8, t.lineStrong, true)
	n.text(n.tr("Background aplikasi"), thumbX+thumbW+16, bgCard[1]+14, 276, 22, 13, true, ink)
	bgSub := bgImageLabel(n.bgImagePath)
	if n.bgImagePath == "" {
		bgSub = n.tr("Default (kaca transparan)")
	}
	if st := bgApiStatusText(); st != "" {
		bgSub = st
	}
	n.drawText(bgSub, thumbX+thumbW+16, bgCard[1]+38, 276, 18, 10, false, muted, false, true)

	saved := n.beginPress(89)
	pb := nativeControlBoxes[89]
	n.drawFluentCard(pb[0], pb[1], pb[2], pb[3], 8, t.accentSoft, edge)
	n.drawText(n.tr("Pilih foto"), pb[0], pb[1], pb[2], pb[3], 11, true, ink, true)
	n.endPress(saved)

	b91 := nativeControlBoxes[91]
	saved = n.beginPress(91)
	n.drawFluentCard(b91[0], b91[1], b91[2], b91[3], 8, t.accentSoft, edge)
	n.drawText(n.tr("Anime 4K"), b91[0], b91[1], b91[2], b91[3], 11, true, ink, true)
	n.endPress(saved)

	rstBox := nativeControlBoxes[90]
	saved = n.beginPress(90)
	n.drawFluentCard(rstBox[0], rstBox[1], rstBox[2], rstBox[3], 8, t.well, edge)
	rstInk := ink
	if n.bgImagePath == "" {
		rstInk = muted
	}
	n.drawText(n.tr("Reset"), rstBox[0], rstBox[1], rstBox[2], rstBox[3], 11, true, rstInk, true)
	n.endPress(saved)

	// Toggle cards: hitbox hanya pada area switch pill di kanan (bukan seluruh background card)
	nativeControlBoxes[5] = [4]int{24 + 690 - 72, 160 + 12, 56, 36}
	nativeControlBoxes[4] = [4]int{24 + 690 - 72, 230 + 12, 56, 36}

	rows := []struct {
		idx int
		sw  int
		y   int
		t   string
		sub string
	}{
		{5, 1, 160, n.tr("Mulai otomatis"), n.tr("Jalankan aplikasi saat Windows dimulai")},
		{4, 0, 230, n.tr("Sudut membulat"), n.tr("Bulatkan sudut taskbar")},
	}
	for _, r := range rows {
		n.drawFluentCard(24, r.y, 690, 60, 12, card, edge)
		n.text(r.t, 44, r.y+10, 600, 22, 13, true, ink)
		n.text(r.sub, 44, r.y+34, 600, 18, 10, false, muted)
		saved := n.beginPress(r.idx)
		n.drawFluentSwitch(24+690-60, r.y+20, n.switches[r.sw])
		n.endPress(saved)
	}

	// Language selector card + 4x2 flag grid below it
	n.drawFluentCard(24, 300, 690, 60, 12, card, edge)
	n.text(n.tr("Bahasa"), 44, 300+10, 420, 22, 13, true, ink)
	n.text(n.tr("Pilih bahasa tampilan aplikasi"), 44, 300+34, 420, 18, 10, false, muted)
	nativeControlBoxes[6] = [4]int{488, 300 + 13, 206, 34}
	nativeControlCommands[6] = cmdLangDropdown
	lb := nativeControlBoxes[6]
	saved = n.beginPress(6)
	n.drawFluentCard(lb[0], lb[1], lb[2], lb[3], 8, t.well, t.lineStrong)
	n.drawSidebarPNG("flag_"+n.activeLang(), lb[0]+10, lb[1]+8, 18)
	n.drawText(n.langLabel(), lb[0]+34, lb[1]+8, lb[2]-58, 18, 10, true, ink, false, true)
	n.drawText("⌄", lb[0]+lb[2]-22, lb[1]+4, 16, 22, 12, false, muted, true)
	n.endPress(saved)
	if n.langDropdownOpen {
		n.drawLangDropdown(ink, muted, edge)
	}
}

func (n *nativeGlassPanel) drawAboutPage(ink, muted, card, edge uint32) {
	t := n.tokens()
	ensureGithubProfileLoaded(n.hwnd)
	prof, avatarBmp := githubProfileSnapshot()
	n.drawFluentHero("About", "Scroll ke bawah untuk melihat fitur lengkap & riwayat update", ink, muted, false)

	scrollY := int(n.aboutScroll.value + 0.5)
	var clipSaved uint32
	nativeG("GdipSaveGraphics", n.graphics, uintptr(unsafe.Pointer(&clipSaved)))
	nativeG("GdipSetClipRect", n.graphics, nativeF(20), nativeF(80), nativeF(698), nativeF(372), 1)
	defer nativeG("GdipRestoreGraphics", n.graphics, uintptr(clipSaved))

	y := 82 - scrollY

	// Card 1: Real-time Landscape Developer GitHub Profile + tombol Star
	n.drawFluentCard(24, y, 690, 98, 12, card, edge)
	n.round(42, y+17, 64, 64, 32, t.well, false)
	if avatarBmp != 0 {
		n.drawRoundedBitmap(avatarBmp, 42, y+17, 64, 64, 32)
	} else {
		n.drawSidebarPNG("github", 58, y+33, 32)
	}
	n.round(42, y+17, 64, 64, 32, t.lineStrong, true)
	n.text(prof.Name, 122, y+20, 340, 24, 15, true, ink)
	n.drawText(githubProfileSubtitle(prof), 122, y+46, 360, 18, 11, false, t.ink2, false, true)
	n.drawText("github.com/"+githubRepository, 122, y+66, 360, 16, 10, false, muted, false, true)

	nativeControlBoxes[107] = [4]int{492, y + 31, 96, 36}
	nativeControlCommands[107] = cmdOpenProfile
	b107 := nativeControlBoxes[107]
	saved := n.beginPress(107)
	n.drawFluentCard(b107[0], b107[1], b107[2], b107[3], 8, t.well, t.lineStrong)
	n.drawSidebarPNG("github", b107[0]+12, b107[1]+10, 16)
	n.drawText("GitHub", b107[0]+30, b107[1], b107[2]-36, b107[3], 10, true, ink, true)
	n.endPress(saved)

	nativeControlBoxes[106] = [4]int{596, y + 31, 100, 36}
	nativeControlCommands[106] = cmdOpenGithub
	b106 := nativeControlBoxes[106]
	saved = n.beginPress(106)
	n.drawFluentCard(b106[0], b106[1], b106[2], b106[3], 8, t.accentSoft, t.lineStrong)
	n.drawSidebarPNG("star", b106[0]+12, b106[1]+10, 16)
	starLabel := "Star"
	if prof.Loaded {
		starLabel = fmt.Sprintf("Star · %d", prof.Stars)
	}
	n.drawText(starLabel, b106[0]+30, b106[1], b106[2]-36, b106[3], 10, true, ink, true)
	n.endPress(saved)

	// Card 2: Identitas Senja Bar & Fitur Lengkap
	y += 112
	n.drawFluentCard(24, y, 690, 184, 12, card, edge)
	n.drawSidebarPNGRect("logo", 44, y+16, 40, 32)
	n.text("Senja Bar  ·  v"+buildVersion, 96, y+20, 320, 22, 14, true, ink)
	n.line(44, y+60, 694, y+60, t.line, 1)
	features := []string{
		"•  Taskbar: Gaya Kaca, Akrilik, Bening, Solid & sudut membulat Windows secara real-time.",
		"•  RAM & CPU: Pemantauan memori/CPU, trim aman aplikasi latar, Balanced RAM & EcoQoS.",
		"•  Mikrofon & Headset: Peredam bising Lite (RNNoise) / AI serta perutean VB-CABLE.",
		"•  Personalisasi: Foto background custom 95% jernih, galeri Anime 4K, dan tab Favorit.",
	}
	for idx, line := range features {
		n.drawText(line, 44, y+72+idx*24, 646, 20, 11, false, t.ink2, false, true)
	}

	// Card 3: Riwayat Pembaruan (Changelog tersinkron dengan FyarrAja/Senja-Bar)
	y += 198
	n.drawFluentCard(24, y, 690, 306, 12, card, edge)
	n.text("Riwayat Pembaruan (Changelog)", 44, y+16, 360, 22, 13, true, ink)
	updates := []struct{ ver, desc string }{
		{"v1.3.14", "UI Liquid Glass baru, ikon Icons8, smooth scroll 60 FPS, galeri Anime 4K + Favorit, profil About real-time, multi-bahasa, & modal blur."},
		{"v1.3.4", "Audio VB-CABLE & Dengar suara sendiri menunggu prebuffer ~50 ms dengan prioritas Windows MMCSS Audio agar bebas stutter saat game."},
		{"v1.3.3", "Perbaikan rute Discord/FiveM via WASAPI shared mode & gate RNNoise 20 ms agar ketukan keyboard tidak memicu mic."},
		{"v1.3.2", "Pengiriman audio olahan RNNoise ke VB-CABLE (CABLE Input / Senja Microphone) untuk Discord & FiveM."},
		{"v1.3.1", "Pengurangan noise sisa RNNoise, skip scan idle saat aturan nonaktif, & proses updater Rust terpisah."},
		{"v1.3.0", "Manajemen RAM & CPU otomatis (Balanced RAM & EcoQoS), pemantauan sistem, dan kontrol mikrofon lokal."},
		{"v1.2.0", "Panel native glass, pembaruan otomatis/manual dengan verifikasi SHA-256, dan tata letak Settings baru."},
	}
	for idx, u := range updates {
		uy := y + 46 + idx*36
		n.text(u.ver, 44, uy, 68, 18, 11, true, ink)
		n.drawText(u.desc, 118, uy, 572, 32, 10, false, t.ink2, false, false)
	}
}

func (n *nativeGlassPanel) drawUpdatePage(ink, muted, card, edge uint32) {
	t := n.tokens()
	n.drawFluentHero("Update", "", ink, muted, false)

	nativeControlBoxes[9] = [4]int{24 + 690 - 72, 82 + 16, 56, 36}
	nativeControlBoxes[7] = [4]int{24, 162, 690, 56}

	n.drawFluentCard(24, 82, 690, 68, 12, card, edge)
	n.text("Update otomatis", 44, 96, 600, 22, 13, true, ink)
	n.text("Pasang pembaruan secara otomatis", 44, 120, 600, 18, 10, false, muted)
	saved := n.beginPress(9)
	n.drawFluentSwitch(24+690-60, 82+24, n.switches[2])
	n.endPress(saved)

	if n.updatePhase == 2 {
		n.drawDownload(ink, muted, card)
		return
	}
	if n.showReadyPrompt() {
		nativeControlBoxes[6] = [4]int{24, 240, 336, 44}
		nativeControlBoxes[7] = [4]int{378, 240, 336, 44}
		n.drawReady(ink, muted, card)
		return
	}

	ub := nativeControlBoxes[7]
	saved = n.beginPress(7)
	updateLabel, updateDetail, updateEnabled, updateMark := updatePresentation(n.updatePhase, n.updateAvailable, buildVersion)
	if n.state.AutoInstall && n.updatePhase == updatestate.Ready {
		updateLabel = "Update otomatis"
		updateDetail = "Menyiapkan..."
		updateEnabled = false
		updateMark = false
	}
	btnFill, btnEdge, updateInk := card, edge, ink
	if updateEnabled && updateMark {
		btnFill, btnEdge, updateInk = t.accentSoft, 0x78ffffff, t.ink
	} else if !updateEnabled {
		updateInk = muted
	}
	n.drawFluentCard(ub[0], ub[1], ub[2], ub[3], 12, btnFill, btnEdge)
	n.text(updateLabel, ub[0]+20, ub[1]+17, 360, 22, 13, true, updateInk)
	n.drawText(updateDetail, ub[0]+ub[2]-220, ub[1]+17, 200, 22, 11, false, muted, false, true)
	n.endPress(saved)

	if n.updatePhase == 0 {
		nativeControlBoxes[113] = [4]int{24, 232, 168, 36}
		nativeControlCommands[113] = cmdSimUpdate
		sb := nativeControlBoxes[113]
		saved = n.beginPress(113)
		n.drawFluentCard(sb[0], sb[1], sb[2], sb[3], 8, t.well, edge)
		n.drawText("Simulasi Update", sb[0], sb[1], sb[2], sb[3], 11, true, ink, true)
		n.endPress(saved)
	}
}

func (n *nativeGlassPanel) startUpdateSimulation() {
	if n.simUpdateActive || n.updatePhase == 2 {
		return
	}
	n.simUpdateActive = true
	n.updateAvailable = true
	n.updatePhase = 2
	n.downloadStarted = time.Now()
	n.downloadMotion.value = 0
	n.downloadMotion.to = 0
	hwnd := n.hwnd
	go func() {
		const total = uint64(12 * 1024 * 1024)
		for step := 1; step <= 10; step++ {
			time.Sleep(160 * time.Millisecond)
			if hwnd == 0 || !n.simUpdateActive {
				return
			}
			prog := (total * uint64(step)) / 10
			postMessageW.Call(hwnd, wmUpdateProgress, uintptr(prog), uintptr(step*160))
		}
		if hwnd != 0 && n.simUpdateActive {
			postMessageW.Call(hwnd, wmUpdatePhase, uintptr(updatestate.Ready)|uintptr(updatestate.PendingFlag), 0)
		}
	}()
}

func (n *nativeGlassPanel) drawTitleBar() {
	t := n.tokens()
	minimize, _, close := titleBarWindowControlBounds()

	n.drawSidebarPNGRect("logo", 80, 18, 60, 48)

	n.round(minimize[0], minimize[1], minimize[2], minimize[3], 8, t.subtle, false)
	n.round(minimize[0], minimize[1], minimize[2], minimize[3], 8, t.lineStrong, true)
	n.line(minimize[0]+16, minimize[1]+18, minimize[0]+28, minimize[1]+18, t.ink2, 1.4)

	n.round(close[0], close[1], close[2], close[3], 8, t.subtle, false)
	n.round(close[0], close[1], close[2], close[3], 8, t.lineStrong, true)
	n.line(close[0]+16, close[1]+12, close[0]+28, close[1]+24, t.ink2, 1.4)
	n.line(close[0]+28, close[1]+12, close[0]+16, close[1]+24, t.ink2, 1.4)
}

func (n *nativeGlassPanel) ensureTaskbarPlate() {
	if n.plateX != 0 || n.plateY != 0 {
		return
	}
	i := max(0, min(3, n.state.Style-1))
	b := nativeControlBoxes[i]
	n.plateX, n.plateY = float64(b[0]), float64(b[1])
}

func (n *nativeGlassPanel) paint() {
	n.drawPanelContents()
	var ps previewPaint
	user32.NewProc("BeginPaint").Call(n.hwnd, uintptr(unsafe.Pointer(&ps)))
	user32.NewProc("EndPaint").Call(n.hwnd, uintptr(unsafe.Pointer(&ps)))
	nativeG("GdipFlush", n.graphics, 1)
	if n.alpha >= 255 && !n.checked {
		n.checked = true
		px := unsafe.Slice((*byte)(unsafe.Pointer(n.pixels)), int(n.w*n.h*4))
		at := (int(menuPx(90))*int(n.w) + int(menuPx(180))) * 4
		logEvent("INFO", "native.alpha", fmt.Sprintf("corner=%d panel=%d", px[3], px[at+3]))
	}
	destination := point{n.bounds.left, n.bounds.top + menuPx(int32(n.slide+.5))}
	cssPopupBounds = rect{destination.x, destination.y, destination.x + n.w, destination.y + n.h}
	size := point{n.w, n.h}
	origin := point{}
	blend := struct{ Operation, Flags, Alpha, Format byte }{Alpha: byte(n.alpha + .5), Format: 1}
	if ok, _, err := user32.NewProc("UpdateLayeredWindow").Call(n.hwnd, 0, uintptr(unsafe.Pointer(&destination)), uintptr(unsafe.Pointer(&size)), n.dc, uintptr(unsafe.Pointer(&origin)), 0, uintptr(unsafe.Pointer(&blend)), 2); ok == 0 {
		logWin32Error("native.present", "UpdateLayeredWindow", err)
	}
}
func (n *nativeGlassPanel) animate(close bool) {
	n.closing = close
	n.syncResourceLoader()
	if close {
		user32.NewProc("KillTimer").Call(n.hwnd, 0x4e44)
	}
	cssClosing = close
	n.alphaFrom, n.alphaTo = n.alpha, 255
	n.slideFrom, n.slideTo = n.slide, 0
	if close {
		n.alphaTo = 0
		n.slideTo = 10
	}
	n.plateFromX, n.plateFromY = n.plateX, n.plateY
	i := max(0, min(3, n.state.Style-1))
	n.plateToX, n.plateToY = float64(24+(i%2)*354), float64(82+(i/2)*168)
	n.switchFrom = n.switches
	n.switchTo = [5]float64{}
	if n.state.Rounded {
		n.switchTo[0] = 17
	}
	if n.state.Startup {
		n.switchTo[1] = 17
	}
	if n.state.AutoInstall {
		n.switchTo[2] = 17
	}
	if n.resources.config.Automatic {
		n.switchTo[3] = 17
	}
	if n.resources.config.EcoCPU {
		n.switchTo[4] = 17
	}
	if n.reduceMotion() {
		n.alpha = n.alphaTo
		n.slide = n.slideTo
		n.plateX, n.plateY = n.plateToX, n.plateToY
		n.switches = n.switchTo
		if close {
			destroyWindow.Call(n.hwnd)
		} else {
			user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
			user32.NewProc("UpdateWindow").Call(n.hwnd)
		}
		return
	}
	n.started = time.Now()
	n.ensureAnimationTicker()
}
func (n *nativeGlassPanel) ensureAnimationTicker() {
	if n.stop != nil || n.hwnd == 0 {
		return
	}
	n.stop = make(chan struct{})
	n.queued = make(chan struct{}, 1)
	stop, queued, hwnd := n.stop, n.queued, n.hwnd

	go func() {
		ticker := time.NewTicker(time.Second / 60)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				select {
				case queued <- struct{}{}:
					postMessageW.Call(hwnd, wmApp+48, 0, 0)
				default:
				}
			}
		}
	}()
}
func (n *nativeGlassPanel) endAnimation() {
	if n.stop != nil {
		close(n.stop)
		n.stop = nil

	}
}
func nativeGlassProc(hwnd uintptr, message uint32, w, l uintptr) uintptr {
	n := nativePanel
	if n == nil {
		r, _, _ := defWindowProcW.Call(hwnd, uintptr(message), w, l)
		return r
	}
	switch message {
	case 0x102:
		if n.resourceSearchChar(w) {
			return 0
		}
	case wmApp + 76:
		n.acceptResourceScan()
		return 0
	case wmBgUpdated:
		n.bgImagePath = n.currentBgImagePath()
		n.bgImageLoaded = true
		user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
		return 0
	case 0x20a: // WM_MOUSEWHEEL: scroll open dropdown options or resource list.
		delta := int(int16(uint16(w >> 16)))
		step := 1
		if delta > 0 {
			step = -1
		}
		if n.micPage && n.mic.dropdown != 0 {
			limit := min(4, micDropdownLimit(n.mic.dropdown))
			maxOff := max(0, len(n.micOptions(n.mic.dropdown))-limit)
			n.mic.offset = max(0, min(maxOff, n.mic.offset+step))
			n.layoutMicDropdown()
			user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
		} else if n.resourcePage && n.resources.optionOpen == 0 && !n.resources.loading {
			rows := n.resources.visibleRows()
			maxScroll := max(0, (len(rows)-resourcePageSize)*resourceRowHeight)
			n.resourceTarget = max(0, min(float64(maxScroll), n.resourceTarget+float64(step*resourceRowHeight*2)))
			n.resources.offset = max(0, min(max(0, len(rows)-resourcePageSize), int(n.resourceTarget+0.5)/resourceRowHeight))
			n.move(&n.resourceScroll, n.resourceTarget)
		} else if n.currentPage() == pageSettings && n.langDropdownOpen {
			maxOff := max(0, len(supportedLanguages)-3)
			n.langOffset = max(0, min(maxOff, n.langOffset+step))
			user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
		} else if n.currentPage() == pageSettings && n.bgGalleryOpen {
			items := n.activeGalleryItems()
			rows := (len(items) + 1) / 2
			maxScroll := max(0, rows*182-364)
			n.bgGalleryTarget = max(0, min(float64(maxScroll), n.bgGalleryTarget+float64(step*110)))
			n.move(&n.bgGalleryScroll, n.bgGalleryTarget)
		} else if n.currentPage() == pageAbout {
			const maxAboutScroll = 256.0
			n.aboutTarget = max(0, min(maxAboutScroll, n.aboutTarget+float64(step*90)))
			n.move(&n.aboutScroll, n.aboutTarget)
		}
		return 0
	case 0x20e:
		return 0
	case 0x20: // WM_SETCURSOR: never inherit the shell's launch/busy cursor.
		if int16(l&0xffff) == 1 {
			cursor := n.arrowCursor
			var p point
			getCursorPos.Call(uintptr(unsafe.Pointer(&p)))
			user32.NewProc("ScreenToClient").Call(hwnd, uintptr(unsafe.Pointer(&p)))
			i := n.controlAt(int(p.x)*96/int(menuDPI), int(p.y)*96/int(menuDPI))
			if i == 25 {
				cursor, _, _ = loadCursorW.Call(0, 32513)
			} else {
				if i >= 0 && n.controlEnabled(i) && n.handCursor != 0 {
					cursor = n.handCursor
				}
			}
			user32.NewProc("SetCursor").Call(cursor)
			return 1
		}
	case wmUpdateProgress:
		n.updateProgress = uint64(w)
		n.downloadStarted = time.Now().Add(-time.Duration(min(l, uintptr(24*time.Hour/time.Millisecond))) * time.Millisecond)
		if percent := n.downloadStats(time.Now()).Percent(); percent >= 0 {
			n.downloadMotion.target(float64(percent)/100, time.Now())
			if nativeMotionEnabled {
				n.ensureAnimationTicker()
			}
		}
		user32.NewProc("SetTimer").Call(hwnd, 0x4e44, 500, 0)
		user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
		return 0
	case wmUpdatePhase:
		oldPhase := n.updatePhase
		wasReady := n.updateAvailable && n.controlEnabled(7)
		n.updatePhase = min(uint32(w)&0xff, updatestate.Ready)
		n.updateAvailable = uint32(w)&updatestate.PendingFlag != 0
		if n.updatePhase == updatestate.Ready && oldPhase != updatestate.Ready {
			n.readyDismissed = false
		}
		if n.updateAvailable && n.controlEnabled(7) && !wasReady {
			n.noticeStarted = time.Now()
			if nativeMotionEnabled {
				n.ensureAnimationTicker()
			}
		}
		if n.showReadyPrompt() {
			if n.focus == 4 || n.focus == 5 || n.focus == 9 {
				n.focus = -1
			}
			if n.pressed == 4 || n.pressed == 5 || n.pressed == 9 {
				i := n.pressed
				n.pressed = -1
				user32.NewProc("ReleaseCapture").Call()
				n.releaseControl(i, false)
			}
			if n.keyPressed == 4 || n.keyPressed == 5 || n.keyPressed == 9 {
				i := n.keyPressed
				n.keyPressed = -1
				n.releaseControl(i, false)
			}
		}
		if n.updatePhase == 2 {
			user32.NewProc("SetTimer").Call(hwnd, 0x4e44, 500, 0)
			if (n.focus >= 4 && n.focus <= 7) || n.focus == 9 {
				n.focus = -1
			}
			if (n.pressed >= 4 && n.pressed <= 7) || n.pressed == 9 {
				i := n.pressed
				n.pressed = -1
				user32.NewProc("ReleaseCapture").Call()
				n.releaseControl(i, false)
			}
			if (n.keyPressed >= 4 && n.keyPressed <= 7) || n.keyPressed == 9 {
				i := n.keyPressed
				n.keyPressed = -1
				n.releaseControl(i, false)
			}
		}
		if n.updatePhase != 2 {
			n.updateProgress = 0
			n.downloadStarted = time.Time{}
			user32.NewProc("KillTimer").Call(hwnd, 0x4e44)
			n.downloadMotion = nativeDownloadMotion{}
		}
		if !n.controlEnabled(7) {
			if n.pressed == 7 {
				n.pressed = -1
				user32.NewProc("ReleaseCapture").Call()
				n.releaseControl(7, false)
			}
			if n.keyPressed == 7 {
				n.keyPressed = -1
				n.releaseControl(7, false)
			}
		}
		user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
		return 0
	case 0x14:
		return 1
	case 0xf:
		if n.graphics != 0 {
			n.paint()
		}
		return 0
	case wmApp + 48:
		if n.stop == nil {
			return 0
		}
		select {
		case <-n.queued:
		default:
		}
		duration := 320 * time.Millisecond
		if n.closing {
			duration = 160 * time.Millisecond
		}
		t := min(1., float64(time.Since(n.started))/float64(duration))
		if n.reduceMotion() {
			t = 1
		}
		e := 1 - math.Pow(1-t, 3)
		lerp := func(a, b float64) float64 { return a + (b-a)*e }
		n.alpha = lerp(n.alphaFrom, n.alphaTo)
		n.slide = lerp(n.slideFrom, n.slideTo)
		n.plateX, n.plateY = lerp(n.plateFromX, n.plateToX), lerp(n.plateFromY, n.plateToY)
		for i := range n.switches {
			n.switches[i] = lerp(n.switchFrom[i], n.switchTo[i])
		}
		progressAnimating := n.downloadMotion.advance(time.Now())
		motionAnimating := n.advanceMotion(time.Now())
		_, noticeAnimating := updateNoticeScale(n.noticeStarted, time.Now())
		noticeAnimating = noticeAnimating && n.updateAvailable && n.controlEnabled(7)
		pressAnimating := false
		for i := range n.presses {
			if n.presses[i].advance(time.Now()) {
				pressAnimating = true
			}
		}
		user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
		user32.NewProc("UpdateWindow").Call(hwnd)
		if t >= 1 && (n.closing || (!pressAnimating && !progressAnimating && !noticeAnimating && !motionAnimating)) {
			n.endAnimation()
			if n.closing {
				destroyWindow.Call(hwnd)
			}
		}
		return 0
	case 0x201: // WM_LBUTTONDOWN
		n.keyboardFocus = false
		if n.closing {
			return 0
		}
		x, y := int(int16(l&0xffff))*96/int(menuDPI), int(int16(l>>16))*96/int(menuDPI)
		n.pressed = n.controlAt(x, y)
		if n.micPage && n.mic.dropdown != 0 && n.pressed < 0 {
			n.closeMicDropdown()
			return 0
		}
		if n.resources.optionOpen != 0 && n.pressed < 0 {
			n.resources.optionOpen = 0
			n.focus = -1
			user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
			return 0
		}
		if n.langDropdownOpen && n.pressed < 0 {
			n.langDropdownOpen = false
			user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
			return 0
		}
		if n.pressed >= 0 && !n.controlEnabled(n.pressed) {
			n.pressed = -1
		}
		if n.pressed >= 0 {
			user32.NewProc("SetCapture").Call(hwnd)
			n.pressControl(n.pressed)
		}
		return 0
	case 0x200: // WM_MOUSEMOVE, including captured drags outside the window.
		x, y := int(int16(l&0xffff))*96/int(menuDPI), int(int16(l>>16))*96/int(menuDPI)
		n.updateHover(n.controlAt(x, y))
		if !n.hoverTracking {
			tracking := struct {
				Size, Flags uint32
				Window      uintptr
				Time        uint32
			}{Flags: 2, Window: hwnd}
			tracking.Size = uint32(unsafe.Sizeof(tracking))
			user32.NewProc("TrackMouseEvent").Call(uintptr(unsafe.Pointer(&tracking)))
			n.hoverTracking = true
		}
		if n.pressed >= 0 {
			x, y := int(int16(l&0xffff))*96/int(menuDPI), int(int16(l>>16))*96/int(menuDPI)
			if n.controlAt(x, y) == n.pressed {
				n.pressControl(n.pressed)
			} else {
				n.releaseControl(n.pressed, false)
			}
		}
		return 0
	case 0x2a3: // WM_MOUSELEAVE
		n.hoverTracking = false
		n.updateHover(-1)
		return 0
	case 0x215, 0x1f: // Capture loss / cancel mode must never invoke a button.
		if n.pressed >= 0 {
			i := n.pressed
			n.pressed = -1
			n.releaseControl(i, false)
		}
		if message == 0x1f {
			user32.NewProc("ReleaseCapture").Call()
		}
		return 0
	case wmLButtonUp:
		n.focus = -1
		x, y := int(int16(l&0xffff))*96/int(menuDPI), int(int16(l>>16))*96/int(menuDPI)
		i := n.pressed
		n.pressed = -1
		user32.NewProc("ReleaseCapture").Call()
		clicked := i >= 0 && n.controlAt(x, y) == i && n.controlEnabled(i)
		n.releaseControl(i, clicked)
		if clicked {
			n.choose(nativeControlCommands[i])
		}
		return 0
	case wmSystemResult:
		n.pollSystem()
		user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
		return 0
	case wmCSSResult:
		if n.closing {
			return 0
		}
		n.busy = 0
		n.commandError = w != 0
		n.actual = currentCSSState()
		if w != 0 {
			n.desired = n.actual
			n.actions = nil
			logEvent("ERROR", "native.command", "engine rejected command; restored actual settings")
		}
		n.state = n.desired
		cssCommandGrace = time.Now().Add(180 * time.Millisecond)
		n.animate(false)
		n.pump()
		return 0
	case 0x21:
		if cssOverflow != 0 {
			return 3
		}
	case wmCSSShutdown, wmCSSToggle:
		n.animate(true)
		return 0
	case 0x100:
		if n.micPage && n.mic.dropdown != 0 {
			if w == 27 {
				n.closeMicDropdown()
				return 0
			}
			if w == 38 || w == 40 {
				delta := 1
				if w == 38 {
					delta = -1
				}
				n.keyboardFocus = true
				n.focus = n.nextFocus(n.focus, delta)
				user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
				return 0
			}
		}
		if w == 9 || w == 38 || w == 40 || w == 13 || w == 32 {
			n.keyboardFocus = true
		}
		if n.resources.optionOpen != 0 {
			if w == 27 {
				n.resources.optionOpen = 0
				n.focus = -1
				user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
				return 0
			}
			if w == 38 || w == 40 {
				delta := 1
				if w == 38 {
					delta = -1
				}
				n.focus = 30 + (n.focus-30+delta+len(resourceOptionValues(n.resources.optionOpen)))%len(resourceOptionValues(n.resources.optionOpen))
				user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
				return 0
			}
			if w != 9 && w != 13 && w != 32 {
				return 0
			}
		}
		if n.resourceSearchKey(w) {
			return 0
		}
		if w == 27 {
			n.animate(true)
		}
		if w == 9 {
			delta := 1
			shift, _, _ := user32.NewProc("GetKeyState").Call(0x10)
			if shift&0x8000 != 0 {
				delta = -1
			}
			n.focus = n.nextFocus(n.focus, delta)
			if n.focus == 25 {
				n.focusResourceSearch()
			}
			user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
		}
		if (w == 13 || w == 32) && n.focus >= 0 && l&(1<<30) == 0 {
			n.keyPressed = n.focus
			n.pressControl(n.keyPressed)
		}
		return 0
	case 0x101: // WM_KEYUP, one activation per complete key press.
		if (w == 13 || w == 32) && n.keyPressed >= 0 {
			i := n.keyPressed
			n.keyPressed = -1
			clicked := i == n.focus && n.controlEnabled(i)
			n.releaseControl(i, clicked)
			if clicked {
				n.choose(nativeControlCommands[i])
			}
		}
		return 0
	case 0x8: // WM_KILLFOCUS: a held key must not leave a pressed button behind.
		if n.keyPressed >= 0 {
			i := n.keyPressed
			n.keyPressed = -1
			n.releaseControl(i, false)
		}
		return 0
	case 0x113:
		if w == 0x534d {
			if n.micPage {
				if n.pollMic() {
					user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
				}
			} else {
				user32.NewProc("KillTimer").Call(hwnd, 0x534d)
			}
			return 0
		}
		if w == 0x5254 {
			if n.resourcePage && n.focus == 25 && !n.closing {
				n.resources.caretVisible = !n.resources.caretVisible
				user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
			} else {
				user32.NewProc("KillTimer").Call(hwnd, 0x5254)
			}
			return 0
		}
		if w == 0x5253 && n.resourcePage {
			n.acceptResourceScan()
			n.pollSystem()
			if !n.system.busy && time.Since(n.system.lastRead) > 5*time.Second {
				n.readSystem()
			}
			if n.preview {
				return 0
			}
			status := resources.ReadStatus()
			if status.Updated.After(n.resources.updated) {
				n.resources.updated = status.Updated
				n.resources.message = status.Message
				n.resources.lastTrim = status.LastTrim
				user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
			}
			return 0
		}
		if w == 0x4c44 {
			if n.resourceLoaderVisible() {
				user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
			} else {
				user32.NewProc("KillTimer").Call(hwnd, 0x4c44)
			}
			return 0
		}
		if w == 0x4e44 {
			if n.updatePhase == 2 && !n.closing {
				user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
			} else {
				user32.NewProc("KillTimer").Call(hwnd, 0x4e44)
			}
			return 0
		}
		if w == 0x4e43 {
			user32.NewProc("KillTimer").Call(hwnd, 0x4e43)
		}
		return 0
	case 0x001A: // WM_SETTINGCHANGE: sync Fluent Light/Dark theme live.
		if n.refreshTheme() {
			user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
		}
		return 0
	case wmClose:
		if isBgPickerOpen() && (w == 1 || w == 2) {
			return 0
		}
		n.animate(true)
		return 0
	case wmDestroy:
		n.endAnimation()
		postQuitMessage.Call(0)
		return 0
	}
	r, _, _ := defWindowProcW.Call(hwnd, uintptr(message), w, l)
	return r
}

func runNativeGlassPreview() { runNativeGlassPanel(true) }
func runNativeGlassPanel(preview bool) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	prepareProcess()
	openLog()
	defer closeLog()
	mutexName := "Local\\Senja.CSSMenu"
	if preview {
		mutexName = "Local\\Senja.NativePreview"
	}
	mutex, _, mutexErr := createMutexW.Call(0, 0, uintptr(unsafe.Pointer(utf16ptr(mutexName))))
	if mutex == 0 {
		return false
	}
	defer closeHandle.Call(mutex)
	if mutexErr == syscall.Errno(errorAlreadyExists) {
		return true
	}
	var token uintptr
	input := struct {
		Version            uint32
		Debug              uintptr
		Background, Codecs int32
	}{Version: 1}
	if nativeG("GdiplusStartup", uintptr(unsafe.Pointer(&token)), uintptr(unsafe.Pointer(&input)), 0) != 0 {
		return false
	}
	defer nativeG("GdiplusShutdown", token)
	n := &nativeGlassPanel{preview: preview, state: currentCSSState(), fonts: make(map[int]uintptr), slide: 26, focus: -1, pressed: -1, keyPressed: -1}
	defer n.resources.dispose()
	if preview && len(os.Args) > 1 && (os.Args[1] == "--native-check" || os.Args[1] == "--native-control") {
		n.preview = false
	}
	n.actual, n.desired = n.state, n.state
	if !n.preview {
		n.parent, _, _ = findWindowW.Call(uintptr(unsafe.Pointer(utf16ptr(windowClass))), 0)
		if n.parent == 0 {
			if len(os.Args) < 2 || os.Args[1] != "--native-control" {
				return false
			}
		}
		var supported uintptr
		if n.parent != 0 {
			user32.NewProc("SendMessageTimeoutW").Call(n.parent, wmApp+81, 0, 0, 2, 200, uintptr(unsafe.Pointer(&supported)))
		}
		if len(os.Args) > 1 && os.Args[1] == "--native-control" && supported != 1 {
			n.localResources = resources.Start()
			defer n.localResources.Close()
			stopFocus := n.localResources.WatchForeground()
			defer stopFocus()
		}
		var phase uintptr
		user32.NewProc("SendMessageTimeoutW").Call(n.parent, wmUpdateQuery, 0, 0, 2, 200, uintptr(unsafe.Pointer(&phase)))
		n.updatePhase = min(uint32(phase)&0xff, updatestate.Ready)
		n.updateAvailable = uint32(phase)&updatestate.PendingFlag != 0
		if n.updatePhase == 2 {
			var progress uintptr
			user32.NewProc("SendMessageTimeoutW").Call(n.parent, wmUpdateProgressQuery, 0, 0, 2, 200, uintptr(unsafe.Pointer(&progress)))
			n.updateProgress = uint64(progress)
			var elapsed uintptr
			user32.NewProc("SendMessageTimeoutW").Call(n.parent, wmUpdateElapsedQuery, 0, 0, 2, 200, uintptr(unsafe.Pointer(&elapsed)))
			n.downloadStarted = time.Now().Add(-time.Duration(elapsed) * time.Millisecond)
			if percent := n.downloadStats(time.Now()).Percent(); percent >= 0 {
				n.downloadMotion.value = float64(percent) / 100
				n.downloadMotion.to = n.downloadMotion.value
			}
		}
	}
	nativePanel = n
	defer func() { nativePanel = nil }()
	// The preview is an app window solely so supported UI tools can inspect it.
	className := utf16ptr("SenjaNativeGlassPreview")
	if preview && !n.preview {
		className = utf16ptr("SenjaNativeCheckPanel")
	}
	if !preview {
		className = utf16ptr(cssMenuClass)
	}
	brush, _, _ := gdi32.NewProc("GetStockObject").Call(4)
	n.arrowCursor, _, _ = loadCursorW.Call(0, cursorArrow)
	n.handCursor, _, _ = loadCursorW.Call(0, 32649) // IDC_HAND, shared system cursor.
	class := wndClassEx{cbSize: uint32(unsafe.Sizeof(wndClassEx{})), lpfnWndProc: syscall.NewCallback(nativeGlassProc), hInstance: getModuleHandle(), hCursor: syscall.Handle(n.arrowCursor), lpszClassName: className, hbrBackground: syscall.Handle(brush)}
	if r, _, _ := registerClassExW.Call(uintptr(unsafe.Pointer(&class))); r == 0 {
		return false
	}
	menuDPI = 96
	var cursor point
	user32.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&cursor)))
	if !preview && len(os.Args) < 4 {
		if anchor, ok := cssTrayAnchor(syscall.Handle(n.parent)); ok {
			cursor = anchor
			cssOverflow = trayOverflowAt(anchor)
		}
	}
	if !preview && len(os.Args) > 3 {
		if ax, err := strconv.Atoi(os.Args[2]); err == nil {
			cursor.x = int32(ax)
		}
		if ay, err := strconv.Atoi(os.Args[3]); err == nil {
			cursor.y = int32(ay)
		}
	}
	monitor, _, _ := user32.NewProc("MonitorFromPoint").Call(uintptr(uint64(uint32(cursor.x))|uint64(uint32(cursor.y))<<32), 2)
	mi := cssMonitorInfo{Size: uint32(unsafe.Sizeof(cssMonitorInfo{}))}
	user32.NewProc("GetMonitorInfoW").Call(monitor, uintptr(unsafe.Pointer(&mi)))
	var dx, dy uint32 = 96, 96
	syscall.NewLazyDLL("shcore.dll").NewProc("GetDpiForMonitor").Call(monitor, 0, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy)))
	menuDPI = int32(dx)
	menuDPI = min(menuDPI, (mi.Work.bottom-mi.Work.top)*96/(nativePanelHeight+8), (mi.Work.right-mi.Work.left)*96/(nativePanelWidth+8))
	menuDPI = max(48, menuDPI)
	n.w, n.h = menuPx(nativePanelWidth), menuPx(nativePanelHeight)
	n.bounds = centeredPanelBounds(mi.Work, n.w, n.h)
	x, y := n.bounds.left, n.bounds.top
	exStyle := uintptr(0x000c0008)
	if !preview {
		if len(os.Args) > 3 {
			if ax, err := strconv.Atoi(os.Args[2]); err == nil {
				cursor.x = int32(ax)
			}
			if ay, err := strconv.Atoi(os.Args[3]); err == nil {
				cursor.y = int32(ay)
			}
		}
		if len(os.Args) > 4 {
			if overflow, err := strconv.ParseUint(os.Args[4], 10, 64); err == nil {
				cssOverflow = uintptr(overflow)
			}
		}
		if cssOverflow != 0 && !trayWindowPresented(cssOverflow) {
			return true
		}
		n.bounds = centeredPanelBounds(mi.Work, n.w, n.h)
		x, y = n.bounds.left, n.bounds.top
		exStyle = wsExToolWindow | 8 | 0x80000
		if cssOverflow != 0 {
			exStyle |= wsExNoActivate
		}
	}
	cssPopupBounds = n.bounds
	title := "Senja Bar"
	if n.preview {
		title = "Senja — Preview"
	}
	n.hwnd, _, _ = createWindowExW.Call(exStyle, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(utf16ptr(title))), wsPopup, uintptr(x), uintptr(y), uintptr(n.w), uintptr(n.h), 0, 0, uintptr(getModuleHandle()), 0)
	if n.hwnd == 0 {
		return false
	}
	defer destroyWindow.Call(n.hwnd)
	// UpdateLayeredWindow already supplies the exact rounded alpha silhouette;
	// do not clip it again with the hard, integer CreateRoundRectRgn raster.
	n.dc, _, _ = gdi32.NewProc("CreateCompatibleDC").Call(0)
	if n.dc == 0 {
		return false
	}
	header := struct {
		Size                   uint32
		W, H                   int32
		Planes, Bits           uint16
		Compression, ImageSize uint32
		X, Y                   int32
		Used, Important        uint32
	}{Size: 40, W: n.w, H: -n.h, Planes: 1, Bits: 32}
	var pixels uintptr
	n.bitmap, _, _ = gdi32.NewProc("CreateDIBSection").Call(n.dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&pixels)), 0, 0)
	if n.bitmap == 0 {
		gdi32.NewProc("DeleteDC").Call(n.dc)
		return false
	}
	n.pixels = pixels
	n.oldBitmap, _, _ = menuSelect.Call(n.dc, n.bitmap)
	defer func() {
		for _, sf := range n.strFormats {
			if sf != 0 {
				nativeG("GdipDeleteStringFormat", sf)
			}
		}
		for _, f := range n.fonts {
			nativeG("GdipDeleteFont", f)
		}
		nativeG("GdipDeleteFontFamily", n.family)
		nativeG("GdipDeleteGraphics", n.graphics)
		nativeG("GdipDisposeImage", n.image)
		menuSelect.Call(n.dc, n.oldBitmap)
		deleteObject.Call(n.bitmap)
		gdi32.NewProc("DeleteDC").Call(n.dc)
	}()
	nativeG("GdipCreateBitmapFromScan0", uintptr(n.w), uintptr(n.h), uintptr(n.w*4), 0x000e200b, pixels, uintptr(unsafe.Pointer(&n.image)))
	nativeG("GdipGetImageGraphicsContext", n.image, uintptr(unsafe.Pointer(&n.graphics)))
	if n.image == 0 || n.graphics == 0 {
		return false
	}
	nativeG("GdipSetSmoothingMode", n.graphics, 4)
	nativeG("GdipSetTextRenderingHint", n.graphics, 4)
	scale := float32(menuDPI) / 96
	nativeG("GdipScaleWorldTransform", n.graphics, nativeF(scale), nativeF(scale), 0)
	n.family = lamoraFontFamily()
	if n.family == 0 {
		return false
	}
	i := max(0, min(3, n.state.Style-1))
	b := nativeControlBoxes[i]
	n.plateX, n.plateY = float64(b[0]), float64(b[1])
	if n.state.Rounded {
		n.switches[0] = 17
	}
	if n.state.Startup {
		n.switches[1] = 17
	}
	if n.state.AutoInstall {
		n.switches[2] = 17
	}
	n.refreshTheme()
	if !preview {
		n.bgImagePath = n.currentBgImagePath()
		n.bgImageLoaded = true
		if n.bgImagePath != "" {
			bgMu.Lock()
			if bgCachedPath != n.bgImagePath {
				if bgBitmap != 0 {
					nativeG("GdipDisposeImage", bgBitmap)
					bgBitmap = 0
					bgPixels = nil
				}
				bgCachedPath = n.bgImagePath
				bgBitmap, bgPixels = loadScaledBackdrop(n.bgImagePath, nativePanelWidth, nativePanelHeight)
			}
			bgMu.Unlock()
		}
	}
	n.paint()
	show := uintptr(5)
	if !preview && cssOverflow != 0 {
		show = 4
	}
	user32.NewProc("ShowWindow").Call(n.hwnd, show)
	user32.NewProc("ShowWindow").Call(n.hwnd, show)
	if !preview && cssOverflow != 0 {
		user32.NewProc("ShowWindow").Call(n.hwnd, 4)
	} else {
		setForegroundWindow.Call(n.hwnd)
	}
	n.triggerPageReveal()
	n.animate(false)
	if !preview {
		stopClicks := watchPopupOutsideClicks(n.hwnd)
		defer stopClicks()
		if cssOverflow != 0 {
			stopOverflow := watchTrayOverflow(n.hwnd, cssOverflow)
			defer stopOverflow()
		}
	}
	if n.updatePhase == 2 {
		user32.NewProc("SetTimer").Call(n.hwnd, 0x4e44, 500, 0)
	}
	if n.updateAvailable && n.controlEnabled(7) {
		n.noticeStarted = time.Now()
	}
	if n.preview && len(os.Args) > 1 && (os.Args[1] == "--native-resource-preview" || os.Args[1] == "--native-loader-preview") {
		n.resourcePage = true
		n.resources.config = resources.Load()
		n.resources.config.AllBackground = os.Args[1] != "--native-loader-preview"
		n.resources.loaded = true
		if os.Args[1] == "--native-loader-preview" {
			// Isolated visual fixture only; production scans are never delayed.
			n.resources.loading = true
			n.resources.loadingStarted = time.Now()
			n.resources.config.Automatic = false
			n.resources.config.EcoCPU = false
			n.syncResourceLoader()
		} else {
			n.scanResources(true)
		}
		user32.NewProc("SetTimer").Call(n.hwnd, 0x5253, 1000, 0)
	}
	if len(os.Args) > 1 && os.Args[1] == "--native-control" {
		n.resourcePage = true
		n.resources.config = resources.Load()
		n.resources.loaded = true
		n.scanResources(true)
		user32.NewProc("SetTimer").Call(n.hwnd, 0x5253, 1000, 0)
	}
	messageLoop()
	return true
}
