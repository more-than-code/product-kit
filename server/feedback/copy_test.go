package feedback

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"strings"
	"testing"
)

func jpegOf(t testing.TB, width, height int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, width, height)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestCheckCopy(t *testing.T) {
	const side = 200
	wide, tall := jpegOf(t, side, 30), jpegOf(t, 30, side)
	limit := max(len(wide), len(tall))
	for name, file := range map[string][]byte{"wide": wide, "tall": tall} {
		if got, err := CheckCopy(file, limit, side); err != nil || !bytes.Equal(got, file) {
			t.Errorf("%s: %d bytes, %v", name, len(got), err)
		}
	}

	pngFile, _ := encoded(t)
	noSize := bytes.Clone(wide)
	frame := bytes.Index(noSize, []byte("\xff\xc0"))
	copy(noSize[frame+5:], "\x00\x00\x00\x00")
	// A phone's turned photo with an Exif segment shorter than the one that cleaning writes.
	turned := "\xff\xd8\xff\xe1\x00\x1eExif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00" + string(wide[2:])
	for name, c := range map[string]struct {
		file     []byte
		maxBytes int
	}{
		"empty":             {nil, limit},
		"one byte over":     {wide, len(wide) - 1},
		"too wide":          {jpegOf(t, side+1, 30), 1 << 20},
		"too tall":          {jpegOf(t, 30, side+1), 1 << 20},
		"a PNG":             {[]byte(pngFile), 1 << 20},
		"HTML":              {[]byte("<script>alert(1)</script>"), 1 << 20},
		"HTML in a JPEG":    {[]byte("\xff\xd8\xff<script>alert(1)</script>"), 1 << 20},
		"no size":           {noSize, 1 << 20},
		"no picture":        {[]byte("\xff\xd8\xff\xd9"), 1 << 20},
		"over once cleaned": {[]byte(turned), len(turned)},
	} {
		got, err := CheckCopy(c.file, c.maxBytes, side)
		var invalid *Invalid
		if !errors.As(err, &invalid) || invalid.Code != CodeInvalidPictures || got != nil {
			t.Errorf("%s: %d bytes, %v", name, len(got), err)
		}
	}
	if _, err := CheckCopy([]byte(turned), 1<<20, side); err != nil {
		t.Errorf("a turned photo with room: %v", err)
	}
}

func TestCheckCopyRemovesMetadata(t *testing.T) {
	const place = "GPS -41.29,174.78"
	plain := jpegOf(t, 40, 30)
	file := "\xff\xd8\xff\xfe\x00" + string(rune(2+len(place))) + place + string(plain[2:]) + place
	got, err := CheckCopy([]byte(file), 1<<20, 100)
	if err != nil || !bytes.Equal(got, plain) || strings.Contains(string(got), place) {
		t.Errorf("%d bytes, %v; want the plain picture's %d", len(got), err, len(plain))
	}
}
