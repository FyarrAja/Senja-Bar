//go:build windows

package main

import (
	"fmt"
	"samar/internal/mic"
	"time"
)

var micGains = []int{50, 75, 100, 125, 150}
var micGates = []int{-50, -44, -38, -32, -26}
var micMonitorVolumes = []int{25, 50, 70, 85, 100}
var headsetModes = []string{"jernih", "voice", "warm", "natural"}
var headsetStrengths = []int{50, 75, 90, 100}
var headsetVolumes = []int{75, 85, 100, 115, 130}

func micDropdownLimit(kind int) int {
	if kind == 5 {
		return 7
	}
	return 6
}
func micDropdownStep(kind int) int {
	if kind == 5 {
		return 44
	}
	return 36
}
func (n *nativeGlassPanel) monitorChoices() []int {
	if n.mic.config.Monitor {
		return []int{25, 35, 50}
	}
	return micMonitorVolumes
}

func (n *nativeGlassPanel) micOptions(kind int) []string {
	switch kind {
	case 1:
		out := make([]string, len(n.mic.devices))
		for i, d := range n.mic.devices {
			out[i] = d.Name
		}
		return out
	case 2:
		return []string{"Natural", "Headset jernih", "Bass"}
	case 3:
		return []string{"50%", "75%", "100% · standar", "125%", "150%"}
	case 4:
		return []string{"−50 dB · lebih sensitif", "−44 dB", "−38 dB · seimbang", "−32 dB", "−26 dB · redam lebih kuat"}
	case 5:
		out := make([]string, len(mic.Presets))
		for i, p := range mic.Presets {
			out[i] = p.Name
		}
		return out
	case 7:
		var values []string
		for _, v := range n.monitorChoices() {
			values = append(values, fmt.Sprintf("%d%%", v))
		}
		return values
	case 8:
		out := make([]string, len(n.mic.headsetOuts))
		for i, d := range n.mic.headsetOuts {
			out[i] = d.Name
		}
		return out
	case 9:
		return []string{"IEM Jernih · anti-borax", "Fokus Suara · Discord", "Halus & Hangat", "Natural"}
	case 10:
		return []string{"50% · ringan", "75% · seimbang", "90% · kuat", "100% · maksimal"}
	case 11:
		return []string{"75%", "85%", "100% · penuh", "115%", "130%"}
	}
	return nil
}
func (n *nativeGlassPanel) micSelected(kind int) int {
	switch kind {
	case 1:
		for i, d := range n.mic.devices {
			if d.Name == n.mic.config.Input {
				return i
			}
		}
	case 2:
		if n.mic.config.Deep {
			return 2
		}
		if n.mic.config.HeadsetAuto {
			return 1
		}
		return 0
	case 3:
		for i, v := range micGains {
			if v == n.mic.config.InputGain {
				return i
			}
		}
	case 4:
		for i, v := range micGates {
			if v == n.mic.config.Gate {
				return i
			}
		}
	case 5:
		return mic.PresetIndex(n.mic.config)
	case 7:
		for i, v := range n.monitorChoices() {
			if v == n.mic.config.MonitorVolume {
				return i
			}
		}
	case 8:
		for i, d := range n.mic.headsetOuts {
			if d.Name == n.mic.headset.Target {
				return i
			}
		}
	case 9:
		for i, v := range headsetModes {
			if v == n.mic.headset.Mode {
				return i
			}
		}
	case 10:
		for i, v := range headsetStrengths {
			if v == n.mic.headset.Strength {
				return i
			}
		}
	case 11:
		for i, v := range headsetVolumes {
			if v == n.mic.headset.Volume {
				return i
			}
		}
	}
	return -1
}
func (n *nativeGlassPanel) openMicDropdown(kind int) {
	m := &n.mic
	if len(n.micOptions(kind)) == 0 {
		m.message = "Mic belum ditemukan · sambungkan lalu buka pilihan input"
		return
	}
	m.dropdown, m.closingDropdown, m.offset = kind, 0, 0
	selected := n.micSelected(kind)
	if selected >= 6 && kind != 5 {
		m.offset = selected / 6 * 6
	}
	m.reveal.set(1, time.Now(), true)
	n.focus = 56 + max(0, selected-m.offset)
	n.layoutMicDropdown()
}
func (n *nativeGlassPanel) closeMicDropdown() {
	m := &n.mic
	m.closingDropdown, m.dropdown = 0, 0
	m.reveal.set(0, time.Now(), true)
	n.focus = -1
	user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
}
func (n *nativeGlassPanel) micDropdownBox(kind int) (int, int, int, int) {
	limit := min(4, micDropdownLimit(kind))
	opts := n.micOptions(kind)
	if n.mic.offset > max(0, len(opts)-limit) {
		n.mic.offset = max(0, len(opts)-limit)
	}
	count := min(limit, len(opts)-n.mic.offset)
	height := count*micDropdownStep(kind) + 12
	if len(opts) > limit {
		height += 32
	}
	// Anchor each dropdown strictly below its trigger pill (or above if near bottom) so it never covers the trigger.
	x, w, pillY, pillH := 204, 240, 260, 30
	switch kind {
	case 1:
		x, w, pillY, pillH = 42, 340, 128, 36
	case 8:
		x, w, pillY, pillH = 42, 360, 200, 34
	case 5: // Preset suara
		x, w, pillY, pillH = 204, 260, 252, 28
	case 3: // Level input
		x, w, pillY, pillH = 204, 210, 288, 28
	case 4: // Gate ucapan
		x, w, pillY, pillH = 204, 210, 324, 28
	case 2: // Karakter suara (mic)
		x, w, pillY, pillH = 204, 210, 360, 28
	case 7: // Volume dengar
		x, w, pillY, pillH = 204, 210, 396, 28
	case 9: // Karakter suara (headset)
		x, w, pillY, pillH = 486, 210, 294, 28
	case 10: // Kekuatan filter
		x, w, pillY, pillH = 486, 210, 328, 28
	case 11: // Volume output
		x, w, pillY, pillH = 486, 210, 362, 28
	}
	y := pillY + pillH + 6
	if y+height > 448 {
		above := pillY - height - 6
		if above >= 12 {
			y = above
		} else {
			y = max(12, 448-height)
		}
	}
	return x, y, w, height
}
func (n *nativeGlassPanel) micDropdownGeometry(kind int) (int, int, int) {
	_, y, _, height := n.micDropdownBox(kind)
	limit := min(4, micDropdownLimit(kind))
	count := min(limit, len(n.micOptions(kind))-n.mic.offset)
	return y, height, count
}
func (n *nativeGlassPanel) layoutMicDropdown() {
	if n.mic.dropdown == 0 {
		return
	}
	x, y, w, _ := n.micDropdownBox(n.mic.dropdown)
	_, _, count := n.micDropdownGeometry(n.mic.dropdown)
	step := micDropdownStep(n.mic.dropdown)
	for i := 0; i < 6; i++ {
		if i < count {
			nativeControlBoxes[56+i] = [4]int{x + 4, y + 6 + i*step, w - 8, step}
		} else {
			nativeControlBoxes[56+i] = [4]int{}
		}
	}
	limit := min(5, micDropdownLimit(n.mic.dropdown))
	if len(n.micOptions(n.mic.dropdown)) > limit {
		half := (w - 16) / 2
		nativeControlBoxes[62] = [4]int{x + 6, y + 6 + count*step, half, 28}
		nativeControlBoxes[63] = [4]int{x + 10 + half, y + 6 + count*step, half, 28}
	} else {
		nativeControlBoxes[62] = [4]int{}
		nativeControlBoxes[63] = [4]int{}
	}
}
func (n *nativeGlassPanel) selectMicOption(row int) {
	m := &n.mic
	if m.dropdown == 0 {
		return
	}
	if row >= 6 {
		limit := min(5, micDropdownLimit(m.dropdown))
		delta := -limit
		if row == 7 {
			delta = limit
		}
		m.offset = max(0, min(max(0, len(n.micOptions(m.dropdown))-limit), m.offset+delta))
		n.focus = 56
		n.layoutMicDropdown()
	} else {
		index := m.offset + row
		if index >= len(n.micOptions(m.dropdown)) {
			return
		}
		switch m.dropdown {
		case 1:
			m.config.Input = m.devices[index].Name
		case 2:
			switch index {
			case 0:
				m.config.Deep = false
				m.config.HeadsetAuto = false
			case 1:
				m.config.Deep = false
				m.config.HeadsetAuto = true
			case 2:
				m.config.Deep = true
			}
		case 3:
			m.config.InputGain = micGains[index]
		case 4:
			m.config.Gate = micGates[index]
			m.config.SmartVoice = false
		case 5:
			m.config = mic.ApplyPreset(m.config, index)
		case 7:
			m.config.MonitorVolume = n.monitorChoices()[index]
		case 8:
			m.headset.Target = m.headsetOuts[index].Name
		case 9:
			m.headset.Mode = headsetModes[index]
		case 10:
			m.headset.Strength = headsetStrengths[index]
		case 11:
			m.headset.Volume = headsetVolumes[index]
		}
		if m.dropdown >= 8 {
			if err := mic.SaveHeadset(m.headset); err != nil {
				m.headsetMsg = fmt.Sprint(err)
			}
		} else if err := mic.Save(m.config); err != nil {
			m.message = fmt.Sprint(err)
		} else if !n.preview && m.dropdown == 1 && !mic.ReadStatus().Active && mic.AutoRouteAvailable() {
			if err := mic.EnsureAutoRoute(); err != nil {
				m.message = err.Error()
			}
		}
		n.closeMicDropdown()
	}
	user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
}
func (n *nativeGlassPanel) drawMicDropdown(ink, muted uint32) {
	t := n.tokens()
	m := &n.mic
	kind := m.dropdown
	if kind == 0 {
		kind = m.closingDropdown
	}
	if kind == 0 || m.reveal.value < .01 {
		return
	}
	x, y, w, height := n.micDropdownBox(kind)
	_, _, count := n.micDropdownGeometry(kind)
	var saved uint32
	// Render crisp dropdown directly without squishy/bounce scale or clip distortion.
	saved = n.beginPress(-1)
	background, edge, selection := uint32(0xf4222224), t.lineStrong, t.accentSoft
	n.round(x-2, y-2, w+4, height+4, 10, 0x44000000, false)
	n.drawFluentCard(x, y, w, height, 10, background, edge)
	options := n.micOptions(kind)
	selected := n.micSelected(kind)
	for i := 0; i < count; i++ {
		index := m.offset + i
		step := micDropdownStep(kind)
		top := y + 6 + i*step
		if index == selected || n.keyboardFocus && n.focus == 56+i {
			n.round(x+5, top+1, w-10, step-2, 6, selection, false)
		}
		if index == selected {
			n.roundFloat(float32(x+7), float32(top+8), 3, float32(step-16), 1.5, t.accent, false, 0)
		}
		textX, textW := x+16, w-44
		if kind == 1 || kind == 8 {
			n.drawDeviceIcon(mic.DeviceKind(options[index], kind == 1), x+14, top+8, muted)
			textX, textW = x+40, w-68
		}
		if kind == 5 {
			n.drawPresetIcon(index, x+14, top+11, muted)
			n.text(options[index], x+42, top+3, w-64, 21, 12, true, ink)
			n.text(mic.Presets[index].Detail, x+42, top+23, w-64, 17, 10, false, muted)
		} else {
			n.drawText(options[index], textX, top+8, textW, 22, 11, index == selected, ink, false, true)
		}
		if index == selected {
			cy := top + step/2
			n.line(x+w-24, cy, x+w-21, cy+3, t.accentText, 1.6)
			n.line(x+w-21, cy+3, x+w-15, cy-4, t.accentText, 1.6)
		}
	}
	limit := min(5, micDropdownLimit(kind))
	if len(options) > limit {
		previousColor, nextColor := muted, muted
		if m.offset == 0 {
			previousColor = t.lineStrong
		}
		if m.offset+limit >= len(options) {
			nextColor = t.lineStrong
		}
		step := micDropdownStep(kind)
		half := (w - 16) / 2
		n.drawText("‹ Sebelum", x+6, y+6+count*step, half, 28, 10, true, previousColor, true)
		n.drawText("Berikut ›", x+10+half, y+6+count*step, half, 28, 10, true, nextColor, true)
	}
	n.endPress(saved)
}
