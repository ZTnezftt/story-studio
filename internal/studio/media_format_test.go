package studio

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"testing"
)

func TestMediaStillImages(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3, 7))
	var p, j bytes.Buffer
	if err := png.Encode(&p, img); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&j, img, nil); err != nil {
		t.Fatal(err)
	}
	// A single lossless pixel (no external encoders or sample downloads).
	webp, err := base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")
	if err != nil {
		t.Fatal(err)
	}
	for format, buf := range map[string][]byte{"png": p.Bytes(), "jpeg": j.Bytes(), "webp": webp} {
		t.Run(format, func(t *testing.T) {
			width, height := 3, 7
			if format == "webp" {
				width, height = 1, 1
			}
			info := stillImage(buf)
			if info["width"] != width || info["height"] != height || info["format"] != format {
				t.Fatal(info)
			}
			for _, n := range []int{0, 8, len(buf) / 2, len(buf) - 1} {
				if stillImage(buf[:n]) != nil {
					t.Fatalf("accepted truncated %s at %d", format, n)
				}
			}
		})
	}
	animated := append([]byte{}, webp...)
	animated = append(animated, []byte("ANIM\x06\x00\x00\x00\x00\x00\x00\x00\x00\x00")...)
	binary.LittleEndian.PutUint32(animated[4:], uint32(len(animated)-8))
	if stillImage(animated) != nil {
		t.Fatal("accepted animation")
	}
	// The PNG decoder ignores these ancillary chunks and returns frame 1.
	chunk := []byte("\x00\x00\x00\x08acTL\x00\x00\x00\x02\x00\x00\x00\x00")
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(chunk[4:]))
	apng := append(append(bytes.Clone(p.Bytes()[:33]), chunk...), p.Bytes()[33:]...)
	if _, err := png.Decode(bytes.NewReader(apng)); err != nil {
		t.Fatal(err)
	}
	if stillImage(apng) != nil || stillImage(append(p.Bytes(), p.Bytes()[8:]...)) != nil {
		t.Fatal("accepted animated or concatenated PNG")
	}
}

func TestMediaWaveSamples(t *testing.T) {
	wav := func(code, bits uint16, samples int) []byte {
		b := new(bytes.Buffer)
		size := samples * int(bits/8)
		b.WriteString("RIFF")
		binary.Write(b, binary.LittleEndian, uint32(36+size))
		b.WriteString("WAVEfmt ")
		for _, v := range []any{uint32(16), code, uint16(1), uint32(8000), uint32(8000) * uint32(bits/8), bits / 8, bits} {
			binary.Write(b, binary.LittleEndian, v)
		}
		b.WriteString("data")
		binary.Write(b, binary.LittleEndian, uint32(size))
		b.Write(make([]byte, size))
		return b.Bytes()
	}
	for _, format := range [][2]uint16{{1, 8}, {1, 16}, {1, 24}, {1, 32}, {3, 32}, {3, 64}} {
		buf := wav(format[0], format[1], 800)
		if waveDuration(buf) != 100 || waveDuration(buf[:len(buf)-1]) != 0 {
			t.Fatal(format)
		}
	}
	invalid := wav(3, 64, 800)
	binary.LittleEndian.PutUint64(invalid[44:], math.Float64bits(math.NaN()))
	badAlign := wav(1, 16, 800)
	badAlign[32]++
	pcm := wav(1, 24, 800)
	ext := append(bytes.Clone(pcm[:36]), 22, 0, 24, 0, 4, 0, 0, 0)
	ext = append(ext, 1, 0, 0, 0, 0, 0, 0x10, 0, 0x80, 0, 0, 0xaa, 0, 0x38, 0x9b, 0x71)
	ext = append(ext, pcm[36:]...)
	binary.LittleEndian.PutUint32(ext[4:], uint32(len(ext)-8))
	binary.LittleEndian.PutUint32(ext[16:], 40)
	binary.LittleEndian.PutUint16(ext[20:], 0xfffe)
	if waveDuration(ext) != 100 {
		t.Fatal("rejected extensible PCM")
	}
	ext[36]++ // extra format size no longer matches
	for _, b := range [][]byte{invalid, badAlign, ext, wav(9, 16, 800), wav(1, 16, 0), []byte("RIFF")} {
		if waveDuration(b) != 0 {
			t.Fatal("accepted bad sample, codec or layout")
		}
	}
}

func TestMediaMP3Frames(t *testing.T) {
	// Silent MPEG-1 Layer III at 128 kbps, 44100 Hz. Zero-length Huffman
	// data in each granule decodes to silence. The padded frame is 418 bytes.
	frame := append([]byte{0xff, 0xfb, 0x90, 0xc0}, make([]byte, 413)...)
	next := append([]byte{0xff, 0xfb, 0x92, 0xc0}, make([]byte, 414)...)
	body := append(frame, next...)
	tag := []byte("ID3\x04\x00\x00\x00\x00\x00\x03abc")
	if mp3Duration(body) != 52 || mp3Duration(append(tag, body...)) != 52 {
		t.Fatal("unexpected duration for two complete frames")
	}
	mpeg2 := append([]byte{0xff, 0xf3, 0x80, 0xc0}, make([]byte, 204)...)
	if mp3Duration(bytes.Repeat(mpeg2, 3)) != 78 {
		t.Fatal("rejected MPEG-2 Layer III at 22050 Hz")
	}
	footer := []byte("ID3\x04\x00\x10\x00\x00\x00\x033433DI\x04\x00\x10\x00\x00\x00\x03")
	withFooter := append(footer, body...)
	if mp3Duration(withFooter) != 52 {
		t.Fatal("rejected ID3v2.4 footer")
	}
	withFooter[13] = 0
	bad := bytes.Clone(body)
	bad[417] = 0
	for _, b := range [][]byte{nil, body[:4], body[:416], body[:418], body[:len(body)-1], bad, tag, withFooter, append(bytes.Clone(body), 1)} {
		if mp3Duration(b) != 0 {
			t.Fatal("accepted bad frames")
		}
	}
}
