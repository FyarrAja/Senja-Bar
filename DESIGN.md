# Senja Bar — Ghost Fluent Landscape

## Direction

Native Windows utility with Ghost Downloader 3's broad desktop composition translated into Senja's Go/Win32/GDI+ renderer. A narrow icon rail, calm graphite canvas, title-level commands, flat grouped surfaces, and high-information list rows make the app read as a Windows 11 utility rather than a stretched compact popup. Ghost's Python/PySide6 runtime and branding are not embedded.

## Tokens

### Graphite Dark (`AppsUseLightTheme = 0`)
- Canvas and hero `#181A1E`, sidebar `#111317`, surface `#24272C`, surface hover `#2B2F35`, subtle `#2B2E34`, well `#101216`.
- Hairline border `#28FFFFFF`, strong border `#40FFFFFF`.
- Primary ink `#F5F7FA`, secondary `#D9DDE3`, muted `#AAB1BC`.
- Primary accent `#4CC2FF`, hover accent `#6BCFFF`, soft accent `#204CC2FF`, text on accent `#001926`.
- Success `#6CCB5F`, warning `#F5B942`, danger ink `#FF99A4`, solid danger `#C42B1C`.

### Fluent Light (`AppsUseLightTheme = 1`)
- Canvas `#F3F3F3`, sidebar `#F7F7F7`, hero `#F3F3F3`, surface `#FFFFFF`, subtle `#FBFBFB`, well `#E6E6E6`.
- Hairline border `#18000000`, strong border `#30000000`.
- Primary ink `#1B1B1B`, secondary `#3D3D3D`, muted `#616161`.
- Primary accent `#0067C0` with white on-fill text; success `#0F7B0F`, warning `#9D5D00`, danger `#C42B1C`.

## Layout

- Panel: `976 × 556` logical pixels, 4 px outer radius, automatic DPI scaling, centered on the active monitor.
- Navigation rail: `72 px`, icon-only, with exactly three destinations: Taskbar, RAM & CPU, and Mikrofon.
- Internal title bar: `48 px`, with branding, centered search, and native window commands.
- Content: `904 × 508 px` native 1:1 coordinate space below the title bar. Drawing, text, icons, focus, and hit targets use identical geometry; no horizontal projection.
- Taskbar: four material choices share one broad row; three preference panels and two actions follow on a landscape grid.
- RAM & CPU: global controls and scope/search form a toolbar. Application rows are `60 px` high with a `32 px` real shell icon, stacked name/status, tabular memory, separate selection, and an `84 × 34` Trim action. Loading is centered from the `788 × 244` list bounds.
- Mikrofon and Output IEM: two-column operating surfaces. Source, preset, and live meter stay left; processing values and the primary monitor/filter switch stay right.
- The standalone System page is removed. Its telemetry backend remains internal because RAM & CPU uses the live RAM/CPU snapshot.

## Interaction

- Windows ToggleSwitch, ProgressBar, keyboard focus rings, title-level commands, and clear hover/selected states follow native Fluent expectations.
- Decorative hover, press, slide, spring, and loading animation stays disabled. State changes render immediately; meters and progress remain event-driven.
- Loading uses three static dots plus `Memuat aplikasi…`; no idle repaint loop.
- Long application/device names truncate before memory and action columns; no control is scaled or flattened.

## Reference and licensing

Layout grammar references [Ghost Downloader 3](https://github.com/xiaoyouchr/ghost-downloader-3), especially its `MSFluentWindow`, 960 × 540 minimum shell, 60 px task cards, 48 px source icons, stacked metadata, and right-side actions. Both projects use GPL-3.0. Senja ports the structure into its existing native renderer rather than adding PySide6/QFluentWidgets.
