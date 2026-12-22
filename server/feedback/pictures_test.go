package feedback

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"reflect"
	"strings"
	"testing"
)

const place = "GPS -41.29,174.78 Jo Tester"

func testImage() image.Image {
	m := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for i := range m.Pix {
		m.Pix[i] = byte(i * 7)
	}
	m.Set(0, 0, color.Black)
	return m
}

func pngChunk(kind, data string) string {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	b = append(b, kind+data...)
	return string(binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE([]byte(kind+data))))
}

func segment(marker byte, data string) string {
	return string(binary.BigEndian.AppendUint16([]byte{0xff, marker}, uint16(len(data)+2))) + data
}

func riff(chunks ...string) string {
	body := "WEBP" + strings.Join(chunks, "")
	return "RIFF" + string(binary.LittleEndian.AppendUint32(nil, uint32(len(body)))) + body
}

func riffChunk(kind, data string) string {
	s := kind + string(binary.LittleEndian.AppendUint32(nil, uint32(len(data)))) + data
	if len(data)%2 == 1 {
		s += "\x00"
	}
	return s
}

// exif is a segment with a text and then an orientation, in the byte order of an iPhone (MM) or of
// most Android phones (II).
func exif(order binary.AppendByteOrder, start string, turn uint16) string {
	b := []byte("Exif\x00\x00" + start)
	b = order.AppendUint16(b, 42)
	b = order.AppendUint32(b, 8)
	b = order.AppendUint16(b, 2)
	b = order.AppendUint16(b, 0x010e) // a description
	b = order.AppendUint16(b, 2)
	b = order.AppendUint32(b, uint32(len(place)))
	b = order.AppendUint32(b, 38)
	b = order.AppendUint16(b, 0x0112)
	b = order.AppendUint16(b, 3)
	b = order.AppendUint32(b, 1)
	b = order.AppendUint16(b, turn)
	b = order.AppendUint16(b, 0)
	b = order.AppendUint32(b, 0)
	return segment(0xe1, string(b)+place)
}

func encoded(t *testing.T) (pngFile, jpgFile string) {
	t.Helper()
	var p, j bytes.Buffer
	if err := errors.Join(png.Encode(&p, testImage()), jpeg.Encode(&j, testImage(), nil)); err != nil {
		t.Fatal(err)
	}
	return p.String(), j.String()
}

func samePixels(t *testing.T, a, b []byte) {
	t.Helper()
	x, _, err := image.Decode(bytes.NewReader(a))
	if err != nil {
		t.Fatal(err)
	}
	y, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("the cleaned picture does not open: %v", err)
	}
	if !reflect.DeepEqual(x, y) {
		t.Error("the pixels changed")
	}
}

func TestCleanPNG(t *testing.T) {
	plain, _ := encoded(t)
	head := 8 + 25 // the start and IHDR
	full := plain[:head] + pngChunk("tEXt", "Author\x00"+place) + pngChunk("iTXt", place) + pngChunk("eXIf", place) +
		pngChunk("tIME", "\x07\xea\x01\x02\x03\x04\x05") + pngChunk("prIv", place) + plain[head:] + place
	got, ext := cleanPicture([]byte(full))
	if string(got) != plain || ext != "png" {
		t.Errorf("%d bytes %q, want the plain picture's %d", len(got), ext, len(plain))
	}
	samePixels(t, []byte(plain), got)
}

func TestCleanJPEG(t *testing.T) {
	_, plain := encoded(t)
	rest := plain[2:]
	jfif := segment(0xe0, "JFIF\x00\x01\x02\x00\x00\x01\x00\x01\x00\x00")
	colours := segment(0xe2, "ICC_PROFILE\x00\x01\x01profile")
	adobe := segment(0xee, "Adobe\x00d\x00\x00\x00\x00\x01")
	private := segment(0xe1, "http://ns.adobe.com/xap/1.0/\x00"+place) + segment(0xed, "Photoshop 3.0\x00"+place) +
		segment(0xe2, "MPF\x00"+place) + segment(0xeb, place) + segment(0xfe, place)

	// The same JFIF segment with a preview picture of 2 by 1 pixels in it.
	preview := segment(0xe0, "JFIF\x00\x01\x02\x00\x00\x01\x00\x01\x02\x01abcdef")

	got, ext := cleanPicture([]byte(jpgStart + preview + private + colours + adobe + rest + "\x00" + place))
	if want := jpgStart + jfif + colours + adobe + rest; string(got) != want || ext != "jpg" {
		t.Errorf("%d bytes %q, want %d", len(got), ext, len(want))
	}
	if got, _ := cleanPicture([]byte(jpgStart + segment(0xe0, "JFIF\x00\x01") + rest)); string(got) != plain {
		t.Error("a JFIF segment too short for its fields is kept")
	}
	for name, order := range map[string]binary.AppendByteOrder{"MM": binary.BigEndian, "II": binary.LittleEndian} {
		file := []byte(jpgStart + exif(order, name, 6) + private + rest)
		got, _ := cleanPicture(file)
		if strings.Contains(string(got), place) {
			t.Errorf("%s: the metadata is still there", name)
		}
		samePixels(t, file, got)
		if len(got) < 40 || orientation(got[6:]) != 6 || int(binary.BigEndian.Uint16(got[4:])) != len(uprightExif)-2 {
			t.Errorf("%s: a turned photo would lie on its side", name)
		}
		upright, _ := cleanPicture([]byte(jpgStart + exif(order, name, 1) + rest))
		if string(upright) != plain {
			t.Errorf("%s: an upright photo keeps an Exif segment", name)
		}
	}
	// One byte, or a second picture, after the end.
	for _, after := range []string{"\x00", plain, exif(binary.BigEndian, "MM", 3)} {
		if got, _ := cleanPicture([]byte(plain + after)); string(got) != plain {
			t.Errorf("%d bytes after the end: %d left, want %d", len(after), len(got), len(plain))
		}
	}
	if got, _ := cleanPicture([]byte(plain[:len(plain)-20])); string(got) != plain[:len(plain)-20] {
		t.Error("a JPEG cut short in its picture data is refused")
	}
}

