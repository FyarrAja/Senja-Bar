//go:build windows

package main

import (
	"runtime"
	"testing"
	"unsafe"
)

func TestStaticLoaderVisibilityFollowsListState(t *testing.T) {
	n := nativeGlassPanel{resourcePage: true}
	n.resources.loading = true
	if !n.resourceLoaderVisible() {
		t.Fatal("loading list has no status")
	}
	n.resources.loading = false
	if n.resourceLoaderVisible() {
		t.Fatal("completed scan keeps animation alive")
	}
	n.resources.loading = true
	n.resources.config.AllBackground = true
	if !n.resourceLoaderVisible() {
		t.Fatal("all-background list must show the loader")
	}
	n.resourcePage = false
	if n.resourceLoaderVisible() {
		t.Fatal("other page keeps animation alive")
	}
	n.resourcePage = true
	n.closing = true
	if n.resourceLoaderVisible() {
		t.Fatal("closing panel keeps animation alive")
	}
}

func TestResourceLoaderCentersInProjectedList(t *testing.T) {
	n := nativeGlassPanel{projected: true}
	x, y := n.resourceLoaderCenter()
	wantX := n.projectX(resourceListX + resourceListWidth/2)
	wantY := float32(resourceRowY + 2*resourceRowHeight)
	if x != wantX || y != wantY {
		t.Fatalf("loader center = %.0f, %.0f; want %.0f, %.0f", x, y, wantX, wantY)
	}
}

func TestStaticLoadingStateActuallyRenders(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var token uintptr
	input := struct {
		Version            uint32
		Debug              uintptr
		Background, Codecs int32
	}{Version: 1}
	if nativeG("GdiplusStartup", uintptr(unsafe.Pointer(&token)), uintptr(unsafe.Pointer(&input)), 0) != 0 {
		t.Fatal("GDI+ startup")
	}
	defer nativeG("GdiplusShutdown", token)
	pixels := make([]uint32, 900*540)
	n := nativeGlassPanel{}
	if nativeG("GdipCreateBitmapFromScan0", 900, 540, 900*4, 0xe200b, uintptr(unsafe.Pointer(&pixels[0])), uintptr(unsafe.Pointer(&n.image))) != 0 {
		t.Fatal("cube canvas")
	}
	defer nativeG("GdipDisposeImage", n.image)
	nativeG("GdipGetImageGraphicsContext", n.image, uintptr(unsafe.Pointer(&n.graphics)))
	defer nativeG("GdipDeleteGraphics", n.graphics)
	n.drawResourceCubeLoader(0xfff6f7fa)
	nativeG("GdipFlush", n.graphics, 1)
	count := 0
	for _, p := range pixels {
		if p>>24 > 0 {
			count++
		}
	}
	centerX, centerY := resourceListX+resourceListWidth/2, resourceRowY+2*resourceRowHeight
	if count < 60 || pixels[0] != 0 {
		t.Fatalf("static loading state missing: %d pixels (center %d,%d)", count, centerX, centerY)
	}
	runtime.KeepAlive(pixels)
}
