<div align="center">

<img src="cmd/samar/assets/icons8/logo.png" width="72" alt="Senja Bar Logo" />

# Senja Bar

### **Windows taskbar, RAM & CPU, and local AI mic — in one native Liquid Glass bar.**

[![Release](https://img.shields.io/github/v/release/FyarrAja/Senja-Bar?style=flat-square&color=e4e4e7&labelColor=18181b)](https://github.com/FyarrAja/Senja-Bar/releases/latest)
[![Platform](https://img.shields.io/badge/platform-Windows%2011%20x64-3f3f46?style=flat-square&labelColor=18181b)](https://github.com/FyarrAja/Senja-Bar)
[![Stack](https://img.shields.io/badge/stack-Go%20%2B%20Win32%20%2B%20GDI%2B-3f3f46?style=flat-square&labelColor=18181b)](docs/ARCHITECTURE.md)
[![License](https://img.shields.io/github/license/FyarrAja/Senja-Bar?style=flat-square&color=52525b&labelColor=18181b)](LICENSE)

<table>
  <tr>
    <td align="center" width="25%">
      <h3>Liquid Glass</h3>
      <sub>Native Win32 + GDI+<br/>zero WebView2 bloat</sub>
    </td>
    <td align="center" width="25%">
      <h3>60 FPS</h3>
      <sub>Smooth scroll, page reveal,<br/>&amp; frosted blur modals</sub>
    </td>
    <td align="center" width="25%">
      <h3>Local AI Mic</h3>
      <sub>RNNoise + DeepFilterNet3<br/>with VB-CABLE routing</sub>
    </td>
    <td align="center" width="25%">
      <h3>8 Languages</h3>
      <sub>ID · EN · JA · KO<br/>ZH · ES · FR · DE</sub>
    </td>
  </tr>
</table>

[Install](#install) · [Preview](#preview) · [Features](#features) · [Architecture](#architecture) · [Changelog](#changelog) · [Build](#build-from-source)

</div>

---

## Preview

<p align="center">
  <img src="docs/preview.png" width="48%" alt="Senja Bar Liquid Glass Settings" />
  <img src="docs/preview-gallery.png" width="48%" alt="Senja Bar Wallpaper Anime 4K Gallery" />
</p>

<p align="center">
  <sub>Captured from <b>Senja Bar v1.3.14</b> — Liquid Glass panel with 95% custom wallpaper, 2x2 Anime 4K gallery, and smooth 60 FPS motion.</sub>
</p>

---

## Install

1. Unduh **[Senja-Bar.exe](https://github.com/FyarrAja/Senja-Bar/releases/latest/download/Senja-Bar.exe)** atau build `Senja-Fluent.exe` langsung dari source.
2. Jalankan aplikasi — jendela GUI langsung terbuka dan ikon tray aktif di system tray.
3. Konfigurasi, favorit wallpaper, dan cache bitmap disimpan di `%LOCALAPPDATA%\Senja\`.

---

## Features

| Module | What it does | Highlights |
| --- | --- | --- |
| **Taskbar** | Adaptive Windows taskbar appearance | **Glass**, **Acrylic**, **Clear**, **Solid** + rounded corners |
| **RAM & CPU** | Installed app list & safe memory trimming | **Balanced RAM**, **EcoQoS**, active-app protection, 60 FPS scroll |
| **Microphone & Headset** | Real-time local noise suppression | **Lite** (RNNoise) / **AI** (DeepFilterNet3), **VB-CABLE** auto-route |
| **Personalization** | Custom photo & online 4K gallery | 95% clear backdrop, **Anime 4K** 2×2 grid, **Favorites** tab, 8 languages |
| **About & Update** | Live GitHub profile & verified updates | Real-time `@FyarrAja` card, **Star** link, SHA-256 update verification |

---

## Architecture

Struktur proyek dirancang modular agar mudah dipelajari dan dikembangkan ulang oleh developer:

```text
Senja-Bar/
├── cmd/
│   ├── samar/                 # Native Win32 + GDI+ Liquid Glass UI & tray host
│   │   ├── assets/icons8/     # Embedded Fluent Icons8 PNGs & logo
│   │   ├── about_github.go    # Real-time GitHub profile & avatar loader
│   │   ├── bg_api.go          # Anime 4K gallery (Wallhaven API) & favorites
│   │   ├── bg_image.go        # Custom wallpaper picker, raw cache, & 95% backdrop
│   │   ├── i18n.go            # 8-language runtime dictionary (id/en/ja/ko/zh/es/fr/de)
│   │   ├── menu_native.go     # Main window proc, page renderer, & frosted blur modal
│   │   ├── menu_motion.go     # 60 FPS ticker, hover glow, page reveal, & smooth scroll
│   │   ├── mic_ui.go          # Microphone & Headset controls + dropdowns
│   │   └── resources_ui.go    # RAM & CPU manager + navigation sidebar
│   ├── launcher/              # Single-file Windows launcher
│   └── updater/               # Update process wrapper
├── internal/
│   ├── mic/                   # WASAPI audio worker, RNNoise, DeepFilterNet3, VB-CABLE
│   ├── resources/             # Installed app scanner, RAM trim policy, & EcoQoS
│   ├── systemtools/           # Live RAM/CPU/device snapshot
│   └── updatestate/           # Update download & verification state machine
├── native/                    # C++/WinRT taskbar hooks (ExplorerHooks, ExplorerTAP)
├── rust/                      # Rust engine core & standalone updater
├── docs/                      # Architecture docs, build guide, & UI previews
└── build.ps1                  # Full Windows build script
```

---

## Build from Source

Prasyarat: **Go 1.22+** (Windows x64).

```powershell
# Run unit tests
go test ./cmd/samar/... ./internal/resources/...

# Build native Liquid Glass binary (no console window)
go build -ldflags="-H windowsgui" -o Senja-Fluent.exe ./cmd/samar

# Or build full suite including native C++ / Rust / DeepFilterNet3
./build.ps1
```

---

## Changelog

| Version | Highlights |
| --- | --- |
| **v1.3.14** | Full **Liquid Glass** redesign, **Icons8** Fluent icons, 60 FPS smooth scroll & page reveal, **Anime 4K** 2×2 gallery + **Favorites**, 95% clear custom background, frosted blur close modal, **8 languages**, & live **About** GitHub profile. |
| **v1.3.4** | VB-CABLE & self-monitoring wait ~50 ms prebuffer with Windows MMCSS `Audio` thread priority for stutter-free gaming. |
| **v1.3.3** | Fixed **Send to Discord/FiveM** via WASAPI shared mode & 20 ms RNNoise gate to ignore keyboard taps. |
| **v1.3.2** | Direct RNNoise processed audio routing to `CABLE Input` / `Senja Microphone` (VB-CABLE). |
| **v1.3.1** | Reduced residual RNNoise noise, disabled idle scans when auto rules are off, & separate Rust updater. |
| **v1.3.0** | Added **RAM & CPU** manager (`Balanced RAM`, `EcoQoS`), system monitor, & local microphone processing. |
| **v1.2.0** | Native glass panel, auto/manual updates with SHA-256 verification, & refreshed Settings layout. |

---

<div align="center">
  <sub>Made by <a href="https://github.com/FyarrAja">FyarrAja</a> · Icons by <a href="https://icons8.com/icons">Icons8</a> · Licensed under <a href="LICENSE">GPL-3.0</a></sub>
</div>
