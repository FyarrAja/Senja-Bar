//go:build windows

package mic

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractInstallerExePrefersVBCableX64AndKeepsDriverFiles(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files := map[string]string{
		"VBCABLE_Setup.exe":       "x86",
		"VBCABLE_Setup_x64.exe":   "x64",
		"vbcable.inf":             "inf-data",
		"vbaudio_cable64.sys":     "sys-data",
		"../evil_traversal.exe":   "bad",
	}
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	got, err := extractInstallerExe(buf.Bytes(), dir, "VBCABLE_Setup_x64.exe", "VBCABLE_Setup.exe")
	if err != nil {
		t.Fatalf("extractInstallerExe failed: %v", err)
	}
	if filepath.Base(got) != "VBCABLE_Setup_x64.exe" {
		t.Fatalf("expected VBCABLE_Setup_x64.exe, got %s", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "vbcable.inf")); err != nil {
		t.Fatalf("expected vbcable.inf to be extracted alongside setup exe: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "evil_traversal.exe")); !os.IsNotExist(err) {
		t.Fatalf("expected traversal entry to be skipped")
	}
}
