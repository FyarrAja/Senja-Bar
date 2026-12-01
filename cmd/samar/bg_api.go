//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unsafe"
)

type wallhavenThumbs struct {
	Small string `json:"small"`
	Large string `json:"large"`
}

type wallhavenItem struct {
	ID         string          `json:"id"`
	Path       string          `json:"path"`
	DimensionX int             `json:"dimension_x"`
	DimensionY int             `json:"dimension_y"`
	FileSize   int             `json:"file_size"`
	Thumbs     wallhavenThumbs `json:"thumbs"`
}

type wallhavenResponse struct {
	Data []wallhavenItem `json:"data"`
}

type bgThumbEntry struct {
	bmp     uintptr
	pix     []byte
	loading bool
}

var (
	bgApiMu      sync.Mutex
	bgApiItems   []wallhavenItem
	bgFavItems   []wallhavenItem
	bgFavLoaded  bool
	bgApiBusy    bool
	bgApiMessage string
	bgThumbMap   = map[string]*bgThumbEntry{}
)

func favoritesPath() string {
	return filepath.Join(filepath.Dir(configPath()), "favorites.json")
}

func loadFavoritesLocked() {
	if bgFavLoaded {
		return
	}
	bgFavLoaded = true
	data, err := os.ReadFile(favoritesPath())
	if err != nil {
		return
	}
	var items []wallhavenItem
	if json.Unmarshal(data, &items) == nil {
		bgFavItems = items
	}
}

func saveFavoritesLocked() {
	_ = os.MkdirAll(filepath.Dir(favoritesPath()), 0o755)
	if data, err := json.MarshalIndent(bgFavItems, "", "  "); err == nil {
		_ = os.WriteFile(favoritesPath(), data, 0o644)
	}
}

func isFavoriteID(id string) bool {
	bgApiMu.Lock()
	defer bgApiMu.Unlock()
	loadFavoritesLocked()
	for _, it := range bgFavItems {
		if it.ID == id {
			return true
		}
	}
	return false
}

func bgApiStatusText() string {
	bgApiMu.Lock()
	msg := bgApiMessage
	bgApiMu.Unlock()
	return msg
}

func bgGallerySnapshot() ([]wallhavenItem, []wallhavenItem, bool, string) {
	bgApiMu.Lock()
	loadFavoritesLocked()
	items := append([]wallhavenItem(nil), bgApiItems...)
	favs := append([]wallhavenItem(nil), bgFavItems...)
	busy := bgApiBusy
	msg := bgApiMessage
	bgApiMu.Unlock()
	return items, favs, busy, msg
}

func (n *nativeGlassPanel) activeGalleryItems() []wallhavenItem {
	items, favs, _, _ := bgGallerySnapshot()
	if n.bgGalleryFavTab {
		return favs
	}
	return items
}

func fetchWallhavenAnime() ([]wallhavenItem, error) {
	seed := fmt.Sprintf("%x", time.Now().UnixNano()&0xffffff)
	endpoint := "https://wallhaven.cc/api/v1/search?categories=010&purity=100&sorting=random&ratios=16x9&atleast=1920x1080&seed=" + seed
	client := &http.Client{Timeout: 12 * time.Second}
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "SenjaBar/1.3")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	var parsed wallhavenResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	return parsed.Data, nil
}

func downloadToPath(rawURL, dst string) error {
	if st, err := os.Stat(dst); err == nil && st.Size() > 1024 {
		return nil
	}
	_ = os.MkdirAll(filepath.Dir(dst), 0o755)
	client := &http.Client{Timeout: 25 * time.Second}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "SenjaBar/1.3")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download status %d", resp.StatusCode)
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(f, io.LimitReader(resp.Body, 25<<20))
	closeErr := f.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func (n *nativeGlassPanel) ensureGalleryLoaded(refresh bool) {
	bgApiMu.Lock()
	if bgApiBusy || (!refresh && len(bgApiItems) > 0) {
		bgApiMu.Unlock()
		return
	}
	bgApiBusy = true
	bgApiMessage = "Memuat daftar wallpaper anime 4K..."
	bgApiMu.Unlock()
	hwnd := n.hwnd
	if hwnd != 0 {
		user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
	}
	go func() {
		defer func() {
			bgApiMu.Lock()
			bgApiBusy = false
			bgApiMu.Unlock()
		}()
		items, err := fetchWallhavenAnime()
		bgApiMu.Lock()
		if err != nil || len(items) == 0 {
			bgApiMessage = "Gagal memuat daftar (cek koneksi internet)"
		} else {
			bgApiItems = items
			bgApiMessage = ""
		}
		bgApiMu.Unlock()
		if hwnd != 0 {
			postMessageW.Call(hwnd, wmBgUpdated, 0, 0)
		}
	}()
}

