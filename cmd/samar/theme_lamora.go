//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

// fluentTokens holds a complete Windows 11 Fluent Design palette (Dark or Light).
type fluentTokens struct {
	dark            bool
	canvas          uint32
	sidebar         uint32
	hero            uint32
	card            uint32
	cardHover       uint32
	subtle          uint32
	well            uint32
	line            uint32
	lineStrong      uint32
	ink             uint32
	ink2            uint32
	muted           uint32
	accent          uint32
	accentHover     uint32
	accentSoft      uint32
	accentText      uint32
	accentInkOnFill uint32
	ok              uint32
	okSoft          uint32
	gold            uint32
	goldSoft        uint32
	danger          uint32
	dangerSolid     uint32
	dangerSoft      uint32
	dangerEdge      uint32
	hoverFill       uint32
	backdropTint    uint32
	switchOffTrack  uint32
	switchOffBorder uint32
	switchThumbOff  uint32
	switchThumbOn   uint32
}

var fluentDarkTokens = fluentTokens{
	dark:            true,
	canvas:          0x84161618,
	sidebar:         0x58242426,
	hero:            0x54222224,
	card:            0x682e2e32,
	cardHover:       0x8038383c,
	subtle:          0x6c28282b,
	well:            0x7818181a,
	line:            0x22ffffff,
	lineStrong:      0x38ffffff,
	ink:             0xfff4f4f5,
	ink2:            0xffd4d4d8,
	muted:           0xffa1a1aa,
	accent:          0xffffffff,
	accentHover:     0xffe4e4e7,
	accentSoft:      0x2cffffff,
	accentText:      0xffffffff,
	accentInkOnFill: 0xff18181b,
	ok:              0xff6ccb5f,
	okSoft:          0x246ccb5f,
	gold:            0xfff5b942,
	goldSoft:        0x24f5b942,
	danger:          0xffff99a4,
	dangerSolid:     0xffc42b1c,
	dangerSoft:      0x308e1f27,
	dangerEdge:      0x48ff99a4,
	hoverFill:       0x1cffffff,
	backdropTint:    0x4e141416,
	switchOffTrack:  0x782a2a2c,
	switchOffBorder: 0x60ffffff,
	switchThumbOff:  0xffd4d4d8,
	switchThumbOn:   0xff18181b,
}

var fluentLightTokens = fluentTokens{
	dark:            false,
	canvas:          0xfff3f3f3,
	sidebar:         0xfff7f7f7,
	hero:            0xfff3f3f3,
	card:            0xffffffff,
	cardHover:       0xfff9fafb,
	subtle:          0xfffbfbfb,
	well:            0xffe6e6e6,
	line:            0x18000000,
	lineStrong:      0x30000000,
	ink:             0xff1b1b1b,
	ink2:            0xff3d3d3d,
	muted:           0xff616161,
	accent:          0xff0067c0,
	accentHover:     0xff005a9e,
	accentSoft:      0x160067c0,
	accentText:      0xff0067c0,
	accentInkOnFill: 0xffffffff,
	ok:              0xff0f7b0f,
	okSoft:          0x1a0f7b0f,
	gold:            0xff9d5d00,
	goldSoft:        0x1a9d5d00,
	danger:          0xffc42b1c,
	dangerSolid:     0xffc42b1c,
	dangerSoft:      0x18c42b1c,
	dangerEdge:      0x38c42b1c,
	hoverFill:       0x0d000000,
	backdropTint:    0x72f3f5f8,
	switchOffTrack:  0xffe5e7eb,
	switchOffBorder: 0xff6b7280,
	switchThumbOff:  0xff5e646e,
	switchThumbOn:   0xffffffff,
}

var advapiPersonalize = syscall.NewLazyDLL("advapi32.dll").NewProc("RegGetValueW")

