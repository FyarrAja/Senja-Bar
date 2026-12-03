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
		"about_feat_1":              "•  Taskbar: Real-time Glass, Acrylic, Clear, Solid styles & Windows rounded corners.",
		"about_feat_2":              "•  RAM & CPU: Live memory/CPU monitor, safe background trim, Balanced RAM & EcoQoS.",
		"about_feat_3":              "•  Mic & Headset: Lite (RNNoise) / AI noise suppression & VB-CABLE audio routing.",
		"about_feat_4":              "•  Personalization: Crystal-clear 95% custom wallpaper, Anime 4K gallery & Favorites tab.",
		"Riwayat Pembaruan (Changelog)": "Update History (Changelog)",
		"cl_1315":                   "Auto-install VB-CABLE in Senja-Setup.exe & 1-click Install VB-CABLE button in Microphone tab.",
		"cl_1314":                   "New Liquid Glass UI, Icons8 icons, 60 FPS smooth scroll, Anime 4K + Favorites gallery, live About profile, multi-language & blur modal.",
		"cl_134":                    "VB-CABLE & sidetone monitoring wait for ~50 ms prebuffer with Windows MMCSS Audio priority for stutter-free gaming.",
		"cl_133":                    "Fixed virtual audio routing via WASAPI shared mode & 20 ms RNNoise gate to prevent keyboard clicks from triggering mic.",
		"cl_132":                    "Routed processed RNNoise audio to VB-CABLE (CABLE Input / Senja Microphone) for all voice & gaming platforms.",
		"cl_131":                    "Reduced residual RNNoise hiss, skipped idle scans when rules are off, & split standalone Rust updater process.",
		"cl_130":                    "Automatic RAM & CPU management (Balanced RAM & EcoQoS), system monitoring, and local microphone controls.",
		"cl_120":                    "Native glass panel, auto/manual updates with SHA-256 verification, and new Settings layout.",
		"Cari aplikasi…":            "Search apps…",
		"Adaptif 200–600 MiB sesuai beban RAM": "Adaptive 200–600 MiB by RAM load",
		"Rute semua aplikasi\nMemerlukan VB-CABLE.": "Route to all apps\nRequires VB-CABLE.",
		"Pasang VB-CABLE":                         "Install VB-CABLE",
		"Memasang VB-CABLE…":                      "Installing VB-CABLE…",
		"VB-CABLE siap · rute otomatis aktif":     "VB-CABLE ready · select CABLE Output in Discord/FiveM",
		"Kelola aplikasi latar & pantau performa real-time": "Manage background apps & monitor real-time performance",
		"Daftar aplikasi":           "Application list",
		"Pilih aplikasi":            "Select apps",
		"Semua aplikasi":            "All apps",
		"Aplikasi":                  "App",
		"Tindakan":                  "Action",
		"Aturan otomatis":           "Automatic rules",
		"Balanced RAM":              "Balanced RAM",
		"Hemat CPU":                 "CPU Saver",
		"Trim sekarang":             "Trim now",
		"Muat ulang":                "Refresh",
		"Belum ada aplikasi. Tekan Muat ulang.": "No apps yet. Press Refresh.",
		"Aplikasi tidak ditemukan.\nCoba nama lain atau hapus pencarian.": "App not found.\nTry another name or clear search.",
		"Cek update":                "Check for updates",
		"Perbarui":                  "Update",
		"Pembaruan":                 "Updates",
		"Memeriksa…":                "Checking…",
		"Periksa versi baru":        "Check for new version",
		"Versi baru tersedia":       "New version available",
		"Mulai ulang":               "Restart",
		"Pembaruan siap":            "Update ready",
		"Coba lagi":                 "Try again",
		"Coba periksa lagi":         "Check again",
		"Simulasi Update":           "Simulate Update",
		"Reset Simulasi":            "Reset Simulation",
		"Menyiapkan...":             "Preparing...",
		"Mengunduh update":          "Downloading update",
		"Kecepatan":                 "Speed",
		"Sisa waktu":                "Time remaining",
		"Pembaruan siap diterapkan": "Update ready to install",
		"Mulai ulang Senja untuk menggunakan versi terbaru.": "Restart Senja to use the latest version.",
		"Windows tetap berjalan dan preferensi tidak berubah.": "Windows keeps running and preferences remain unchanged.",
		"Nanti":                     "Later",
		"Mulai ulang Senja":         "Restart Senja",
		"Perangkat input":           "Input device",
		"Mikrofon default Windows":  "Windows default microphone",
		"Level sinyal":              "Signal level",
		"Pengaturan suara":          "Sound settings",
		"Kustom":                    "Custom",
		"Otomatis":                  "Auto",
		"Preset suara":              "Voice preset",
		"Level input":               "Input level",
		"Gate ucapan":               "Speech gate",
		"Karakter suara":            "Voice character",
		"Volume dengar":             "Monitor volume",
		"Pemrosesan lokal":          "Local processing",
		"Dengar suara sendiri":      "Listen to myself",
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
		"about_feat_1":              "•  タスクバー: ガラス・アクリル・クリア・ソリッドと角丸をリアルタイム適用。",
		"about_feat_2":              "•  RAM & CPU: ライブ監視、安全なメモリ解放、Balanced RAM & EcoQoS。",
		"about_feat_3":              "•  マイク & ヘッドセット: Lite (RNNoise) / AI ノイズ抑制と VB-CABLE ルーティング。",
		"about_feat_4":              "•  カスタマイズ: 95%鮮明な背景画像、アニメ4Kギャラリー、お気に入りタブ。",
		"Riwayat Pembaruan (Changelog)": "更新履歴 (Changelog)",
		"Kelola aplikasi latar & pantau performa real-time": "バックグラウンドアプリを管理しリアルタイムで監視",
		"Daftar aplikasi": "アプリ一覧", "Pilih aplikasi": "アプリを選択", "Semua aplikasi": "すべてのアプリ",
		"Aplikasi": "アプリ", "Tindakan": "操作", "Aturan otomatis": "自動ルール",
		"Hemat CPU": "CPU 節約", "Trim sekarang": "今すぐ解放", "Muat ulang": "更新",
		"Cek update": "アップデート確認", "Simulasi Update": "更新テスト", "Reset Simulasi": "リセット",
		"Nanti": "後で", "Mulai ulang Senja": "Senja を再起動",
		"Perangkat input": "入力デバイス", "Level sinyal": "信号レベル", "Pengaturan suara": "音声設定",
		"Pemrosesan lokal": "ローカル処理", "Dengar suara sendiri": "自分の声を聞く",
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
		"about_feat_1":              "•  작업 표시줄: 유리, 아크릴, 투명, 단색 스타일 및 둥근 모서리 실시간 적용.",
		"about_feat_2":              "•  RAM & CPU: 실시간 모니터링, 안전한 메모리 정리, Balanced RAM & EcoQoS.",
		"about_feat_3":              "•  마이크 & 헤드셋: Lite (RNNoise) / AI 노이즈 제거 및 VB-CABLE 라우팅.",
		"about_feat_4":              "•  개인화: 선명한 95% 배경 이미지, 애니 4K 갤러리 및 즐겨찾기 탭.",
		"Riwayat Pembaruan (Changelog)": "업데이트 기록 (Changelog)",
		"Kelola aplikasi latar & pantau performa real-time": "백그라운드 앱 관리 및 실시간 성능 모니터링",
		"Daftar aplikasi": "앱 목록", "Pilih aplikasi": "앱 선택", "Semua aplikasi": "모든 앱",
		"Aplikasi": "앱", "Tindakan": "작업", "Aturan otomatis": "자동 규칙",
		"Hemat CPU": "CPU 절약", "Trim sekarang": "지금 정리", "Muat ulang": "새로고침",
		"Cek update": "업데이트 확인", "Simulasi Update": "업데이트 시뮬레이션", "Reset Simulasi": "시뮬레이션 초기화",
		"Nanti": "나중에", "Mulai ulang Senja": "Senja 다시 시작",
		"Perangkat input": "입력 장치", "Level sinyal": "신호 레벨", "Pengaturan suara": "사운드 설정",
		"Pemrosesan lokal": "로컬 처리", "Dengar suara sendiri": "내 목소리 듣기",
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
		"about_feat_1":              "•  任务栏：实时玻璃、亚克力、透明、纯色样式及圆角。",
		"about_feat_2":              "•  内存与 CPU：实时监控、安全后台清理、Balanced RAM 与 EcoQoS。",
		"about_feat_3":              "•  麦克风与耳机：Lite (RNNoise) / AI 降噪与 VB-CABLE 音频路由。",
		"about_feat_4":              "•  个性化：95% 高清自定义背景、动漫 4K 图库与收藏夹。",
		"Riwayat Pembaruan (Changelog)": "更新日志 (Changelog)",
		"Kelola aplikasi latar & pantau performa real-time": "管理后台应用并实时监控性能",
		"Daftar aplikasi": "应用列表", "Pilih aplikasi": "选择应用", "Semua aplikasi": "所有应用",
		"Aplikasi": "应用", "Tindakan": "操作", "Aturan otomatis": "自动规则",
		"Hemat CPU": "CPU 节能", "Trim sekarang": "立即清理", "Muat ulang": "刷新",
		"Cek update": "检查更新", "Simulasi Update": "模拟更新", "Reset Simulasi": "重置模拟",
		"Nanti": "稍后", "Mulai ulang Senja": "重启 Senja",
		"Perangkat input": "输入设备", "Level sinyal": "信号电平", "Pengaturan suara": "声音设置",
		"Pemrosesan lokal": "本地处理", "Dengar suara sendiri": "监听自己声音",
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
		"about_feat_1":              "•  Barra de tareas: Estilos Cristal, Acrílico, Transparente, Sólido y esquinas redondeadas.",
		"about_feat_2":              "•  RAM y CPU: Monitor en vivo, limpieza segura, Balanced RAM y EcoQoS.",
		"about_feat_3":              "•  Micrófono y Auriculares: Reducción de ruido Lite (RNNoise) / IA y ruta VB-CABLE.",
		"about_feat_4":              "•  Personalización: Fondo personalizado nítido al 95%, galería Anime 4K y Favoritos.",
		"Riwayat Pembaruan (Changelog)": "Historial de cambios (Changelog)",
		"Kelola aplikasi latar & pantau performa real-time": "Gestiona apps en segundo plano y rendimiento en vivo",
		"Daftar aplikasi": "Lista de apps", "Pilih aplikasi": "Elegir apps", "Semua aplikasi": "Todas las apps",
		"Aplikasi": "App", "Tindakan": "Acción", "Aturan otomatis": "Reglas automáticas",
		"Hemat CPU": "Ahorro CPU", "Trim sekarang": "Liberar ahora", "Muat ulang": "Recargar",
		"Cek update": "Buscar actualizaciones", "Simulasi Update": "Simular actualización", "Reset Simulasi": "Reiniciar",
		"Nanti": "Luego", "Mulai ulang Senja": "Reiniciar Senja",
		"Perangkat input": "Dispositivo de entrada", "Level sinyal": "Nivel de señal", "Pengaturan suara": "Ajustes de voz",
		"Pemrosesan lokal": "Procesamiento local", "Dengar suara sendiri": "Escucharme",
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
		"about_feat_1":              "•  Barre des tâches : Styles Verre, Acrylique, Clair, Uni & coins arrondis en direct.",
		"about_feat_2":              "•  RAM & CPU : Moniteur temps réel, nettoyage sûr, Balanced RAM & EcoQoS.",
		"about_feat_3":              "•  Micro & Casque : Réduction de bruit Lite (RNNoise) / IA & routage VB-CABLE.",
		"about_feat_4":              "•  Personnalisation : Fond personnalisé 95% net, galerie Anime 4K & Favoris.",
		"Riwayat Pembaruan (Changelog)": "Historique des mises à jour (Changelog)",
		"Kelola aplikasi latar & pantau performa real-time": "Gérer les apps en arrière-plan et la performance en direct",
		"Daftar aplikasi": "Liste des apps", "Pilih aplikasi": "Choisir apps", "Semua aplikasi": "Toutes les apps",
		"Aplikasi": "App", "Tindakan": "Action", "Aturan otomatis": "Règles automatiques",
		"Hemat CPU": "Éco CPU", "Trim sekarang": "Libérer", "Muat ulang": "Actualiser",
		"Cek update": "Vérifier les mises à jour", "Simulasi Update": "Simuler MAJ", "Reset Simulasi": "Réinitialiser",
		"Nanti": "Plus tard", "Mulai ulang Senja": "Redémarrer Senja",
		"Perangkat input": "Périphérique d'entrée", "Level sinyal": "Niveau du signal", "Pengaturan suara": "Réglages audio",
		"Pemrosesan lokal": "Traitement local", "Dengar suara sendiri": "Retour micro",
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
		"about_feat_1":              "•  Taskleiste: Glas, Acryl, Klar, Einfarbig & runde Ecken in Echtzeit.",
		"about_feat_2":              "•  RAM & CPU: Live-Monitor, sicheres Trimmen, Balanced RAM & EcoQoS.",
		"about_feat_3":              "•  Mikrofon & Headset: Lite (RNNoise) / KI-Rauschunterdrückung & VB-CABLE.",
		"about_feat_4":              "•  Personalisierung: 95% klares Hintergrundbild, Anime-4K-Galerie & Favoriten.",
		"Riwayat Pembaruan (Changelog)": "Änderungsprotokoll (Changelog)",
		"Kelola aplikasi latar & pantau performa real-time": "Hintergrund-Apps verwalten & Leistung live überwachen",
		"Daftar aplikasi": "App-Liste", "Pilih aplikasi": "Apps wählen", "Semua aplikasi": "Alle Apps",
		"Aplikasi": "App", "Tindakan": "Aktion", "Aturan otomatis": "Automatische Regeln",
		"Hemat CPU": "CPU-Sparmodus", "Trim sekarang": "Jetzt trimmen", "Muat ulang": "Neu laden",
		"Cek update": "Nach Updates suchen", "Simulasi Update": "Update testen", "Reset Simulasi": "Zurücksetzen",
		"Nanti": "Später", "Mulai ulang Senja": "Senja neu starten",
		"Perangkat input": "Eingabegerät", "Level sinyal": "Signalpegel", "Pengaturan suara": "Klangeinstellungen",
		"Pemrosesan lokal": "Lokale Verarbeitung", "Dengar suara sendiri": "Mithören",
	},
}