func (n *nativeGlassPanel) thumbForItem(item wallhavenItem) uintptr {
	thumbURL := item.Thumbs.Large
	if thumbURL == "" {
		thumbURL = item.Thumbs.Small
	}
	if item.ID == "" || thumbURL == "" {
		return 0
	}
	bgApiMu.Lock()
	entry := bgThumbMap[item.ID]
	if entry != nil {
		bmp := entry.bmp
		bgApiMu.Unlock()
		return bmp
	}
	entry = &bgThumbEntry{loading: true}
	bgThumbMap[item.ID] = entry
	bgApiMu.Unlock()

	hwnd := n.hwnd
	go func() {
		client := &http.Client{Timeout: 10 * time.Second}
		req, err := http.NewRequest(http.MethodGet, thumbURL, nil)
		if err != nil {
			return
		}
		req.Header.Set("User-Agent", "SenjaBar/1.3")
		resp, err := client.Do(req)
		if err != nil {
			return
		}
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		_ = resp.Body.Close()
		src, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return
		}
		const tw, th = 336, 166
		sb := src.Bounds()
		sw, sh := sb.Dx(), sb.Dy()
		if sw <= 0 || sh <= 0 {
			return
		}
		scaleX, scaleY := float64(tw)/float64(sw), float64(th)/float64(sh)
		scale := scaleX
		if scaleY > scale {
			scale = scaleY
		}
		offX := float64(sb.Min.X) + (float64(sw)-float64(tw)/scale)/2
		offY := float64(sb.Min.Y) + (float64(sh)-float64(th)/scale)/2
		pix := make([]byte, tw*th*4)
		for y := 0; y < th; y++ {
			sy := max(sb.Min.Y, min(sb.Max.Y-1, int(offY+(float64(y)+0.5)/scale)))
			for x := 0; x < tw; x++ {
				sx := max(sb.Min.X, min(sb.Max.X-1, int(offX+(float64(x)+0.5)/scale)))
				r, g, b, _ := src.At(sx, sy).RGBA()
				i := (y*tw + x) * 4
				pix[i] = byte(b >> 8)
				pix[i+1] = byte(g >> 8)
				pix[i+2] = byte(r >> 8)
				pix[i+3] = 255
			}
		}
		var bmp uintptr
		nativeG("GdipCreateBitmapFromScan0", uintptr(tw), uintptr(th), uintptr(tw*4), 0x26200A, uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&bmp)))
		bgApiMu.Lock()
		entry.bmp = bmp
		entry.pix = pix
		entry.loading = false
		bgApiMu.Unlock()
		if hwnd != 0 {
			postMessageW.Call(hwnd, wmBgUpdated, 0, 0)
		}
	}()
	return 0
}

func (n *nativeGlassPanel) toggleGalleryFavorite(index int) {
	items := n.activeGalleryItems()
	if index < 0 || index >= len(items) {
		return
	}
	item := items[index]
	bgApiMu.Lock()
	loadFavoritesLocked()
	found := -1
	for i, it := range bgFavItems {
		if it.ID == item.ID {
			found = i
			break
		}
	}
	if found >= 0 {
		bgFavItems = append(bgFavItems[:found], bgFavItems[found+1:]...)
		bgApiMessage = "Dihapus dari Favorit: #" + item.ID
	} else {
		bgFavItems = append([]wallhavenItem{item}, bgFavItems...)
		bgApiMessage = "Ditambahkan ke Favorit: #" + item.ID
	}
	saveFavoritesLocked()
	bgApiMu.Unlock()
	if n.bgGalleryFavTab && found >= 0 {
		n.bgGallerySelected = -1
	}
	if n.hwnd != 0 {
		user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
	}
}

