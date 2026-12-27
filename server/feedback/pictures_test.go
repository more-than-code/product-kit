package feedback

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"testing"
)

func encoded(t *testing.T) (pngFile, jpgFile string) {
	t.Helper()
	m := image.NewRGBA(image.Rect(0, 0, 40, 30))
	var p, j bytes.Buffer
	if err := errors.Join(png.Encode(&p, m), jpeg.Encode(&j, m, nil)); err != nil {
		t.Fatal(err)
	}
	return p.String(), j.String()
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
		"only a PNG start": {[]byte("\x89PNG\r\n\x1a\n")},
		"a long PNG chunk": {[]byte("\x89PNG\r\n\x1a\n" + "\xff\xff\xff\xffIDAT12345678")},
		"no JPEG data":     {[]byte("\xff\xd8" + "\xff\xd9")},
		"a bad segment":    {[]byte("\xff\xd8" + "\xff\xe0\x00\x01" + j[2:])},
		"an empty WebP":    {[]byte("RIFF\x04\x00\x00\x00WEBP")},
		"a short WebP":     {[]byte("RIFF\xff\xff\xff\xffWEBPVP8 ")},
	} {
		_, err := readPictures(list, MaxPictureBytes)
		var invalid *Invalid
		if !errors.As(err, &invalid) || invalid.Code != CodeInvalidPictures {
			t.Errorf("%s: error %v", name, err)
		}
	}
}
