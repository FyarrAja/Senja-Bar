//go:build windows

package main

import (
	"math"
	"time"
)

var cubeLoaderMatrix = [5]string{
	"00100",
	"01110",
	"10101",
	"11011",
	"01110",
}

func (n *nativeGlassPanel) resourceLoaderVisible() bool {
	return n.resourcePage && n.resources.loading && !n.closing
}

func (n *nativeGlassPanel) syncResourceLoader() {
	if n.hwnd == 0 {
		return
	}
	if n.resourceLoaderVisible() {
		user32.NewProc("SetTimer").Call(n.hwnd, 0x4c44, 33, 0)
	} else {
		user32.NewProc("KillTimer").Call(n.hwnd, 0x4c44)
	}
}

func (n *nativeGlassPanel) resourceLoaderCenter() (float32, float32) {
	return float32(resourceListX + resourceListWidth/2), float32(resourceRowY + 2*resourceRowHeight)
}

// drawResourceCubeLoader renders the 5x5 AbstractCubeIsometricLoader in GDI+.
func (n *nativeGlassPanel) drawResourceCubeLoader(ink uint32) {
	centerX, centerY := n.resourceLoaderCenter()
	projection := n.projected
	n.projected = false
	defer func() { n.projected = projection }()

	const dotSize = float32(5.5)
	const gap = float32(4.0)
	const step = dotSize + gap
	const speed = 1.2

	elapsed := time.Since(n.resources.loadingStarted).Seconds()
	gridW := float32(5)*dotSize + float32(4)*gap
	startX := centerX - gridW/2
	startY := centerY - gridW/2 - 10
	baseRGB := ink & 0x00ffffff

	for r := 0; r < 5; r++ {
		for c := 0; c < 5; c++ {
			active := cubeLoaderMatrix[r][c] == '1'
			delay := float64(r*5+c) * 0.04
			phase := math.Mod(elapsed-delay, speed) / speed
			if phase < 0 {
				phase += 1
			}

			var opacity, scale float64
			if active {
				// dot-orbit keyframes: 0->0.2 (0.15->1.0, 0.8->1.2), 0.2->0.6 (1.0->0.35, 1.2->0.95), 0.6->1.0 (0.35->0.15, 0.95->0.8)
				if phase < 0.2 {
					f := phase / 0.2
					opacity = 0.15 + f*(1.0-0.15)
					scale = 0.8 + f*(1.2-0.8)
				} else if phase < 0.6 {
					f := (phase - 0.2) / 0.4
					opacity = 1.0 + f*(0.35-1.0)
					scale = 1.2 + f*(0.95-1.2)
				} else {
					f := (phase - 0.6) / 0.4
					opacity = 0.35 + f*(0.15-0.35)
					scale = 0.95 + f*(0.8-0.95)
				}
			} else {
				// dot-idle keyframes: 0.08 <-> 0.22, scale 0.75 <-> 0.9
				s := 0.5 - 0.5*math.Cos(phase*2*math.Pi)
				opacity = 0.08 + s*(0.22-0.08)
				scale = 0.75 + s*(0.9-0.75)
			}

			a := uint32(math.Round(max(0, min(1, opacity)) * 255))
			sz := dotSize * float32(scale)
			cx := startX + float32(c)*step + dotSize/2
			cy := startY + float32(r)*step + dotSize/2
			n.roundFloat(cx-sz/2, cy-sz/2, sz, sz, sz/2, baseRGB|(a<<24), false, 0)
		}
	}
	n.drawText("Memuat aplikasi…", resourceListX, int(startY+gridW)+10, resourceListWidth, 22, 11, true, ink, true)
}
