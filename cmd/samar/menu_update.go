//go:build windows

package main

import (
	"fmt"
	"math"
	"samar/internal/updatestate"
	"strings"
	"time"
	"unsafe"
)

func updatePresentation(phase uint32, pending bool, version string) (label, detail string, enabled, mark bool) {
	label = "Pembaruan"
	switch phase {
	case 1:
		detail = "Memeriksa…"
	case 2:
		detail = "Mengunduh…"
	case 3:
		detail = "Memasang…"
	case 4:
		return "Cek update", "v" + strings.TrimPrefix(version, "v") + " · terbaru", true, false
	case 5:
		if pending {
			return "Perbarui", "Coba lagi", true, true
		}
		return "Cek update", "Coba periksa lagi", true, false
	case 7:
		return "Mulai ulang", "Pembaruan siap", true, true
	case 6:
		if pending {
			return "Perbarui", "Versi baru tersedia", true, true
		}
		return "Cek update", "Periksa versi baru", true, false
	default:
		return "Cek update", "Periksa versi baru", true, false
	}
	return label, detail, false, pending
}
func (n *nativeGlassPanel) controlEnabled(i int) bool {
	if i < 0 || i >= len(nativeControlBoxes) {
		return false
	}
	if n.closePromptOpen {
		return i >= 103 && i <= 105
	}
	if n.micPage && n.mic.dropdown != 0 {
		limit := min(5, micDropdownLimit(n.mic.dropdown))
		count := min(limit, len(n.micOptions(n.mic.dropdown))-n.mic.offset)
		return i >= 56 && i < 56+count || i == 62 && n.mic.offset > 0 || i == 63 && n.mic.offset+limit < len(n.micOptions(n.mic.dropdown))
	}
	if n.resourcePage && n.resources.optionOpen != 0 {
		return i >= 30 && i < 30+len(resourceOptionValues(n.resources.optionOpen))
	}
	if i >= 30 && i <= 34 {
		return false
	}
	if i == 8 || i == 10 || i == 11 || i == 48 || (i >= 84 && i <= 88) {
		return true
	}
	page := n.currentPage()
	if page == pageSettings {
		if n.bgGalleryOpen {
			if i == 92 || i == 94 || i == 95 {
				return true
			}
			if i == 93 {
				return !n.bgGalleryFavTab
			}
			items := n.activeGalleryItems()
			if i >= 96 && i <= 99 {
				idx := n.bgGallerySlots[i-96]
				return idx >= 0 && idx < len(items)
			}
			if i >= 100 && i <= 102 {
				return n.bgGallerySelected >= 0 && n.bgGallerySelected < len(items)
			}
			return false
		}
		if n.langDropdownOpen {
			return i == 6 || (i >= 108 && i < 108+len(supportedLanguages))
		}
		return i == 4 || i == 5 || i == 6 || i == 89 || i == 90 || i == 91
	}
	if page == pageAbout {
		return i == 106 || i == 107
	}
	if page == pageUpdate {
		if i == 113 {
			return n.updatePhase != 2 && !n.showReadyPrompt()
		}
		if i == 9 {
			return n.updatePhase != 2
		}
		if i == 7 {
			_, _, enabled, _ := updatePresentation(n.updatePhase, n.updateAvailable, buildVersion)
			return enabled && !n.state.AutoInstall
		}
		return false
	}
	if i >= resourceTrimControl && i < resourceTrimControl+resourcePageSize {
		index := n.resources.offset + i - resourceTrimControl
		rows := n.resources.visibleRows()
		return n.resourcePage && !n.resources.loading && index < len(rows) && rows[index].canTrim(n.resources.config)
	}
	if i == 38 {
		return false
	}
	if i == 72 {
		return false
	}
	if i == 73 {
		return n.micPage && !n.mic.details
	}
	if i >= 74 && i <= 79 {
		return n.micPage && n.mic.headsetTab && !n.mic.details
	}
	if i >= 49 {
		if i == 52 || i == 53 || i == 66 || i == 67 || i == 71 {
			return false
		}
		if n.mic.headsetTab && i != 55 {
			return false
		}
		return n.micPage && (i <= 55 || i >= 64 && i <= 71) && (i != 49 || !n.mic.config.PreviewSample) && (i != 52 || len(n.mic.devices) > 0) && (!n.mic.details || i == 55)
	}
	if n.micPage {
		return false
	}
	if i >= 4 && i <= 9 {
		return false
	}
	if n.resourcePage {
		if i == 37 {
			return true
		}
		if i >= 27 && i <= 36 || i == 24 {
			return false
		}
		if i == 20 || i == 21 {
			return true
		}
		if i == 25 {
			return true
		}
		if i == 26 {
			return n.resources.query != ""
		}
		if i < 12 {
			return false
		}
		if n.resources.loading {
			return false
		}
		if i == 22 {
			return n.resources.config.AllBackground || len(n.resources.config.Paths) > 0
		}
		if i >= 12 && i < 18 {
			index := n.resources.offset + i - 12
			rows := n.resources.visibleRows()
			return i-12 < resourcePageSize && index < len(rows) && resourceAppSelectable(rows[index].path)
		}
		if i == 18 {
			return n.resources.offset > 0
		}
		if i == 19 {
			return n.resources.offset+resourcePageSize < len(n.resources.visibleRows())
		}
		if i == 23 {
			return !n.resources.refreshing
		}
		return true
	}
	if i >= 12 {
		return false
	}
	if !n.preview && n.parent == 0 && n.localResources != nil {
		return false
	}
	if ((i >= 4 && i <= 6 || i == 9) && n.updatePhase == 2) || ((i == 4 || i == 5 || i == 9) && n.showReadyPrompt()) {
		return false
	}
	if i == 7 && n.state.AutoInstall && n.updatePhase == updatestate.Ready {
		return false
	}
	if i != 7 {
		return true
	}
	_, _, enabled, _ := updatePresentation(n.updatePhase, n.updateAvailable, buildVersion)
	return enabled
}

