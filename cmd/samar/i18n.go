//go:build windows

package main

import "strings"

type langOption struct {
	Code string
	Name string
}

var supportedLanguages = []langOption{
	{Code: "id", Name: "Indonesia"},
	{Code: "en", Name: "English"},
	{Code: "ja", Name: "日本語"},
	{Code: "ko", Name: "한국어"},
	{Code: "zh", Name: "中文"},
	{Code: "es", Name: "Español"},
	{Code: "fr", Name: "Français"},
	{Code: "de", Name: "Deutsch"},
}

var translations = map[string]map[string]string{
	"en": {
		"Taskbar": "Taskbar", "RAM & CPU": "RAM & CPU", "Mikrofon": "Microphone", "Headset": "Headset",
		"Settings": "Settings", "About": "About", "Update": "Update",
		"Kaca": "Glass", "Akrilik": "Acrylic", "Bening": "Clear", "Solid": "Solid",
		"desc_glass":   "Background stays visible with\na soft blur effect.",
		"desc_acrylic": "Background looks more frosted\nwith a strong blur effect.",
		"desc_clear":   "Background stays clear with\nfull transparency.",
		"desc_solid":   "Background is solid color\nfollowing your Windows theme.",
		"Background aplikasi": "App background", "Pilih foto": "Choose photo", "Anime 4K": "Anime 4K", "Reset": "Reset",
		"Mulai otomatis": "Run at startup", "Jalankan aplikasi saat Windows dimulai": "Launch app when Windows starts",
		"Sudut membulat": "Rounded corners", "Bulatkan sudut taskbar": "Round the taskbar corners",
		"Bahasa": "Language", "Pilih bahasa tampilan aplikasi": "Choose the application display language",
		"Tutup Senja Bar?": "Close Senja Bar?",
		"close_desc":       "Choose to keep running in background (system tray) or exit completely.",
		"Jalan di background": "Run in background", "Keluar semua": "Exit all", "Batal": "Cancel",
		"Update otomatis": "Auto update", "Pasang pembaruan secara otomatis": "Install updates automatically",
		"Default (kaca transparan)": "Default (transparent glass)",
		"about_sub":                 "Scroll down to view full features & changelog",
	},
	"ja": {
		"Taskbar": "タスクバー", "RAM & CPU": "RAM & CPU", "Mikrofon": "マイク", "Headset": "ヘッドセット",
		"Settings": "設定", "About": "情報", "Update": "アップデート",
		"Kaca": "ガラス", "Akrilik": "アクリル", "Bening": "クリア", "Solid": "ソリッド",
		"Background aplikasi": "アプリ背景", "Pilih foto": "写真を選択", "Anime 4K": "アニメ 4K", "Reset": "リセット",
		"Mulai otomatis": "自動起動", "Jalankan aplikasi saat Windows dimulai": "Windows 起動時にアプリを実行",
		"Sudut membulat": "角丸", "Bulatkan sudut taskbar": "タスクバーの角を丸くする",
		"Bahasa": "言語", "Pilih bahasa tampilan aplikasi": "アプリの表示言語を選択",
		"Tutup Senja Bar?": "Senja Bar を閉じますか？",
		"close_desc":       "バックグラウンド（タスクトレイ）で実行を続けるか、完全に終了するか選択してください。",
		"Jalan di background": "バックグラウンド", "Keluar semua": "すべて終了", "Batal": "キャンセル",
		"Update otomatis": "自動更新", "Pasang pembaruan secara otomatis": "アップデートを自動的にインストール",
		"Default (kaca transparan)": "デフォルト（透明ガラス）",
		"about_sub":                 "下にスクロールして機能と更新履歴を確認",
	},
	"ko": {
		"Taskbar": "작업 표시줄", "RAM & CPU": "RAM & CPU", "Mikrofon": "마이크", "Headset": "헤드셋",
		"Settings": "설정", "About": "정보", "Update": "업데이트",
		"Kaca": "유리", "Akrilik": "아크릴", "Bening": "투명", "Solid": "단색",
		"Background aplikasi": "앱 배경", "Pilih foto": "사진 선택", "Anime 4K": "애니 4K", "Reset": "초기화",
		"Mulai otomatis": "자동 실행", "Jalankan aplikasi saat Windows dimulai": "Windows 시작 시 앱 실행",
		"Sudut membulat": "둥근 모서리", "Bulatkan sudut taskbar": "작업 표시줄 모서리 둥글게",
		"Bahasa": "언어", "Pilih bahasa tampilan aplikasi": "앱 표시 언어 선택",
		"Tutup Senja Bar?": "Senja Bar를 닫을까요?",
		"close_desc":       "백그라운드(트레이)에서 계속 실행하거나 완전히 종료할 수 있습니다.",
		"Jalan di background": "백그라운드 실행", "Keluar semua": "모두 종료", "Batal": "취소",
		"Update otomatis": "자동 업데이트", "Pasang pembaruan secara otomatis": "업데이트 자동 설치",
		"Default (kaca transparan)": "기본 (투명 유리)",
		"about_sub":                 "아래로 스크롤하여 전체 기능 및 업데이트 기록 보기",
	},
	"zh": {
		"Taskbar": "任务栏", "RAM & CPU": "内存与 CPU", "Mikrofon": "麦克风", "Headset": "耳机",
		"Settings": "设置", "About": "关于", "Update": "更新",
		"Kaca": "玻璃", "Akrilik": "亚克力", "Bening": "透明", "Solid": "纯色",
		"Background aplikasi": "应用背景", "Pilih foto": "选择图片", "Anime 4K": "动漫 4K", "Reset": "重置",
		"Mulai otomatis": "开机自启", "Jalankan aplikasi saat Windows dimulai": "Windows 启动时自动运行",
		"Sudut membulat": "圆角", "Bulatkan sudut taskbar": "任务栏圆角效果",
		"Bahasa": "语言", "Pilih bahasa tampilan aplikasi": "选择应用显示语言",
		"Tutup Senja Bar?": "关闭 Senja Bar？",
		"close_desc":       "选择在后台（系统托盘）继续运行或完全退出。",
		"Jalan di background": "后台运行", "Keluar semua": "全部退出", "Batal": "取消",
		"Update otomatis": "自动更新", "Pasang pembaruan secara otomatis": "自动安装更新",
		"Default (kaca transparan)": "默认（透明玻璃）",
		"about_sub":                 "向下滚动查看完整功能与更新日志",
	},
	"es": {
		"Taskbar": "Barra de tareas", "RAM & CPU": "RAM y CPU", "Mikrofon": "Micrófono", "Headset": "Auriculares",
		"Settings": "Ajustes", "About": "Acerca de", "Update": "Actualizar",
		"Kaca": "Cristal", "Akrilik": "Acrílico", "Bening": "Transparente", "Solid": "Sólido",
		"Background aplikasi": "Fondo de app", "Pilih foto": "Elegir foto", "Anime 4K": "Anime 4K", "Reset": "Restablecer",
		"Mulai otomatis": "Inicio automático", "Jalankan aplikasi saat Windows dimulai": "Iniciar al encender Windows",
		"Sudut membulat": "Bordes redondeados", "Bulatkan sudut taskbar": "Redondear esquinas de la barra",
		"Bahasa": "Idioma", "Pilih bahasa tampilan aplikasi": "Elige el idioma de la aplicación",
		"Tutup Senja Bar?": "¿Cerrar Senja Bar?",
		"close_desc":       "Elige seguir en segundo plano o salir por completo.",
		"Jalan di background": "Segundo plano", "Keluar semua": "Salir todo", "Batal": "Cancelar",
		"Update otomatis": "Actualización automática", "Pasang pembaruan secara otomatis": "Instalar actualizaciones automáticamente",
		"Default (kaca transparan)": "Predeterminado (cristal)",
		"about_sub":                 "Desplázate para ver funciones y cambios",
	},
	"fr": {
		"Taskbar": "Barre des tâches", "RAM & CPU": "RAM & CPU", "Mikrofon": "Microphone", "Headset": "Casque",
		"Settings": "Paramètres", "About": "À propos", "Update": "Mise à jour",
		"Kaca": "Verre", "Akrilik": "Acrylique", "Bening": "Clair", "Solid": "Uni",
		"Background aplikasi": "Arrière-plan", "Pilih foto": "Choisir photo", "Anime 4K": "Anime 4K", "Reset": "Réinit.",
		"Mulai otomatis": "Démarrage auto", "Jalankan aplikasi saat Windows dimulai": "Lancer au démarrage de Windows",
		"Sudut membulat": "Coins arrondis", "Bulatkan sudut taskbar": "Arrondir les coins de la barre",
		"Bahasa": "Langue", "Pilih bahasa tampilan aplikasi": "Choisir la langue de l'interface",
		"Tutup Senja Bar?": "Fermer Senja Bar ?",
		"close_desc":       "Continuer en arrière-plan ou quitter complètement.",
		"Jalan di background": "Arrière-plan", "Keluar semua": "Tout quitter", "Batal": "Annuler",
		"Update otomatis": "Mise à jour auto", "Pasang pembaruan secara otomatis": "Installer les mises à jour automatiquement",
		"Default (kaca transparan)": "Défaut (verre transparent)",
		"about_sub":                 "Faites défiler pour voir les fonctionnalités",
	},
	"de": {
		"Taskbar": "Taskleiste", "RAM & CPU": "RAM & CPU", "Mikrofon": "Mikrofon", "Headset": "Headset",
		"Settings": "Einstellungen", "About": "Über", "Update": "Update",
		"Kaca": "Glas", "Akrilik": "Acryl", "Bening": "Klar", "Solid": "Einfarbig",
		"Background aplikasi": "App-Hintergrund", "Pilih foto": "Foto wählen", "Anime 4K": "Anime 4K", "Reset": "Reset",
		"Mulai otomatis": "Autostart", "Jalankan aplikasi saat Windows dimulai": "Beim Windows-Start ausführen",
		"Sudut membulat": "Runde Ecken", "Bulatkan sudut taskbar": "Taskleisten-Ecken abrunden",
		"Bahasa": "Sprache", "Pilih bahasa tampilan aplikasi": "Anzeigesprache der App wählen",
		"Tutup Senja Bar?": "Senja Bar schließen?",
		"close_desc":       "Im Hintergrund weiterlaufen oder komplett beenden.",
		"Jalan di background": "Hintergrund", "Keluar semua": "Alle beenden", "Batal": "Abbrechen",
		"Update otomatis": "Auto-Update", "Pasang pembaruan secara otomatis": "Updates automatisch installieren",
		"Default (kaca transparan)": "Standard (transparentes Glas)",
		"about_sub":                 "Nach unten scrollen für Funktionen & Verlauf",
	},
}