func (n *nativeGlassPanel) applyGalleryItem(index int) {
	items := n.activeGalleryItems()
	if index < 0 || index >= len(items) {
		return
	}
	item := items[index]
	bgApiMu.Lock()
	if bgApiBusy {
		bgApiMu.Unlock()
		return
	}
	bgApiBusy = true
	bgApiMessage = "Memasang #" + item.ID + "..."
	bgApiMu.Unlock()
	hwnd := n.hwnd
	if hwnd != 0 {
		user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
	}
	go func() {
		defer func() {
			bgApiMu.Lock()
			bgApiBusy = false
			bgApiMu.Unlock()
		}()
		ext := filepath.Ext(item.Path)
		if ext == "" {
			ext = ".jpg"
		}
		dst := filepath.Join(filepath.Dir(configPath()), "bg_online_"+item.ID+ext)
		if err := downloadToPath(item.Path, dst); err != nil {
			bgApiMu.Lock()
			bgApiMessage = "Gagal mengunduh #" + item.ID
			bgApiMu.Unlock()
			if hwnd != 0 {
				postMessageW.Call(hwnd, wmBgUpdated, 0, 0)
			}
			return
		}
		cfg := loadConfig()
		cfg.bgImage = dst
		_ = saveConfig(cfg)
		bmp, pix := loadScaledBackdrop(dst, nativePanelWidth, nativePanelHeight)
		bgMu.Lock()
		if bgBitmap != 0 {
			nativeG("GdipDisposeImage", bgBitmap)
		}
		bgCachedPath = dst
		bgBitmap = bmp
		bgPixels = pix
		bgMu.Unlock()
		n.bgImagePath = dst
		n.bgImageLoaded = true
		bgApiMu.Lock()
		bgApiMessage = "Terpasang: #" + item.ID
		bgApiMu.Unlock()
		if hwnd != 0 {
			postMessageW.Call(hwnd, wmBgUpdated, 0, 0)
		}
	}()
}

func (n *nativeGlassPanel) saveGalleryItem(index int) {
	items := n.activeGalleryItems()
	if index < 0 || index >= len(items) {
		return
	}
	item := items[index]
	bgApiMu.Lock()
	if bgApiBusy {
		bgApiMu.Unlock()
		return
	}
	bgApiBusy = true
	bgApiMessage = "Menyimpan #" + item.ID + "..."
	bgApiMu.Unlock()
	hwnd := n.hwnd
	if hwnd != 0 {
		user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
	}
	go func() {
		defer func() {
			bgApiMu.Lock()
			bgApiBusy = false
			bgApiMu.Unlock()
		}()
		home, _ := os.UserHomeDir()
		saveDir := filepath.Join(home, "Pictures", "Senja Wallpapers")
		ext := filepath.Ext(item.Path)
		if ext == "" {
			ext = ".jpg"
		}
		dst := filepath.Join(saveDir, "wallhaven-"+item.ID+ext)
		if err := downloadToPath(item.Path, dst); err != nil {
			bgApiMu.Lock()
			bgApiMessage = "Gagal menyimpan #" + item.ID
			bgApiMu.Unlock()
		} else {
			bgApiMu.Lock()
			bgApiMessage = "Tersimpan di Pictures\\Senja Wallpapers"
			bgApiMu.Unlock()
		}
		if hwnd != 0 {
			postMessageW.Call(hwnd, wmBgUpdated, 0, 0)
		}
	}()
}

