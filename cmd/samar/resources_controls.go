//go:build windows

package main

import (
	"fmt"
	"time"
)

func resourceOptionValues(command uint32) []int {
	switch command {
	case 320:
		return []int{1, 0}
	}
	return nil
}
func (n *nativeGlassPanel) openResourceOptions(command uint32) {
	n.layoutResourceControls()
	n.resources.optionOpen = command
	n.move(&n.scopeDropdownMotion, 1)
	values := resourceOptionValues(command)
	for i := range values {
		nativeControlBoxes[30+i] = [4]int{38, 156 + i*44, 210, 44}
		nativeControlCommands[30+i] = 330 + uint32(i)
	}
	n.focus = 30
	selected := 0
	if n.resources.config.AllBackground {
		selected = 1
	}
	for i, value := range values {
		if value == selected {
			n.focus = 30 + i
			break
		}
	}
	user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
}
func (n *nativeGlassPanel) layoutResourceControls() {
	nativeControlBoxes[20] = [4]int{470 + 244 - 64, 120 + 10, 52, 32}
	nativeControlBoxes[21] = [4]int{470 + 244 - 64, 228 + 10, 52, 32}
	nativeControlBoxes[37] = [4]int{38, 120, 180, 32}
	nativeControlBoxes[25] = [4]int{228, 120, 214, 32}
	nativeControlBoxes[26] = [4]int{412, 120, 30, 32}
	for i := 0; i < resourcePageSize; i++ {
		y := resourceRowY + i*resourceRowHeight
		nativeControlBoxes[12+i] = [4]int{30, y, 308, resourceRowHeight}
		nativeControlBoxes[resourceTrimControl+i] = [4]int{344, y + 6, 68, 26}
	}
	nativeControlBoxes[18] = [4]int{}
	nativeControlBoxes[19] = [4]int{}
	nativeControlBoxes[22] = [4]int{24, resourceActionY, 126, 36}
	nativeControlBoxes[23] = [4]int{160, resourceActionY, 104, 36}
}

func init() {
	nativeControlCommands[37] = 320
	for i := 0; i < resourcePageSize; i++ {
		nativeControlCommands[resourceTrimControl+i] = 340 + uint32(i)
	}
}
func (n *nativeGlassPanel) resourceControlIcon(cpu bool, x, y int, color uint32) {
	x = int(n.projectX(float32(x)))
	projection := n.projected
	n.projected = false
	defer func() { n.projected = projection }()
	if cpu {
		n.round(x+3, y+3, 14, 14, 3, color, true)
		n.round(x+7, y+7, 6, 6, 1, color, true)
		for k := 0; k < 3; k++ {
			p := 6 + k*4
			n.line(x+p, y, x+p, y+2, color, 1)
			n.line(x+p, y+18, x+p, y+20, color, 1)
			n.line(x, y+p, x+2, y+p, color, 1)
			n.line(x+18, y+p, x+20, y+p, color, 1)
		}
	} else {
		n.round(x, y+4, 20, 12, 3, color, true)
		for k := 0; k < 3; k++ {
			n.round(x+3+k*5, y+7, 3, 5, 1, color, false)
			n.line(x+4+k*5, y+17, x+4+k*5, y+20, color, 1)
		}
	}
}
func (n *nativeGlassPanel) drawBalancedControls(ink, muted, group uint32) {
	t := n.tokens()
	c := n.resources.config
	n.drawFluentCard(470, 82, 244, 256, 12, group, t.line)
	n.text(n.tr("Aturan otomatis"), 486, 94, 210, 20, 13, true, ink)
	n.line(486, 120, 698, 120, t.line, 1)
	details := []string{n.tr("Adaptif 200–600 MiB sesuai beban RAM"), fmt.Sprintf("EcoQoS setelah idle %d menit", int(c.IdleWait()/time.Minute))}
	for j, label := range []string{n.tr("Balanced RAM"), n.tr("Hemat CPU")} {
		x, y, w := 470, 120+j*108, 244
		if j == 1 {
			n.line(x+16, y, x+w-16, y, t.line, 1)
		}
		n.drawText(label, x+16, y+16, w-80, 20, 12, true, ink, false, true)
		n.drawText(details[j], x+16, y+44, w-32, 18, 10, false, muted, false, true)
		saved := n.beginPress(20 + j)
		n.drawFluentSwitch(x+w-56, y+16, n.switches[3+j])
		n.endPress(saved)
	}
}
func (n *nativeGlassPanel) drawResourceControls(ink, muted uint32) {
	t := n.tokens()
	saved := n.beginPress(22)
	b := nativeControlBoxes[22]
	n.round(b[0], b[1], b[2], b[3], 8, t.accentSoft, false)
	n.round(b[0], b[1], b[2], b[3], 8, 0x78ffffff, true)
	n.drawText(n.tr("Trim sekarang"), b[0], b[1], b[2], b[3], 12, true, t.ink, true)
	n.endPress(saved)
	saved = n.beginPress(23)
	b = nativeControlBoxes[23]
	n.drawFluentCard(b[0], b[1], b[2], b[3], 8, t.subtle, t.lineStrong)
	n.drawText(n.tr("Muat ulang"), b[0], b[1], b[2], b[3], 12, true, ink, true)
	n.endPress(saved)
	n.drawResourceOptions(ink, muted)
}

