package app

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"log"
	"math"
	"os"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"

	"fluentlauncher/internal/core/settings"
)

type backgroundRequest struct {
	path      string
	maxPixels int
}

type backgroundCache struct {
	request  backgroundRequest
	modified time.Time
	size     int64
	bitmap   *ui.Bitmap
}

// Only the UI thread changes the loader. Workers receive value snapshots;
// generations keep a late decode from replacing a newer image or theme.
type backgroundLoader struct {
	request    backgroundRequest
	generation uint64
	cancel     context.CancelFunc
	cache      backgroundCache
}

func (a *App) loadBackground(theme settings.ThemeSettings) {
	request := backgroundRequest{}
	if theme.Background == settings.BackgroundImage && theme.ImagePath != "" {
		// The same picture serves the panel and settings. Bound the decoded
		// pixels to their displayed size, including high-DPI screens.
		side := max(a.settings.Width, a.settings.Height, 1180, 840)
		request = backgroundRequest{theme.ImagePath, int(math.Ceil(float64(side) * max(a.scaleFactor, 1)))}
	}
	loader := &a.backgroundImage
	if request == loader.request {
		return
	}
	loader.request = request
	loader.generation++
	if loader.cancel != nil {
		loader.cancel()
		loader.cancel = nil
	}
	a.background = nil
	if request.path == "" || a.panel == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	loader.cancel = cancel
	generation, cached := loader.generation, loader.cache
	go func() {
		defer cancel()
		loaded, err := readBackground(ctx, request, cached)
		if ctx.Err() != nil {
			return
		}
		a.panel.Update(func() {
			if a.quitting || generation != a.backgroundImage.generation {
				return
			}
			a.backgroundImage.cancel = nil
			if err != nil {
				log.Printf("background: %v", err)
				return
			}
			a.backgroundImage.cache = loaded
			a.background = loaded.bitmap
			if a.settingsWin != nil {
				a.settingsWin.Invalidate()
			}
			if a.workspaceWin != nil {
				a.workspaceWin.Invalidate()
			}
			for _, sess := range a.pluginWins {
				if sess.win != nil {
					sess.win.Invalidate()
				}
			}
		})
	}()
}

func readBackground(ctx context.Context, request backgroundRequest, cached backgroundCache) (backgroundCache, error) {
	if err := ctx.Err(); err != nil {
		return backgroundCache{}, err
	}
	info, err := os.Stat(request.path)
	if err != nil {
		return backgroundCache{}, err
	}
	if cached.bitmap != nil && cached.request == request && cached.size == info.Size() && cached.modified.Equal(info.ModTime()) {
		return cached, nil
	}
	data, err := os.ReadFile(request.path)
	if err != nil {
		return backgroundCache{}, err
	}
	_, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return backgroundCache{}, err
	}
	if err := ctx.Err(); err != nil {
		return backgroundCache{}, err
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		if format == "jpeg" {
			bitmap, decErr := ui.DecodeBitmap(data)
			return backgroundCache{request, info.ModTime(), info.Size(), bitmap}, decErr
		}
		return backgroundCache{}, err
	}
	if format == "jpeg" {
		if orient := jpegExifOrientation(data); orient >= 2 && orient <= 8 {
			src = applyOrientation(src, orient)
		}
	}
	bounds := src.Bounds()
	shouldScale := request.maxPixels > 0 && max(bounds.Dx(), bounds.Dy()) > request.maxPixels
	if format == "jpeg" && request.maxPixels < 64 {
		shouldScale = false
	}
	if shouldScale {
		side := max(bounds.Dx(), bounds.Dy())
		ratio := float64(request.maxPixels) / float64(side)
		resized := image.NewNRGBA(image.Rect(0, 0, max(1, int(float64(bounds.Dx())*ratio)), max(1, int(float64(bounds.Dy())*ratio))))
		draw.ApproxBiLinear.Scale(resized, resized.Bounds(), src, bounds, draw.Src, nil)
		src = resized
	}
	if err := ctx.Err(); err != nil {
		return backgroundCache{}, err
	}
	return backgroundCache{request, info.ModTime(), info.Size(), ui.NewBitmap(src)}, nil
}

// jpegExifOrientation extracts the EXIF Orientation tag (0x0112) from a JPEG
// APP1 segment so downsampled wallpapers preserve camera rotation.
func jpegExifOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	i := 2
	for i+4 <= len(data) {
		if data[i] != 0xFF {
			return 1
		}
		for i < len(data) && data[i] == 0xFF {
			i++
		}
		if i >= len(data) {
			return 1
		}
		marker := data[i]
		i++
		if marker == 0xDA || marker == 0xD9 { // SOS or EOI
			return 1
		}
		if i+2 > len(data) {
			return 1
		}
		segLen := int(binary.BigEndian.Uint16(data[i : i+2]))
		if segLen < 2 || i+segLen > len(data) {
			return 1
		}
		seg := data[i+2 : i+segLen]
		i += segLen
		if marker != 0xE1 || len(seg) < 14 || !bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
			continue
		}
		tiff := seg[6:]
		var order binary.ByteOrder
		switch string(tiff[:2]) {
		case "II":
			order = binary.LittleEndian
		case "MM":
			order = binary.BigEndian
		default:
			return 1
		}
		if order.Uint16(tiff[2:4]) != 0x002A {
			return 1
		}
		ifdOff := int(order.Uint32(tiff[4:8]))
		if ifdOff < 8 || ifdOff+2 > len(tiff) {
			return 1
		}
		entries := int(order.Uint16(tiff[ifdOff : ifdOff+2]))
		for e := 0; e < entries; e++ {
			off := ifdOff + 2 + e*12
			if off+12 > len(tiff) {
				break
			}
			if order.Uint16(tiff[off:off+2]) == 0x0112 {
				return int(order.Uint16(tiff[off+8 : off+10]))
			}
		}
		return 1
	}
	return 1
}

func applyOrientation(src image.Image, orient int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	var dst *image.NRGBA
	if orient >= 5 && orient <= 8 {
		dst = image.NewNRGBA(image.Rect(0, 0, h, w))
	} else {
		dst = image.NewNRGBA(image.Rect(0, 0, w, h))
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var dx, dy int
			switch orient {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			default:
				dx, dy = x, y
			}
			dst.Set(dx, dy, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}
