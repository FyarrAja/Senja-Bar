//go:build windows

package main

import (
	"fmt"
	"samar/internal/mic"
	"time"
)

const cmdMic = 118
const micPollIntervalMS = 100

type nativeMic struct {
	config                            mic.Config
	devices                           []mic.Device
	loaded, details, aiAvailable      bool
	message                           string
	pending                           time.Time
	status                            mic.Status
	level, reveal                     nativeMotion
	monitorMotion                     nativeMotion
	dropdown, offset, closingDropdown int
	headsetTab                        bool
	headset                           mic.HeadsetConfig
	headsetStatus                     mic.HeadsetStatus
	headsetOuts                       []mic.Device
	headsetMotion, headsetLevel       nativeMotion
	headsetBusy                       bool
	headsetMsg                        string
	headsetInstallCh                  chan error
	vbCableReady                      bool
	vbCableBusy                       bool
	vbCableMsg                        string
	vbCableInstallCh                  chan error
}

func init() {
	nativeControlCommands[48] = cmdMic
	nativeControlBoxes[48] = [4]int{-68, 196, 64, 58}
	for i := 49; i <= 55; i++ {
		nativeControlCommands[i] = 800 + uint32(i-49)
	}
	for i := 56; i <= 63; i++ {
		nativeControlCommands[i] = 820 + uint32(i-56)
	}
	nativeControlCommands[64] = 807
	nativeControlCommands[65] = 808
	nativeControlCommands[66] = 809
	nativeControlCommands[67] = 810
	nativeControlCommands[68] = 811
	nativeControlCommands[69] = 812
	nativeControlCommands[70] = 813
	nativeControlCommands[71] = 814
	nativeControlCommands[72] = 832
	nativeControlCommands[73] = 815
	nativeControlCommands[74] = 816
	nativeControlCommands[75] = 817
	nativeControlCommands[76] = 818
	nativeControlCommands[77] = 819
	nativeControlCommands[78] = 830
	nativeControlCommands[79] = 831
}
func (n *nativeGlassPanel) layoutMicControls() {
	if n.mic.headsetTab {
		for _, id := range []int{49, 50, 51, 52, 53, 54, 55, 64, 65, 66, 67, 68, 69, 70, 71, 72, 73} {
			nativeControlBoxes[id] = [4]int{}
		}
		nativeControlBoxes[79] = [4]int{644, 90, 56, 34}
		nativeControlBoxes[74] = [4]int{42, 204, 360, 38}
		nativeControlBoxes[75] = [4]int{416, 204, 280, 38}
		nativeControlBoxes[76] = [4]int{510, 282, 186, 28}
		nativeControlBoxes[77] = [4]int{510, 316, 186, 28}
		nativeControlBoxes[78] = [4]int{510, 350, 186, 28}
		n.layoutMicDropdown()
		return
	}
	nativeControlBoxes[49] = [4]int{42, 114, 300, 36}
	nativeControlBoxes[65] = [4]int{204, 226, 168, 28}
	nativeControlBoxes[64] = [4]int{204, 262, 168, 28}
	nativeControlBoxes[50] = [4]int{204, 298, 168, 28}
	nativeControlBoxes[51] = [4]int{204, 334, 168, 28}
	nativeControlBoxes[68] = [4]int{204, 370, 168, 28}
	nativeControlBoxes[54] = [4]int{424, 234, 146, 36}
	nativeControlBoxes[70] = [4]int{644, 282, 56, 34}
	if !n.mic.vbCableReady {
		nativeControlBoxes[72] = [4]int{424, 366, 272, 30}
	} else {
		nativeControlBoxes[72] = [4]int{}
	}
	for _, id := range []int{52, 53, 55, 66, 67, 69, 71, 73, 74, 75, 76, 77, 78, 79} {
		nativeControlBoxes[id] = [4]int{}
	}
	n.layoutMicDropdown()
}
func (n *nativeGlassPanel) loadMic() {
	m := &n.mic
	m.config = mic.Load()
	m.aiAvailable = mic.DeepFilterAvailable()
	m.vbCableReady = mic.AutoRouteAvailable()
	m.devices = mic.Devices(true)
	m.loaded = true
	m.status = mic.ReadStatus()
	found := false
	for _, d := range m.devices {
		if d.Name == m.config.Input {
			found = true
			break
		}
	}
	if m.config.Input == "" || !found {
		m.config.Input = mic.PickDefaultInput(m.devices)
	}
	m.headset = mic.LoadHeadset()
	m.headsetStatus = mic.ReadHeadsetStatus()
	m.headsetOuts = mic.PhysicalOutputs(mic.Devices(false))
}
func (n *nativeGlassPanel) micAction(command uint32) bool {
	if command == cmdMic {
		n.activePage = pageMic
		n.micPage = true
		n.mic.headsetTab = false
		n.resourcePage = false
		n.resources.optionOpen = 0
		n.focus = -1
		n.triggerPageReveal()
		if !n.mic.loaded {
			n.loadMic()
		}
		if !n.preview && !n.mic.status.Active && !n.mic.config.PreviewSample && mic.AutoRouteAvailable() {
			go func() { _ = mic.EnsureAutoRoute() }()
		}
		user32.NewProc("SetTimer").Call(n.hwnd, 0x534d, micPollIntervalMS, 0)
	} else if n.micPage && command >= 820 && command <= 827 {
		n.selectMicOption(int(command - 820))
		return true
	} else if !n.micPage || command < 800 || command > 832 {
		return false
	} else {
		m := &n.mic
		m.message = ""
		status := mic.ReadStatus()
		switch command {

		case 813:
			if n.preview {
				break
			}
			m.config = mic.ToggleLive(mic.Load(), status.Active)
			if err := mic.Save(m.config); err != nil {
				m.message = err.Error()
			} else if !status.Active && m.config.Enabled {
				if err := mic.Launch(); err != nil {
					m.message = err.Error()
				}
			}
		case 800:
			if !(status.Active && m.config.PreviewSample) {
				m.devices = mic.Devices(true)
				n.openMicDropdown(1)
			}
		case 801:
			n.openMicDropdown(4)
		case 802:
			n.openMicDropdown(2)
		case 807:
			n.openMicDropdown(3)
		case 808:
			n.openMicDropdown(5)
		case 809:
			{
				if n.preview {
					break
				}
				if status.Active && m.config.PreviewSample {
					break
				}
				m.config.Monitor = false
				m.config.LiveMonitorRequested = false
				m.config.Route, m.config.RouteRequested = false, false
				m.config.PreviewSample = true
				m.config.Enabled = true
				if err := mic.Save(m.config); err != nil {
					m.message = err.Error()
				} else if !status.Active {
					if err := mic.Launch(); err != nil {
						m.message = err.Error()
					}
				}
			}
		case 811:
			n.openMicDropdown(7)
		case 812:
			m.config.SmartVoice = !m.config.SmartVoice
			if m.config.SmartVoice {
				m.config.HeadsetAuto = true
				m.config = mic.ApplyHeadsetAuto(m.config)
			} else {
				m.config.HeadsetAuto = false
			}
			if err := mic.Save(m.config); err != nil {
				m.message = err.Error()
			}
		case 805:
			if n.preview {
				break
			}
			m.aiAvailable = mic.DeepFilterAvailable()
			changed, err := mic.ToggleAIEngine(mic.Load(), m.aiAvailable)
			if err != nil {
				m.message = err.Error()
				break
			}
			if err := mic.Save(changed); err != nil {
				m.message = err.Error()
			} else {
				m.config = changed
				m.message = "Mengganti mesin suara…"
				if !status.Active && mic.AutoRouteAvailable() {
					if err := mic.EnsureAutoRoute(); err != nil {
						m.message = err.Error()
					}
				}
			}
		case 803:
			if n.preview {
				m.message = "Preview · pengambilan suara tidak dijalankan"
				break
			}
			m.config.Enabled = !status.Active
			if m.config.Enabled {
				m.config = mic.PrepareTest(m.config)
			} else {
				m.config.Monitor, m.config.PreviewSample, m.config.LiveMonitorRequested = false, false, false
				m.config.Route, m.config.RouteRequested = false, false
			}
			if err := mic.Save(m.config); err != nil {
				m.message = err.Error()
				break
			}
			if m.config.Enabled {
				if err := mic.Launch(); err != nil {
					m.message = err.Error()
				} else {
					m.message = "Menyiapkan uji mic…"
					m.pending = time.Now()
				}
			}
		case 806:
			m.details = !m.details
		case 815:
			m.headsetTab = !m.headsetTab
			m.details = false
			m.dropdown = 0
			if m.headsetTab {
				m.headset = mic.LoadHeadset()
				m.headsetStatus = mic.ReadHeadsetStatus()
				m.headsetOuts = mic.PhysicalOutputs(mic.Devices(false))
			}
		case 816:
			m.headsetOuts = mic.PhysicalOutputs(mic.Devices(false))
			n.openMicDropdown(8)
		case 817:
			m.headset = mic.LoadHeadset()
			m.headsetOuts = mic.PhysicalOutputs(mic.Devices(false))
			if m.headset.Bus != "" {
				m.headsetMsg = "Kabel virtual IEM siap · " + m.headset.Bus
				_ = mic.SaveHeadset(m.headset)
				break
			}
			if n.preview || m.headsetBusy {
				break
			}
			m.headsetBusy = true
			m.headsetMsg = "Mengunduh & memasang kabel virtual IEM (VB-Audio)…"
			ch := make(chan error, 1)
			m.headsetInstallCh = ch
			hwnd := n.hwnd
			go func() {
				ch <- mic.InstallIEMCable()
				if hwnd != 0 {
					user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
				}
			}()
		case 832:
			if n.preview || m.vbCableBusy {
				break
			}
			if mic.AutoRouteAvailable() {
				m.vbCableReady = true
				m.vbCableMsg = n.tr("VB-CABLE siap · rute otomatis aktif")
				_ = mic.EnsureAutoRoute()
				break
			}
			m.vbCableBusy = true
			m.vbCableMsg = n.tr("Memasang VB-CABLE…")
			ch := make(chan error, 1)
			m.vbCableInstallCh = ch
			hwnd := n.hwnd
			go func() {
				ch <- mic.InstallVBCable()
				if hwnd != 0 {
					user32.NewProc("InvalidateRect").Call(hwnd, 0, 0)
				}
			}()
		case 818:
			n.openMicDropdown(9)
		case 819:
			n.openMicDropdown(10)
		case 830:
			n.openMicDropdown(11)
		case 831:
			if n.preview {
				break
			}
			m.headset = mic.LoadHeadset()
			hs := mic.ReadHeadsetStatus()
			if hs.Active || m.headset.Enabled {
				if err := mic.DisableHeadset(); err != nil {
					m.headsetMsg = err.Error()
				} else {
					m.headset.Enabled = false
					m.headsetMsg = "Filter output IEM dimatikan · output Windows dikembalikan."
				}
				break
			}
			if m.headset.Bus == "" {
				m.headsetMsg = "Pasang kabel virtual IEM dulu di kartu di atas agar suara IEM bisa disaring."
				break
			}
			if m.headset.Target == "" {
				m.headsetMsg = "Pilih headset/IEM fisik tujuan terlebih dahulu."
				break
			}
			m.headset.Enabled = true
			if err := mic.SaveHeadset(m.headset); err != nil {
				m.headsetMsg = err.Error()
			} else if err := mic.LaunchHeadset(); err != nil {
				m.headsetMsg = err.Error()
			} else {
				m.headsetMsg = "Mengaktifkan filter output IEM…"
			}
		}
		if m.dropdown == 0 {
			n.focus = -1
		}
	}
	user32.NewProc("InvalidateRect").Call(n.hwnd, 0, 0)
	return true
}
func (n *nativeGlassPanel) drawMic(ink, muted, card, group uint32) {
	t := n.tokens()
	n.layoutMicControls()
	m := &n.mic
	s := m.status
	if !m.pending.IsZero() && (s.Updated.After(m.pending) || time.Since(m.pending) > 5*time.Second) {
		m.pending = time.Time{}
		m.message = ""
	}
	if m.headsetTab {
		n.drawHeadsetTab(ink, muted, card)
		return
	}
	n.drawFluentHero(n.tr("Mikrofon"), "", ink, muted, false)

	// Card 1: Perangkat input + Level sinyal
	n.drawFluentCard(24, 72, 690, 96, 12, card, t.line)
	n.text(n.tr("Perangkat input"), 42, 86, 200, 20, 13, true, ink)
	saved := n.beginPress(49)
	n.drawFluentCard(42, 114, 300, 36, 6, t.subtle, t.lineStrong)
	name := m.config.Input
	if name == "" {
		name = n.tr("Mikrofon default Windows")
	}
	n.drawText(name, 54, 122, 260, 20, 11, false, ink, false, true)
	n.drawFluentChevron(324, 132, true, muted)
	n.endPress(saved)

	n.text(n.tr("Level sinyal"), 390, 86, 150, 18, 11, false, muted)
	n.drawText(micDBLabel(m.level.value), 618, 86, 72, 18, 10, true, muted, false, true)
	n.round(390, 128, 300, 6, 3, t.well, false)
	levelFrac := micMeterFraction(m.level.value)
	if levelFrac > 0.01 {
		n.round(390, 128, max(6, int(300*levelFrac)), 6, 3, 0xe8ffffff, false)
	}

	// Card 2: Pengaturan suara
	n.drawFluentCard(24, 182, 366, 224, 12, card, t.line)
	n.text(n.tr("Pengaturan suara"), 42, 198, 220, 22, 13, true, ink)
	preset := n.tr("Kustom")
	if index := mic.PresetIndex(m.config); index >= 0 {
		preset = mic.Presets[index].Name
	}
	gateVal := fmt.Sprintf("%d dB", m.config.Gate)
	if m.config.SmartVoice {
		gateVal = n.tr("Otomatis")
	}
	charVal := "Natural"
	if m.config.VoiceEffect == "cewe" {
		charVal = "Cewe Kecil"
	} else if m.config.VoiceEffect == "banana" {
		charVal = "Banana"
	} else if m.config.Deep {
		charVal = "Bass"
	} else if m.config.HeadsetAuto {
		charVal = "Headset"
	}
	voiceRows := []struct {
		id  int
		lbl string
		val string
	}{
		{65, n.tr("Preset suara"), preset},
		{64, n.tr("Level input"), fmt.Sprintf("%d%%", m.config.InputGain)},
		{50, n.tr("Gate ucapan"), gateVal},
		{51, n.tr("Karakter suara"), charVal},
		{68, n.tr("Volume dengar"), fmt.Sprintf("%d%%", m.config.MonitorVolume)},
	}
	for i, row := range voiceRows {
		y := 226 + i*36
		saved = n.beginPress(row.id)
		n.text(row.lbl, 42, y+4, 150, 20, 11, false, muted)
		n.drawFluentCard(204, y, 168, 28, 7, t.subtle, t.line)
		n.drawText(row.val, 214, y+4, 130, 20, 11, true, ink, false, true)
		n.drawFluentChevron(356, y+14, true, muted)
		n.endPress(saved)
	}

	// Card 3: Pemrosesan lokal
	n.drawFluentCard(406, 182, 308, 224, 12, card, t.line)
	n.text(n.tr("Pemrosesan lokal"), 424, 198, 220, 22, 13, true, ink)
	saved = n.beginPress(54)
	aiSelected := m.aiAvailable && m.config.AIEngine != "rnnoise"
	liteFill, liteEdge := t.accentSoft, uint32(0x78ffffff)
	aiFill, aiEdge := t.subtle, t.lineStrong
	if aiSelected {
		liteFill, liteEdge = t.subtle, t.lineStrong
		aiFill, aiEdge = t.accentSoft, uint32(0x78ffffff)
	}
	n.drawFluentCard(424, 234, 68, 36, 8, liteFill, liteEdge)
	n.drawText("Lite", 424, 234, 68, 36, 12, true, ink, true)
	n.drawFluentCard(502, 234, 68, 36, 8, aiFill, aiEdge)
	aiInk := ink
	if !m.aiAvailable {
		aiInk = muted
	}
	n.drawText("AI", 502, 234, 68, 36, 12, true, aiInk, true)
	if hv := n.hovers[54].value; hv >= 0.02 && n.controlEnabled(54) {
		hc := uint32(28*hv)<<24 | 0x00ffffff
		hb := uint32(48*hv)<<24 | 0x00ffffff
		hx := 424
		if !aiSelected && m.aiAvailable {
			hx = 502
		}
		n.round(hx, 234, 68, 36, 8, hc, false)
		n.round(hx, 234, 68, 36, 8, hb, true)
	}
	n.endPress(saved)

	saved = n.beginPress(70)
	n.text(n.tr("Dengar suara sendiri"), 424, 290, 200, 20, 11, false, ink)
	position := 0.0
	if m.config.Monitor && s.Active {
		position = 17
	}
	n.move(&m.monitorMotion, position)
	n.drawFluentSwitch(652, 290, m.monitorMotion.value)
	n.endPress(saved)

	n.applyVBCableInstall()
	if !m.vbCableReady {
		n.text(n.tr("Rute semua aplikasi\nMemerlukan VB-CABLE."), 424, 330, 272, 34, 10, false, muted)
		saved = n.beginPress(72)
		n.drawFluentCard(424, 366, 272, 30, 7, t.accentSoft, 0x78ffffff)
		btnLabel := n.tr("Pasang VB-CABLE")
		if m.vbCableBusy {
			btnLabel = n.tr("Memasang VB-CABLE…")
		}
		n.drawText(btnLabel, 424, 366, 272, 30, 11, true, ink, true)
		n.endPress(saved)
	} else {
		n.text(n.tr("VB-CABLE siap · rute otomatis aktif"), 424, 336, 272, 20, 10, false, muted)
	}
	if m.vbCableMsg != "" && !m.vbCableBusy {
		n.text(m.vbCableMsg, 424, 398, 272, 16, 9, false, muted)
	}
	n.drawMicDropdown(ink, muted)
}
func (n *nativeGlassPanel) drawHeadsetTab(ink, muted, card uint32) {
	t := n.tokens()
	n.applyHeadsetInstall()
	m := &n.mic
	hs := m.headsetStatus
	n.drawFluentHero("Headset", "", ink, muted, false)

	// Card 1: Filter audio headset
	saved := n.beginPress(79)
	n.drawFluentCard(24, 72, 690, 72, 12, card, t.line)
	n.text("Filter audio headset", 42, 86, 400, 22, 13, true, ink)
	n.text("Saring audio game, musik, dan panggilan melalui headset.", 42, 112, 500, 18, 10, false, muted)
	pos := 0.0
	if hs.Active || m.headset.Enabled {
		pos = 17
	}
	n.move(&m.headsetMotion, pos)
	n.drawFluentSwitch(652, 98, m.headsetMotion.value)
	n.endPress(saved)

	// Card 2: Perangkat output + Pasang kabel audio virtual
	n.drawFluentCard(24, 158, 690, 100, 12, card, t.line)
	n.text("Perangkat output", 42, 172, 300, 20, 13, true, ink)
	saved = n.beginPress(74)
	n.drawFluentCard(42, 204, 360, 38, 6, t.subtle, t.lineStrong)
	targetName := m.headset.Target
	if targetName == "" {
		targetName = "Headset default Windows"
	}
	n.drawText(targetName, 54, 213, 320, 20, 11, false, ink, false, true)
	n.drawFluentChevron(384, 223, true, muted)
	n.endPress(saved)

	saved = n.beginPress(75)
	n.drawFluentCard(416, 204, 280, 38, 6, t.subtle, t.lineStrong)
	btnText := "Pasang kabel audio virtual"
	if m.headset.Bus != "" {
		btnText = "Kabel virtual siap"
	} else if m.headsetBusy {
		btnText = "Memasang kabel virtual…"
	}
	n.drawText(btnText, 416, 204, 280, 38, 11, true, ink, true)
	n.endPress(saved)

	// Card 3: Karakter suara, Kekuatan filter, Volume output
	n.drawFluentCard(24, 270, 690, 118, 12, card, t.line)
	modeLabel := "Jernih"
	switch m.headset.Mode {
	case "voice":
		modeLabel = "Fokus Suara"
	case "warm":
		modeLabel = "Halus"
	case "natural":
		modeLabel = "Natural"
	}
	rows := []struct {
		id    int
		label string
		val   string
	}{
		{76, "Karakter suara", modeLabel},
		{77, "Kekuatan filter", fmt.Sprintf("%d%%", m.headset.Strength)},
		{78, "Volume output", fmt.Sprintf("%d%%", m.headset.Volume)},
	}
	for i, r := range rows {
		y := 282 + i*34
		saved = n.beginPress(r.id)
		n.text(r.label, 42, y+4, 220, 20, 11, false, muted)
		n.drawFluentCard(510, y, 186, 28, 7, t.subtle, t.line)
		n.drawText(r.val, 520, y+4, 144, 20, 11, true, ink, false, true)
		n.drawFluentChevron(680, y+14, true, muted)
		n.endPress(saved)
	}

	n.text("Kabel audio virtual diperlukan. Saat filter mati, output Windows dipulihkan.", 24, 398, 690, 20, 10, false, muted)
	n.drawMicDropdown(ink, muted)
}

