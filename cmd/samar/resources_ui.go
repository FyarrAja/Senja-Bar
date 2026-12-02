//go:build windows

package main

import (
	"fmt"
	"path/filepath"
	"samar/internal/resources"
	"sort"
	"strings"
	"sync"
	"time"
	"unsafe"
)

const cmdResources = 115
const cmdTaskbarPage = 116
const wmResources = wmApp + 75
const wmResourcesApp = wmApp + 82
const resourceTrimControl = 80

var resourceManager *resources.Manager

func (n *nativeGlassPanel) resourceStatus() string {
	if n.preview {
		return "Mode preview; trim tidak dijalankan."
	}
	if n.resources.message != "" {
		return n.resources.message
	}
	return "Centang aplikasi yang boleh ditrim. Game, audio, dan aplikasi aktif dilindungi."
}

const nativeSidebar = 212
const resourcePageSize = 4

const (
	resourceListX      = 24
	resourceListWidth  = 430
	resourceListY      = 82
	resourceListHeight = 256
	resourceRowY       = 180
	resourceRowHeight  = 38
	resourcePagerY     = 352
	resourceActionY    = 352
)

type resourceRow struct {
	path, name, status string
	memory             uint64
	trimmableMemory    uint64
	pid                uint32
	created            uint64
	icon               uintptr
}

func (r resourceRow) canTrim(c resources.Config) bool {
	return r.pid != 0 && r.created != 0 && c.Selected(r.path)
}

type resourceScan struct {
	rows    []resourceRow
	catalog []resources.InstalledApp
	err     error
}
type nativeResources struct {
	mu                      sync.Mutex
	closed                  bool
	icons                   map[string]uintptr
	config                  resources.Config
	rows                    []resourceRow
	filtered                []resourceRow
	query                   string
	caret                   int
	selectAll, caretVisible bool
	offset                  int
	loading                 bool
	refreshing              bool
	loadingStarted          time.Time
	results                 chan resourceScan
	message                 string
	lastTrim                string
	updated                 time.Time
	loaded                  bool
	optionOpen              uint32
	catalog                 []resources.InstalledApp
	catalogLoaded           bool
}