// A progressive JPEG has several scans with tables between them.
func TestCleanProgressiveJPEG(t *testing.T) {
	_, plain := encoded(t)
	tables := segment(0xc4, "\x00"+strings.Repeat("\x00", 16))
	scan := segment(0xda, "\x01\x01\x00\x00\x3f\x00") + "ab\xff\x00cd\xff\xd0ef\xff\xff\x00"
	file := plain[:len(plain)-2] + tables + segment(0xfe, place) + scan + tables + scan + "\xff\xd9"
	got, _ := cleanPicture([]byte(file))
	if want := strings.ReplaceAll(file, segment(0xfe, place), ""); string(got) != want {
		t.Errorf("%d bytes, want %d", len(got), len(want))
	}
}

// tinyWebP is a 1x1 picture.
const tinyWebP = "UklGRiIAAABXRUJQVlA4IBYAAAAwAQCdASoBAAEADsD+JaQAA3AAAAAA"

func TestCleanWebP(t *testing.T) {
	simple, err := base64.StdEncoding.DecodeString(tinyWebP)
	if err != nil {
		t.Fatal(err)
	}
	if got, ext := cleanPicture(append(bytes.Clone(simple), place...)); !bytes.Equal(got, simple) || ext != "webp" {
		t.Errorf("a simple picture became %q %q", got, ext)
	}
	picture := string(simple[12:])
	size := "\x00\x00\x00\x00\x00\x00\x00\x00\x00"
	full := riff(riffChunk("VP8X", "\x2c"+size), riffChunk("ICCP", "odd"), picture, riffChunk("EXIF", place), riffChunk("XMP ", place), riffChunk("priv", place))
	want := riff(riffChunk("VP8X", "\x20"+size), riffChunk("ICCP", "odd"), picture)
	if got, _ := cleanPicture([]byte(full)); string(got) != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	unpadded := riff(riffChunk("VP8X", "\x00"+size), strings.TrimSuffix(riffChunk("VP8L", "odd"), "\x00"))
	if got, _ := cleanPicture([]byte(unpadded)); string(got) != riff(riffChunk("VP8X", "\x00"+size), riffChunk("VP8L", "odd")) {
		t.Errorf("without the last padding: %q", got)
	}
}

func TestReadPictures(t *testing.T) {
	p, j := encoded(t)
	got, err := readPictures([][]byte{[]byte(j), []byte(p)}, MaxPictureBytes)
	if err != nil || len(got) != 2 || got[0].name != "picture-1.jpg" || got[1].name != "picture-2.png" {
		t.Fatalf("got %+v, %v", got, err)
	}
	big := func(n int) []byte { return append([]byte(p), make([]byte, n-len(p))...) }
	four := [][]byte{[]byte(p), []byte(p), []byte(p), []byte(p)}
	if _, err := readPictures(append(four[:3:3], big(MaxPictureBytes)), MaxPictureBytes); err != nil {
		t.Errorf("at the limits: %v", err)
	}
	for name, list := range map[string][][]byte{
		"five":             append(four, []byte(p)),
		"one too large":    {big(MaxPictureBytes + 1)},
		"all too large":    {big(8 << 20), big(8 << 20), big(8 << 20), big(8 << 20)},
		"empty":            {{}},
		"a GIF":            {[]byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;")},
		"an SVG":           {[]byte("<svg xmlns='http://www.w3.org/2000/svg'/>")},
		"a cut PNG":        {[]byte(p[:len(p)-6])},
		"only a PNG start": {[]byte(pngStart)},
		"a long PNG chunk": {[]byte(pngStart + "\xff\xff\xff\xffIDAT12345678")},
		"no JPEG data":     {[]byte(jpgStart + "\xff\xd9")},
		"a bad segment":    {[]byte(jpgStart + "\xff\xe0\x00\x01" + j[2:])},
		"an empty WebP":    {[]byte(riff())},
		"a short WebP":     {[]byte("RIFF\xff\xff\xff\xffWEBPVP8 ")},
	} {
		_, err := readPictures(list, MaxPictureBytes)
		var invalid *Invalid
		if !errors.As(err, &invalid) || invalid.Code != CodeInvalidPictures {
			t.Errorf("%s: error %v", name, err)
		}
	}
}

func FuzzCleanPicture(f *testing.F) {
	var p, j bytes.Buffer
	_, _ = png.Encode(&p, testImage()), jpeg.Encode(&j, testImage(), nil)
	webp, _ := base64.StdEncoding.DecodeString(tinyWebP)
	f.Add(p.Bytes())
	f.Add(j.Bytes())
	f.Add(webp)
	f.Add([]byte(jpgStart + exif(binary.LittleEndian, "II", 8) + j.String()[2:]))
	f.Fuzz(func(t *testing.T, b []byte) {
		before := bytes.Clone(b)
		once, ext := cleanPicture(b)
		if !bytes.Equal(b, before) {
			t.Fatal("it changed the product's bytes")
		}
		if once == nil {
			return
		}
		if twice, again := cleanPicture(once); !bytes.Equal(twice, once) || again != ext {
			t.Fatalf("cleaning twice differs: %q, %q", once, twice)
		}
	})
}