func (n *nativeGlassPanel) applyHeadsetInstall() bool {
	m := &n.mic
	if m.headsetInstallCh == nil {
		return false
	}
	select {
	case err := <-m.headsetInstallCh:
		m.headsetInstallCh = nil
		m.headsetBusy = false
		m.headset = mic.LoadHeadset()
		m.headsetOuts = mic.PhysicalOutputs(mic.Devices(false))
		if err != nil {
			m.headsetMsg = err.Error()
		} else if m.headset.Bus != "" {
			m.headsetMsg = "Kabel virtual IEM siap — " + m.headset.Bus
		} else {
			m.headsetMsg = "Driver VB-Audio terpasang; restart Windows jika perangkat virtual belum muncul."
		}
		return true
	default:
		return false
	}
}

func (n *nativeGlassPanel) applyVBCableInstall() bool {
	m := &n.mic
	if m.vbCableInstallCh == nil {
		return false
	}
	select {
	case err := <-m.vbCableInstallCh:
		m.vbCableInstallCh = nil
		m.vbCableBusy = false
		m.vbCableReady = mic.AutoRouteAvailable()
		m.devices = mic.Devices(true)
		if err != nil {
			m.vbCableMsg = err.Error()
		} else if m.vbCableReady {
			m.vbCableMsg = n.tr("VB-CABLE siap · rute otomatis aktif")
		} else {
			m.vbCableMsg = "VB-CABLE terpasang; restart Windows sekali agar aktif."
		}
		return true
	default:
		return false
	}
}

