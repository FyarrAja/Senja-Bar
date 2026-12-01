//go:build windows

package main

import (
	"math"
	"time"
	"unsafe"
)

const (
	pageTaskbar   = 0
	pageResources = 1
	pageMic       = 2
	pageHeadset   = 3
	pageSettings  = 4
	pageAbout     = 5
	pageUpdate    = 6

	cmdHeadsetPage  = 119
	cmdSettingsPage = 120
	cmdAboutPage    = 121
	cmdUpdatePage   = 122
	cmdMinimizeWin  = 123
	cmdPickBg       = 124
	cmdClearBg      = 125
	cmdOnlineBg       = 126
	cmdGalleryBack    = 127
	cmdGalleryRefresh = 128
	cmdGalleryTabAll  = 129
	cmdGalleryTabFav  = 134
	cmdGalleryCard0   = 135
	cmdGalleryApply   = 145
	cmdGallerySave    = 146
	cmdGalleryFav     = 147
	cmdCloseBg        = 148
	cmdCloseAll       = 149
	cmdCloseCancel    = 150
	cmdOpenGithub     = 151
	cmdOpenProfile    = 152
	cmdLangDropdown   = 153
	cmdSimUpdate      = 154
	cmdLangPick0      = 160
)

const nativeControlCount = 116

var nativeControlBoxes = [nativeControlCount][4]int{{24, 86, 336, 130}, {378, 86, 336, 130}, {24, 234, 336, 130}, {378, 234, 336, 130}, {24, 168, 690, 68}, {24, 86, 690, 68}, {24, 250, 690, 56}, {24, 168, 690, 68}, {nativeContentWidth - 64, 22 - nativeTitleBarHeight, 44, 36}, {24, 86, 690, 68}, {-176, 24, 152, 42}, {-176, 74, 152, 42}, {24, 218, 432, 32}, {24, 250, 432, 32}, {24, 282, 432, 32}, {24, 314, 432, 32}, {24, 346, 432, 32}, {24, 378, 432, 32}, {24, 354, 84, 26}, {372, 354, 84, 26}, {24, 344, 432, 44}, {24, 388, 432, 44}, {24, 396, 292, 44}, {328, 396, 128, 44}, {348, 456, 108, 34}, {24, 180, 432, 29}, {426, 180, 30, 29}}
var nativeControlCommands = [nativeControlCount]uint32{cmdStyleGlass, cmdStyleAcrylic, cmdStyleClear, cmdStyleSolid, cmdRounded, cmdStartup, cmdRefresh, cmdCheckUpdates, cmdExit, cmdAutoInstall, cmdTaskbarPage, cmdResources, 300, 301, 302, 303, 304, 305, 306, 307, 308, 309, 310, 311, 312, 313, 314}
var nativeFocusOrder = []int{10, 11, 48, 0, 1, 2, 3, 4, 5, 9, 6, 7, 37, 25, 26, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 35, 27, 28, 29, 36, 22, 23, 24, 30, 31, 32, 33, 34, 8}

func (n *nativeGlassPanel) nextFocus(current, delta int) int {
	order := nativeFocusOrder[:]
	if n.micPage {
		order = []int{10, 11, 48, 73, 54, 69, 49, 65, 64, 50, 51, 68, 70, 55, 8}
		if n.mic.headsetTab {
			order = []int{10, 11, 48, 73, 55, 74, 75, 76, 77, 78, 79, 8}
		}
	}
	if n.micPage && n.mic.dropdown != 0 {
		order = []int{56, 57, 58, 59, 60, 61, 62, 63}
	}
	if n.resourcePage && n.resources.optionOpen == 0 {
		order = []int{10, 11, 48, 20, 21, 37, 25, 26, 12, 80, 13, 81, 14, 82, 15, 83, 18, 19, 22, 23, 8}
	}
	pos := -1
	for i, v := range order {
		if v == current {
			pos = i
			break
		}
	}
	if pos < 0 && delta < 0 {
		pos = 0
	}
	for i := 0; i < len(order); i++ {
		pos = (pos + delta + len(order)) % len(order)
		v := order[pos]
		if n.controlEnabled(v) {
			return v
		}
	}
	return -1
}