// Three small pulses draw attention once, then leave a static readable badge.
func updateNoticeScale(start, now time.Time) (float64, bool) {
	if !nativeMotionEnabled {
		return 1, false
	}
	if start.IsZero() {
		return 1, false
	}
	t := now.Sub(start)
	if t < 0 || t >= 1800*time.Millisecond {
		return 1, false
	}
	pulse := math.Sin(math.Pi * float64(t) / float64(600*time.Millisecond))
	return 1 + .08*pulse*pulse, true
}

func (n *nativeGlassPanel) drawUpdateNotice(now time.Time, x, y int) {
	t := n.tokens()
	scale, _ := updateNoticeScale(n.noticeStarted, now)
	// Keep the badge at the button's top-left, with clearance
	// from the settings group. Text and fill scale together.
	var saved uint32
	nativeG("GdipSaveGraphics", n.graphics, uintptr(unsafe.Pointer(&saved)))
	cx, cy := float32(x+22), float32(y+9)
	nativeG("GdipTranslateWorldTransform", n.graphics, nativeF(cx), nativeF(cy), 0)
	nativeG("GdipScaleWorldTransform", n.graphics, nativeF(float32(scale)), nativeF(float32(scale)), 0)
	nativeG("GdipTranslateWorldTransform", n.graphics, nativeF(-cx), nativeF(-cy), 0)
	n.round(x, y, 44, 18, 9, t.dangerSolid, false)
	n.drawText("Baru", x, y, 44, 18, 10, true, 0xffffffff, true)
	nativeG("GdipRestoreGraphics", n.graphics, uintptr(saved))
}

// Finite interpolation shares the existing menu ticker; no idle animation loop.
type nativeDownloadMotion struct {
	value, from, to float64
	started         time.Time
}

func (m *nativeDownloadMotion) target(to float64, now time.Time) {
	if !nativeMotionEnabled {
		m.value = max(m.value, min(1, to))
		m.from, m.to, m.started = m.value, m.value, time.Time{}
		return
	}
	m.advance(now)
	m.from, m.to, m.started = m.value, max(m.value, min(1, to)), now
}
func (m *nativeDownloadMotion) advance(now time.Time) bool {
	if m.value == m.to {
		return false
	}
	t := min(1., max(0., float64(now.Sub(m.started))/float64(160*time.Millisecond)))
	m.value = m.from + (m.to-m.from)*(1-math.Pow(1-t, 3))
	if t >= 1 {
		m.value = m.to
		return false
	}
	return true
}

