package feedback

import (
	"fmt"

	"github.com/more-than-code/product-kit/server/internal/picfile"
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
		data, ext := picfile.Clean(b)
		if data == nil {
			return nil, &Invalid{CodeInvalidPictures}
		}
		out = append(out, picture{fmt.Sprintf("picture-%d.%s", i+1, ext), data})
	}
	return out, nil
}