func (n *nativeGlassPanel) activeLang() string {
	if n.langCode == "" {
		c := strings.TrimSpace(loadConfig().language)
		if c == "" {
			c = "id"
		}
		n.langCode = c
	}
	return n.langCode
}

func (n *nativeGlassPanel) langLabel() string {
	code := n.activeLang()
	for _, opt := range supportedLanguages {
		if opt.Code == code {
			return opt.Name
		}
	}
	return "Indonesia"
}

func (n *nativeGlassPanel) tr(key string) string {
	code := n.activeLang()
	if code != "id" {
		if dict, ok := translations[code]; ok {
			if val, ok := dict[key]; ok {
				return val
			}
		}
	}
	switch key {
	case "desc_glass":
		return "Latar tetap terlihat dengan\nefek buram yang lembut."
	case "desc_acrylic":
		return "Latar terlihat lebih samar\ndengan efek buram yang kuat."
	case "desc_clear":
		return "Latar terlihat jelas dengan\ntransparansi penuh."
	case "desc_solid":
		return "Latar tertutup warna rata\nyang mengikuti tema Windows."
	case "close_desc":
		return "Pilih tetap berjalan di background (system tray) atau keluar sepenuhnya dari semua proses."
	case "about_sub":
		return "Scroll ke bawah untuk melihat fitur lengkap & riwayat update"
	}
	return key
}

