//go:build windows

package main

import "testing"

func TestMicPageIsolatesControlsAndPreservesResourcePolicy(t *testing.T) {
	n := nativeGlassPanel{preview: true, resourcePage: true}
	n.mic.loaded = true
	n.resources.config.Automatic = true
	if !n.micAction(cmdMic) || !n.micPage || n.resourcePage {
		t.Fatal("mic navigation failed")
	}
	n.layoutMicControls()
	if n.controlEnabled(20) || n.controlEnabled(41) || !n.controlEnabled(51) || !n.controlEnabled(48) {
		t.Fatal("mic page exposes unrelated controls")
	}
	if n.controlAt(testContentX(250), testContentY(345)) != 51 {
		t.Fatal("voice body hit target mismatch")
	}
	if n.controlAt(testContentX(460), testContentY(250)) != 54 {
		t.Fatal("AI mode control hit target mismatch")
	}
	if !n.resources.config.Automatic {
		t.Fatal("navigation changed resource preference")
	}
	if n.controlEnabled(38) {
		t.Fatal("removed System destination remains active")
	}
	for _, page := range []bool{false, true} {
		n.micPage = page
		for _, id := range []int{49, 50, 51, 54, 64, 65, 68, 70} {
			if n.controlEnabled(id) && !page {
				t.Fatal("hidden mic control active")
			}
		}
	}
}
