//go:build windows

package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"unsafe"
)

func TestLoadScaledBackdropAllResolutions(t *testing.T) {
	var token uintptr
	input := gdiplusStartupInput{gdiplusVersion: 1}
	if s := nativeG("GdiplusStartup", uintptr(unsafe.Pointer(&token)), uintptr(unsafe.Pointer(&input)), 0); s != 0 {
		t.Fatalf("GdiplusStartup failed: %d", s)
	}
	defer nativeG("GdiplusShutdown", token)
	sizes := []struct{ w, h int }{
		{1920, 1080},
		{1080, 1920},
		{2560, 1080},
		{120, 90},
	}
	dir := t.TempDir()
	for i, sz := range sizes {
		p := filepath.Join(dir, "img_"+string(rune('a'+i))+".png")
		img := image.NewRGBA(image.Rect(0, 0, sz.w, sz.h))
		img.Set(0, 0, color.RGBA{200, 120, 80, 255})
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		_ = f.Close()

		bmp, pix := loadScaledBackdrop(p, 974, nativePanelHeight)
		if bmp == 0 || len(pix) != 974*nativePanelHeight*4 {
			t.Fatalf("failed for %dx%d: bmp=%v len=%d", sz.w, sz.h, bmp, len(pix))
		}
		nativeG("GdipDisposeImage", bmp)
	}
}
