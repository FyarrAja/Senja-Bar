//go:build windows

package main

import (
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"
)

func (r *nativeResources) visibleRows() []resourceRow {
	if r.query == "" {
		return r.rows
	}
	return r.filtered
}
func (r *nativeResources) refilter() {
	query := strings.ToLower(strings.TrimSpace(r.query))
	r.filtered = nil
	for _, row := range r.rows {
		if strings.Contains(strings.ToLower(row.name), query) || strings.Contains(strings.ToLower(filepath.Base(row.path)), query) {
			r.filtered = append(r.filtered, row)
		}
	}
	r.offset = min(r.offset, max(0, (len(r.visibleRows())-1)/resourcePageSize*resourcePageSize))
}
func (r *nativeResources) setQuery(query string) {
	text := []rune(query)
	if len(text) > 128 {
		text = text[:128]
	}
	r.query = string(text)
	r.caret = len(text)
	r.selectAll = false
	r.caretVisible = true
	r.offset = 0
	r.refilter()
}
func (r *nativeResources) insertSearch(text string) {
	query := []rune(r.query)
	position := min(max(0, r.caret), len(query))
	if r.selectAll {
		query = nil
		position = 0
	}
	inserted := []rune(text)
	filtered := inserted[:0]
	for _, c := range inserted {
		if c >= 32 && c != 127 && c != '\uFFFD' {
			filtered = append(filtered, c)
		}
	}
	if len(filtered) > 128-len(query) {
		filtered = filtered[:128-len(query)]
	}
	result := append([]rune(nil), query[:position]...)
	result = append(result, filtered...)
	result = append(result, query[position:]...)
	r.setQuery(string(result))
	r.caret = position + len(filtered)
}
func (n *nativeGlassPanel) focusResourceSearch() {
	if !n.resourcePage || n.resources.optionOpen != 0 {
		return
	}
	n.focus = 25
	n.resources.caretVisible = true
	n.resources.caret = len([]rune(n.resources.query))
	user32.NewProc("SetTimer").Call(n.hwnd, 0x5254, 500, 0)
	user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
}
func (n *nativeGlassPanel) resourceSearchKey(key uintptr) bool {
	if !n.resourcePage || n.resources.optionOpen != 0 {
		return false
	}
	ctrl, _, _ := user32.NewProc("GetKeyState").Call(0x11)
	if ctrl&0x8000 != 0 && key == 'F' {
		n.focusResourceSearch()
		n.resources.selectAll = n.resources.query != ""
		return true
	}
	if n.focus != 25 {
		return false
	}
	r := &n.resources
	query := []rune(r.query)
	r.caret = min(max(0, r.caret), len(query))
	handled := true
	switch key {
	case 9:
		return false
	case 27:
		if r.query != "" {
			r.setQuery("")
		} else {
			n.focus = -1
		}
	case 13:
		n.focus = n.nextFocus(25, 1)
	case 0x24:
		r.caret = 0
		r.selectAll = false
	case 0x23:
		r.caret = len(query)
		r.selectAll = false
	case 0x25:
		if r.selectAll {
			r.caret = 0
		} else {
			r.caret = max(0, r.caret-1)
		}
		r.selectAll = false
	case 0x27:
		if r.selectAll {
			r.caret = len(query)
		} else {
			r.caret = min(len(query), r.caret+1)
		}
		r.selectAll = false
	case 0x2e:
		if r.selectAll {
			r.setQuery("")
		} else if r.caret < len(query) {
			position := r.caret
			r.setQuery(string(append(query[:position], query[position+1:]...)))
			r.caret = position
		}
	default:
		if ctrl&0x8000 != 0 {
			switch key {
			case 'A':
				r.selectAll = r.query != ""
			case 'V':
				r.insertSearch(resourceClipboardText())
			default:
				handled = false
			}
		}
	}
	r.caretVisible = true
	user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
	return handled
}
func (n *nativeGlassPanel) resourceSearchChar(char uintptr) bool {
	if !n.resourcePage || n.focus != 25 {
		return false
	}
	r := &n.resources
	if char == 8 {
		if r.selectAll {
			r.setQuery("")
		} else {
			query := []rune(r.query)
			position := min(max(0, r.caret), len(query))
			if position > 0 {
				r.setQuery(string(append(query[:position-1], query[position:]...)))
				r.caret = position - 1
			}
		}
	} else if char >= 32 && char <= utf8.MaxRune && !utf16.IsSurrogate(rune(char)) {
		r.insertSearch(string(rune(char)))
	}
	user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
	return true
}
func resourceClipboardText() string {
	return clipboardText(512)
}

