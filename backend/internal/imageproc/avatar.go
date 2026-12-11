// Package imageproc turns user-uploaded photos into small, metadata-free avatars.
package imageproc

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png" // register the PNG decoder for image.Decode
	"io"

	"golang.org/x/image/draw"
)

// AvatarSize is the edge length in pixels of every stored avatar.
const AvatarSize = 256

// maxSourcePixels caps the source resolution regardless of format.
const maxSourcePixels = 4096 * 4096

// maxDecodeBytes caps the memory the decoder allocates up front, so a small, crafted
// file (e.g. a header-only progressive JPEG) cannot exhaust the 256MB Lambda.
const maxDecodeBytes = 96 << 20

var (
	ErrUnsupportedImage = errors.New("image must be a valid JPG or PNG")
	ErrImageTooLarge    = errors.New("image dimensions are too large")
)

// Avatar center-crops the image to a square, scales it to AvatarSize, applies the
// JPEG EXIF orientation, flattens transparency onto white and re-encodes it as JPEG.
// Re-encoding drops all source metadata (EXIF GPS, camera details, ...).
func Avatar(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") {
		return nil, ErrUnsupportedImage
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxSourcePixels {
		return nil, ErrImageTooLarge
	}
	// CMYK/YCCK JPEGs need extra conversion buffers and are not used for photos we expect.
	if cfg.ColorModel == color.CMYKModel {
		return nil, ErrUnsupportedImage
	}
	var info jpegInfo
	if format == "jpeg" {
		info = scanJPEG(data)
	}
	if decodeBytes(cfg, format, info) > maxDecodeBytes {
		return nil, ErrImageTooLarge
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrUnsupportedImage
	}

	b := src.Bounds()
	side := min(b.Dx(), b.Dy())
	crop := image.Rect(0, 0, side, side).Add(image.Pt(b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2))

	dst := image.NewRGBA(image.Rect(0, 0, AvatarSize, AvatarSize))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, crop, draw.Over, nil)

	out := dst
	if format == "jpeg" {
		// A center crop commutes with rotations/flips, so orienting the small square is enough.
		out = orient(dst, info.orientation)
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: 85}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// orient applies an EXIF orientation (1-8) to a square image.
func orient(src *image.RGBA, o int) *image.RGBA {
	if o < 2 || o > 8 {
		return src
	}
	n := src.Bounds().Dx()
	dst := image.NewRGBA(src.Bounds())
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			var sx, sy int
			switch o {
			case 2:
				sx, sy = n-1-x, y
			case 3:
				sx, sy = n-1-x, n-1-y
			case 4:
				sx, sy = x, n-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, n-1-x
			case 7:
				sx, sy = n-1-y, n-1-x
			case 8:
				sx, sy = n-1-y, x
			}
			dst.SetRGBA(x, y, src.RGBAAt(sx, sy))
		}
	}
	return dst
}

// decodeBytes estimates what image.Decode allocates for the source bitmap.
func decodeBytes(cfg image.Config, format string, info jpegInfo) int {
	pixels := cfg.Width * cfg.Height
	if format == "jpeg" {
		// Go's decoder keeps one byte per sample in the image planes and, for progressive
		// scans, a [64]int32 coefficient block per 8x8 samples (4 bytes per sample).
		perSample := 1
		if info.progressive {
			perSample += 4
		}
		if info.samplesPerPixel == 0 {
			info.samplesPerPixel = 3 // unknown layout: assume full-resolution 4:4:4
		}
		return int(float64(pixels)*info.samplesPerPixel) * perSample
	}
	switch cfg.ColorModel {
	case color.GrayModel:
		return pixels
	case color.Gray16Model:
		return pixels * 2
	case color.RGBAModel, color.NRGBAModel:
		return pixels * 4
	}
	if _, ok := cfg.ColorModel.(color.Palette); ok {
		return pixels
	}
	return pixels * 8 // 16-bit RGBA/NRGBA
}

type jpegInfo struct {
	orientation     int     // EXIF orientation, 1 when absent
	progressive     bool    // SOF2 frame
	samplesPerPixel float64 // sum of component sampling relative to the full-resolution grid
}

// scanJPEG walks the JPEG header segments up to the first scan, reading the EXIF
// orientation (APP1, tag 0x0112) and the frame layout (SOF0/1/2). Malformed input
// yields the zero layout and orientation 1.
func scanJPEG(data []byte) jpegInfo {
	info := jpegInfo{orientation: 1}
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return info
	}
	for i := 2; i+4 <= len(data); {
		if data[i] != 0xFF {
			return info
		}
		marker := data[i+1]
		if marker == 0xFF { // fill byte
			i++
			continue
		}
		if marker == 0xDA || marker == 0xD9 { // start of scan / end of image: no more headers
			return info
		}
		segLen := int(binary.BigEndian.Uint16(data[i+2:]))
		if segLen < 2 || i+2+segLen > len(data) {
			return info
		}
		seg := data[i+4 : i+2+segLen]
		switch {
		case marker == 0xE1 && len(seg) >= 6 && string(seg[:6]) == "Exif\x00\x00":
			info.orientation = tiffOrientation(seg[6:])
		case marker == 0xC0 || marker == 0xC1 || marker == 0xC2:
			info.progressive = marker == 0xC2
			info.samplesPerPixel = sofSamplesPerPixel(seg)
		}
		i += 2 + segLen
	}
	return info
}

// sofSamplesPerPixel sums each component's h*v sampling relative to the largest one,
// e.g. 3 for 4:4:4 and 1.5 for 4:2:0.
func sofSamplesPerPixel(seg []byte) float64 {
	if len(seg) < 6 {
		return 0
	}
	n := int(seg[5])
	if n == 0 || len(seg) < 6+3*n {
		return 0
	}
	hmax, vmax := 1, 1
	for c := 0; c < n; c++ {
		hv := seg[6+3*c+1]
		hmax, vmax = max(hmax, int(hv>>4)), max(vmax, int(hv&0x0F))
	}
	var total float64
	for c := 0; c < n; c++ {
		hv := seg[6+3*c+1]
		total += float64(int(hv>>4)*int(hv&0x0F)) / float64(hmax*vmax)
	}
	return total
}

func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	ifd := int(bo.Uint32(t[4:]))
	if ifd < 8 || ifd+2 > len(t) {
		return 1
	}
	count := int(bo.Uint16(t[ifd:]))
	for k := 0; k < count; k++ {
		e := ifd + 2 + k*12
		if e+12 > len(t) {
			return 1
		}
		if bo.Uint16(t[e:]) == 0x0112 {
			if v := int(bo.Uint16(t[e+8:])); v >= 1 && v <= 8 {
				return v
			}
			return 1
		}
	}
	return 1
}