func (n *nativeGlassPanel) drawRoundedBitmap(bmp uintptr, x, y, w, h int, radius float32) {
	if n.graphics == 0 || bmp == 0 {
		return
	}
	var saved uint32
	nativeG("GdipSaveGraphics", n.graphics, uintptr(unsafe.Pointer(&saved)))
	var path uintptr
	nativeG("GdipCreatePath", 0, uintptr(unsafe.Pointer(&path)))
	fx, fy, fw, fh, d := float32(x), float32(y), float32(w), float32(h), 2*radius
	for _, a := range [][6]float32{
		{fx, fy, d, d, 180, 90},
		{fx + fw - d, fy, d, d, 270, 90},
		{fx + fw - d, fy + fh - d, d, d, 0, 90},
		{fx, fy + fh - d, d, d, 90, 90},
	} {
		nativeG("GdipAddPathArc", path, nativeF(a[0]), nativeF(a[1]), nativeF(a[2]), nativeF(a[3]), nativeF(a[4]), nativeF(a[5]))
	}
	nativeG("GdipClosePathFigure", path)
	nativeG("GdipSetClipPath", n.graphics, path, 1)
	nativeG("GdipDeletePath", path)
	nativeG("GdipDrawImageRectI", n.graphics, bmp, uintptr(x), uintptr(y), uintptr(w), uintptr(h))
	nativeG("GdipRestoreGraphics", n.graphics, uintptr(saved))
}

