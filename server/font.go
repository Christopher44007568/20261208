package server

import (
	"os"
	"sync"
)

var (
	fontOnce sync.Once
	fontData []byte
)

// embeddedFont returns a real TTF when the host provides DejaVu Sans so the
// browser FontFace API can load it; otherwise a deterministic placeholder is
// used and the endpoint still behaves like a slow font response.
func embeddedFont() []byte {
	fontOnce.Do(func() {
		candidates := []string{
			"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
			"/usr/share/fonts/dejavu/DejaVuSans.ttf",
		}
		for _, path := range candidates {
			if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
				fontData = data
				return
			}
		}
		fontData = []byte("MOCK-FONT-PLACEHOLDER")
	})
	return fontData
}
