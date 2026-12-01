//go:build windows

package main

import (
	"samar/internal/resources"
	"testing"
	"time"
)

func TestBalancedAndEcoControlsShareApplicationPage(t *testing.T) {
	n := nativeGlassPanel{preview: true, resourcePage: true}
	defer n.endAnimation()
	n.layoutResourceControls()
	n.resources.config = resources.Config{Paths: []string{"notes.exe"}, EcoCPU: true, IdleMinutes: 5}
	n.resources.rows = []resourceRow{{path: "notes.exe"}}
	if n.controlAt(testContentX(675), testContentY(136)) != 20 || n.controlAt(testContentX(675), testContentY(244)) != 21 {
		t.Fatal("Balanced and Eco CPU must be reachable on the main page")
	}
	if !n.controlEnabled(12) || n.controlEnabled(35) || n.controlEnabled(36) || n.nextFocus(20, 1) != 21 || n.nextFocus(21, 1) != 37 {
		t.Fatal("retired tab still interactive or main-page focus order is wrong")
	}
	n.resourceAction(308)
	c := n.resources.config
	if !c.Automatic || !c.EcoCPU || c.IdleWait() != 5*time.Minute || !c.Selected("notes.exe") {
		t.Fatalf("Balanced toggle changed unrelated preferences: %+v", c)
	}
	n.resourceAction(309)
	if !n.resources.config.Automatic || n.resources.config.EcoCPU {
		t.Fatal("Eco toggle changed Balanced state")
	}
}

func TestScopePopoverIsolatesInputAndPreservesSelection(t *testing.T) {
	n := nativeGlassPanel{preview: true, resourcePage: true}
	defer n.endAnimation()
	n.resources.loaded = true
	n.resources.config = resources.Config{Paths: []string{"notes.exe"}, Automatic: true}
	n.resources.rows = []resourceRow{{path: "notes.exe"}}
	n.resourceAction(320)
	for _, i := range []int{12, 20, 21, 22, 23, 25, 37} {
		if n.controlEnabled(i) {
			t.Fatalf("control %d remains interactive behind scope popover", i)
		}
	}
	if n.focus != 31 || n.nextFocus(31, 1) != 30 {
		t.Fatal("scope selection does not capture keyboard focus")
	}
	n.resourceAction(330)
	if !n.controlEnabled(12) || n.controlEnabled(30) || !n.resources.config.Automatic || !n.resources.config.Selected("notes.exe") {
		t.Fatal("closing the popover must restore the list and preserve preferences")
	}
}

func TestPerAppToggleWorksInAllAndSelectedScopes(t *testing.T) {
	c := resources.Config{AllBackground: true, Automatic: true, EcoCPU: true, Paths: []string{"legacy.exe"}}
	toggleResourceApp(&c, "notes.exe")
	if c.Selected("notes.exe") || !c.Selected("other.exe") || !c.AllBackground || !c.Automatic || !c.EcoCPU {
		t.Fatal("app off changed global policy", c)
	}
	toggleResourceApp(&c, "NOTES.exe")
	if !c.Selected("notes.exe") || len(c.ExcludedPaths) != 0 {
		t.Fatal("app on did not remove exclusion", c)
	}
	toggleResourceApp(&c, "installed:metadata")
	if len(c.ExcludedPaths) != 0 {
		t.Fatal("unresolved metadata can be enabled")
	}
	c.AllBackground = false
	toggleResourceApp(&c, "notes.exe")
	if !c.Selected("notes.exe") || !c.Selected("legacy.exe") {
		t.Fatal("selected mode lost previous choices")
	}
	toggleResourceApp(&c, "NOTES.exe")
	if c.Selected("notes.exe") || !c.Selected("legacy.exe") {
		t.Fatal("selected mode app off changed another choice")
	}
	n := nativeGlassPanel{resourcePage: true}
	n.resources.config.AllBackground = true
	n.resources.rows = []resourceRow{{path: "notes.exe"}}
	if !n.controlEnabled(12) || !n.controlEnabled(25) || !n.controlEnabled(37) || n.controlEnabled(27) {
		t.Fatal("all-background page must expose scope and list, not advanced rules")
	}
}