func (n *nativeGlassPanel) downloadStats(now time.Time) updatestate.Download {
	elapsed := time.Duration(0)
	if !n.downloadStarted.IsZero() {
		elapsed = now.Sub(n.downloadStarted)
	}
	return updatestate.ReadDownload(n.updateProgress, elapsed)
}
func downloadCopy(d updatestate.Download) (amount, speed, eta string) {
	amount = fmt.Sprintf("%.2f / -- MB", float64(d.Done)/1e6)
	if d.Total > 0 {
		amount = fmt.Sprintf("%.2f / %.2f MB", float64(d.Done)/1e6, float64(d.Total)/1e6)
	}
	speed = "-- MB/s"
	if rate := d.BytesPerSecond(); rate > 0 {
		speed = fmt.Sprintf("%.2f MB/s", rate/1e6)
	}
	eta = "Menghitung..."
	if remaining, ok := d.Remaining(); ok {
		seconds := int(remaining / time.Second)
		if seconds >= 3600 {
			eta = fmt.Sprintf("Sisa %dj %dm", seconds/3600, seconds%3600/60)
		} else if seconds >= 60 {
			eta = fmt.Sprintf("Sisa %dm %dd", seconds/60, seconds%60)
		} else {
			eta = fmt.Sprintf("Sisa %d dtk", seconds)
		}
	}
	if d.Total <= 0 {
		eta = "Waktu belum diketahui"
	}
	return
}
func (n *nativeGlassPanel) drawDownload(ink, muted, card uint32) {
	t := n.tokens()
	d := n.downloadStats(time.Now())
	amount, speed, eta := downloadCopy(d)
	n.drawFluentCard(24, 174, 690, 236, 12, card, t.line)
	n.text(n.tr("Mengunduh update"), 48, 198, 460, 27, 16, true, ink)
	percent := "--"
	if d.Percent() >= 0 {
		percent = fmt.Sprintf("%d%%", d.Percent())
	}
	n.drawText(percent, 594, 192, 96, 40, 26, true, t.accentText, true)
	n.text(amount, 48, 248, 640, 27, 15, true, ink)
	val := 0.0
	if d.Percent() >= 0 {
		val = n.downloadMotion.value
	}
	n.drawProgressWell(48, 290, 642, 7, val, t.accent)
	n.text(n.tr("Kecepatan"), 48, 326, 280, 20, 11, false, muted)
	n.text(n.tr("Sisa waktu"), 380, 326, 280, 20, 11, false, muted)
	n.text(speed, 48, 352, 280, 25, 13, true, ink)
	eta = strings.TrimPrefix(eta, "Sisa ")
	if d.Total <= 0 {
		eta = "Belum diketahui"
	}
	n.text(eta, 380, 352, 280, 25, 13, true, ink)
}

func (n *nativeGlassPanel) showReadyPrompt() bool {
	return n.updatePhase == updatestate.Ready && !n.readyDismissed && !n.state.AutoInstall
}
func (n *nativeGlassPanel) drawReady(ink, muted, card uint32) {
	t := n.tokens()
	n.drawFluentCard(24, 174, 690, 236, 12, card, t.line)
	n.text(n.tr("Pembaruan siap diterapkan"), 48, 200, 640, 30, 17, true, ink)
	n.text(n.tr("Mulai ulang Senja untuk menggunakan versi terbaru."), 48, 244, 640, 23, 12, false, ink)
	n.text(n.tr("Windows tetap berjalan dan preferensi tidak berubah."), 48, 272, 640, 23, 12, false, muted)
	saved := n.beginPress(6)
	n.drawFluentCard(48, 344, 310, 42, 8, t.well, t.lineStrong)
	n.drawText(n.tr("Nanti"), 48, 344, 310, 42, 12, true, ink, true)
	n.endPress(saved)
	saved = n.beginPress(7)
	n.drawFluentCard(380, 344, 310, 42, 8, t.accentSoft, t.lineStrong)
	n.drawText(n.tr("Mulai ulang Senja"), 380, 344, 310, 42, 12, true, ink, true)
	n.endPress(saved)
}
