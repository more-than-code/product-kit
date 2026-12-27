package profile

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/jpeg"
	"image/png"

	"github.com/more-than-code/product-kit/server/internal/picfile"
)

// The limits of a person's picture. The web card sends a square of 256 pixels, about 30 KB.
const (
	MaxPictureBytes = 256 << 10
	MaxPictureSide  = 512
)

var (
	// ErrPicture refuses a file that is not a still, square PNG, JPEG or WebP within MaxPictureSide.
	// The web card knows it as the code invalid_picture.
	ErrPicture = errors.New("profile: a picture is a still, square PNG, JPEG or WebP of at most 512 by 512 pixels")
	// ErrPictureTooLarge refuses a file over MaxPictureBytes: the code picture_too_large.
	ErrPictureTooLarge = errors.New("profile: a picture is at most 256 KiB")
)

// Picture is a picture that passed, ready to store.
type Picture struct {
	Data        []byte
	ContentType string // "image/png", "image/jpeg" or "image/webp"
}

// CheckPicture checks a person's picture and takes out its metadata (a photo says where and when it
// was taken). The type and size are read from the bytes, never from what a client says, and nothing
// is decoded, so a small file that unpacks to a huge picture costs nothing here.
func CheckPicture(b []byte) (Picture, error) {
	if len(b) > MaxPictureBytes {
		return Picture{}, ErrPictureTooLarge
	}
	data, ext := picfile.Clean(b)
	if data == nil {
		return Picture{}, ErrPicture
	}
	var width, height int
	contentType := "image/" + ext
	switch ext {
	case "png":
		width, height = sizePNG(data)
	case "jpg":
		contentType = "image/jpeg"
		if c, err := jpeg.DecodeConfig(bytes.NewReader(data)); err == nil {
			width, height = c.Width, c.Height
		}
	case "webp":
		width, height = sizeWebP(data)
	}
	// Adding the smallest Exif segment can only make a JPEG longer when it had a longer one, but a
	// product's column may hold exactly the limit, so the stored bytes are held to it too.
	if width < 1 || width != height || width > MaxPictureSide || len(data) > MaxPictureBytes {
		return Picture{}, ErrPicture
	}
	return Picture{Data: data, ContentType: contentType}, nil
}

// sizePNG reads a cleaned PNG's size, 0 by 0 for one that moves or holds no picture data.
func sizePNG(b []byte) (width, height int) {
	drawn := false
	for rest := b[8:]; len(rest) >= 12; {
		switch string(rest[4:8]) {
		case "acTL", "fcTL", "fdAT":
			return 0, 0
		case "IDAT":
			drawn = true
		}
		rest = rest[12+int(binary.BigEndian.Uint32(rest)):]
	}
	c, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || !drawn {
		return 0, 0
	}
	return c.Width, c.Height
}

// sizeWebP reads a cleaned WebP's size, 0 by 0 for one that moves, holds no picture data or gives
// two sizes.
func sizeWebP(b []byte) (width, height int) {
	pictures, canvasWidth, canvasHeight := 0, 0, 0
	for rest := b[12:]; len(rest) >= 8; {
		size := int(binary.LittleEndian.Uint32(rest[4:]))
		data := rest[8 : 8+size]
		switch string(rest[:4]) {
		case "ANIM", "ANMF":
			return 0, 0
		case "VP8X":
			if size < 10 || canvasWidth != 0 {
				return 0, 0
			}
			canvasWidth, canvasHeight = uint24(data[4:])+1, uint24(data[7:])+1
		case "VP8 ":
			if size < 10 || data[0]&1 != 0 || string(data[3:6]) != "\x9d\x01\x2a" {
				return 0, 0
			}
			pictures++
			// The top two bits of each say how to scale it, which browsers ignore.
			width = int(binary.LittleEndian.Uint16(data[6:])) & 0x3fff
			height = int(binary.LittleEndian.Uint16(data[8:])) & 0x3fff
		case "VP8L":
			if size < 5 || data[0] != 0x2f {
				return 0, 0
			}
			pictures++
			bits := int(binary.LittleEndian.Uint32(data[1:]))
			width, height = bits&0x3fff+1, bits>>14&0x3fff+1
		}
		rest = rest[min(8+size+size%2, len(rest)):]
	}
	if pictures != 1 || (canvasWidth != 0 && (canvasWidth != width || canvasHeight != height)) {
		return 0, 0
	}
	return width, height
}

func uint24(b []byte) int { return int(b[0]) | int(b[1])<<8 | int(b[2])<<16 }