func (n *nativeGlassPanel) drawBgGalleryPage(ink, muted, card, edge uint32) {
	t := n.tokens()
	allItems, favItems, busy, msg := bgGallerySnapshot()
	items := allItems
	if n.bgGalleryFavTab {
		items = favItems
	}
	maxOff := max(0, len(items)-4)
	if n.bgGalleryOffset > maxOff {
		n.bgGalleryOffset = maxOff
	}

	n.drawFluentHero("Wallpaper Anime 4K", "", ink, muted, false)
	sub := fmt.Sprintf("Klik kartu untuk Pakai / Simpan / Favorit · %d item", len(items))
	if msg != "" {
		sub = msg
	} else if busy {
		sub = "Memuat daftar wallpaper..."
	}
	n.drawText(sub, 24, 52, 340, 18, 10, false, muted, false, true)

	// Tabs & Header actions: [Semua] [Favorit (N)] | [Acak lagi] [< Kembali]
	nativeControlBoxes[94] = [4]int{362, 24, 72, 30}
	nativeControlCommands[94] = cmdGalleryTabAll
	nativeControlBoxes[95] = [4]int{440, 24, 92, 30}
	nativeControlCommands[95] = cmdGalleryTabFav
	nativeControlBoxes[93] = [4]int{542, 24, 82, 30}
	nativeControlCommands[93] = cmdGalleryRefresh
	nativeControlBoxes[92] = [4]int{630, 24, 84, 30}
	nativeControlCommands[92] = cmdGalleryBack

	tabAllBg, tabAllBorder := card, edge
	if !n.bgGalleryFavTab {
		tabAllBg, tabAllBorder = t.accentSoft, t.lineStrong
	}
	b94 := nativeControlBoxes[94]
	saved := n.beginPress(94)
	n.drawFluentCard(b94[0], b94[1], b94[2], b94[3], 8, tabAllBg, tabAllBorder)
	n.drawText("Semua", b94[0], b94[1], b94[2], b94[3], 10, !n.bgGalleryFavTab, ink, true)
	n.endPress(saved)

	tabFavBg, tabFavBorder := card, edge
	if n.bgGalleryFavTab {
		tabFavBg, tabFavBorder = t.accentSoft, t.lineStrong
	}
	b95 := nativeControlBoxes[95]
	saved = n.beginPress(95)
	n.drawFluentCard(b95[0], b95[1], b95[2], b95[3], 8, tabFavBg, tabFavBorder)
	n.drawText(fmt.Sprintf("Favorit (%d)", len(favItems)), b95[0], b95[1], b95[2], b95[3], 10, n.bgGalleryFavTab, ink, true)
	n.endPress(saved)

	b93 := nativeControlBoxes[93]
	saved = n.beginPress(93)
	n.drawFluentCard(b93[0], b93[1], b93[2], b93[3], 8, t.accentSoft, edge)
	acakInk := ink
	if n.bgGalleryFavTab {
		acakInk = muted
	}
	n.drawText("Muat ulang", b93[0], b93[1], b93[2], b93[3], 10, true, acakInk, true)
	n.endPress(saved)

	b92 := nativeControlBoxes[92]
	saved = n.beginPress(92)
	n.drawFluentCard(b92[0], b92[1], b92[2], b92[3], 8, card, edge)
	n.drawText("< Kembali", b92[0], b92[1], b92[2], b92[3], 10, true, ink, true)
	n.endPress(saved)

	if len(items) == 0 {
		if n.bgGalleryFavTab {
			n.drawFluentCard(24, 86, 690, 140, 12, card, edge)
			n.drawText("Belum ada wallpaper favorit. Klik kartu lalu tekan Favorit.", 24, 86, 690, 140, 12, false, muted, true)
			return
		}
		if !busy && msg != "" {
			n.drawFluentCard(24, 86, 690, 140, 12, card, edge)
			n.drawText(msg, 24, 86, 690, 140, 12, false, muted, true)
			return
		}
		// Skeleton loading 2x2 cards while wallpaper list is fetching.
		for slot := 0; slot < 4; slot++ {
			col, row := slot%2, slot/2
			cx := 24 + col*354
			cy := 84 + row*182
			cw, ch := 336, 166
			n.drawFluentCard(cx, cy, cw, ch, 12, card, edge)
			n.round(cx+14, cy+16, cw-28, ch-74, 8, 0x18ffffff, false)
			n.round(cx+14, cy+ch-42, 130, 14, 6, 0x24ffffff, false)
			n.round(cx+14, cy+ch-22, 170, 10, 5, 0x18ffffff, false)
		}
		return
	}

	// 2x2 Card Grid with smooth pixel scroll clipped inside the gallery viewport
	rows := (len(items) + 1) / 2
	maxScroll := max(0, rows*182-364)
	if n.bgGalleryTarget > float64(maxScroll) {
		n.bgGalleryTarget = float64(maxScroll)
		n.bgGalleryScroll.set(n.bgGalleryTarget, time.Now(), true)
	}
	scrollY := int(math.Round(n.bgGalleryScroll.value))
	for s := range n.bgGallerySlots {
		n.bgGallerySlots[s] = -1
		nativeControlBoxes[96+s] = [4]int{}
	}
	nativeControlBoxes[100] = [4]int{}
	nativeControlBoxes[101] = [4]int{}
	nativeControlBoxes[102] = [4]int{}

	var clipSaved uint32
	nativeG("GdipSaveGraphics", n.graphics, uintptr(unsafe.Pointer(&clipSaved)))
	nativeG("GdipSetClipRect", n.graphics, nativeF(20), nativeF(80), nativeF(698), nativeF(366), 1)
	defer nativeG("GdipRestoreGraphics", n.graphics, uintptr(clipSaved))

	slot := 0
	for idx, item := range items {
		col, row := idx%2, idx/2
		cx := 24 + col*354
		cy := 84 + row*182 - scrollY
		cw, ch := 336, 166
		if cy+ch < 80 || cy > 446 {
			continue
		}
		cardCtrl := -1
		if slot < 4 && cy+ch/2 >= 80 && cy+ch/2 <= 446 {
			cardCtrl = 96 + slot
			n.bgGallerySlots[slot] = idx
			// Clamp clickable hitbox inside visible viewport [80, 446]
			visY := max(80, cy)
			visEnd := min(446, cy+ch)
			nativeControlBoxes[cardCtrl] = [4]int{cx, visY, cw, max(0, visEnd-visY)}
			nativeControlCommands[cardCtrl] = uint32(cmdGalleryCard0 + slot)
			slot++
		}

		selected := n.bgGallerySelected == idx
		cardEdge := edge
		if selected {
			cardEdge = t.accent
		}

		var cardSaved uint32
		if cardCtrl >= 0 {
			cardSaved = n.beginPress(cardCtrl)
		}
		n.drawFluentCard(cx, cy, cw, ch, 12, card, cardEdge)
		if bmp := n.thumbForItem(item); bmp != 0 {
			n.drawRoundedBitmap(bmp, cx, cy, cw, ch, 12)
		} else {
			// Skeleton loading placeholder while this card's thumbnail downloads.
			n.round(cx+14, cy+16, cw-28, ch-74, 8, 0x16ffffff, false)
			n.round(cx+cw/2-28, cy+ch/2-22, 56, 12, 6, 0x22ffffff, false)
		}
		n.round(cx, cy+ch-48, cw, 48, 10, 0xb8101014, false)
		n.round(cx, cy, cw, ch, 12, cardEdge, true)

		fav := isFavoriteID(item.ID)
		if fav {
			n.round(cx+cw-34, cy+10, 24, 24, 8, 0xc8141418, false)
			n.drawVectorStar(float32(cx+cw-22), float32(cy+22), 6.5, t.gold, true)
		}

		if selected {
			nativeControlBoxes[100] = [4]int{cx + 12, cy + ch - 40, 96, 30}
			nativeControlCommands[100] = cmdGalleryApply
			nativeControlBoxes[101] = [4]int{cx + 116, cy + ch - 40, 96, 30}
			nativeControlCommands[101] = cmdGallerySave
			nativeControlBoxes[102] = [4]int{cx + 220, cy + ch - 40, 104, 30}
			nativeControlCommands[102] = cmdGalleryFav

			b100 := nativeControlBoxes[100]
			n.drawFluentCard(b100[0], b100[1], b100[2], b100[3], 8, t.accentSoft, t.lineStrong)
			n.drawText("Pakai", b100[0], b100[1], b100[2], b100[3], 10, true, ink, true)

			b101 := nativeControlBoxes[101]
			n.drawFluentCard(b101[0], b101[1], b101[2], b101[3], 8, 0xe028282c, t.lineStrong)
			n.drawText("Simpan", b101[0], b101[1], b101[2], b101[3], 10, true, ink, true)

			b102 := nativeControlBoxes[102]
			favLabel := "Favorit"
			starColor := t.ink2
			if fav {
				favLabel = "Hapus"
				starColor = t.gold
			}
			n.drawFluentCard(b102[0], b102[1], b102[2], b102[3], 8, 0xe028282c, t.lineStrong)
			n.drawVectorStar(float32(b102[0]+22), float32(b102[1]+15), 5.5, starColor, fav)
			n.drawText(favLabel, b102[0]+14, b102[1], b102[2]-14, b102[3], 10, true, ink, true)
		} else {
			sizeMB := float64(item.FileSize) / (1024 * 1024)
			n.text(fmt.Sprintf("Anime #%s", item.ID), cx+14, cy+ch-42, 200, 18, 12, true, ink)
			n.drawText(fmt.Sprintf("%dx%d · %.1f MB", item.DimensionX, item.DimensionY, sizeMB), cx+14, cy+ch-22, 220, 16, 9, false, t.ink2, false, true)
		}
		if cardCtrl >= 0 {
			n.endPress(cardSaved)
		}
	}
}