func (n *nativeGlassPanel) activeLang() string {
	if n.langCode == "" {
		c := strings.TrimSpace(loadConfig().language)
		if c == "" {
			c = "en"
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
	case "about_feat_1":
		return "•  Taskbar: Gaya Kaca, Akrilik, Bening, Solid & sudut membulat Windows secara real-time."
	case "about_feat_2":
		return "•  RAM & CPU: Pemantauan memori/CPU, trim aman aplikasi latar, Balanced RAM & EcoQoS."
	case "about_feat_3":
		return "•  Mikrofon & Headset: Peredam bising Lite (RNNoise) / AI serta perutean VB-CABLE."
	case "about_feat_4":
		return "•  Personalisasi: Foto background custom 95% jernih, galeri Anime 4K, dan tab Favorit."
	case "cl_1315":
		return "Otomatis pasang VB-CABLE di Senja-Setup.exe & tombol 1-klik Pasang VB-CABLE di tab Mikrofon."
	case "cl_1314":
		return "UI Liquid Glass baru, ikon Icons8, smooth scroll 60 FPS, galeri Anime 4K + Favorit, profil About real-time, multi-bahasa, & modal blur."
	case "cl_134":
		return "Audio VB-CABLE & Dengar suara sendiri menunggu prebuffer ~50 ms dengan prioritas Windows MMCSS Audio agar bebas stutter saat game."
	case "cl_133":
		return "Perbaikan rute audio virtual via WASAPI shared mode & gate RNNoise 20 ms agar ketukan keyboard tidak memicu mic."
	case "cl_132":
		return "Pengiriman audio olahan RNNoise ke VB-CABLE (CABLE Input / Senja Microphone) untuk semua platform suara & game."
	case "cl_131":
		return "Pengurangan noise sisa RNNoise, skip scan idle saat aturan nonaktif, & proses updater Rust terpisah."
	case "cl_130":
		return "Manajemen RAM & CPU otomatis (Balanced RAM & EcoQoS), pemantauan sistem, dan kontrol mikrofon lokal."
	case "cl_120":
		return "Panel native glass, pembaruan otomatis/manual dengan verifikasi SHA-256, dan tata letak Settings baru."
	}
	return key
}

func (n *nativeGlassPanel) drawLangDropdown(ink, muted, card, edge uint32) {
	v := n.langDropdownMotion.value
	if v <= 0.01 {
		return
	}
	t := n.tokens()
	dy := int((1 - v) * 8)
	gx, gy, gw, gh := 24, 368-dy, 690, 86
	n.drawFluentCard(gx, gy, gw, gh, 12, scaleAlpha(card, v), scaleAlpha(edge, v))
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
		n.drawFluentCard(bx, by, cellW, cellH, 8, scaleAlpha(bg, v), scaleAlpha(bd, v))
		if v > 0.25 {
			n.drawSidebarPNG("flag_"+opt.Code, bx+10, by+7, 18)
		}
		n.drawText(opt.Name, bx+34, by+7, cellW-42, 18, 10, opt.Code == active, scaleAlpha(ink, v), false, true)
		n.endPress(saved)
	}
}
