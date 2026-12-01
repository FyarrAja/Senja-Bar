//go:build windows

package main

import (
	"bytes"
	"embed"
	"image"
	"image/draw"
	_ "image/png"
	"unsafe"
)

//go:embed assets/icons8/*.png
var sidebarIconsFS embed.FS

var sidebarIconCache = map[string]uintptr{}
var sidebarIconPixels = map[string][]byte{}

// drawSidebarPNG draws an embedded square Icons8 PNG using GDI+ premultiplied ARGB.
func (n *nativeGlassPanel) drawSidebarPNG(name string, x, y, size int) bool {
	return n.drawSidebarPNGRect(name, x, y, size, size)
}

func (n *nativeGlassPanel) drawSidebarPNGRect(name string, x, y, w, h int) bool {
	if n.graphics == 0 {
		return false
	}
	bmp := sidebarIconCache[name]
	if bmp == 0 {
		raw, err := sidebarIconsFS.ReadFile("assets/icons8/" + name + ".png")
		if err != nil {
			return false
		}
		img, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			return false
		}
		b := img.Bounds()
		rgba := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
		// Convert NRGBA to BGRA premultiplied for GDI+ PixelFormat32bppPARGB (0x26200A).
		pix := rgba.Pix
		for i := 0; i < len(pix); i += 4 {
			r, g, bl, a := uint32(pix[i]), uint32(pix[i+1]), uint32(pix[i+2]), uint32(pix[i+3])
			pix[i] = byte((bl * a) / 255)
			pix[i+1] = byte((g * a) / 255)
			pix[i+2] = byte((r * a) / 255)
			pix[i+3] = byte(a)
		}
		nativeG(
			"GdipCreateBitmapFromScan0",
			uintptr(b.Dx()),
			uintptr(b.Dy()),
			uintptr(rgba.Stride),
			0x26200A,
			uintptr(unsafe.Pointer(&pix[0])),
			uintptr(unsafe.Pointer(&bmp)),
		)
		if bmp == 0 {
			return false
		}
		sidebarIconCache[name] = bmp
		sidebarIconPixels[name] = pix
	}
	x = int(n.projectX(float32(x)))
	nativeG("GdipSetInterpolationMode", n.graphics, 7)
	nativeG("GdipDrawImageRectI", n.graphics, bmp, uintptr(x), uintptr(y), uintptr(w), uintptr(h))
	return true
}