func clipboardText(limit uintptr) string {
	ok, _, _ := user32.NewProc("OpenClipboard").Call(0)
	if ok == 0 {
		return ""
	}
	defer user32.NewProc("CloseClipboard").Call()
	handle, _, _ := user32.NewProc("GetClipboardData").Call(13)
	if handle == 0 {
		return ""
	}
	size, _, _ := kernel32.NewProc("GlobalSize").Call(handle)
	if size < 2 {
		return ""
	}
	ptr, _, _ := kernel32.NewProc("GlobalLock").Call(handle)
	if ptr == 0 {
		return ""
	}
	defer kernel32.NewProc("GlobalUnlock").Call(handle)
	data := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), min(size/2, limit))
	return syscall.UTF16ToString(data)
}
func (n *nativeGlassPanel) drawResourceSearch(ink, muted, card uint32) {
	t := n.tokens()
	r := &n.resources
	focused := n.focus == 25
	b := nativeControlBoxes[25]
	n.round(b[0], b[1], b[2], b[3], 6, t.well, false)
	border := t.line
	if focused {
		border = t.lineStrong
	}
	n.roundFloat(float32(b[0])+.5, float32(b[1])+.5, float32(b[2])-1, float32(b[3])-1, 6, border, true, 1)
	target := 0.0
	if focused {
		target = 1.0
	}
	if n.searchFocusMotion.target != target {
		n.move(&n.searchFocusMotion, target)
	}
	if v := n.searchFocusMotion.value; v > 0.01 {
		uw := float32(b[2]-16) * float32(v)
		ux := float32(b[0]) + (float32(b[2])-uw)/2
		uy := float32(b[1]+b[3]) - 2.5
		n.roundFloat(ux-2, uy-1, uw+4, 3.6, 1.8, scaleAlpha(0x22ffffff, v), false, 0)
		n.roundFloat(ux, uy, uw, 1.6, 0.8, scaleAlpha(0x72ffffff, v), false, 0)
	}
	sx := int(n.projectX(float32(b[0] + 13)))
	projection := n.projected
	n.projected = false
	n.round(sx, b[1]+12, 9, 9, 4, muted, true)
	n.line(sx+8, b[1]+20, sx+12, b[1]+24, muted, 1.4)
	n.projected = projection
	text, color := r.query, ink
	if text == "" && !focused {
		text = n.tr("Cari aplikasi…")
		color = muted
	}
	// Scroll the displayed text to keep the caret visible for long queries.
	runes := []rune(text)
	start := 0
	if focused && r.caret > 62 {
		start = r.caret - 62
	}
	if start > len(runes) {
		start = 0
	}
	text = string(runes[start:])
	if focused && r.selectAll && r.query != "" {
		n.round(b[0]+34, b[1]+8, min(b[2]-80, n.resourceSearchWidth(text)), 20, 2, t.accentSoft, false)
	}
	n.drawText(text, b[0]+34, b[1]+7, b[2]-80, 24, 12, false, color, false, true)
	if focused && r.caretVisible && !r.selectAll {
		before := []rune(r.query)
		position := min(max(0, r.caret), len(before))
		prefix := syscall.StringToUTF16(string(before[min(start, position):position]))
		bounds := nativeFloatRect{0, 0, 2000, 25}
		var measured nativeFloatRect
		nativeG("GdipMeasureString", n.graphics, uintptr(unsafe.Pointer(&prefix[0])), uintptr(len(prefix)-1), n.fonts[24], uintptr(unsafe.Pointer(&bounds)), 0, uintptr(unsafe.Pointer(&measured)), 0, 0)
		width := n.textWidthLogical(int(measured.w) - 3)
		if position == start {
			width = 0
		}
		x := min(b[0]+b[2]-44, b[0]+34+max(0, width))
		n.line(x, b[1]+9, x, b[1]+27, ink, 1)
	}
	if r.query != "" {
		x := b[0] + b[2] - 23
		n.line(x-4, b[1]+15, x+4, b[1]+23, muted, 1.5)
		n.line(x-4, b[1]+23, x+4, b[1]+15, muted, 1.5)
	}
}

func (n *nativeGlassPanel) resourceSearchWidth(text string) int {
	if text == "" {
		return 0
	}
	chars := syscall.StringToUTF16(text)
	bounds := nativeFloatRect{0, 0, 4000, 25}
	var measured nativeFloatRect
	nativeG("GdipMeasureString", n.graphics, uintptr(unsafe.Pointer(&chars[0])), uintptr(len(chars)-1), n.fonts[24], uintptr(unsafe.Pointer(&bounds)), 0, uintptr(unsafe.Pointer(&measured)), 0, 0)
	return n.textWidthLogical(max(1, int(measured.w+.5)-4))
}
