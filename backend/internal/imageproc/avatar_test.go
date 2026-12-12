package imageproc

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
)

// halves returns a w×h image whose left half is red and right half is blue.
func halves(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{R: 255, A: 255}
			if x >= w/2 {
				c = color.RGBA{B: 255, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func withOrientation(t *testing.T, jpg []byte, o uint16) []byte {
	t.Helper()
	var tiff bytes.Buffer
	tiff.WriteString("MM\x00\x2a")
	_ = binary.Write(&tiff, binary.BigEndian, uint32(8))
	_ = binary.Write(&tiff, binary.BigEndian, uint16(1))
	_ = binary.Write(&tiff, binary.BigEndian, []uint16{0x0112, 3})
	_ = binary.Write(&tiff, binary.BigEndian, uint32(1))
	_ = binary.Write(&tiff, binary.BigEndian, []uint16{o, 0})
	_ = binary.Write(&tiff, binary.BigEndian, uint32(0))
	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)

	var out bytes.Buffer
	out.Write(jpg[:2])
	out.Write([]byte{0xFF, 0xE1})
	_ = binary.Write(&out, binary.BigEndian, uint16(len(payload)+2))
	out.Write(payload)
	out.Write(jpg[2:])
	return out.Bytes()
}

func decode(t *testing.T, b []byte) image.Image {
	t.Helper()
	img, format, err := image.Decode(bytes.NewReader(b))
	if err != nil || format != "jpeg" {
		t.Fatalf("output is not a JPEG: %v (%s)", err, format)
	}
	if got := img.Bounds(); got.Dx() != AvatarSize || got.Dy() != AvatarSize {
		t.Fatalf("size = %v, want %dx%d", got, AvatarSize, AvatarSize)
	}
	return img
}

func isRed(c color.Color) bool  { r, _, b, _ := c.RGBA(); return r > 0xC000 && b < 0x4000 }
func isBlue(c color.Color) bool { r, _, b, _ := c.RGBA(); return b > 0xC000 && r < 0x4000 }

func TestAvatar(t *testing.T) {
	var src bytes.Buffer
	if err := jpeg.Encode(&src, halves(400, 200), &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}

	t.Run("center-crops a wide JPEG to a square", func(t *testing.T) {
		out, err := Avatar(bytes.NewReader(src.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		img := decode(t, out)
		if !isRed(img.At(40, 128)) || !isBlue(img.At(215, 128)) {
			t.Fatalf("expected red left / blue right, got %v / %v", img.At(40, 128), img.At(215, 128))
		}
	})

	t.Run("applies EXIF orientation 6 and drops the EXIF segment", func(t *testing.T) {
		in := withOrientation(t, src.Bytes(), 6)
		if scanJPEG(in).orientation != 6 {
			t.Fatal("test fixture orientation not detected")
		}
		out, err := Avatar(bytes.NewReader(in))
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(out, []byte("Exif")) {
			t.Fatal("output still carries EXIF metadata")
		}
		img := decode(t, out)
		if !isRed(img.At(128, 40)) || !isBlue(img.At(128, 215)) {
			t.Fatalf("expected red top / blue bottom after 90° CW, got %v / %v", img.At(128, 40), img.At(128, 215))
		}
	})

	t.Run("flattens transparent PNG onto white", func(t *testing.T) {
		var p bytes.Buffer
		if err := png.Encode(&p, image.NewNRGBA(image.Rect(0, 0, 64, 64))); err != nil {
			t.Fatal(err)
		}
		out, err := Avatar(&p)
		if err != nil {
			t.Fatal(err)
		}
		r, g, b, _ := decode(t, out).At(128, 128).RGBA()
		if r < 0xF000 || g < 0xF000 || b < 0xF000 {
			t.Fatalf("expected white, got %d %d %d", r>>8, g>>8, b>>8)
		}
	})

	t.Run("rejects oversized dimensions before decoding", func(t *testing.T) {
		var p bytes.Buffer
		if err := png.Encode(&p, image.NewGray(image.Rect(0, 0, 4097, 4097))); err != nil {
			t.Fatal(err)
		}
		if _, err := Avatar(&p); !errors.Is(err, ErrImageTooLarge) {
			t.Fatalf("err = %v, want ErrImageTooLarge", err)
		}
	})

	t.Run("rejects progressive JPEGs whose coefficient buffers would not fit", func(t *testing.T) {
		// 8MP is under the pixel cap, but 4:4:4 progressive needs ~120MB of coefficients and planes.
		in := jpegHeader(0xC2, 4096, 2048, 0x11, 0x11, 0x11)
		if _, err := Avatar(bytes.NewReader(in)); !errors.Is(err, ErrImageTooLarge) {
			t.Fatalf("err = %v, want ErrImageTooLarge", err)
		}
	})

	t.Run("lets typical photo layouts through the memory check", func(t *testing.T) {
		for name, in := range map[string][]byte{
			"12MP progressive 4:2:0": jpegHeader(0xC2, 4000, 3000, 0x22, 0x11, 0x11),
			"16MP baseline 4:4:4":    jpegHeader(0xC0, 4096, 4096, 0x11, 0x11, 0x11),
		} {
			// The header-only fixture fails to decode, but must not be rejected as too large.
			if _, err := Avatar(bytes.NewReader(in)); !errors.Is(err, ErrUnsupportedImage) {
				t.Fatalf("%s: err = %v, want ErrUnsupportedImage", name, err)
			}
		}
	})

	t.Run("rejects CMYK JPEGs", func(t *testing.T) {
		in := jpegHeader(0xC0, 64, 64, 0x11, 0x11, 0x11, 0x11)
		if _, err := Avatar(bytes.NewReader(in)); !errors.Is(err, ErrUnsupportedImage) {
			t.Fatalf("err = %v, want ErrUnsupportedImage", err)
		}
	})

	t.Run("rejects non-images", func(t *testing.T) {
		if _, err := Avatar(strings.NewReader("GIF89a not really")); !errors.Is(err, ErrUnsupportedImage) {
			t.Fatalf("err = %v, want ErrUnsupportedImage", err)
		}
	})
}

// jpegHeader builds a JPEG with only SOI, a SOF frame and a SOS header: enough for
// image.DecodeConfig, but with no scan data to decode.
func jpegHeader(sof byte, w, h int, samplings ...byte) []byte {
	var b bytes.Buffer
	b.Write([]byte{0xFF, 0xD8, 0xFF, sof})
	_ = binary.Write(&b, binary.BigEndian, uint16(8+3*len(samplings)))
	b.WriteByte(8)
	_ = binary.Write(&b, binary.BigEndian, []uint16{uint16(h), uint16(w)})
	b.WriteByte(byte(len(samplings)))
	for i, hv := range samplings {
		b.Write([]byte{byte(i + 1), hv, 0})
	}
	b.Write([]byte{0xFF, 0xDA, 0x00, 0x08, 0x01, 0x01, 0x00, 0x00, 0x3F, 0x00})
	return b.Bytes()
}

func TestDecodeBytesPNG(t *testing.T) {
	const px = 4096 * 4096
	cases := map[string]struct {
		model color.Model
		want  int
	}{
		"8-bit RGBA":  {color.NRGBAModel, px * 4},
		"16-bit RGBA": {color.NRGBA64Model, px * 8},
		"gray":        {color.GrayModel, px},
		"paletted":    {color.Palette{color.Black}, px},
	}
	for name, tc := range cases {
		got := decodeBytes(image.Config{ColorModel: tc.model, Width: 4096, Height: 4096}, "png", jpegInfo{})
		if got != tc.want {
			t.Fatalf("%s: decodeBytes = %d, want %d", name, got, tc.want)
		}
	}
	if decodeBytes(image.Config{ColorModel: color.NRGBA64Model, Width: 4096, Height: 4096}, "png", jpegInfo{}) <= maxDecodeBytes {
		t.Fatal("16MP 16-bit PNG should exceed the decode budget")
	}
}

// TestOrient checks every EXIF orientation by where the stored image's first row
// (red at its start, green at its end) ends up once displayed.
func TestOrient(t *testing.T) {
	const n = 8
	red, green := color.RGBA{R: 255, A: 255}, color.RGBA{G: 255, A: 255}
	src := image.NewRGBA(image.Rect(0, 0, n, n))
	src.SetRGBA(0, 0, red)
	src.SetRGBA(n-1, 0, green)

	tl, tr, bl, br := image.Pt(0, 0), image.Pt(n-1, 0), image.Pt(0, n-1), image.Pt(n-1, n-1)
	cases := map[int][2]image.Point{ // orientation -> {red, green} displayed position
		1: {tl, tr}, 2: {tr, tl}, 3: {br, bl}, 4: {bl, br},
		5: {tl, bl}, 6: {tr, br}, 7: {br, tr}, 8: {bl, tl},
	}
	for o, want := range cases {
		out := orient(src, o)
		if out.RGBAAt(want[0].X, want[0].Y) != red || out.RGBAAt(want[1].X, want[1].Y) != green {
			t.Fatalf("orientation %d: red/green not at %v/%v", o, want[0], want[1])
		}
	}
}
