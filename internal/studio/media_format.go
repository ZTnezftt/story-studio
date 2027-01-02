package studio

import (
	"bytes"
	"encoding/binary"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"

	"github.com/hajimehoshi/go-mp3"
	_ "golang.org/x/image/webp"
)

// Detect by content. No extension, declared MIME type or filename enters
// the decision. The decoded representation is discarded, never re-encoded.
func inspectMedia(b []byte, purpose string) M {
	if purpose == "body" {
		if info := stillImage(b); info != nil {
			return info
		}
		failAt("INVALID_FORMAT", "/file", "body requires a decodable static PNG, JPEG or WebP up to 33,554,432 pixels")
	}
	if duration := waveDuration(b); duration > 0 {
		return M{"format": "wav", "durationMs": duration}
	}
	if duration := mp3Duration(b); duration > 0 {
		return M{"format": "mp3", "durationMs": duration}
	}
	failAt("INVALID_FORMAT", "/file", "voice requires a decodable WAV or MP3 recording")
	return nil
}

func stillImage(b []byte) M {
	config, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || config.Width < 1 || config.Height < 1 || int64(config.Width)*int64(config.Height) > 32<<20 {
		return nil
	}
	switch format {
	case "png":
		// The standard decoder would accept the first frame of an APNG.
		for chunks := b[8:]; len(chunks) > 0; {
			if len(chunks) < 12 {
				return nil
			}
			n := int(binary.BigEndian.Uint32(chunks)) + 12
			if n > len(chunks) {
				return nil
			}
			switch string(chunks[4:8]) {
			case "acTL", "fcTL", "fdAT":
				return nil
			case "IEND":
				if n != 12 || n != len(chunks) {
					return nil
				}
			}
			chunks = chunks[n:]
		}
	case "webp":
		images := 0
		if !riffChunks(b, "WEBP", func(kind string, data []byte) bool {
			switch kind {
			case "ANIM", "ANMF":
				return false
			case "VP8X":
				return images == 0 && len(data) == 10 && data[0]&2 == 0
			case "VP8 ", "VP8L":
				images++
			}
			return true
		}) || images != 1 {
			return nil
		}
	case "jpeg":
		if !bytes.HasSuffix(b, []byte{0xff, 0xd9}) {
			return nil
		}
	default:
		return nil
	}
	img, detected, err := image.Decode(bytes.NewReader(b))
	if err != nil || detected != format || img.Bounds().Dx() != config.Width || img.Bounds().Dy() != config.Height {
		return nil
	}
	return M{"format": format, "width": config.Width, "height": config.Height}
}

func riffChunks(b []byte, form string, visit func(string, []byte) bool) bool {
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != form || int(binary.LittleEndian.Uint32(b[4:])) != len(b)-8 {
		return false
	}
	for b = b[12:]; len(b) > 0; {
		if len(b) < 8 {
			return false
		}
		n := int(binary.LittleEndian.Uint32(b[4:]))
		if n > len(b)-8 || !visit(string(b[:4]), b[8:8+n]) {
			return false
		}
		b = b[8+n:]
		if n%2 != 0 {
			// Some WAV writers omit the very last padding byte.
			if form == "WAVE" && len(b) == 0 {
				break
			}
			if len(b) == 0 || b[0] != 0 {
				return false
			}
			b = b[1:]
		}
	}
	return true
}

func durationMs(samples, rate int) int {
	return max(1, (samples*1000+rate/2)/rate)
}