func (n *nativeGlassPanel) drawResourceScope(ink, muted, card uint32) {
	t := n.tokens()
	saved := n.beginPress(37)
	b := nativeControlBoxes[37]
	n.drawFluentCard(b[0], b[1], b[2], b[3], 6, t.subtle, t.lineStrong)
	label := n.tr("Pilih aplikasi")
	if n.resources.config.AllBackground {
		label = n.tr("Semua aplikasi")
	}
	n.drawText(label, b[0]+12, b[1]+7, b[2]-32, b[3]-12, 11, true, ink, false, true)
	n.drawFluentChevron(b[0]+b[2]-16, b[1]+b[3]/2, true, muted)
	n.endPress(saved)
}
func (n *nativeGlassPanel) drawResourceOptions(ink, muted uint32) {
	v := n.scopeDropdownMotion.value
	if n.resources.optionOpen != 320 && v <= 0.01 {
		return
	}
	t := n.tokens()
	dy := int((1 - v) * 8)
	gx, gy, gw, gh := 36, 156-dy, 404, 42
	n.drawFluentCard(gx, gy, gw, gh, 10, scaleAlpha(t.card, v), scaleAlpha(t.lineStrong, v))
	selected := 0
	if n.resources.config.AllBackground {
		selected = 1
	}
	nativeControlBoxes[30] = [4]int{gx + 6, gy + 5, 192, 32}
	nativeControlBoxes[31] = [4]int{gx + 206, gy + 5, 192, 32}
	for i, label := range []string{n.tr("Pilih aplikasi"), n.tr("Semua aplikasi")} {
		b := nativeControlBoxes[30+i]
		bg, bd := t.well, t.line
		if i == selected || (n.keyboardFocus && n.focus == 30+i) {
			bg, bd = t.accentSoft, t.lineStrong
		}
		n.drawFluentCard(b[0], b[1], b[2], b[3], 8, scaleAlpha(bg, v), scaleAlpha(bd, v))
		n.drawText(label, b[0], b[1], b[2], b[3], 10, i == selected, scaleAlpha(ink, v), true)
	}
}

func (n *nativeGlassPanel) drawScopeIcon(all bool, x, y int, color uint32) {
	x = int(n.projectX(float32(x)))
	projection := n.projected
	n.projected = false
	defer func() { n.projected = projection }()
	if all {
		for i := 0; i < 4; i++ {
			n.round(x+(i%2)*9, y+(i/2)*9, 6, 6, 2, color, true)
		}
	} else {
		for i := 0; i < 3; i++ {
			n.round(x, y+i*6, 3, 3, 1, color, true)
			n.line(x+7, y+1+i*6, x+16, y+1+i*6, color, 1.2)
		}
	}
}
func (n *nativeGlassPanel) drawScopeChoices(x, y, width, selected int, ink, muted, highlight uint32) {
	t := n.tokens()
	brand := t.accentText
	for i, value := range []int{1, 0} {
		yy := y + 6 + i*48
		saved := n.beginPress(30 + i)
		chosen := value == selected
		focused := n.keyboardFocus && n.focus == 30+i
		if chosen || focused {
			n.round(x+5, yy, width-10, 48, 7, highlight, false)
		}
		iconInk := muted
		if chosen {
			iconInk = brand
		}
		n.drawScopeIcon(value == 1, x+16, yy+16, iconInk)
		label, detail := "Pilih aplikasi", "Tentukan aplikasi sendiri"
		if value == 1 {
			label, detail = "Semua aplikasi latar", "Aplikasi yang memenuhi syarat"
		}
		n.drawText(label, x+44, yy+5, width-86, 23, 13, true, ink, false, true)
		n.drawText(detail, x+44, yy+25, width-86, 18, 10, false, muted, false, true)
		ring := t.lineStrong
		if chosen || focused {
			ring = t.accent
		}
		rx := int(n.projectX(float32(x + width - 29)))
		projection := n.projected
		n.projected = false
		n.round(rx, yy+18, 12, 12, 6, ring, true)
		if chosen {
			n.round(rx+3, yy+21, 6, 6, 3, t.accent, false)
		}
		n.projected = projection
		n.endPress(saved)
	}
}
