//go:build windows

package main

import (
	"fmt"
	"samar/internal/mic"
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
		return []string{"Natural", "Headset jernih", "Bass", "Cewe Kecil", "Banana"}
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
		return []string{"IEM Jernih · anti-borax", "Fokus Suara · Jelas", "Halus & Hangat", "Natural"}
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
		if n.mic.config.VoiceEffect == "cewe" {
			return 3
		}
		if n.mic.config.VoiceEffect == "banana" {
			return 4
		}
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
	n.move(&m.reveal, 1)
	n.focus = 56 + max(0, selected-m.offset)
	n.layoutMicDropdown()
}
func (n *nativeGlassPanel) closeMicDropdown() {
	m := &n.mic
	if m.dropdown == 0 {
		return
	}
	m.closingDropdown = m.dropdown
	m.dropdown = 0
	n.move(&m.reveal, 0)
	n.focus = -1
	user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
}
func (n *nativeGlassPanel) micDropdownGridCols(kind int) int {
	switch kind {
	case 5:
		return 2
	case 2, 3, 4, 7, 9, 10, 11:
		return 3
	default:
		return 1
	}
}

func (n *nativeGlassPanel) micDropdownBox(kind int) (int, int, int, int) {
	cols := n.micDropdownGridCols(kind)
	opts := n.micOptions(kind)
	if cols > 1 {
		count := min(6, len(opts))
		rows := (count + cols - 1) / cols
		w := 366
		if cols == 3 {
			w = 330
		}
		h := rows*36 + 14
		x, y := 24, 344
		switch kind {
		case 5, 3, 4, 2, 7:
			x = 126
			y = 444 - h
		case 9, 10, 11:
			x = 384
			y = 444 - h
		}
		return x, y, w, h
	}
	limit := min(4, micDropdownLimit(kind))
	if n.mic.offset > max(0, len(opts)-limit) {
		n.mic.offset = max(0, len(opts)-limit)
	}
	count := min(limit, len(opts)-n.mic.offset)
	height := count*micDropdownStep(kind) + 12
	if len(opts) > limit {
		height += 32
	}
	x, w, pillY, pillH := 42, 340, 128, 36
	if kind == 8 {
		x, w, pillY, pillH = 42, 360, 200, 34
	}
	y := pillY + pillH + 6
	if y+height > 448 {
		y = max(12, pillY-height-6)
	}
	return x, y, w, height
}
func (n *nativeGlassPanel) micDropdownGeometry(kind int) (int, int, int) {
	_, y, _, height := n.micDropdownBox(kind)
	if n.micDropdownGridCols(kind) > 1 {
		return y, height, min(6, len(n.micOptions(kind)))
	}
	limit := min(4, micDropdownLimit(kind))
	count := min(limit, len(n.micOptions(kind))-n.mic.offset)
	return y, height, count
}
func (n *nativeGlassPanel) layoutMicDropdown() {
	if n.mic.dropdown == 0 {
		return
	}
	x, y, w, _ := n.micDropdownBox(n.mic.dropdown)
	cols := n.micDropdownGridCols(n.mic.dropdown)
	if cols > 1 {
		count := min(6, len(n.micOptions(n.mic.dropdown)))
		gap := 6
		cellW := (w - 14 - (cols-1)*gap) / cols
		for i := 0; i < 6; i++ {
			nativeControlBoxes[56+i] = [4]int{}
			if i < count {
				c, r := i%cols, i/cols
				nativeControlBoxes[56+i] = [4]int{x + 7 + c*(cellW+gap), y + 7 + r*36, cellW, 30}
			}
		}
		nativeControlBoxes[62], nativeControlBoxes[63] = [4]int{}, [4]int{}
		return
	}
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
				m.config.VoiceEffect = ""
			case 1:
				m.config.Deep = false
				m.config.HeadsetAuto = true
				m.config.VoiceEffect = ""
			case 2:
				m.config.Deep = true
				m.config.HeadsetAuto = false
				m.config.VoiceEffect = ""
			case 3:
				m.config.Deep = false
				m.config.HeadsetAuto = false
				m.config.VoiceEffect = "cewe"
			case 4:
				m.config.Deep = false
				m.config.HeadsetAuto = false
				m.config.VoiceEffect = "banana"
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
	v := m.reveal.value
	if kind == 0 || v <= .01 {
		m.closingDropdown = 0
		return
	}
	x, y, w, height := n.micDropdownBox(kind)
	dy := int((1 - v) * 8)
	y -= dy
	_, _, count := n.micDropdownGeometry(kind)
	var saved uint32
	// Lightweight slide+fade animation with zero extra bitmap allocation.
	saved = n.beginPress(-1)
	background, edge, selection := scaleAlpha(0xe6202026, v), scaleAlpha(t.lineStrong, v), scaleAlpha(t.accentSoft, v)
	n.drawFluentCard(x, y, w, height, 12, background, edge)
	options := n.micOptions(kind)
	selected := n.micSelected(kind)
	cols := n.micDropdownGridCols(kind)
	if cols > 1 {
		for i := 0; i < count; i++ {
			b := nativeControlBoxes[56+i]
			pillBg, pillEdge := t.well, t.line
			if i == selected || (n.keyboardFocus && n.focus == 56+i) {
				pillBg, pillEdge = t.accentSoft, t.lineStrong
			}
			n.drawFluentCard(b[0], b[1]-dy, b[2], b[3], 8, scaleAlpha(pillBg, v), scaleAlpha(pillEdge, v))
			n.drawText(options[i], b[0]+8, b[1]-dy, b[2]-16, b[3], 10, i == selected, scaleAlpha(ink, v), true)
		}
		n.endPress(saved)
		return
	}
	for i := 0; i < count; i++ {
		index := m.offset + i
		step := micDropdownStep(kind)
		top := y + 6 + i*step
		pillBg, pillEdge := t.well, t.line
		if index == selected || n.keyboardFocus && n.focus == 56+i {
			pillBg, pillEdge = selection, edge
		}
		n.drawFluentCard(x+6, top+2, w-12, step-4, 8, scaleAlpha(pillBg, v), scaleAlpha(pillEdge, v))
		textX, textW := x+16, w-44
		if kind == 1 || kind == 8 {
			n.drawDeviceIcon(mic.DeviceKind(options[index], kind == 1), x+16, top+8, scaleAlpha(muted, v))
			textX, textW = x+42, w-70
		}
		if kind == 5 {
			n.drawPresetIcon(index, x+16, top+11, scaleAlpha(muted, v))
			n.text(options[index], x+44, top+3, w-66, 21, 12, true, scaleAlpha(ink, v))
			n.text(mic.Presets[index].Detail, x+44, top+23, w-66, 17, 10, false, scaleAlpha(muted, v))
		} else {
			n.drawText(options[index], textX, top+8, textW, 22, 11, index == selected, scaleAlpha(ink, v), false, true)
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