type nativePress struct {
	value, from, to float64
	started         time.Time
	releasePending  bool
}

func (p *nativePress) target(to float64, now time.Time) {
	if p.to == to && !p.releasePending {
		return
	}
	p.from, p.to, p.started, p.releasePending = p.value, to, now, false
}
func (p *nativePress) release(now time.Time, clicked bool) {
	// Very short clicks still complete the downstroke. Commands do not wait
	// for the visual pulse, and reversal never jumps to an artificial peak.
	if clicked && p.to == 1 && p.value < .85 {
		p.releasePending = true
		return
	}
	p.target(0, now)
}
func (p *nativePress) advance(now time.Time) bool {
	if p.value == p.to && !p.releasePending {
		return false
	}
	d := 70 * time.Millisecond
	if p.to == 0 {
		d = 180 * time.Millisecond
	}
	t := min(1., max(0., float64(now.Sub(p.started))/float64(d)))
	p.value = p.from + (p.to-p.from)*(1-math.Pow(1-t, 3))
	if t >= 1 {
		p.value = p.to
		if p.releasePending {
			p.target(0, now)
			return true
		}
		return false
	}
	return true
}
func nativeControlAt(x, y int) int {
	for i, b := range nativeControlBoxes {
		if i >= 12 {
			break
		}
		if x >= b[0] && x < b[0]+b[2] && y >= b[1] && y < b[1]+b[3] {
			return i
		}
	}
	return -1
}
func (n *nativeGlassPanel) pressControl(i int) {
	if i < 0 || i >= len(n.presses) || n.closing || !n.controlEnabled(i) {
		return
	}
	if n.presses[i].to == 1 && !n.presses[i].releasePending {
		return
	}
	if n.reduceMotion() {
		n.presses[i] = nativePress{}
		return
	}
	n.presses[i].target(1, time.Now())
	n.ensureAnimationTicker()
}
func (n *nativeGlassPanel) releaseControl(i int, clicked bool) {
	if i < 0 || i >= len(n.presses) {
		return
	}
	if n.reduceMotion() {
		n.presses[i] = nativePress{}
		return
	}
	if n.presses[i].to == 0 && !n.presses[i].releasePending {
		return
	}
	n.presses[i].release(time.Now(), clicked)
	n.ensureAnimationTicker()
}
func (n *nativeGlassPanel) beginPress(i int) uint32 {
	if i < 0 || i >= len(nativeControlBoxes) {
		return n.beginPressAt(i, 0, 0)
	}
	b := nativeControlBoxes[i]
	return n.beginPressAt(i, float32(b[0])+float32(b[2])/2, float32(b[1])+float32(b[3])/2)
}
func (n *nativeGlassPanel) beginPressAt(i int, cx, cy float32) uint32 {
	var saved uint32
	nativeG("GdipSaveGraphics", n.graphics, uintptr(unsafe.Pointer(&saved)))
	return saved
}
func (n *nativeGlassPanel) endPress(saved uint32) {
	nativeG("GdipRestoreGraphics", n.graphics, uintptr(saved))
}

func nativeSwitchTrack(position float64, light ...bool) uint32 {
	t := max(0., min(1., position/17))
	off, on := uint32(0xff555b66), uint32(0xff4388ff)
	if len(light) > 0 && light[0] {
		off, on = 0xff8792a5, 0xff286be0
	}
	var color uint32
	for shift := uint(0); shift < 32; shift += 8 {
		a, b := float64(off>>shift&255), float64(on>>shift&255)
		color |= uint32(a+(b-a)*t+.5) << shift
	}
	return color
}
