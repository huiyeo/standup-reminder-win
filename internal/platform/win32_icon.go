//go:build windows

package platform

import (
	"encoding/binary"
	"math"
	"unsafe"
)

// createStatusIcon synthesizes a crisp 32x32 ARGB Win32 HICON in memory
// showing a clean colored circle with a minimalist white standing figure inside.
func createStatusIcon(r, g, b uint8) uintptr {
	const size = 32
	const headerSize = 40
	xorSize := size * size * 4
	andRowBytes := ((size + 31) / 32) * 4
	andSize := andRowBytes * size
	buf := make([]byte, headerSize+xorSize+andSize)

	// BITMAPINFOHEADER
	binary.LittleEndian.PutUint32(buf[0:4], headerSize)
	binary.LittleEndian.PutUint32(buf[4:8], uint32(size))
	binary.LittleEndian.PutUint32(buf[8:12], uint32(size*2)) // height * 2 for XOR + AND
	binary.LittleEndian.PutUint16(buf[12:14], 1)             // planes
	binary.LittleEndian.PutUint16(buf[14:16], 32)            // 32bpp BGRA
	binary.LittleEndian.PutUint32(buf[16:20], 0)             // BI_RGB
	binary.LittleEndian.PutUint32(buf[20:24], uint32(xorSize+andSize))

	cx, cy := float64(size-1)/2.0, float64(size-1)/2.0
	outerR := 14.5

	// DIB is bottom-up
	for y := 0; y < size; y++ {
		dy := float64(y) - cy
		for x := 0; x < size; x++ {
			dx := float64(x) - cx
			dist := math.Sqrt(dx*dx + dy*dy)

			var pr, pg, pb, pa uint8
			if dist <= outerR+0.5 {
				alpha := 1.0
				if dist > outerR-0.5 {
					alpha = outerR + 0.5 - dist
				}
				if alpha < 0 {
					alpha = 0
				}
				if alpha > 1 {
					alpha = 1
				}
				pr, pg, pb = r, g, b
				pa = uint8(alpha * 255)

				// Draw a clean minimalist white standing glyph inside the circle
				if isStandingGlyphPixel(x, y) {
					pr, pg, pb = 255, 255, 255
					pa = 255
				}
			}

			row := size - 1 - y
			off := headerSize + (row*size+x)*4
			buf[off+0] = pb
			buf[off+1] = pg
			buf[off+2] = pr
			buf[off+3] = pa
		}
	}

	hIcon, _, _ := procCreateIconFromResourceEx.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		1,          // fIcon = TRUE
		0x00030000, // dwVer
		size,
		size,
		0,
	)
	return hIcon
}

// isStandingGlyphPixel draws a simple, recognizable standing person icon in 32x32 coords.
func isStandingGlyphPixel(x, y int) bool {
	// Head: circle centered at (15.5, 8.5), radius 2.6
	hx := float64(x) - 15.5
	hy := float64(y) - 8.5
	if hx*hx+hy*hy <= 2.6*2.6 {
		return true
	}
	// Shoulders & arms: y in [12, 14], x in [10, 21]
	if y >= 12 && y <= 14 && x >= 10 && x <= 21 {
		return true
	}
	// Torso: y in [12, 19], x in [13, 18]
	if y >= 12 && y <= 19 && x >= 13 && x <= 18 {
		return true
	}
	// Left leg: y in [20, 25], x in [13, 14]
	if y >= 20 && y <= 25 && (x == 13 || x == 14) {
		return true
	}
	// Right leg: y in [20, 25], x in [17, 18]
	if y >= 20 && y <= 25 && (x == 17 || x == 18) {
		return true
	}
	return false
}
