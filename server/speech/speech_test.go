package speech

import (
	"bytes"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestVoiceSpeaks(t *testing.T) {
	for _, c := range []struct {
		has, asked string
		want       bool
	}{
		{"en-US", "en", true}, {"en-US", "en-GB", true}, {"en-US", "EN_us", true}, {"en-US", "fr", false},
		{"cmn-CN", "zh", true}, {"cmn-CN", "zh-Hans-CN", true}, {"yue-HK", "zh-HK", true}, {"zh-CN", "cmn-CN", true},
		{"yue-HK", "zh", true}, {"yue-HK", "zh-CN", false}, {"yue-HK", "zh-TW", false}, {"yue-HK", "zh-Hans", false}, {"yue-HK", "zh-Hant-MO", true},
		{"cmn-TW", "zh-Hant-TW", true}, {"cmn-CN", "zh-HK", false}, {"cmn-TW", "zh-Hant", true},
		{"cmn-CN", "yue-HK", false}, {"cmn-CN", "ja", false}, {"nb-NO", "no", true}, {"en-US", "", false},
	} {
		if got := (Voice{Languages: []string{c.has}}).Speaks(c.asked); got != c.want {
			t.Errorf("a voice for %s speaks %q: %v", c.has, c.asked, got)
		}
	}
	if !(Voice{}).Speaks("tlh") {
		t.Error("a voice with no languages speaks any")
	}
}

func TestRefusal(t *testing.T) {
	err := fmt.Errorf("wrapped: %w", &Refusal{Service: "OpenAI", Status: 401, Code: "invalid_api_key", Key: true})
	if !errors.Is(err, ErrRefused) || !errors.Is(err, ErrKey) || err.Error() != "wrapped: speech: OpenAI answered 401 invalid_api_key" {
		t.Error(err)
	}
	busy := &Refusal{Service: "Google", Status: 429}
	if !errors.Is(busy, ErrRefused) || errors.Is(busy, ErrKey) || busy.Error() != "speech: Google answered 429" {
		t.Error(busy)
	}
}

// mpegFrame is a whole frame of size bytes with the header h.
func mpegFrame(size int, h ...byte) []byte { return append(h, make([]byte, size-len(h))...) }

func TestLength(t *testing.T) {
	v2 := mpegFrame(96, 0xFF, 0xF3, 0x44, 0xC0)              // MPEG 2, 32 kbit/s, 24 kHz, mono: 24 ms
	v1 := mpegFrame(417, 0xFF, 0xFB, 0x90, 0x00)             // MPEG 1, 128 kbit/s, 44.1 kHz, stereo: 26.12 ms
	padded := mpegFrame(418, 0xFF, 0xFB, 0x92, 0x00)         // the same with a padding byte
	v25 := mpegFrame(72*8*1000/8000, 0xFF, 0xE3, 0x18, 0xC0) // MPEG 2.5, 8 kbit/s, 8 kHz, mono: 72 ms
	info := append([]byte(nil), v2...)                       // the encoder's note
	copy(info[4+9:], "Info")                                 //
	xing := append([]byte(nil), v2...)
	copy(xing[4+9:], "Xing")
	info1 := append([]byte(nil), v1...) // in stereo MPEG 1 it stands further on
	copy(info1[4+32:], "Info")
	id3 := append([]byte("ID3\x04\x00\x00\x00\x00\x01\x02"), bytes.Repeat([]byte{0xFF, 0xF3, 0x44, 0xC0, 0}, 26)...) // 130 bytes that look like headers
	join := func(parts ...[]byte) []byte { return bytes.Join(parts, nil) }
	for _, c := range []struct {
		name string
		mp3  []byte
		want time.Duration
	}{
		{"one frame", v2, 24 * time.Millisecond},
		{"MPEG 2", bytes.Repeat(v2, 100), 2400 * time.Millisecond},
		{"MPEG 1 with padding", join(bytes.Repeat(v1, 50), bytes.Repeat(padded, 50)), 2612 * time.Millisecond},
		{"MPEG 2.5", bytes.Repeat(v25, 10), 720 * time.Millisecond},
		{"the encoder's note is no sound", join(info, bytes.Repeat(v2, 10)), 240 * time.Millisecond},
		{"the same for a variable bit rate", join(xing, bytes.Repeat(v2, 10)), 240 * time.Millisecond},
		{"the same in stereo", join(info1, bytes.Repeat(v1, 100)), 2612 * time.Millisecond},
		{"tags at both ends", join(id3, bytes.Repeat(v2, 10), mpegFrame(128, 'T', 'A', 'G')), 240 * time.Millisecond},
		{"junk between frames", join(v2, v2, []byte{0xFF, 0xF3, 0x44, 0xC0, 1, 2}, v2, v2), 96 * time.Millisecond},
		{"cut off in the last frame", bytes.Repeat(v2, 10)[:950], 216 * time.Millisecond},
	} {
		if got, err := Length(c.mp3); err != nil || got != c.want {
			t.Errorf("%s: %v %v, want %v", c.name, got, err, c.want)
		}
	}
	for name, b := range map[string][]byte{
		"empty": nil, "text": []byte("not an mp3 at all"), "WAV": append([]byte("RIFF\x24\x00\x00\x00WAVEfmt "), make([]byte, 400)...),
		"only a tag": id3[:10], "a header alone": {0xFF, 0xF3, 0x44, 0xC0}, "reserved bit rate": mpegFrame(96, 0xFF, 0xF3, 0xF4, 0xC0),
	} {
		if got, err := Length(b); !errors.Is(err, ErrAudio) || got != 0 {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
}

// FuzzLength: an answer from outside never panics or hangs.
func FuzzLength(f *testing.F) {
	f.Add(mpegFrame(96, 0xFF, 0xF3, 0x44, 0xC0))
	f.Add([]byte("ID3\x04\x00\x00\x7f\x7f\x7f\x7f"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if d, err := Length(b); d < 0 || (err == nil) != (d > 0) {
			t.Errorf("%v %v", d, err)
		}
	})
}
