//go:build windows

package main

import (
	"fmt"
	"time"
	"unsafe"
)

type systemMetricPoint struct {
	ramPct float64
	cpuPct float64
}

func (n *nativeGlassPanel) recordSystemMetric() {
	if !n.system.loaded || n.system.snapshot.Error != "" {
		return
	}
	d := n.system.snapshot
	ramPct := 0.0
	if d.RAMTotalGB > 0 {
		ramPct = ((d.RAMTotalGB - d.RAMFreeGB) / d.RAMTotalGB) * 100
	}
	ramPct = max(0., min(100., ramPct))
	cpuPct := max(0., min(100., d.CPULoad))

	if len(n.systemHistory) == 0 || time.Since(n.systemHistoryAt) >= 1200*time.Millisecond {
		n.systemHistory = append(n.systemHistory, systemMetricPoint{ramPct: ramPct, cpuPct: cpuPct})
		if len(n.systemHistory) > 20 {
			n.systemHistory = n.systemHistory[len(n.systemHistory)-20:]
		}
		n.systemHistoryAt = time.Now()
	}
}

func (n *nativeGlassPanel) drawRealtimeAnalyticsCard(ink, muted, card, edge uint32) {
	t := n.tokens()
	n.recordSystemMetric()

	// Placed cleanly below Aturan otomatis (y=82..332) with 8px gap.
	x, y, w, h := 470, 340, 244, 100
	n.drawFluentCard(x, y, w, h, 12, card, edge)

	n.round(x+14, y+13, 7, 7, 4, 0xff4ade80, false)
	n.text("Live", x+26, y+8, 36, 18, 10, true, t.ink2)

	ramVal, cpuVal, ramUsed, ramTot := 0.0, 0.0, 0.0, 0.0
	if n.system.loaded && n.system.snapshot.Error == "" {
		d := n.system.snapshot
		ramTot = d.RAMTotalGB
		ramUsed = d.RAMTotalGB - d.RAMFreeGB
		if ramTot > 0 {
			ramVal = (ramUsed / ramTot) * 100
		}
		cpuVal = d.CPULoad
	}
	statsText := fmt.Sprintf("CPU %.0f%% · RAM %.1f/%.0f GB", cpuVal, ramUsed, ramTot)
	n.drawText(statsText, x+60, y+8, w-72, 18, 10, true, ink, false, true)

	// Plot area
	gx, gy, gw, gh := x+14, y+30, w-28, h-42
	n.round(gx, gy, gw, gh, 8, t.well, false)
	for _, frac := range []float64{0.33, 0.66} {
		ly := gy + int(float64(gh)*frac)
		n.line(gx+4, ly, gx+gw-4, ly, 0x16ffffff, 1)
	}

	pts := n.systemHistory
	if len(pts) < 2 {
		pts = []systemMetricPoint{{ramPct: ramVal, cpuPct: cpuVal}, {ramPct: ramVal, cpuPct: cpuVal}}
	}
	// Auto-scale CPU min/max so real-time fluctuations look crisp & alive.
	minCPU, maxCPU := pts[0].cpuPct, pts[0].cpuPct
	for _, p := range pts {
		if p.cpuPct < minCPU {
			minCPU = p.cpuPct
		}
		if p.cpuPct > maxCPU {
			maxCPU = p.cpuPct
		}
	}
	span := max(14.0, (maxCPU-minCPU)+8.0)
	baseCPU := max(0.0, minCPU-4.0)

	pxAt := func(i int) float32 {
		if len(pts) <= 1 {
			return float32(gx + 4)
		}
		return float32(gx+4) + float32(i)*float32(gw-8)/float32(len(pts)-1)
	}
	pyCPU := func(cpu float64) float32 {
		norm := max(0.06, min(0.94, (cpu-baseCPU)/span))
		return float32(gy+gh-4) - float32(norm)*float32(gh-8)
	}

	// Liquid-glass area fill under CPU curve
	var areaPath uintptr
	nativeG("GdipCreatePath", 0, uintptr(unsafe.Pointer(&areaPath)))
	for i := 0; i < len(pts)-1; i++ {
		nativeG("GdipAddPathLine", areaPath, nativeF(pxAt(i)), nativeF(pyCPU(pts[i].cpuPct)), nativeF(pxAt(i+1)), nativeF(pyCPU(pts[i+1].cpuPct)))
	}
	bottomY := float32(gy + gh - 2)
	nativeG("GdipAddPathLine", areaPath, nativeF(pxAt(len(pts)-1)), nativeF(pyCPU(pts[len(pts)-1].cpuPct)), nativeF(pxAt(len(pts)-1)), nativeF(bottomY))
	nativeG("GdipAddPathLine", areaPath, nativeF(pxAt(len(pts)-1)), nativeF(bottomY), nativeF(pxAt(0)), nativeF(bottomY))
	nativeG("GdipClosePathFigure", areaPath)
	var areaBrush uintptr
	nativeG("GdipCreateSolidFill", 0x22ffffff, uintptr(unsafe.Pointer(&areaBrush)))
	nativeG("GdipFillPath", n.graphics, areaBrush, areaPath)
	nativeG("GdipDeleteBrush", areaBrush)
	nativeG("GdipDeletePath", areaPath)

	for i := 0; i < len(pts)-1; i++ {
		n.line(int(pxAt(i)), int(pyCPU(pts[i].cpuPct)), int(pxAt(i+1)), int(pyCPU(pts[i+1].cpuPct)), 0xebffffff, 1.8)
	}
	lx := int(pxAt(len(pts) - 1))
	ly := int(pyCPU(pts[len(pts)-1].cpuPct))
	n.round(lx-3, ly-3, 6, 6, 3, 0xffffffff, false)
}
