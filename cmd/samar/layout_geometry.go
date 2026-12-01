//go:build windows

package main

// Geometry is authored and rendered in the same native coordinate space.
// Keeping the content grid 1:1 avoids stretched controls and expensive inverse
// transforms during input and animation.
const (
	nativeTitleBarHeight = 84
	nativeContentWidth   = 762
	nativePanelWidth     = nativeSidebar + nativeContentWidth
	nativePanelHeight    = 556
)

func (n *nativeGlassPanel) wide() bool        { return n.w == menuPx(nativePanelWidth) }
func (n *nativeGlassPanel) sidebarWidth() int { return nativeSidebar }
func (n *nativeGlassPanel) projectX(x float32) float32 {
	return x
}

// fixedHorizontalBounds keeps compact controls in their authored native bounds.
func (n *nativeGlassPanel) fixedHorizontalBounds(x, width float32) (float32, float32) {
	return n.projectX(x), width
}
func (n *nativeGlassPanel) logicalPointerX(x int) int {
	return x - n.sidebarWidth()
}
func (n *nativeGlassPanel) logicalPointerY(y int) int {
	return y - nativeTitleBarHeight
}
func (n *nativeGlassPanel) textWidthLogical(x int) int {
	return x
}

func centeredPanelBounds(work rect, width, height int32) rect {
	x := work.left + (work.right-work.left-width)/2
	y := work.top + (work.bottom-work.top-height)/2
	return rect{x, y, x + width, y + height}
}

func titleBarSearchBounds() [4]int {
	return [4]int{(nativePanelWidth - 300) / 2, 9, 300, 30}
}

func titleBarWindowControlBounds() ([4]int, [4]int, [4]int) {
	return [4]int{nativePanelWidth - 116, 22, 44, 36},
		[4]int{0, 0, 0, 0},
		[4]int{nativePanelWidth - 64, 22, 44, 36}
}
