package feedback

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// Limits of a report's pictures. Defect Drainer drops a file over its own limit without a word, and
// refuses a body over 32 MiB: these stay below both.
const (
	MaxPictures      = 4
	MaxPictureBytes  = 10 << 20
	MaxPicturesBytes = 30 << 20 // together
)

// picture is a picture as it is sent.
type picture struct {
	name string // made here: a phone's own file name can hold a date, a place or a name
	data []byte
}

// readPictures checks a report's pictures and takes out what they say about the person.
func readPictures(list [][]byte, maxEach int) ([]picture, error) {
	total := 0
	for _, b := range list {
		total += len(b)
		if len(b) > maxEach {
			return nil, &Invalid{CodeInvalidPictures}
		}
	}
	if len(list) > MaxPictures || total > MaxPicturesBytes {
		return nil, &Invalid{CodeInvalidPictures}
	}
	var out []picture
	for i, b := range list {
		data, ext := cleanPicture(b)
		if data == nil {
			return nil, &Invalid{CodeInvalidPictures}
		}
		out = append(out, picture{fmt.Sprintf("picture-%d.%s", i+1, ext), data})
	}
	return out, nil
}

const (
	pngStart = "\x89PNG\r\n\x1a\n"
	jpgStart = "\xff\xd8"
)

// cleanPicture copies a PNG, JPEG or WebP without its metadata (a photo holds where and when it was
// taken, and with what), keeping the pixels as they are. The type is read from the bytes, never from
// what a client says. data is nil for anything else.
func cleanPicture(b []byte) (data []byte, ext string) {
	switch {
	case bytes.HasPrefix(b, []byte(pngStart)):
		return cleanPNG(b), "png"
	case bytes.HasPrefix(b, []byte(jpgStart+"\xff")):
		return cleanJPEG(b), "jpg"
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return cleanWebP(b), "webp"
	}
	return nil, ""
}

// cleanPNG keeps the chunks that draw the picture, and nothing after the end.
func cleanPNG(b []byte) []byte {
	out := append(make([]byte, 0, len(b)), pngStart...)
	for rest := b[len(pngStart):]; len(rest) >= 12; {
		size := uint64(binary.BigEndian.Uint32(rest)) + 12 // length, type and checksum
		if size > uint64(len(rest)) {
			return nil
		}
		chunk := rest[:size]
		rest = rest[size:]
		switch string(chunk[4:8]) {
		case "IHDR", "PLTE", "IDAT", "tRNS", "acTL", "fcTL", "fdAT", "bKGD", "pHYs", "sBIT",
			"cHRM", "gAMA", "iCCP", "sRGB", "cICP", "mDCV", "cLLI":
			out = append(out, chunk...)
		case "IEND":
			return append(out, chunk...)
		}
	}
	return nil
}

// cleanWebP keeps the chunks that draw the picture, and nothing after the end.
func cleanWebP(b []byte) []byte {
	size := uint64(binary.LittleEndian.Uint32(b[4:])) + 8
	if size < 12 || size > uint64(len(b)) {
		return nil
	}
	out := append(make([]byte, 0, size), b[:12]...)
	for rest := b[12:size]; len(rest) > 0; {
		if len(rest) < 8 {
			return nil
		}
		size := 8 + uint64(binary.LittleEndian.Uint32(rest[4:]))
		if size%2 == 1 && size < uint64(len(rest)) {
			size++ // chunks start on even bytes; some writers leave out the last one's padding
		}
		if size > uint64(len(rest)) {
			return nil
		}
		chunk := rest[:size]
		rest = rest[size:]
		switch string(chunk[:4]) {
		case "VP8 ", "VP8L", "ALPH", "ANIM", "ANMF", "ICCP":
		case "VP8X":
			if len(chunk) < 18 {
				return nil
			}
			chunk = bytes.Clone(chunk)
			chunk[8] &^= 0x08 | 0x04 // it has Exif, it has XMP
		default:
			continue
		}
		out = append(out, chunk...)
		if len(out)%2 == 1 {
			out = append(out, 0)
		}
	}
	if len(out) == 12 {
		return nil
	}
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-8))
	return out
}

