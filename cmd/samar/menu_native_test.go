//go:build windows

package main

import (
	"fmt"
	"math"
	"runtime"
	"testing"
	"unsafe"
)

// Check rendered alpha rather than path coordinates: a broken connection or
// clipped arc must not leave a gap anywhere around the panel's perimeter.
func TestNativeOutlineRasterIsContinuous(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var token uintptr
	input := struct {
		Version            uint32
		Debug              uintptr
		Background, Codecs int32
	}{Version: 1}
	if s := nativeG("GdiplusStartup", uintptr(unsafe.Pointer(&token)), uintptr(unsafe.Pointer(&input)), 0); s != 0 {
		t.Fatalf("GDI+ startup: %d", s)
	}
	defer nativeG("GdiplusShutdown", token)
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			w, h := int(float32(nativePanelWidth)*scale), int(float32(nativePanelHeight)*scale)
			pixels := make([]uint32, w*h)
			n := &nativeGlassPanel{motionChecked: true}
			if s := nativeG("GdipCreateBitmapFromScan0", uintptr(w), uintptr(h), uintptr(w*4), 0x000e200b, uintptr(unsafe.Pointer(&pixels[0])), uintptr(unsafe.Pointer(&n.image))); s != 0 {
				t.Fatalf("bitmap: %d", s)
			}
			defer nativeG("GdipDisposeImage", n.image)
			nativeG("GdipGetImageGraphicsContext", n.image, uintptr(unsafe.Pointer(&n.graphics)))
			defer nativeG("GdipDeleteGraphics", n.graphics)
			nativeG("GdipSetSmoothingMode", n.graphics, 4)
			nativeG("GdipScaleWorldTransform", n.graphics, nativeF(scale), nativeF(scale), 0)
			n.roundFloat(1, 1, nativePanelWidth-3, nativePanelHeight-3, nativePanelRadius-1, 0x60ffffff, true, 1.25)
			nativeG("GdipFlush", n.graphics, 1)
			check := func(x, y float64) {
				px, py := int(math.Round(x*float64(scale))), int(math.Round(y*float64(scale)))
				var coverage uint32
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						if xx, yy := px+dx, py+dy; xx >= 0 && xx < w && yy >= 0 && yy < h {
							coverage = max(coverage, pixels[yy*w+xx]>>24)
						}
					}
				}
				if coverage < 24 {
					t.Fatalf("outline gap at %.2f,%.2f: alpha=%d", x, y, coverage)
				}
			}
			for x := float64(nativePanelRadius); x <= float64(nativePanelWidth-nativePanelRadius-1); x++ {
				check(x, 1)
				check(x, float64(nativePanelHeight-2))
			}
			for y := float64(nativePanelRadius); y <= float64(nativePanelHeight-nativePanelRadius-1); y++ {
				check(1, y)
				check(float64(nativePanelWidth-2), y)
			}
			r := float64(nativePanelRadius - 1)
			for i, c := range [][2]float64{{r + 1, r + 1}, {float64(nativePanelWidth-2) - r, r + 1}, {float64(nativePanelWidth-2) - r, float64(nativePanelHeight-2) - r}, {r + 1, float64(nativePanelHeight-2) - r}} {
				for a := 0; a <= 90; a++ {
					theta := float64(180+i*90+a) * math.Pi / 180
					check(c[0]+r*math.Cos(theta), c[1]+r*math.Sin(theta))
				}
			}
			if pixels[0] != 0 || pixels[w-1] != 0 || pixels[(h-1)*w] != 0 || pixels[w*h-1] != 0 {
				t.Fatal("outer corners must remain transparent")
			}
			// Decorative press transforms are disabled; drawing must remain in
			// the authored bounds at every DPI without jitter or delayed feedback.
			nativeG("GdipGraphicsClear", n.graphics, 0)
			n.presses[6].value = 1
			b := nativeControlBoxes[6]
			saved := n.beginPress(6)
			n.round(b[0], b[1], b[2], b[3], 8, 0xffffffff, false)
			n.endPress(saved)
			nativeG("GdipFlush", n.graphics, 1)
			minX, minY, maxX, maxY := w, h, 0, 0
			for y := 0; y < h; y++ {
				for x := 0; x < w; x++ {
					if pixels[y*w+x]>>24 > 127 {
						minX = min(minX, x)
						minY = min(minY, y)
						maxX = max(maxX, x)
						maxY = max(maxY, y)
					}
				}
			}
			if float64(maxX-minX) > float64(b[2])*float64(scale)+2 || float64(maxY-minY) > float64(b[3])*float64(scale)+2 {
				t.Fatalf("button stretched outside authored bounds: %d,%d .. %d,%d", minX, minY, maxX, maxY)
			}
			runtime.KeepAlive(pixels)
		})
	}
}

func TestNativeMenuHitTargetsExcludeCardGaps(t *testing.T) {
	n := nativeGlassPanel{activePage: pageTaskbar}
	for _, p := range [][2]int{{368, 150}, {200, 224}, {-2, 200}, {0, 0}} {
		if id := n.controlAt(nativeSidebar+p[0], nativeTitleBarHeight+p[1]); id >= 0 {
			t.Fatalf("gap %v invoked %d", p, id)
		}
	}
	for _, p := range []struct {
		x, y int
		c    uint32
	}{{100, 150, 100}, {500, 150, 101}, {100, 300, 102}, {500, 300, 103}, {720, -40, 140}} {
		id := n.controlAt(nativeSidebar+p.x, nativeTitleBarHeight+p.y)
		if id < 0 || nativeControlCommands[id] != p.c {
			t.Fatalf("control at %d,%d: id=%d != %d", p.x, p.y, id, p.c)
		}
	}
}

func TestTaskbarPlateStartsInsideSelectedCard(t *testing.T) {
	n := nativeGlassPanel{state: cssState{Style: 4}}
	n.ensureTaskbarPlate()
	if n.plateX != 378 || n.plateY != 234 {
		t.Fatalf("style 4 plate starts at %.0f,%.0f", n.plateX, n.plateY)
	}

	n.plateX, n.plateY = 92, 149
	n.ensureTaskbarPlate()
	if n.plateX != 92 || n.plateY != 149 {
		t.Fatal("active plate animation must not be reset")
	}
}

func TestNativeStateQueueHonorsRapidReversalAfterAcknowledgement(t *testing.T) {
	actual := cssState{Style: 1, Rounded: true, Startup: true}
	desired := actual
	desired.Rounded = false
	if nativeStateCommand(actual, desired) != cmdRounded {
		t.Fatal("first toggle missing")
	}
	// User reverses while the first engine command is in flight.
	desired.Rounded = true
	actual.Rounded = false
	if nativeStateCommand(actual, desired) != cmdRounded {
		t.Fatal("reversal was lost after acknowledgement")
	}
	actual.Rounded = true
	if nativeStateCommand(actual, desired) != 0 {
		t.Fatal("settled state must not keep toggling")
	}
	desired.Style = 4
	desired.Startup = false
	if nativeStateCommand(actual, desired) != cmdStyleSolid {
		t.Fatal("latest mode not prioritized")
	}
	actual.Style = 4
	if nativeStateCommand(actual, desired) != cmdStartup {
		t.Fatal("queued startup change lost")
	}
}