func (n *nativeGlassPanel) drawLangDropdown(ink, muted, edge uint32) {
	t := n.tokens()
	gx, gy, gw, gh := 24, 368, 690, 86
	n.drawFluentCard(gx, gy, gw, gh, 12, 0xe81e1e24, t.lineStrong)
	active := n.activeLang()
	const cols = 4
	cellW, cellH, gapX, gapY := 162, 32, 8, 8
	for idx, opt := range supportedLanguages {
		col, row := idx%cols, idx/cols
		bx := gx + 10 + col*(cellW+gapX)
		by := gy + 7 + row*(cellH+gapY)
		ctrl := 108 + idx
		nativeControlBoxes[ctrl] = [4]int{bx, by, cellW, cellH}
		nativeControlCommands[ctrl] = uint32(cmdLangPick0 + idx)
		bg, bd := t.well, edge
		if opt.Code == active {
			bg, bd = t.accentSoft, t.lineStrong
		}
		saved := n.beginPress(ctrl)
		n.drawFluentCard(bx, by, cellW, cellH, 8, bg, bd)
		n.drawSidebarPNG("flag_"+opt.Code, bx+10, by+7, 18)
		n.drawText(opt.Name, bx+34, by+7, cellW-42, 18, 10, opt.Code == active, ink, false, true)
		n.endPress(saved)
	}
}