// Uncompressed integer PCM admits every sample bit pattern. Validate the
// complete block layout, and for float PCM reject non-finite samples.
func waveDuration(b []byte) int {
	var format, data []byte
	if !riffChunks(b, "WAVE", func(kind string, chunk []byte) bool {
		switch kind {
		case "fmt ":
			if format != nil || len(chunk) < 16 {
				return false
			}
			format = chunk
		case "data":
			if data != nil || format == nil {
				return false
			}
			data = chunk
		}
		return true
	}) || len(data) == 0 {
		return 0
	}
	u16, u32 := binary.LittleEndian.Uint16, binary.LittleEndian.Uint32
	if len(format) != 16 && (len(format) < 18 || int(u16(format[16:])) != len(format)-18) {
		return 0
	}
	code, channels, rate := u16(format), int(u16(format[2:])), int(u32(format[4:]))
	align, bits := int(u16(format[12:])), int(u16(format[14:]))
	if channels == 0 || rate == 0 || align == 0 || align*8 != channels*bits || int(u32(format[8:])) != rate*align || len(data)%align != 0 {
		return 0
	}
	if code == 0xfffe { // WAVE_FORMAT_EXTENSIBLE
		if len(format) < 40 || u16(format[16:]) < 22 || int(u16(format[18:])) > bits ||
			!bytes.Equal(format[26:40], []byte{0, 0, 0, 0, 0x10, 0, 0x80, 0, 0, 0xaa, 0, 0x38, 0x9b, 0x71}) {
			return 0
		}
		code = u16(format[24:])
	}
	switch code {
	case 1:
		if bits != 8 && bits != 16 && bits != 24 && bits != 32 {
			return 0
		}
	case 3:
		if bits != 32 && bits != 64 {
			return 0
		}
		for samples := data; len(samples) > 0; samples = samples[bits/8:] {
			var sample float64
			if bits == 32 {
				sample = float64(math.Float32frombits(u32(samples)))
			} else {
				sample = math.Float64frombits(binary.LittleEndian.Uint64(samples))
			}
			if math.IsNaN(sample) || math.IsInf(sample, 0) {
				return 0
			}
		}
	default:
		return 0
	}
	return durationMs(len(data)/align, rate)
}

// The decoder resynchronizes past junk and treats a partial final frame
// as EOF. Require a complete contiguous Layer III stream as well as a full
// decode. ID3 tags are kept in the original but are not audio frames.
func mp3Duration(b []byte) (duration int) {
	if bytes.HasPrefix(b, []byte("ID3")) {
		if len(b) < 10 || b[3] < 2 || b[3] > 4 {
			return 0
		}
		n := 0
		for _, v := range b[6:10] {
			if v >= 128 {
				return 0
			}
			n = n*128 + int(v)
		}
		if n > len(b)-10 {
			return 0
		}
		if b[3] == 4 && b[5]&0x10 != 0 {
			footer := b[10+n:]
			if len(footer) < 10 || string(footer[:3]) != "3DI" || !bytes.Equal(footer[3:10], b[3:10]) {
				return 0
			}
			n += 10
		}
		b = b[10+n:]
	}
	if len(b) >= 128 && string(b[len(b)-128:len(b)-125]) == "TAG" {
		b = b[:len(b)-128]
	}
	rate, samples := 0, 0
	for frames := b; len(frames) > 0; {
		if len(frames) < 4 || frames[0] != 0xff || frames[1]&0xe6 != 0xe2 || frames[3]&3 == 2 {
			return 0
		}
		version, index, freq := frames[1]>>3&3, frames[2]>>4, frames[2]>>2&3
		if (version != 3 && version != 2) || index == 0 || index == 15 || freq == 3 {
			return 0
		}
		hz := [...]int{44100, 48000, 32000}[freq]
		kbps := [...]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}[index]
		frameSamples := 1152
		if version == 2 {
			hz, frameSamples = hz/2, 576
			kbps = [...]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}[index]
		}
		size := frameSamples*kbps*1000/(8*hz) + int(frames[2]>>1&1)
		if size > len(frames) || rate != 0 && rate != hz {
			return 0
		}
		rate, samples = hz, samples+frameSamples
		frames = frames[size:]
	}
	if samples == 0 {
		return 0
	}
	// Malformed bitstreams can make the third-party decoder panic.
	defer func() {
		if recover() != nil {
			duration = 0
		}
	}()
	d, err := mp3.NewDecoder(io.LimitReader(bytes.NewReader(b), int64(len(b))))
	if err != nil || d.SampleRate() != rate {
		return 0
	}
	decoded, err := io.Copy(io.Discard, d)
	if err != nil || decoded != int64(samples)*4 {
		return 0
	}
	return durationMs(samples, rate)
}
