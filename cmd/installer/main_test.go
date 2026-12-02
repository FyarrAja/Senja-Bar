//go:build windows

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSafeEntryRejectsTraversal(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Senja Bar")
	for _, bad := range []string{"../evil.exe", "/abs.exe", `a\b.exe`, "C:evil.exe"} {
		if _, err := safeEntry(root, bad); err == nil {
			t.Fatalf("expected error for %q", bad)
		}
	}
	ok, err := safeEntry(root, "Senja-Fluent.exe")
	if err != nil || !strings.HasSuffix(ok, "Senja-Fluent.exe") {
		t.Fatalf("valid entry failed: ok=%q err=%v", ok, err)
	}
}

func TestDefaultInstallDirHasSenjaBar(t *testing.T) {
	t.Setenv("LOCALAPPDATA", `C:\Users\Test\AppData\Local`)
	got := defaultInstallDir()
	want := filepath.Join(`C:\Users\Test\AppData\Local`, "Programs", "Senja Bar")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