func (n *nativeGlassPanel) pollMic() bool {
	installChanged := n.applyHeadsetInstall() || n.applyVBCableInstall()
	previous := n.mic.status
	n.mic.status = mic.ReadStatus()
	s := n.mic.status
	if previous.Active && !s.Active {
		n.mic.config = mic.Load()
	}
	prevHS := n.mic.headsetStatus
	if n.mic.headsetTab || n.mic.headset.Enabled {
		n.mic.headsetStatus = mic.ReadHeadsetStatus()
	}
	hs := n.mic.headsetStatus
	if prevHS.Active && !hs.Active {
		n.mic.headset = mic.LoadHeadset()
	}
	hsLevel := float64(hs.Level)
	if !hs.Active {
		hsLevel = 0
	}
	if !n.mic.headsetLevel.ready {
		n.mic.headsetLevel.set(0, time.Now(), true)
	}
	n.mic.headsetLevel.set(hsLevel, time.Now(), true)
	changed := installChanged || s.Active != previous.Active || micMeterBin(s.Level) != micMeterBin(previous.Level) || s.Message != previous.Message || s.Engine != previous.Engine ||
		hs.Active != prevHS.Active || micMeterBin(hs.Level) != micMeterBin(prevHS.Level) || hs.Message != prevHS.Message
	if !n.mic.pending.IsZero() && time.Since(n.mic.pending) > 5*time.Second {
		changed = true
	}
	level := float64(n.mic.status.Level)
	if !n.mic.status.Active {
		level = 0
	}
	if !n.mic.level.ready {
		n.mic.level.set(0, time.Now(), true)
	}
	// Meter telemetry is sampled at 10Hz. Do not launch a 120Hz full
	// layered-window animation for each audio peak; controls keep their own
	// smooth hover/switch/navigation animations.
	n.mic.level.set(level, time.Now(), true)
	return changed
}

func micMeterBin(level int) int { return int(micMeterFraction(float64(level)) * 64) }
