package resources

import (
	"strings"
	"testing"
)

func TestAutoTrimUsesTheCombinedWorkingSetOfAnEligibleApp(t *testing.T) {
	c := Config{Automatic: true, Paths: []string{"notes.exe"}, MemoryPercent: 95, IdleMinutes: 10, CooldownMinutes: 120}
	a := Candidate{Path: "notes.exe", WorkingSet: 250 * MiB, Minimized: true}
	b := Candidate{Path: "NOTES.EXE", WorkingSet: 150 * MiB, Minimized: true}
	other := Candidate{Path: "other.exe", WorkingSet: 700 * MiB, Minimized: true}
	protected := Candidate{Path: a.Path, WorkingSet: 900 * MiB, Minimized: true, Protected: "audio"}
	sample := []Candidate{a, b, other, protected}
	totals := trimmableWorkingSets(sample, c, true, false)
	if totals["notes.exe"] != 400*MiB || len(totals) != 1 {
		t.Fatalf("incorrect app totals: %v", totals)
	}
	for _, p := range []Candidate{a, b} {
		if !trimRequested(p, c, false, totals[strings.ToLower(p.Path)], 0) {
			t.Fatal("first qualifying sample must trim, regardless of legacy delay and system threshold")
		}
	}
	if trimRequested(a, c, false, 400*MiB-1, 0) {
		t.Fatal("trimmed below the threshold")
	}
}

func TestBalancedIgnoresLegacyAggressiveThreshold(t *testing.T) {
	c := Config{Automatic: true, AutoTrimMiB: 256}
	p := Candidate{WorkingSet: 399 * MiB}
	if trimRequested(p, c, false, p.WorkingSet, 0) {
		t.Fatal("legacy threshold bypassed Balanced")
	}
}

func TestBalancedBudgetPrefersLargeEligibleApps(t *testing.T) {
	c := Config{Automatic: true, AllBackground: true, ExcludedPaths: []string{"excluded.exe"}}
	all := []Candidate{
		{PID: 1, Path: "notes.exe", WorkingSet: 1100 * MiB, Minimized: true},
		{PID: 2, Path: "browser.exe", WorkingSet: 800 * MiB, Minimized: true},
		{PID: 3, Path: "BROWSER.EXE", WorkingSet: 650 * MiB, Minimized: true},
		{PID: 4, Path: "music.exe", WorkingSet: 2000 * MiB, Minimized: true, Protected: "audio"},
		{PID: 5, Path: "excluded.exe", WorkingSet: 3000 * MiB, Minimized: true},
		{PID: 6, Path: "game.exe", WorkingSet: 4000 * MiB, Minimized: true},
	}
	last := func(p Candidate) uint64 {
		if p.PID == 3 {
			return 650 * MiB
		}
		return 0
	}
	if got := balancedTarget(all, c, true, false, last); got != 2 {
		t.Fatalf("picked PID %d, want 2", got)
	}
	for _, flags := range [][2]bool{{false, false}, {true, true}} {
		if got := balancedTarget(all, c, flags[0], flags[1], last); got != 0 {
			t.Fatalf("protection bypassed: %v", got)
		}
	}
}

func TestAutoTrimGrowthAndImmediateManualTrim(t *testing.T) {
	c := Config{Automatic: true}
	p := Candidate{WorkingSet: 600 * MiB}
	for _, last := range []uint64{600 * MiB, 480 * MiB, 700 * MiB} {
		if trimRequested(p, c, false, 1024*MiB, last) {
			t.Fatalf("unchanged or modestly grown app retrimmed: %d", last)
		}
	}
	if !trimRequested(p, c, false, 1024*MiB, 450*MiB) {
		t.Fatal("meaningful growth must trim on the next sample without waiting")
	}
	p.WorkingSet = MiB
	if trimRequested(p, c, false, 1024*MiB, 0) || trimRequested(Candidate{WorkingSet: 1024 * MiB}, Config{}, false, 1024*MiB, 0) {
		t.Fatal("auto trim should skip tiny processes or a disabled policy")
	}
	if !trimRequested(p, Config{CooldownMinutes: 120}, true, 0, 600*MiB) {
		t.Fatal("manual trim must not wait or require auto trim")
	}
}

func TestTrimProtectionAppliesWithoutAnIdleGate(t *testing.T) {
	c := Config{AllBackground: true, ExcludedPaths: []string{"excluded.exe"}}
	p := Candidate{Path: "notes.exe", WorkingSet: 800 * MiB, Minimized: true}
	if !canTrim(p, c, true, false) || canTrim(p, c, false, false) || canTrim(p, c, true, true) {
		t.Fatal("unsafe screen/audio policy")
	}
	for _, p := range []Candidate{
		{Path: p.Path},
		{Path: p.Path, Protected: "audio", Minimized: true},
		{Path: "FiveM.exe", Minimized: true},
		{Path: "excluded.exe", Minimized: true},
	} {
		if canTrim(p, c, true, false) {
			t.Fatalf("protected process eligible: %+v", p)
		}
	}
}

func TestTrimPausesOnBusyOrUnverifiedWindows(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		fullscreen bool
		cpu        float64
		paused     bool
	}{
		{"desktop with headroom", "taskmgr.exe", false, 79, false},
		{"busy CPU", "taskmgr.exe", false, 80, true},
		{"unknown CPU", "taskmgr.exe", false, -1, true},
		{"windowed FiveM", "C:\\FiveM\\FiveM_b3889_GTAProcess.exe", false, 20, true},
		{"fullscreen", "app.exe", true, 20, true},
		{"unknown foreground", "", false, 20, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := trimPauseReason(tc.path, tc.fullscreen, tc.cpu); (got != "") != tc.paused {
				t.Fatalf("pause reason = %q, want paused = %t", got, tc.paused)
			}
		})
	}
}