// cleanJPEG keeps what draws the picture: of the application segments only JFIF's fields, the colour
// profile and Adobe's colour transform, and of Exif only which way up the picture is. What follows the end
// goes too (phones put a video or a second picture there).
func cleanJPEG(b []byte) []byte {
	out := append(make([]byte, 0, len(b)+len(uprightExif)), jpgStart...)
	turned, scanned := false, false
	for i := 2; i+2 <= len(b); {
		if b[i] != 0xff {
			return nil
		}
		marker := b[i+1]
		if marker == 0xff { // padding
			i++
			continue
		}
		if marker == 0xd9 { // the end
			if !scanned {
				return nil
			}
			return append(out, 0xff, 0xd9)
		}
		if i+4 > len(b) {
			return nil
		}
		size := int(binary.BigEndian.Uint16(b[i+2:]))
		if size < 2 || i+2+size > len(b) {
			return nil
		}
		segment, body := b[i:i+2+size], b[i+4:i+2+size]
		i += len(segment)
		switch {
		case marker == 0xe1:
			if o := orientation(body); o > 1 && !turned {
				turned = true
				out = append(out, uprightExif...)
				out[len(out)-7] = o
			}
			continue
		case marker == 0xe0 && len(body) >= 14 && bytes.HasPrefix(body, []byte("JFIF\x00")):
			// Its 14 bytes of fields, without the small preview picture that may follow them.
			out = append(append(append(out, 0xff, 0xe0, 0, 16), body[:12]...), 0, 0)
			continue
		case marker == 0xe2 && bytes.HasPrefix(body, []byte("ICC_PROFILE\x00")),
			marker == 0xee && bytes.HasPrefix(body, []byte("Adobe")):
		case marker >= 0xe0 && marker <= 0xef, marker == 0xfe: // the others, and comments
			continue
		}
		out = append(out, segment...)
		if marker != 0xda {
			continue
		}
		// The scan's data runs to the next marker that is not a stuffed 0xff, padding or a restart.
		scanned = true
		start := i
		for i+1 < len(b) && (b[i] != 0xff || b[i+1] == 0 || b[i+1] == 0xff || (b[i+1] >= 0xd0 && b[i+1] <= 0xd7)) {
			i++
		}
		if i+1 >= len(b) { // cut short: browsers show it, so it is sent as far as it goes
			return append(out, b[start:]...)
		}
		out = append(out, b[start:i]...)
	}
	return nil
}

// uprightExif is an Exif segment that holds an orientation and nothing else; the orientation is its
// seventh byte from the end.
const uprightExif = "\xff\xe1\x00\x22Exif\x00\x00" + "MM\x00\x2a\x00\x00\x00\x08" +
	"\x00\x01" + "\x01\x12\x00\x03\x00\x00\x00\x01\x00\x01\x00\x00" + "\x00\x00\x00\x00"

// orientation is Exif's 1 to 8, or 0 when the segment does not say.
func orientation(segment []byte) byte {
	tiff, ok := bytes.CutPrefix(segment, []byte("Exif\x00\x00"))
	if !ok || len(tiff) < 8 {
		return 0
	}
	var order binary.ByteOrder = binary.BigEndian
	if tiff[0] == 'I' {
		order = binary.LittleEndian
	}
	at := uint64(order.Uint32(tiff[4:]))
	if at+2 > uint64(len(tiff)) {
		return 0
	}
	entries := tiff[at+2:]
	for range order.Uint16(tiff[at:]) {
		if len(entries) < 12 {
			return 0
		}
		if order.Uint16(entries) == 0x0112 {
			if o := order.Uint16(entries[8:]); o >= 1 && o <= 8 {
				return byte(o)
			}
			return 0
		}
		entries = entries[12:]
	}
	return 0
}