func TestResourceScopeDropdownChangesLayoutWithoutLosingChoices(t *testing.T) {
	n := nativeGlassPanel{preview: true, resourcePage: true}
	defer n.endAnimation()
	n.resources.config = resources.Config{AllBackground: true, Paths: []string{"notes.exe"}, ExcludedPaths: []string{"other.exe"}}
	n.resourceAction(320)
	n.resourceAction(331)
	if n.resources.config.AllBackground || !n.controlEnabled(25) || !n.controlEnabled(12) && len(n.resources.rows) > 0 || len(n.resources.config.Paths) != 1 {
		t.Fatal("selected scope layout lost choices")
	}
	n.resourceAction(320)
	n.resourceAction(330)
	if !n.resources.config.AllBackground || n.resources.config.Selected("other.exe") || !n.controlEnabled(25) || n.controlEnabled(19) {
		t.Fatal("all scope must preserve exclusions and expose search")
	}
	n.layoutResourceControls()
	if !n.controlEnabled(22) || !n.controlEnabled(23) {
		t.Fatal("all-scope actions unavailable")
	}
}

func TestTrimRowHitboxAndKeyboardFocus(t *testing.T) {
	n := nativeGlassPanel{resourcePage: true}
	n.layoutResourceControls()
	n.resources.config = resources.Config{AllBackground: true, ExcludedPaths: []string{"skip.exe"}}
	n.resources.rows = []resourceRow{
		{path: "notes.exe", pid: 123, created: 456},
		{path: "skip.exe", pid: 345, created: 678},
		{path: "active.exe"},
	}
	if n.controlAt(testContentX(40), testContentY(resourceRowY+20)) != 12 || n.controlAt(testContentX(400), testContentY(resourceRowY+20)) != 80 || nativeControlCommands[80] != 340 {
		t.Fatal("row selection and trim do not have separate hitboxes")
	}
	if n.nextFocus(12, 1) != 80 || n.nextFocus(80, 1) != 13 || n.controlEnabled(81) || n.controlEnabled(82) {
		t.Fatal("keyboard focus or excluded/protected trim state is wrong")
	}
}

func TestResourceRowsHaveReadableVerticalRhythm(t *testing.T) {
	n := nativeGlassPanel{resourcePage: true}
	n.layoutResourceControls()
	for i := 0; i < resourcePageSize; i++ {
		if height := nativeControlBoxes[12+i][3]; height < 36 {
			t.Fatalf("row %d height = %d; want at least 36", i, height)
		}
	}
}

func TestResourceActionsFitBelowTitleBar(t *testing.T) {
	n := nativeGlassPanel{resourcePage: true}
	n.layoutResourceControls()
	contentHeight := nativePanelHeight - nativeTitleBarHeight

	for _, control := range []int{18, 19, 22, 23} {
		box := nativeControlBoxes[control]
		if box[1]+box[3] > contentHeight {
			t.Fatalf("control %d ends at %d; content height is %d", control, box[1]+box[3], contentHeight)
		}
	}
}

func TestSilentResourceRefreshKeepsResultAndDoesNotMovePressedRow(t *testing.T) {
	n := nativeGlassPanel{resourcePage: true, focus: 80, pressed: 80, keyPressed: -1}
	r := &n.resources
	r.config.AllBackground = true
	r.rows = []resourceRow{{path: "notes.exe", pid: 123, created: 456}}
	r.refreshing = true
	r.message = "Auto Trim: 1 proses."
	r.results = make(chan resourceScan, 1)
	r.results <- resourceScan{rows: []resourceRow{{path: "other.exe", pid: 234, created: 567}}}
	n.acceptResourceScan()
	if r.rows[0].path != "notes.exe" || !r.refreshing {
		t.Fatal("refreshed a row mid-click")
	}
	n.pressed = -1
	n.acceptResourceScan()
	if r.rows[0].path != "other.exe" || r.refreshing || n.focus != -1 || r.message != "Auto Trim: 1 proses." {
		t.Fatal("refresh lost the result message or kept focus on a different target")
	}
}
