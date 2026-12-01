//go:build windows

package main

import (
	"samar/internal/mic"
	"testing"
)

func testContentX(logical int) int {
	return nativeSidebar + logical
}

func testContentY(logical int) int {
	return nativeTitleBarHeight + logical
}

func TestPanelIsCenteredInMonitorWorkArea(t *testing.T) {
	got := centeredPanelBounds(rect{0, 0, 1920, 1040}, nativePanelWidth, nativePanelHeight)
	want := rect{473, 242, 1447, 798}
	if got != want {
		t.Fatalf("centered bounds = %+v, want %+v", got, want)
	}
}

func TestPanelKeepsBalancedDesktopProportions(t *testing.T) {
	if got := float64(nativePanelWidth) / float64(nativePanelHeight); got < 1.7 || got > 1.8 {
		t.Fatalf("panel aspect ratio %.2f; want a 1.70-1.80 window", got)
	}
	if nativePanelWidth != 974 || nativePanelHeight != 556 {
		t.Fatalf("panel = %dx%d; want 974x556", nativePanelWidth, nativePanelHeight)
	}
}

func TestPanelUsesOneToOneNativeGeometry(t *testing.T) {
	if nativePanelWidth != nativeSidebar+nativeContentWidth {
		t.Fatalf("panel width = %d; want %d", nativePanelWidth, nativeSidebar+nativeContentWidth)
	}
	n := nativeGlassPanel{projected: true}
	if got := n.projectX(400); got != 400 {
		t.Fatalf("content x projected to %.0f; want native 1:1 coordinate 400", got)
	}
	if got := n.logicalPointerX(nativeSidebar + 400); got != 400 {
		t.Fatalf("pointer inverse = %d; want 400", got)
	}
	if got := n.logicalPointerY(nativeTitleBarHeight + 120); got != 120 {
		t.Fatalf("content pointer y = %d; want 120 below title bar", got)
	}
}

func TestTitleBarKeepsSearchAndWindowControlsSeparated(t *testing.T) {
	minimize, _, close := titleBarWindowControlBounds()
	if minimize != [4]int{858, 22, 44, 36} || close != [4]int{910, 22, 44, 36} {
		t.Fatalf("window controls = %v %v; want right-aligned 44x36 controls", minimize, close)
	}
}

func TestFixedSizeControlsDoNotStretchWithContentProjection(t *testing.T) {
	n := nativeGlassPanel{projected: true}
	x, width := n.fixedHorizontalBounds(400, 40)
	if x != 400 || width != 40 {
		t.Fatalf("fixed control bounds = %.0f, %.0f; want 400, 40", x, width)
	}
}

func TestTaskbarSecondaryControlsUseCompactColumns(t *testing.T) {
	for _, i := range []int{4, 5, 9} {
		if width := nativeControlBoxes[i][2]; width < 300 {
			t.Fatalf("setting %d width = %d; want >= 300", i, width)
		}
	}
	for _, i := range []int{6, 7} {
		if width := nativeControlBoxes[i][2]; width < 200 {
			t.Fatalf("action %d width = %d; want >= 200", i, width)
		}
	}
}

func TestStandaloneSystemDestinationIsRemoved(t *testing.T) {
	n := nativeGlassPanel{}
	n.syncSidebarBoxes()
	if nativeControlBoxes[38] != [4]int{} || n.controlEnabled(38) {
		t.Fatal("removed System destination remains reachable")
	}
	if nativeSidebar != 212 || nativeTitleBarHeight != 84 {
		t.Fatalf("shell rail/title = %d/%d; want 212/84", nativeSidebar, nativeTitleBarHeight)
	}
	if nativeControlBoxes[10] != [4]int{-176, 24, 152, 42} || nativeControlBoxes[11] != [4]int{-176, 74, 152, 42} || nativeControlBoxes[48] != [4]int{-176, 124, 152, 42} {
		t.Fatalf("labeled navigation geometry mismatch: %v %v %v", nativeControlBoxes[10], nativeControlBoxes[11], nativeControlBoxes[48])
	}
}

func TestWidePanelHitTargetsMatchDrawing(t *testing.T) {
	old := menuDPI
	defer func() { menuDPI = old }()
	for _, dpi := range []int32{96, 120, 144, 192} {
		menuDPI = dpi
		n := nativeGlassPanel{w: menuPx(nativePanelWidth), micPage: true}
		n.mic.devices = []mic.Device{{Name: "Fixture microphone"}}
		n.layoutMicControls()
		n.projected = true
		for _, i := range []int{48, 50, 51, 65} {
			b := nativeControlBoxes[i]
			x := n.sidebarWidth() + int(n.projectX(float32(b[0])+float32(b[2])/2))
			y := nativeTitleBarHeight + b[1] + b[3]/2
			if got := n.controlAt(x, y); got != i {
				t.Fatalf("dpi %d control %d mapped to %d", dpi, i, got)
			}
		}
	}
}
