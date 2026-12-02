# Ghost Fluent Landscape Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace Senja's compact square UI with a native 900 × 540 Ghost-inspired Fluent landscape UI and remove the standalone System page.

**Architecture:** Keep the Win32/GDI+ renderer and shared telemetry backend. Author every page directly in the new logical coordinate space; no horizontal projection or Python UI dependency. Resource rows use a dedicated 60 px geometry shared by rendering, loader centering, hit testing, and keyboard navigation.

**Tech Stack:** Go, Win32, GDI+, existing screenshot fixtures and Go tests.

**Spec:** `docs/superpowers/specs/2026-11-30-ghost-fluent-landscape-design.md`

## Global Constraints

- Panel is 900 × 540 logical pixels with a 64 px navigation rail.
- Navigation contains only Taskbar, RAM & CPU, and Mikrofon.
- Geometry remains native 1:1 with no axis-specific scaling.
- No new dependency or animation loop.

## Review Focus

- 96%, 120%, 144%, and 192% DPI: painted controls and hit targets stay aligned.
- Small work areas: DPI clamp keeps full panel visible and centered.
- Resource loading and empty states remain centered inside the wide list.
- Long process and device names truncate without covering memory or actions.
- Keyboard focus never reaches removed System controls.

---

### Task 1: Landscape shell and navigation

**Files:** `cmd/samar/layout_geometry.go`, `cmd/samar/resources_ui.go`, `cmd/samar/menu_native.go`, `cmd/samar/menu_press.go`, related tests.

- [ ] Write failing geometry and navigation tests for 900 × 540, three destinations, and 1:1 mapping.
- [ ] Implement landscape constants and remove the System destination and draw route.
- [ ] Run focused geometry/navigation tests.

### Task 2: Ghost-style application list

**Files:** `cmd/samar/resources_ui.go`, `cmd/samar/resources_controls.go`, `cmd/samar/resources_loader.go`, related tests.

- [ ] Write failing tests for 60 px rows, wide bounds, independent Trim targets, and loader center.
- [ ] Implement wide header controls, search/scope toolbar, 60 px rows, pagination, and footer actions.
- [ ] Run resource UI tests.

### Task 3: Wide Taskbar and Microphone pages

**Files:** `cmd/samar/menu_native.go`, `cmd/samar/mic_ui.go`, `cmd/samar/mic_dropdown.go`, related tests.

- [ ] Write failing hit-target tests for wide page controls.
- [ ] Recompose Taskbar and microphone surfaces into wide columns with unchanged behavior.
- [ ] Run taskbar and microphone UI tests.

### Task 4: Verification and documentation

**Files:** `DESIGN.md`, `.impeccable/design.json`, screenshot fixtures.

- [ ] Run focused tests, then `go test ./...`.
- [ ] Build `Senja-Fluent.exe` and capture Taskbar, RAM & CPU, and Mikrofon at 96% plus resource loading at 120%.
- [ ] Inspect one batched screenshot round, fix material issues once, and confirm once.
- [ ] Update design documentation and run finish review.
