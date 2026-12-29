package feedback

import (
	"bytes"
	"image/jpeg"

	"github.com/more-than-code/product-kit/server/internal/picfile"
)

// CheckCopy checks the small JPEG copy of a report's picture that a product keeps to show the person
// what they sent (the web package's copyPicture makes it), and returns it without its metadata, ready
// to store as image/jpeg. It may have any shape; maxBytes is its largest size, and maxSide that of its
// width and of its height in pixels.
//
// The type and size are read from the bytes, never from what a client says, and nothing is decoded, so
// a small file that unpacks to a huge picture costs nothing here. The error is an *Invalid with
// CodeInvalidPictures. The copy is what the client says it is a copy of: nothing compares the two.
func CheckCopy(b []byte, maxBytes, maxSide int) ([]byte, error) {
	if len(b) > maxBytes {
		return nil, &Invalid{CodeInvalidPictures}
	}
	data, ext := picfile.Clean(b)
	if data == nil || ext != "jpg" {
		return nil, &Invalid{CodeInvalidPictures}
	}
	c, err := jpeg.DecodeConfig(bytes.NewReader(data))
	// Cleaning can make a file a few bytes longer, and a column may hold exactly the limit.
	if err != nil || min(c.Width, c.Height) < 1 || max(c.Width, c.Height) > maxSide || len(data) > maxBytes {
		return nil, &Invalid{CodeInvalidPictures}
	}
	return data, nil
}