func systemAppsUseLightTheme() bool {
	var value uint32
	size := uint32(4)
	r, _, _ := advapiPersonalize.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(utf16ptr(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`))),
		uintptr(unsafe.Pointer(utf16ptr("AppsUseLightTheme"))),
		0x10,
		0,
		uintptr(unsafe.Pointer(&value)),
		uintptr(unsafe.Pointer(&size)),
	)
	if r != 0 {
		return false
	}
	return value != 0
}

func (n *nativeGlassPanel) refreshTheme() bool {
	dark := !systemAppsUseLightTheme()
	changed := !n.themeChecked || n.darkMode != dark
	n.darkMode = dark
	n.themeChecked = true
	return changed
}

func (n *nativeGlassPanel) tokens() fluentTokens {
	if !n.themeChecked {
		n.refreshTheme()
	}
	if n.darkMode {
		return fluentDarkTokens
	}
	return fluentLightTokens
}

func fluentLerpColor(off, on uint32, t float64) uint32 {
	t = max(0., min(1., t))
	var color uint32
	for shift := uint(0); shift < 32; shift += 8 {
		a, b := float64(off>>shift&255), float64(on>>shift&255)
		color |= uint32(a+(b-a)*t+.5) << shift
	}
	return color
}

func (n *nativeGlassPanel) fillRect(x, y, w, h float32, color uint32) {
	w = n.projectX(x+w) - n.projectX(x)
	x = n.projectX(x)
	var brush uintptr
	nativeG("GdipCreateSolidFill", uintptr(color), uintptr(unsafe.Pointer(&brush)))
	nativeG("GdipFillRectangle", n.graphics, brush, nativeF(x), nativeF(y), nativeF(w), nativeF(h))
	nativeG("GdipDeleteBrush", brush)
}

func (n *nativeGlassPanel) clipPanelRounded(panelWidth int, radius float32) {
	var path uintptr
	nativeG("GdipCreatePath", 0, uintptr(unsafe.Pointer(&path)))
	defer nativeG("GdipDeletePath", path)
	w, h, d := float32(panelWidth-1), float32(nativePanelHeight-1), 2*radius
	for _, a := range [][6]float32{{0, 0, d, d, 180, 90}, {w - d, 0, d, d, 270, 90}, {w - d, h - d, d, d, 0, 90}, {0, h - d, d, d, 90, 90}} {
		nativeG("GdipAddPathArc", path, nativeF(a[0]), nativeF(a[1]), nativeF(a[2]), nativeF(a[3]), nativeF(a[4]), nativeF(a[5]))
	}
	nativeG("GdipClosePathFigure", path)
	nativeG("GdipSetClipPath", n.graphics, path, 0)
}

func (n *nativeGlassPanel) resetPanelClip() {
	nativeG("GdipResetClip", n.graphics)
}

// drawFluentCard renders a clean liquid-glass surface with a smooth rounded border.
func (n *nativeGlassPanel) drawFluentCard(x, y, w, h, r int, fill, border uint32) {
	n.round(x, y, w, h, r, fill, false)
	if border != 0 {
		n.round(x, y, w, h, r, border, true)
	}
}

// drawFluentSwitch renders an authentic Windows 11 ToggleSwitch pill.
func (n *nativeGlassPanel) drawFluentSwitch(x, y int, position float64) {
	t := n.tokens()
	frac := max(0., min(1., position/17))
	track := fluentLerpColor(t.switchOffTrack, t.accent, frac)
	border := fluentLerpColor(t.switchOffBorder, t.accent, frac)
	thumb := fluentLerpColor(t.switchThumbOff, t.switchThumbOn, frac)
	projectedX, _ := n.fixedHorizontalBounds(float32(x), 40)
	projection := n.projected
	n.projected = false
	defer func() { n.projected = projection }()
	x = int(projectedX + .5)
	n.round(x, y, 40, 20, 10, track, false)
	n.round(x, y, 40, 20, 10, border, true)
	thumbX := float32(x+4) + float32(frac)*20
	n.roundFloat(thumbX, float32(y+4), 12, 12, 6, thumb, false, 0)
}

// drawFluentHero renders the shared settings surface and page heading.
func (n *nativeGlassPanel) drawFluentHero(title, subtitle string, titleColor, subtitleColor uint32, compact bool) {
	t := n.tokens()
	cw, ch := nativeContentWidth-24, nativePanelHeight-nativeTitleBarHeight-24
	n.round(0, 0, cw, ch, 20, t.hero, false)
	n.round(0, 0, cw, ch, 20, t.line, true)
	titleW := cw - 48
	if compact {
		titleW = 430
	}
	n.text(title, 24, 18, titleW, 32, 22, true, titleColor)
	if subtitle != "" {
		n.text(subtitle, 24, 50, cw-48, 20, 11, false, subtitleColor)
	}
}

func (n *nativeGlassPanel) drawFluentBadge(label string, x, y, w, h int, bg, border, text uint32) {
	n.round(x, y, w, h, 3, bg, false)
	if border != 0 {
		n.round(x, y, w, h, 3, border, true)
	}
	n.drawText(label, x, y, w, h, 10, true, text, true)
}

func (n *nativeGlassPanel) drawFluentChevron(x, y int, down bool, color uint32) {
	x = int(n.projectX(float32(x)))
	projection := n.projected
	n.projected = false
	defer func() { n.projected = projection }()
	if down {
		n.line(x-4, y-2, x, y+2, color, 1.35)
		n.line(x, y+2, x+4, y-2, color, 1.35)
	} else {
		n.line(x-2, y-4, x+2, y, color, 1.35)
		n.line(x+2, y, x-2, y+4, color, 1.35)
	}
}

func (n *nativeGlassPanel) drawFluentRefreshIcon(x, y int, color uint32) {
	x = int(n.projectX(float32(x)))
	projection := n.projected
	n.projected = false
	defer func() { n.projected = projection }()
	var path, pen uintptr
	nativeG("GdipCreatePath", 0, uintptr(unsafe.Pointer(&path)))
	defer nativeG("GdipDeletePath", path)
	nativeG("GdipAddPathArc", path, nativeF(float32(x)), nativeF(float32(y)), nativeF(14), nativeF(14), nativeF(-35), nativeF(290))
	nativeG("GdipCreatePen1", uintptr(color), nativeF(1.5), 2, uintptr(unsafe.Pointer(&pen)))
	defer nativeG("GdipDeletePen", pen)
	nativeG("GdipSetPenStartCap", pen, 2)
	nativeG("GdipSetPenEndCap", pen, 2)
	nativeG("GdipDrawPath", n.graphics, pen, path)
	n.line(x+11, y+1, x+14, y+4, color, 1.5)
	n.line(x+14, y+4, x+10, y+5, color, 1.5)
}

// drawSenjaMark renders the signature Senja sunset badge in Fluent geometry.
func (n *nativeGlassPanel) drawSenjaMark(x, y int) {
	x = int(n.projectX(float32(x)))
	projection := n.projected
	n.projected = false
	defer func() { n.projected = projection }()
	n.round(x, y, 28, 28, 7, 0xffd97706, false)
	n.round(x, y, 28, 28, 7, 0x38ffffff, true)
	n.round(x+6, y+8, 16, 6, 3, 0xffffedd5, false)
	n.line(x+6, y+18, x+22, y+18, 0xfffed7aa, 1.7)
	n.line(x+9, y+22, x+19, y+22, 0xfffdba74, 1.5)
}

func (n *nativeGlassPanel) drawFluentDot(x, y, size int, color uint32) {
	x = int(n.projectX(float32(x)))
	projection := n.projected
	n.projected = false
	defer func() { n.projected = projection }()
	var brush uintptr
	nativeG("GdipCreateSolidFill", uintptr(color), uintptr(unsafe.Pointer(&brush)))
	nativeG("GdipFillEllipse", n.graphics, brush, nativeF(float32(x)), nativeF(float32(y)), nativeF(float32(size)), nativeF(float32(size)))
	nativeG("GdipDeleteBrush", brush)
}

// drawProgressWell renders a crisp Windows 11 ProgressBar track and value bar.
func (n *nativeGlassPanel) drawProgressWell(x, y, w, h int, fraction float64, barColor uint32) {
	t := n.tokens()
	n.round(x, y, w, h, h/2, t.well, false)
	clamped := max(0., min(1., fraction))
	if clamped > 0 {
		fillW := float32(float64(w) * clamped)
		if fillW < float32(h) {
			fillW = float32(h)
		}
		r := float32(h) / 2
		n.roundFloat(float32(x), float32(y), fillW, float32(h), min(r, fillW/2), barColor, false, 0)
	}
}

func lamoraFontFamily() uintptr {
	var family uintptr
	nativeG("GdipCreateFontFamilyFromName", uintptr(unsafe.Pointer(utf16ptr("Segoe UI Variable Text"))), 0, uintptr(unsafe.Pointer(&family)))
	if family == 0 {
		nativeG("GdipCreateFontFamilyFromName", uintptr(unsafe.Pointer(utf16ptr("Segoe UI"))), 0, uintptr(unsafe.Pointer(&family)))
	}
	return family
}