func TestManualTrimPicksOneEligibleProcess(t *testing.T) {
	c := Config{AllBackground: true}
	all := []Candidate{
		{PID: 1, Path: "notes.exe", WorkingSet: 300 * MiB, Minimized: true},
		{PID: 2, Path: "NOTES.EXE", WorkingSet: 350 * MiB, Minimized: true},
		{PID: 3, Path: "browser.exe", WorkingSet: 600 * MiB, Minimized: true},
		{PID: 4, Path: "notes.exe", WorkingSet: 700 * MiB, Minimized: true, Protected: "audio"},
	}
	for path, want := range map[string]uint32{"": 3, "notes.exe": 2, "closed.exe": 0} {
		if got := manualTrimTarget(all, c, true, false, path); got != want {
			t.Errorf("target %q: PID %d, want %d", path, got, want)
		}
	}
}

func TestCPULoadCountsIdleInsideKernelTime(t *testing.T) {
	before := systemCPUTimes{idle: 100, kernel: 150, user: 100}
	for _, tc := range []struct {
		after systemCPUTimes
		want  float64
	}{
		{systemCPUTimes{idle: 105, kernel: 170, user: 130}, 90},
		{systemCPUTimes{idle: 150, kernel: 200, user: 100}, 0},
		{before, -1},
		{systemCPUTimes{idle: 99, kernel: 170, user: 130}, -1},
	} {
		if got := systemCPULoad(before, tc.after); got != tc.want {
			t.Errorf("CPU after %+v = %.1f, want %.1f", tc.after, got, tc.want)
		}
	}
}

func TestBalancedTargetsTrimMultiProcessAppsUpToBatchLimit(t *testing.T) {
	c := Config{Automatic: true, AllBackground: true}
	all := []Candidate{
		{PID: 10, Path: "brave.exe", WorkingSet: 220 * MiB, Minimized: true},
		{PID: 11, Path: "brave.exe", WorkingSet: 180 * MiB, Minimized: true},
		{PID: 12, Path: "brave.exe", WorkingSet: 140 * MiB, Minimized: true},
		{PID: 13, Path: "brave.exe", WorkingSet: 10 * MiB, Minimized: true},
		{PID: 20, Path: "spotify.exe", WorkingSet: 300 * MiB, Minimized: true},
		{PID: 21, Path: "spotify.exe", WorkingSet: 150 * MiB, Minimized: true},
		{PID: 30, Path: "small.exe", WorkingSet: 390 * MiB, Minimized: true},
		{PID: 40, Path: "FiveM.exe", WorkingSet: 3000 * MiB, Minimized: true},
	}
	got := balancedTargets(all, c, true, false, func(Candidate) uint64 { return 0 })
	want := []uint32{10, 11, 12, 20, 21}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got[%d] = %d, want %d (all=%v)", i, got[i], want[i], got)
		}
	}
}

func TestManualTrimTargetsIncludeMultiProcessApp(t *testing.T) {
	c := Config{AllBackground: true}
	all := []Candidate{
		{PID: 1, Path: "brave.exe", WorkingSet: 100 * MiB, Minimized: true},
		{PID: 2, Path: "BRAVE.EXE", WorkingSet: 250 * MiB, Minimized: true},
		{PID: 3, Path: "brave.exe", WorkingSet: 180 * MiB, Minimized: true, Protected: "audio"},
		{PID: 4, Path: "other.exe", WorkingSet: 400 * MiB, Minimized: true},
	}
	got := manualTrimTargets(all, c, true, false, "brave.exe")
	if len(got) != 2 || got[0] != 2 || got[1] != 1 {
		t.Fatalf("got %v, want [2 1]", got)
	}
}

func TestOnlyForegroundWindowBlocksBackgroundMinimizedFlag(t *testing.T) {
	if windowIsBackground(100, 100, false) {
		t.Fatal("foreground non-iconic window must not be treated as background")
	}
	if !windowIsBackground(100, 200, false) {
		t.Fatal("occluded non-foreground window behind active app should be background-eligible")
	}
	if !windowIsBackground(100, 100, true) {
		t.Fatal("iconic window should be background-eligible")
	}
}

func TestAdaptiveTrimConfigAndRefaultBackoff(t *testing.T) {
	if th, b := adaptiveTrimConfig(40); th != 600 || b != 4 {
		t.Fatalf("low RAM got (%d,%d), want (600,4)", th, b)
	}
	if th, b := adaptiveTrimConfig(65); th != 400 || b != 6 {
		t.Fatalf("normal RAM got (%d,%d), want (400,6)", th, b)
	}
	if th, b := adaptiveTrimConfig(82); th != 200 || b != 8 {
		t.Fatalf("high RAM got (%d,%d), want (200,8)", th, b)
	}
	if th, b := adaptiveTrimConfig(90); th != 150 || b != 10 {
		t.Fatalf("critical RAM got (%d,%d), want (150,10)", th, b)
	}
	c := Config{AllBackground: true, Automatic: true}
	p := Candidate{PID: 10, Path: "app.exe", WorkingSet: 350 * MiB, Minimized: true}
	if trimRequestedSmart(p, c, false, 350*MiB, 100*MiB, 200, 0) != true {
		t.Fatal("expected clean candidate with +250 MiB growth to trim")
	}
	if trimRequestedSmart(p, c, false, 350*MiB, 100*MiB, 200, 2) != false {
		t.Fatal("expected refault-striked candidate (min growth 512 MiB) to back off")
	}
}
