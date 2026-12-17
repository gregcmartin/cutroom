//go:build ignore

// Render the Cutroom split-frame mark at each Mac icon resolution.
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

func inside(x, y, w, h, r float64) bool {
	return math.Hypot(max(0, math.Abs(x)-w+r), max(0, math.Abs(y)-h+r)) <= r
}
func main() {
	for _, size := range []int{16, 32, 128, 256, 512} {
		for scale := 1; scale <= 2; scale++ {
			n := size * scale
			icon := image.NewNRGBA(image.Rect(0, 0, n, n))
			for i := range n {
				for j := range n {
					x := (float64(i)+.5)/float64(n) - .5
					y := (float64(j)+.5)/float64(n) - .5
					if !inside(x, y, .42, .42, .19) {
						continue
					}
					shade := uint8(33 - 25*y)
					pixel := color.NRGBA{shade, shade + 2, shade + 7, 255}
					if inside(x, y, .289, .227, .061) && math.Abs(x+y*.36) > .034 {
						pixel = color.NRGBA{210, 251, 131, 255}
					}
					icon.SetNRGBA(i, j, pixel)
				}
			}
			suffix := ""
			if scale == 2 {
				suffix = "@2x"
			}
			f, err := os.Create(filepath.Join(os.Args[1], fmt.Sprintf("icon_%dx%d%s.png", size, size, suffix)))
			if err != nil {
				panic(err)
			}
			if err = png.Encode(f, icon); err != nil {
				panic(err)
			}
			if err = f.Close(); err != nil {
				panic(err)
			}
		}
	}
}
