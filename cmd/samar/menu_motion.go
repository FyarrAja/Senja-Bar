//go:build windows

package main

import (
	"math"
	"time"
)

const nativeMotionEnabled = true

// Analytic critical damping preserves velocity on interruption and is frame-rate independent.
type nativeMotion struct {
	value, velocity, target float64
	last                    time.Time
	ready                   bool
}

func (m *nativeMotion) set(target float64, now time.Time, snap bool) {
	if !m.ready || snap {
		m.value, m.velocity, m.ready = target, 0, true
	}
	m.target = target
	if m.last.IsZero() {
		m.last = now
	}
}
func (m *nativeMotion) advance(now time.Time, frequency float64) bool {
	if !m.ready {
		return false
	}
	dt := max(0., now.Sub(m.last).Seconds())
	m.last = now
	x := m.value - m.target
	decay := math.Exp(-frequency * dt)
	c := m.velocity + frequency*x
	m.value = m.target + (x+c*dt)*decay
	m.velocity = (m.velocity - frequency*c*dt) * decay
	if math.Abs(m.value-m.target) < .015 && math.Abs(m.velocity) < .1 {
		m.value = m.target
		m.velocity = 0
		return false
	}
	return true
}
func (n *nativeGlassPanel) reduceMotion() bool {
	return !nativeMotionEnabled
}
func (n *nativeGlassPanel) move(m *nativeMotion, target float64) {
	if m.ready && m.target == target {
		return
	}
	now := time.Now()
	if m.ready {
		m.advance(now, 28)
	}
	m.set(target, now, n.reduceMotion())
	if m.value != target {
		n.ensureAnimationTicker()
	}
}
func scaleAlpha(argb uint32, v float64) uint32 {
	if v >= 1 {
		return argb
	}
	if v <= 0 {
		return argb & 0x00ffffff
	}
	a := uint32(float64(argb>>24) * v)
	return (a << 24) | (argb & 0x00ffffff)
}

func (n *nativeGlassPanel) advanceMotion(now time.Time) bool {
	active := n.navMotion.advance(now, 16)
	active = n.pageReveal.advance(now, 14) || active
	active = n.tabMotion.advance(now, 30) || active
	active = n.mic.reveal.advance(now, 22) || active
	if n.mic.dropdown == 0 && n.mic.reveal.value <= 0.01 {
		n.mic.closingDropdown = 0
	}
	active = n.mic.monitorMotion.advance(now, 32) || active
	active = n.bgGalleryScroll.advance(now, 14) || active
	active = n.resourceScroll.advance(now, 14) || active
	active = n.aboutScroll.advance(now, 14) || active
	active = n.closePromptMotion.advance(now, 18) || active
	active = n.langDropdownMotion.advance(now, 20) || active
	active = n.scopeDropdownMotion.advance(now, 20) || active
	active = n.searchFocusMotion.advance(now, 20) || active
	for i := range n.hovers {
		active = n.hovers[i].advance(now, 22) || active
	}
	return active
}

func (n *nativeGlassPanel) updateHover(index int) {
	for i := range n.hovers {
		target := 0.
		if i == index {
			target = 1
		}
		if !n.hovers[i].ready {
			n.hovers[i].set(0, time.Now(), true)
		}
		n.move(&n.hovers[i], target)
	}
}
func (n *nativeGlassPanel) drawHover() {
	t := n.tokens()
	alphaMax := 30.
	borderMax := 52.
	rgb := uint32(0x00ffffff)
	if !t.dark {
		alphaMax = 14.
		borderMax = 28.
		rgb = 0x00000000
	}
	for i := range n.hovers {
		if i == 4 || i == 5 || i == 9 || i == 20 || i == 21 || i == 54 || i == 70 || i == 79 {
			continue
		}
		if !n.controlEnabled(i) || n.hovers[i].value < .02 {
			continue
		}
		b := nativeControlBoxes[i]
		r := min(10, b[3]/2)
		if b[3] >= 70 {
			r = 12
		}
		color := uint32(alphaMax*n.hovers[i].value)<<24 | rgb
		borderColor := uint32(borderMax*n.hovers[i].value)<<24 | rgb
		n.round(b[0], b[1], b[2], b[3], r, color, false)
		n.round(b[0], b[1], b[2], b[3], r, borderColor, true)
	}
}