func (n *nativeGlassPanel) drawVectorStar(cx, cy, outerR float32, color uint32, filled bool) {
	if n.graphics == 0 {
		return
	}
	var path uintptr
	nativeG("GdipCreatePath", 0, uintptr(unsafe.Pointer(&path)))
	defer nativeG("GdipDeletePath", path)

	innerR := outerR * 0.44
	var pts [10][2]float32
	for k := 0; k < 10; k++ {
		r := outerR
		if k%2 == 1 {
			r = innerR
		}
		angle := -math.Pi/2 + float64(k)*math.Pi/5
		pts[k] = [2]float32{cx + r*float32(math.Cos(angle)), cy + r*float32(math.Sin(angle))}
	}
	for k := 0; k < 10; k++ {
		next := (k + 1) % 10
		nativeG("GdipAddPathLine", path, nativeF(pts[k][0]), nativeF(pts[k][1]), nativeF(pts[next][0]), nativeF(pts[next][1]))
	}
	nativeG("GdipClosePathFigure", path)
	if filled {
		var brush uintptr
		nativeG("GdipCreateSolidFill", uintptr(color), uintptr(unsafe.Pointer(&brush)))
		nativeG("GdipFillPath", n.graphics, brush, path)
		nativeG("GdipDeleteBrush", brush)
		return
	}
	var pen uintptr
	nativeG("GdipCreatePen1", uintptr(color), nativeF(1.4), 2, uintptr(unsafe.Pointer(&pen)))
	nativeG("GdipDrawPath", n.graphics, pen, path)
	nativeG("GdipDeletePen", pen)
}
