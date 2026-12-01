//go:build windows

package main

import "testing"

func TestSystemPollingSkipsIdleRedraw(t *testing.T) {
	n := nativeGlassPanel{}
	n.system.loaded = true
	if n.pollSystem() {
		t.Fatal("idle telemetry polling requested an unnecessary repaint")
	}
	n.system.results = make(chan systemResult, 1)
	n.system.results <- systemResult{snapshot: &n.system.snapshot}
	if !n.pollSystem() {
		t.Fatal("new telemetry result must be accepted")
	}
}

func TestStandaloneSystemPageIsUnavailable(t *testing.T) {
	n := nativeGlassPanel{preview: true, resourcePage: true}
	if n.controlEnabled(38) || nativeControlBoxes[38] != [4]int{} {
		t.Fatal("standalone System UI must stay removed")
	}
}
