package image

import (
	"bytes"
	"encoding/binary"
	"image"
	"testing"

	"github.com/disintegration/imaging"
)

// paletteTIFFWithBadIndex builds a 2x1 8-bit palette TIFF whose ColorMap has
// two colours but whose second pixel uses index 200.
func paletteTIFFWithBadIndex() []byte {
	var b bytes.Buffer
	le := binary.LittleEndian
	w16 := func(v uint16) { _ = binary.Write(&b, le, v) }
	w32 := func(v uint32) { _ = binary.Write(&b, le, v) }

	b.WriteString("II")
	w16(42)
	w32(8) // IFD offset

	const entries = 9
	ifdSize := 2 + entries*12 + 4
	colorMapOff := uint32(8 + ifdSize)
	pixelsOff := colorMapOff + 6*2

	w16(entries)
	entry := func(tag, typ uint16, count, value uint32) {
		w16(tag)
		w16(typ)
		w32(count)
		w32(value)
	}
	const short, long = 3, 4
	entry(256, short, 1, 2)           // ImageWidth
	entry(257, short, 1, 1)           // ImageLength
	entry(258, short, 1, 8)           // BitsPerSample
	entry(259, short, 1, 1)           // Compression: none
	entry(262, short, 1, 3)           // Photometric: palette
	entry(273, long, 1, pixelsOff)    // StripOffsets
	entry(278, short, 1, 1)           // RowsPerStrip
	entry(279, long, 1, 2)            // StripByteCounts
	entry(320, short, 6, colorMapOff) // ColorMap: 2 colours
	w32(0)                            // no next IFD

	for _, v := range []uint16{0, 0xffff, 0, 0xffff, 0, 0xffff} {
		w16(v)
	}
	b.Write([]byte{0, 200})
	return b.Bytes()
}

// CVE-2023-36308 / GO-2024-2937: a palette TIFF with an out-of-range colour
// index used to decode into an image.Paletted that panicked when read, for
// example by imaging.Grayscale. Stash registers the TIFF decoder through
// imaging, so a crafted .tiff in a library could crash a scan or thumbnail
// job. golang.org/x/image >= 0.18.0 rejects the file instead; this test keeps
// that dependency floor from regressing.
func TestPaletteTIFFWithInvalidIndexIsRejected(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("decoding a malformed palette TIFF panicked: %v", r)
		}
	}()

	img, format, err := image.Decode(bytes.NewReader(paletteTIFFWithBadIndex()))
	if format != "tiff" && err == nil {
		t.Fatalf("expected the TIFF decoder to be registered, got format %q", format)
	}
	if err == nil {
		// Older decoders accepted the file; reading it must still not panic.
		_ = imaging.Grayscale(img)
		t.Fatal("malformed palette TIFF was decoded without an error")
	}
}