func (n *nativeGlassPanel) controlAt(x, y int) int {
	if n.micPage {
		n.layoutMicControls()
	}
	if n.resourcePage {
		n.layoutResourceControls()
	}
	x = n.logicalPointerX(x)
	y = n.logicalPointerY(y)
	if n.closePromptOpen {
		for i := 103; i <= 105; i++ {
			cb := nativeControlBoxes[i]
			if x >= cb[0] && x < cb[0]+cb[2] && y >= cb[1] && y < cb[1]+cb[3] {
				return i
			}
		}
		return -1
	}
	if n.micPage && n.mic.dropdown != 0 {
		for i := 56; i <= 63; i++ {
			b := nativeControlBoxes[i]
			if n.controlEnabled(i) && x >= b[0] && x < b[0]+b[2] && y >= b[1] && y < b[1]+b[3] {
				return i
			}
		}
		return -1
	}
	b := nativeControlBoxes[26]
	if n.resourcePage && n.controlEnabled(26) && x >= b[0] && x < b[0]+b[2] && y >= b[1] && y < b[1]+b[3] {
		return 26
	}
	if n.currentPage() == pageSettings && n.langDropdownOpen {
		b6 := nativeControlBoxes[6]
		if n.controlEnabled(6) && x >= b6[0] && x < b6[0]+b6[2] && y >= b6[1] && y < b6[1]+b6[3] {
			return 6
		}
		for i := 108; i < 108+len(supportedLanguages); i++ {
			lb := nativeControlBoxes[i]
			if n.controlEnabled(i) && x >= lb[0] && x < lb[0]+lb[2] && y >= lb[1] && y < lb[1]+lb[3] {
				return i
			}
		}
		return -1
	}
	if n.currentPage() == pageSettings && n.bgGalleryOpen {
		for i := 100; i <= 102; i++ {
			ab := nativeControlBoxes[i]
			if n.controlEnabled(i) && x >= ab[0] && x < ab[0]+ab[2] && y >= ab[1] && y < ab[1]+ab[3] {
				return i
			}
		}
	}
	for i, b := range nativeControlBoxes {
		if n.controlEnabled(i) && x >= b[0] && x < b[0]+b[2] && y >= b[1] && y < b[1]+b[3] {
			return i
		}
	}
	return -1
}
func (n *nativeGlassPanel) scanResources(showLoader bool) {
	r := &n.resources
	if r.refreshing {
		return
	}
	r.refreshing = true
	if showLoader {
		r.loading = true
		r.loadingStarted = time.Now()
		n.syncResourceLoader()
	}
	r.results = make(chan resourceScan, 1)
	result := r.results
	window := n.hwnd
	catalog := append([]resources.InstalledApp(nil), r.catalog...)
	catalogLoaded := r.catalogLoaded
	paths := append([]string(nil), r.config.Paths...)
	paths = append(paths, r.config.ExcludedPaths...)
	cached := map[string]bool{}
	for key := range r.icons {
		cached[key] = true
	}
	go func() {
		if !catalogLoaded {
			catalog = resources.InstalledApps()
		}
		all, _, paused, err := resources.ProtectedSnapshot()
		installed := map[string]resources.InstalledApp{}
		for _, app := range catalog {
			if app.Path != "" {
				installed[strings.ToLower(app.Path)] = app
			}
		}
		savedPaths := map[string]bool{}
		for _, path := range paths {
			savedPaths[strings.ToLower(path)] = true
		}
		byPath := map[string]resourceRow{}
		for _, app := range catalog {
			key := strings.ToLower(app.Path)
			if key == "" || isWindowsSystemApp(app.Path) {
				continue
			}
			byPath[key] = resourceRow{path: app.Path, name: app.Name, status: "Terinstal"}
		}
		for _, p := range all {
			key := strings.ToLower(p.Path)
			if isWindowsSystemApp(p.Path) {
				continue
			}
			// Only include running processes if they match an installed app or user-saved choice.
			if _, ok := installed[key]; !ok && !savedPaths[key] {
				continue
			}
			row := byPath[key]
			row.path = p.Path
			if row.name == "" {
				row.name = p.Name
			}
			row.memory += p.WorkingSet
			if p.Protected != "" && row.pid == 0 {
				row.status = p.Protected
			} else if p.Protected == "" && p.Minimized && !paused {
				row.trimmableMemory += p.WorkingSet
				if row.pid == 0 {
					row.pid, row.created = p.PID, p.Created
				}
				row.status = "Latar / siap ditrim"
			}
			if paused && p.Protected == "" {
				row.status = "Dijeda: layar penuh"
			}
			byPath[key] = row
		}
		for _, path := range paths {
			key := strings.ToLower(path)
			if _, ok := byPath[key]; !ok && !isWindowsSystemApp(path) {
				byPath[key] = resourceRow{path: path, name: filepath.Base(path), status: "Tidak berjalan"}
			}
		}
		rows := []resourceRow{}
		for _, r := range byPath {
			if resourceAppSelectable(r.path) {
				rows = append(rows, r)
			}
		}
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].memory != rows[j].memory {
				return rows[i].memory > rows[j].memory
			}
			if a, b := strings.ToLower(rows[i].name), strings.ToLower(rows[j].name); a != b {
				return a < b
			}
			return strings.ToLower(rows[i].path) < strings.ToLower(rows[j].path)
		})
		for i := range rows {
			if !cached[strings.ToLower(rows[i].path)] {
				rows[i].icon = resourceFileIcon(rows[i].path)
			}
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.closed {
			releaseResourceRows(rows)
			return
		}
		result <- resourceScan{rows, catalog, err}
		postMessageW.Call(window, wmApp+76, 0, 0)
	}()
}

