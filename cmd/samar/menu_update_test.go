//go:build windows

package main

import (
	"samar/internal/updatestate"
	"testing"
	"time"
)

func TestUpdateActionAvailability(t *testing.T) {
	for _, c := range []struct {
		phase                  uint32
		pending, enabled, mark bool
		label                  string
	}{
		{0, false, true, false, "Cek update"}, {1, true, false, true, "Pembaruan"},
		{2, true, false, true, "Pembaruan"}, {3, true, false, true, "Pembaruan"},
		{4, false, true, false, "Cek update"}, {5, false, true, false, "Cek update"},
		{5, true, true, true, "Perbarui"}, {6, true, true, true, "Perbarui"}, {6, false, true, false, "Cek update"},
	} {
		label, _, enabled, mark := updatePresentation(c.phase, c.pending, "1.1.7")
		if label != c.label || enabled != c.enabled || mark != c.mark {
			t.Fatalf("%+v: %s %v %v", c, label, enabled, mark)
		}
		n := nativeGlassPanel{activePage: pageUpdate, updatePhase: c.phase, updateAvailable: c.pending}
		if n.controlEnabled(7) != c.enabled {
			t.Fatalf("control state %+v", c)
		}
	}
}

func TestDownloadProgressUpdatesImmediatelyAndNeverMovesBackward(t *testing.T) {
	start := time.Now()
	m := nativeDownloadMotion{}
	m.target(.4, start)
	m.advance(start.Add(80 * time.Millisecond))
	if m.value <= 0 || m.value > .4 {
		t.Fatal(m)
	}
	prev := m.value
	m.target(.8, start.Add(80*time.Millisecond))
	m.advance(start.Add(160 * time.Millisecond))
	if m.value <= prev || m.value > .8 {
		t.Fatal("progress did not advance smoothly", m)
	}
	m.target(.1, start.Add(time.Second))
	if m.to != .8 {
		t.Fatal("bar moved backward", m)
	}
}

func TestDownloadCopyRealMeasurements(t *testing.T) {
	d := updatestate.Download{Done: 2500000, Total: 10000000, Elapsed: 2 * time.Second}
	amount, speed, eta := downloadCopy(d)
	if amount != "2.50 / 10.00 MB" || speed != "1.25 MB/s" || eta != "Sisa 6 dtk" {
		t.Fatal(amount, speed, eta)
	}
	d.Done = 0
	d.Elapsed = 0
	amount, speed, eta = downloadCopy(d)
	if amount != "0.00 / 10.00 MB" || speed != "-- MB/s" || eta != "Menghitung..." {
		t.Fatal(amount, speed, eta)
	}
	d.Total = 0
	amount, _, eta = downloadCopy(d)
	if amount != "0.00 / -- MB" || eta != "Waktu belum diketahui" {
		t.Fatal(amount, eta)
	}
}

func TestUpdateNoticeNeverPulses(t *testing.T) {
	start := time.Now()
	if scale, active := updateNoticeScale(time.Time{}, start); scale != 1 || active {
		t.Fatal("idle badge animates")
	}
}

func TestReadyPromptCanBeDeferredWithoutApplying(t *testing.T) {
	n := nativeGlassPanel{preview: true, activePage: pageUpdate, updatePhase: 7, updateAvailable: true, pressed: -1, keyPressed: -1}
	if !n.showReadyPrompt() || !n.controlEnabled(7) {
		t.Fatal("invalid ready controls")
	}
	n.choose(cmdRefresh)
	if n.showReadyPrompt() || n.updatePhase != 7 || len(n.actions) != 0 || !n.controlEnabled(7) {
		t.Fatal("Nanti applied or lost update")
	}
	label, _, enabled, _ := updatePresentation(7, true, "1.1.12")
	if label != "Mulai ulang" || !enabled {
		t.Fatal(label, enabled)
	}
	reopened := nativeGlassPanel{updatePhase: 7, updateAvailable: true}
	if !reopened.showReadyPrompt() {
		t.Fatal("lost ready prompt on reopening")
	}
}
