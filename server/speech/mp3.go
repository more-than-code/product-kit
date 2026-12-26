package speech

import "time"

// Length is how long an MP3 plays, counted from its frames, since no service says it. The silence an
// encoder adds at the ends counts, as it does in a player that does not cut it. A file without a whole
// MP3 frame is ErrAudio.
func Length(mp3 []byte) (time.Duration, error) {
	var seconds float64
	frames, end := 0, -1 // end is where the last counted frame stopped
	for i := id3Size(mp3); i < len(mp3); {
		f, ok := readFrame(mp3[i:])
		// Two bytes that look like a header can turn up anywhere, so outside a run of frames another
		// one, or the end of the file, must follow.
		if ok && i != end && i+f.size < len(mp3) {
			_, ok = readFrame(mp3[i+f.size:])
		}
		if !ok {
			i++
			continue
		}
		i += f.size
		end = i
		if !f.info {
			frames++
			seconds += f.seconds
		}
	}
	if frames == 0 {
		return 0, ErrAudio
	}
	return time.Duration(seconds*1000+0.5) * time.Millisecond, nil
}

type frame struct {
	size    int
	seconds float64
	info    bool // an encoder's note about the file, which holds no sound
}

// Kilobits a second by the header's index, for MPEG 1 and for MPEG 2 and 2.5 (layer III).
var (
	rates1 = [16]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
	rates2 = [16]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}
)

// readFrame reads the whole MPEG layer III frame that b starts with.
func readFrame(b []byte) (frame, bool) {
	if len(b) < 4 || b[0] != 0xFF || b[1]&0xE0 != 0xE0 || b[1]>>1&3 != 1 {
		return frame{}, false
	}
	version, rate, hz := b[1]>>3&3, 0, [4]int{44100, 48000, 32000, 0}[b[2]>>2&3]
	samples, side := 576, 17 // side is the length of the side information
	mono := b[3]>>6 == 3
	switch version {
	case 3: // MPEG 1
		samples, side, rate = 1152, 32, rates1[b[2]>>4]
		if mono {
			side = 17
		}
	case 2, 0: // MPEG 2 and 2.5
		rate, hz = rates2[b[2]>>4], hz/2
		if version == 0 {
			hz /= 2
		}
		if mono {
			side = 9
		}
	}
	if rate == 0 || hz == 0 {
		return frame{}, false
	}
	f := frame{size: samples/8*rate*1000/hz + int(b[2]>>1&1), seconds: float64(samples) / float64(hz)}
	if f.size > len(b) {
		return frame{}, false
	}
	if tag := 4 + side; tag+4 <= f.size {
		s := string(b[tag : tag+4])
		f.info = s == "Xing" || s == "Info"
	}
	return f, true
}

// id3Size is the length of the ID3v2 tag that b starts with, or 0.
func id3Size(b []byte) int {
	if len(b) < 10 || string(b[:3]) != "ID3" {
		return 0
	}
	return 10 + (int(b[6]&0x7F)<<21 | int(b[7]&0x7F)<<14 | int(b[8]&0x7F)<<7 | int(b[9]&0x7F))
}