func isWindowsSystemApp(path string) bool {
	lower := strings.ToLower(filepath.Clean(path))
	if lower == "" || lower == "." {
		return true
	}
	if strings.Contains(lower, `\windows\`) {
		return true
	}
	name := strings.ToLower(filepath.Base(lower))
	for _, sys := range []string{"svchost.exe", "csrss.exe", "lsass.exe", "winlogon.exe", "dwm.exe", "explorer.exe", "taskhostw.exe", "runtimebroker.exe", "sihost.exe", "ctfmon.exe", "conhost.exe", "dllhost.exe", "spoolsv.exe", "searchhost.exe", "searchindexer.exe", "shellexperiencehost.exe", "startmenuexperiencehost.exe", "textinputhost.exe", "senja", "samar"} {
		if strings.Contains(name, sys) {
			return true
		}
	}
	return false
}

func (n *nativeGlassPanel) acceptResourceScan() {
	r := &n.resources
	// Do not replace a row while a mouse or keyboard activation is in progress.
	if n.pressed >= 0 || n.keyPressed >= 0 || r.optionOpen != 0 {
		return
	}
	select {
	case result := <-r.results:
		visibleScan := r.loading
		r.loading, r.refreshing = false, false
		r.catalog, r.catalogLoaded = result.catalog, true
		n.syncResourceLoader()
		if result.err != nil {
			releaseResourceRows(result.rows)
			if visibleScan {
				r.message = "Daftar belum tersedia. Tekan Muat ulang."
			}
		} else {
			oldFocusPath := ""
			index := -1
			if n.focus >= 12 && n.focus < 12+resourcePageSize {
				index = r.offset + n.focus - 12
			} else if n.focus >= resourceTrimControl && n.focus < nativeControlCount {
				index = r.offset + n.focus - resourceTrimControl
			}
			if index >= 0 && index < len(r.visibleRows()) {
				oldFocusPath = r.visibleRows()[index].path
			}
			r.acceptRows(result.rows)
			if index >= 0 && (index >= len(r.visibleRows()) || !strings.EqualFold(oldFocusPath, r.visibleRows()[index].path) || !n.controlEnabled(n.focus)) {
				n.focus = -1
			}
		}
		user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
	default:
	}
}
func resourceAppSelectable(path string) bool {
	return path != "" && !strings.HasPrefix(path, "installed:") && !strings.HasPrefix(path, "store:")
}
func resourceSelected(c resources.Config, path string) bool { return c.Selected(path) }
func toggleResourceApp(c *resources.Config, path string) {
	if !resourceAppSelectable(path) {
		return
	}
	paths := &c.Paths
	if c.AllBackground {
		paths = &c.ExcludedPaths
	}
	next := make([]string, 0, len(*paths)+1)
	found := false
	for _, p := range *paths {
		if strings.EqualFold(p, path) {
			found = true
		} else {
			next = append(next, p)
		}
	}
	if !found {
		next = append(next, path)
	}
	*paths = next
}
func (n *nativeGlassPanel) resourceAction(command uint32) bool {
	if command == 310 || command >= 340 && command < 340+resourcePageSize {
		if !n.resourcePage || n.resources.loading || n.resources.optionOpen != 0 {
			return true
		}
		var row resourceRow
		if command != 310 {
			i := n.resources.offset + int(command-340)
			rows := n.resources.visibleRows()
			if i >= len(rows) || !rows[i].canTrim(n.resources.config) {
				return true
			}
			row = rows[i]
		}
		n.requestResourceAction(true, row)
		return true
	}
	picked := 0
	if command == 320 {
		n.openResourceOptions(command)
		return true
	}
	if command >= 330 && command <= 334 {
		values := resourceOptionValues(n.resources.optionOpen)
		i := int(command - 330)
		if i >= len(values) {
			return true
		}
		picked = values[i]
		command = n.resources.optionOpen
		n.resources.optionOpen = 0
		n.move(&n.scopeDropdownMotion, 0)
		n.focus = -1
		n.triggerPageReveal()
	}
	if command == 313 {
		n.focusResourceSearch()
		return true
	}
	if command == 314 {
		n.resources.setQuery("")
		n.focusResourceSearch()
		return true
	}
	if command == cmdTaskbarPage || command == cmdResources {
		n.micPage = false
		n.mic.headsetTab = false
		n.resourcePage = command == cmdResources
		if n.resourcePage {
			n.activePage = pageResources
		} else {
			n.activePage = pageTaskbar
		}
		n.resources.optionOpen = 0
		n.focus = -1
		n.triggerPageReveal()
		if n.resourcePage {
			if !n.resources.loaded || !n.preview {
				n.resources.config = resources.Load()
				n.resources.loaded = true
			}
			if n.hwnd != 0 && len(n.resources.rows) == 0 {
				n.scanResources(true)
			}
			if !n.system.loaded && !n.system.busy {
				n.readSystem()
			}
			user32.NewProc("SetTimer").Call(n.hwnd, 0x5253, 1200, 0)
			n.syncResourceLoader()
		} else {
			user32.NewProc("KillTimer").Call(n.hwnd, 0x5253)
			n.syncResourceLoader()
		}
		user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
		n.animate(false)
		return true
	}
	if command < 300 || command > 320 || command >= 312 && command < 320 {
		return false
	}
	r := &n.resources
	if r.loading && command != 320 && command != 308 && command != 309 {
		return true
	}
	if command == 306 {
		r.offset = max(0, r.offset-resourcePageSize)
	} else if command == 307 {
		r.offset = min(max(0, (len(r.visibleRows())-1)/resourcePageSize*resourcePageSize), r.offset+resourcePageSize)
	} else if command == 311 {
		if !r.refreshing {
			r.catalogLoaded = false
			n.scanResources(true)
		}
	} else {
		before := r.config
		before.Paths = append([]string(nil), before.Paths...)
		before.ExcludedPaths = append([]string(nil), before.ExcludedPaths...)
		switch {
		case command >= 300 && command < 306:
			i := r.offset + int(command-300)
			if i >= len(r.visibleRows()) {
				return true
			}
			path := r.visibleRows()[i].path
			toggleResourceApp(&r.config, path)
		case command == 308:
			r.config.Automatic = !r.config.Automatic
		case command == 309:
			r.config.EcoCPU = !r.config.EcoCPU
		case command == 320:
			if n.preview && r.results == nil {
				r.loading = false
			}
			r.config.AllBackground = picked == 1
			n.focus = -1
		}
		if n.preview {
			r.message = "Pratinjau: perubahan tidak diterapkan."
		} else if err := resources.Save(r.config); err != nil {
			r.config = before
			r.message = "Pilihan gagal disimpan. Coba lagi."
		} else {
			n.requestResourceAction(false, resourceRow{})
		}
	}
	n.syncResourceLoader()
	user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
	n.animate(false)
	return true
}

func (n *nativeGlassPanel) requestResourceAction(manual bool, row resourceRow) {
	r := &n.resources
	if n.preview {
		r.message = "Pratinjau: trim tidak dijalankan."
	} else {
		started := time.Now()
		var accepted bool
		if n.localResources != nil {
			if row.pid != 0 {
				accepted = n.localResources.TrimApp(row.pid, row.created)
			} else {
				accepted = n.localResources.Reload(manual)
			}
		} else if n.parent != 0 {
			op := uintptr(row.pid)
			if manual && op == 0 {
				op = 1
			}
			// Supported local builds are amd64. The engine checks PID + FILETIME.
			var result uintptr
			message := uintptr(wmResources)
			if row.pid != 0 {
				message = wmResourcesApp
			}
			if row.pid == 0 || uint64(uintptr(row.created)) == row.created {
				ok, _, _ := user32.NewProc("SendMessageTimeoutW").Call(n.parent, message, op, uintptr(row.created), 2, 200, uintptr(unsafe.Pointer(&result)))
				accepted = ok != 0 && result == 1
			}
		}
		if accepted {
			r.updated = started
			r.message = "Pengaturan tersimpan."
			if manual {
				r.message = "Memeriksa target trim…"
			}
		} else {
			r.message = "Engine belum siap. Buka ulang Senja atau coba lagi."
		}
	}
	user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
}

func (n *nativeGlassPanel) syncSidebarBoxes() {
	navY := [7]int{24, 74, 124, 174, 244, 294, 344}
	navIDs := [7]int{10, 11, 48, 84, 85, 86, 87}
	navCmds := [7]uint32{cmdTaskbarPage, cmdResources, cmdMic, cmdHeadsetPage, cmdSettingsPage, cmdAboutPage, cmdUpdatePage}
	for idx, id := range navIDs {
		nativeControlBoxes[id] = [4]int{-176, navY[idx], 152, 42}
		nativeControlCommands[id] = navCmds[idx]
	}
	nativeControlBoxes[88] = [4]int{nativeContentWidth - 116, 22 - nativeTitleBarHeight, 44, 36}
	nativeControlCommands[88] = cmdMinimizeWin
}

func (n *nativeGlassPanel) currentPage() int {
	if n.activePage >= pageTaskbar && n.activePage <= pageUpdate {
		if n.activePage == pageTaskbar && n.resourcePage {
			return pageResources
		}
		if n.activePage == pageTaskbar && n.micPage {
			if n.mic.headsetTab {
				return pageHeadset
			}
			return pageMic
		}
		return n.activePage
	}
	if n.micPage {
		if n.mic.headsetTab {
			return pageHeadset
		}
		return pageMic
	}
	if n.resourcePage {
		return pageResources
	}
	return pageTaskbar
}

func (n *nativeGlassPanel) drawSidebar(ink, muted, card uint32) {
	t := n.tokens()
	n.syncSidebarBoxes()
	sh := nativePanelHeight - nativeTitleBarHeight - 24
	n.round(-188, 0, 176, sh, 24, t.sidebar, false)
	n.round(-188, 0, 176, sh, 24, t.line, true)

	selectedRow := n.currentPage()
	navY := [7]int{24, 74, 124, 174, 244, 294, 344}
	navIDs := [7]int{10, 11, 48, 84, 85, 86, 87}
	navLabels := [7]string{
		n.tr("Taskbar"), n.tr("RAM & CPU"), n.tr("Mikrofon"), n.tr("Headset"),
		n.tr("Settings"), n.tr("About"), n.tr("Update"),
	}
	navIcons := [7]string{"taskbar", "ram_cpu", "mikrofon", "headset", "settings", "about", ""}

	n.move(&n.navMotion, float64(navY[selectedRow]))
	py := float32(n.navMotion.value)
	n.roundFloat(-176, py, 152, 42, 10, t.accentSoft, false, 0)
	n.roundFloat(-176, py, 152, 42, 10, 0x78ffffff, true, 1)
	n.roundFloat(-172, py+11, 3, 20, 1.5, t.accentText, false, 0)

	// Divider between Headset and Settings.
	n.line(-168, 229, -32, 229, t.line, 1)

	for j, label := range navLabels {
		y := navY[j]
		saved := n.beginPress(navIDs[j])
		textColor := t.ink2
		if selectedRow == j {
			textColor = t.ink
		}
		if j < 6 {
			n.drawSidebarPNG(navIcons[j], -160, y+12, 18)
		} else {
			n.updateIcon(-158, y+14, textColor)
			if n.updateAvailable || n.showReadyPrompt() {
				// Clean static glass-matching "New" badge neatly inside the right edge of Update.
				n.round(-72, y+12, 34, 18, 6, t.accentSoft, false)
				n.round(-72, y+12, 34, 18, 6, t.lineStrong, true)
				n.drawText("New", -72, y+12, 34, 18, 8, true, t.ink, true)
			}
		}
		n.drawText(label, -132, y+10, 100, 22, 12, selectedRow == j, textColor, false, true)
		n.endPress(saved)
	}
}
func (n *nativeGlassPanel) drawResources(ink, muted, card, group uint32) {
	t := n.tokens()
	r := &n.resources
	n.layoutResourceControls()
	n.drawFluentHero(n.tr("RAM & CPU"), n.tr("Kelola aplikasi latar & pantau performa real-time"), ink, muted, false)
	n.drawFluentCard(resourceListX, resourceListY, resourceListWidth, resourceListHeight, 12, card, t.line)
	n.text(n.tr("Daftar aplikasi"), resourceListX+16, resourceListY+12, 200, 20, 13, true, ink)
	n.drawResourceScope(ink, muted, card)
	n.drawResourceSearch(ink, muted, card)
	n.drawBalancedControls(ink, muted, group)
	n.drawRealtimeAnalyticsCard(ink, muted, card, t.line)
	dropShift := int(48*n.scopeDropdownMotion.value + 0.5)
	if r.optionOpen == 320 && dropShift == 0 {
		dropShift = 48
	}
	n.text(n.tr("Aplikasi"), 38, 158+dropShift, 180, 16, 10, true, t.ink2)
	n.text("RAM", 268, 158+dropShift, 70, 16, 10, true, t.ink2)
	n.text(n.tr("Tindakan"), 354, 158+dropShift, 86, 16, 10, true, t.ink2)
	n.line(36, 176+dropShift, resourceListX+resourceListWidth-14, 176+dropShift, t.line, 1)
	if !r.loading {
		rows := r.visibleRows()
		maxScroll := max(0, (len(rows)-resourcePageSize)*resourceRowHeight)
		if int(n.resourceTarget+0.5)/resourceRowHeight != r.offset {
			n.resourceTarget = float64(min(maxScroll, r.offset*resourceRowHeight))
			n.move(&n.resourceScroll, n.resourceTarget)
		}
		scrollY := int(n.resourceScroll.value + 0.5)
		rowStartY := resourceRowY + dropShift
		viewH := max(resourceRowHeight, resourcePageSize*resourceRowHeight-dropShift)
		var listClip uint32
		nativeG("GdipSaveGraphics", n.graphics, uintptr(unsafe.Pointer(&listClip)))
		nativeG("GdipSetClipRect", n.graphics, nativeF(float32(resourceListX+4)), nativeF(float32(rowStartY)), nativeF(float32(resourceListWidth-8)), nativeF(float32(viewH)), 1)
		for i, row := range rows {
			y := rowStartY + i*resourceRowHeight - scrollY
			if y+resourceRowHeight < rowStartY || y > rowStartY+viewH {
				continue
			}
			j := i - r.offset
			hasCtrl := j >= 0 && j < resourcePageSize
			var saved uint32
			if hasCtrl {
				saved = n.beginPress(12 + j)
			}
			checked := resourceSelected(r.config, row.path)
			boxFill, boxEdge := t.subtle, t.lineStrong
			if checked {
				boxFill, boxEdge = t.accentSoft, 0x78ffffff
			}
			enabled := !hasCtrl || n.controlEnabled(12+j)
			if !enabled {
				boxFill, boxEdge = t.well, t.line
			}
			n.round(36, y+11, 14, 14, 3, boxFill, false)
			n.round(36, y+11, 14, 14, 3, boxEdge, true)
			if checked {
				n.line(39, y+18, 41, y+21, t.ink, 1.4)
				n.line(41, y+21, 47, y+14, t.ink, 1.4)
			} else if !enabled {
				n.line(39, y+18, 47, y+18, muted, 1)
			}
			n.drawResourceIcon(row.path, 56, y+6, muted)
			n.drawText(row.name, 88, y+9, 176, 18, 11, false, ink, false, true)
			if row.memory > 0 {
				color := t.ink2
				if r.config.Automatic && checked && row.pid != 0 && row.trimmableMemory >= uint64(r.config.AutoTrimThresholdMiB())*resources.MiB {
					color = t.accentText
				}
				n.drawText(fmt.Sprintf("%.0f MiB", float64(row.memory)/resources.MiB), 268, y+9, 76, 18, 11, false, color, false, true)
			}
			if i < len(rows)-1 {
				n.line(36, y+resourceRowHeight-1, resourceListX+resourceListWidth-14, y+resourceRowHeight-1, t.line, 1)
			}
			canTrim := row.canTrim(r.config)
			actionText, actionColor := "—", muted
			if canTrim {
				actionText, actionColor = "Trim", t.accentText
			}
			if hasCtrl {
				n.endPress(saved)
				control := resourceTrimControl + j
				saved = n.beginPress(control)
				n.drawText(actionText, 344, y+6, 68, 26, 11, true, actionColor, true)
				n.endPress(saved)
			} else {
				n.drawText(actionText, 344, y+6, 68, 26, 11, true, actionColor, true)
			}
		}
		nativeG("GdipRestoreGraphics", n.graphics, uintptr(listClip))
	}
	if r.loading {
		n.drawResourceCubeLoader(t.accentText)
	} else if len(r.visibleRows()) == 0 {
		empty := n.tr("Belum ada aplikasi. Tekan Muat ulang.")
		if r.query != "" {
			empty = n.tr("Aplikasi tidak ditemukan.\nCoba nama lain atau hapus pencarian.")
		}
		n.drawText(empty, resourceListX+16, 216, resourceListWidth-32, 80, 11, false, muted, true)
	}
	n.text(n.resourceStatus(), 24, 398, 690, 20, 10, false, muted)
	n.drawResourceControls(ink, muted)
}
