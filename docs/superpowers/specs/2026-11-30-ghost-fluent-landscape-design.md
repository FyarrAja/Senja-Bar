# Ghost Fluent Landscape Design

## Intent

Senja becomes a larger landscape Windows utility that keeps its native Go/GDI+ renderer while adopting the proven desktop structure of Ghost Downloader 3: a 64 px navigation rail, broad command surface, title-level actions, and readable 60 px application rows. The System page is removed from the product navigation because its information duplicates the RAM & CPU surface.

## Goals

- Use a 900 × 540 logical-pixel landscape panel, centered on the active monitor and rendered at native 1:1 geometry.
- Keep Taskbar, RAM & CPU, and Mikrofon as the only navigation destinations.
- Recompose every destination for the wide content area instead of stretching the previous 480 px layout.
- Replace the compact software list with 60 px Fluent rows: 40 px app icon, stacked name/status, right-aligned memory, explicit selection control, and separate Trim action.
- Keep loaders centered within the actual list bounds at every supported DPI.
- Preserve all taskbar, resource, and microphone behavior and preferences.

## Non-goals

- Do not add PySide6, QFluentWidgets, Python, or a WebView dependency.
- Do not copy Ghost Downloader branding or downloader-specific copy.
- Do not remove system telemetry used by the RAM & CPU header; only remove the standalone System UI and navigation.
- Do not restore decorative animation.

## Approach

Port Ghost Downloader's layout grammar, not its runtime: Senja remains native Win32/GDI+. Shared geometry constants define the landscape shell and wide resource list. Page-specific control boxes are authored in the same coordinate space as painting and hit testing. The resource page receives the closest structural port because its application list maps directly to Ghost's task rows. Taskbar and microphone pages use wide two-column compositions so no page looks stretched or leaves a dead right half.

## Constraints

- Both projects are GPL-3.0; source-derived layout ideas are license-compatible.
- Minimum supported work area must still fit after DPI clamping.
- Keyboard order, search caret, popovers, focus rings, and row actions must match painted controls.
- Existing dirty worktree changes are preserved.
