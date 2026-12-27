package profile

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
)

func pngFile(t testing.TB, width, height int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func jpegFile(t testing.TB, width, height int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, width, height)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func pngChunk(kind, data string) string {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	b = append(b, kind+data...)
	return string(binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE([]byte(kind+data))))
}

func webp(chunks ...string) []byte {
	body := "WEBP" + strings.Join(chunks, "")
	return []byte("RIFF" + string(binary.LittleEndian.AppendUint32(nil, uint32(len(body)))) + body)
}

func chunk(kind, data string) string {
	s := kind + string(binary.LittleEndian.AppendUint32(nil, uint32(len(data)))) + data
	return s + strings.Repeat("\x00", len(data)%2)
}

func vp8(width, height uint16) string {
	b := binary.LittleEndian.AppendUint16([]byte("\x30\x01\x00\x9d\x01\x2a"), width)
	return chunk("VP8 ", string(binary.LittleEndian.AppendUint16(b, height))+"data")
}

func vp8l(width, height uint32) string {
	return chunk("VP8L", string(binary.LittleEndian.AppendUint32([]byte{0x2f}, width-1|(height-1)<<14))+"data")
}

func vp8x(flags byte, width, height uint32) string {
	b := binary.LittleEndian.AppendUint32([]byte{flags, 0, 0, 0}, width-1)[:7]
	return chunk("VP8X", string(binary.LittleEndian.AppendUint32(b, height-1)[:10]))
}

// tinyWebP is a real picture of 1 by 1.
const tinyWebP = "UklGRiIAAABXRUJQVlA4IBYAAAAwAQCdASoBAAEADsD+JaQAA3AAAAAA"

func TestCheckPicture(t *testing.T) {
	tiny, err := base64.StdEncoding.DecodeString(tinyWebP)
	if err != nil {
		t.Fatal(err)
	}
	full := pngFile(t, 256, 256)
	full = append(full, make([]byte, MaxPictureBytes-len(full))...) // what follows the end does not count
	for name, c := range map[string]struct {
		file []byte
		want string
	}{
		"PNG":                {pngFile(t, 256, 256), "image/png"},
		"PNG at the side":    {pngFile(t, 512, 512), "image/png"},
		"PNG at the bytes":   {full, "image/png"},
		"JPEG":               {jpegFile(t, 256, 256), "image/jpeg"},
		"JPEG at the side":   {jpegFile(t, 512, 512), "image/jpeg"},
		"a real WebP":        {tiny, "image/webp"},
		"WebP at the side":   {webp(vp8(512, 512)), "image/webp"},
		"lossless WebP":      {webp(vp8l(512, 512)), "image/webp"},
		"WebP with a canvas": {webp(vp8x(0x10, 300, 300), chunk("ALPH", "odd"), vp8(300, 300)), "image/webp"},
	} {
		got, err := CheckPicture(c.file)
		if err != nil || got.ContentType != c.want || len(got.Data) == 0 {
			t.Errorf("%s: %q, %d bytes, %v", name, got.ContentType, len(got.Data), err)
		}
	}

	still := pngFile(t, 64, 64)
	moving := string(still[:33]) + pngChunk("acTL", "\x00\x00\x00\x02\x00\x00\x00\x00") + string(still[33:])
	for name, file := range map[string][]byte{
		"empty":                      nil,
		"text":                       []byte("not a picture"),
		"an SVG":                     []byte("<svg xmlns='http://www.w3.org/2000/svg'><script/></svg>"),
		"a GIF":                      []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"),
		"HTML after a start":         []byte("\x89PNG\r\n\x1a\n<script>alert(1)</script>"),
		"PNG over the side":          pngFile(t, 513, 513),
		"PNG not square":             pngFile(t, 256, 255),
		"JPEG over the side":         jpegFile(t, 513, 513),
		"JPEG not square":            jpegFile(t, 255, 256),
		"WebP over the side":         webp(vp8(513, 513)),
		"WebP not square":            webp(vp8(256, 255)),
		"WebP of no size":            webp(vp8(0, 0)),
		"lossless over":              webp(vp8l(513, 513)),
		"lossless not square":        webp(vp8l(256, 255)),
		"a canvas that lies":         webp(vp8x(0, 256, 256), vp8(16383, 16383)),
		"a short canvas":             webp(chunk("VP8X", "123456789"), vp8(256, 256)),
		"two canvases":               webp(vp8x(0, 256, 256), vp8x(0, 256, 256), vp8(256, 256)),
		"a canvas alone":             webp(vp8x(0, 256, 256)),
		"two WebP pictures":          webp(vp8(256, 256), vp8(256, 256)),
		"a bad VP8 start":            webp(chunk("VP8 ", "0123456789abc")),
		"a VP8 that is no key frame": webp(strings.Replace(vp8(256, 256), "\x30\x01\x00", "\x31\x01\x00", 1)),
		"a short VP8":                webp(chunk("VP8 ", "\x30\x01\x00\x9d\x01\x2a")),
		"a short VP8L":               webp(chunk("VP8L", "\x2f")),
		"a moving PNG":               []byte(moving),
		"a moving WebP":              webp(vp8x(2, 256, 256), chunk("ANIM", "\x00\x00\x00\x00\x00\x00"), chunk("ANMF", "frame.")),
		"a PNG with no picture":      []byte(string(still[:33]) + pngChunk("IEND", "")),
	} {
		if got, err := CheckPicture(file); !errors.Is(err, ErrPicture) || got.Data != nil {
			t.Errorf("%s: %d bytes, %v; want ErrPicture", name, len(got.Data), err)
		}
	}
	if _, err := CheckPicture(append(full, 0)); !errors.Is(err, ErrPictureTooLarge) {
		t.Errorf("one byte over: %v", err)
	}
}

func TestCheckPictureRemovesMetadata(t *testing.T) {
	const place = "GPS -41.29,174.78"
	plain := pngFile(t, 64, 64)
	got, err := CheckPicture([]byte(string(plain[:33]) + pngChunk("tEXt", place) + string(plain[33:])))
	if err != nil || !bytes.Equal(got.Data, plain) {
		t.Errorf("%d bytes, %v; want the plain picture's %d", len(got.Data), err, len(plain))
	}
}

func FuzzCheckPicture(f *testing.F) {
	tiny, _ := base64.StdEncoding.DecodeString(tinyWebP)
	f.Add(pngFile(f, 8, 8))
	f.Add(jpegFile(f, 8, 8))
	f.Add(tiny)
	f.Add(webp(vp8x(0, 8, 8), vp8l(8, 8)))
	f.Fuzz(func(t *testing.T, b []byte) {
		got, err := CheckPicture(b)
		if err != nil {
			return
		}
		if again, err := CheckPicture(got.Data); err != nil || !bytes.Equal(again.Data, got.Data) {
			t.Fatalf("what is stored does not pass again: %v", err)
		}
	})
}
