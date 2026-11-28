package elevenlabs

import (
	"encoding/binary"
	"net/http"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const defaultFormat = "mp3_44100_128"

var speechFormats = set(
	"mp3_22050_32", "mp3_24000_48", "mp3_44100_32", "mp3_44100_64", "mp3_44100_96", "mp3_44100_128", "mp3_44100_192",
	"opus_48000_32", "opus_48000_64", "opus_48000_96", "opus_48000_128", "opus_48000_192",
	"pcm_8000", "pcm_16000", "pcm_22050", "pcm_24000", "pcm_32000", "pcm_44100", "pcm_48000",
	"wav_8000", "wav_16000", "wav_22050", "wav_24000", "wav_32000", "wav_44100", "wav_48000",
	"ulaw_8000", "alaw_8000",
)

var musicFormats = set(
	"mp3_48000_128", "mp3_48000_192", "mp3_48000_240", "mp3_48000_320",
	"mp3_22050_32", "mp3_24000_48", "mp3_44100_32", "mp3_44100_64", "mp3_44100_96", "mp3_44100_128", "mp3_44100_192",
	"pcm_8000", "pcm_16000", "pcm_22050", "pcm_24000", "pcm_32000", "pcm_44100", "pcm_48000",
	"opus_48000_32", "opus_48000_64", "opus_48000_96", "opus_48000_128", "opus_48000_192",
	"ulaw_8000", "alaw_8000",
)

func set(items ...string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, it := range items {
		m[it] = true
	}
	return m
}

func pickFormat(asked string, allowed map[string]bool) (string, error) {
	f := strings.TrimSpace(asked)
	if f == "" {
		return defaultFormat, nil
	}
	if !allowed[f] {
		return "", httpx.Fail(http.StatusBadRequest, "bad_format", "That audio format is not offered here. Leave it empty to get MP3.")
	}
	return f, nil
}

func audioFor(format string, data []byte) contract.Audio {
	a := contract.Audio{Data: data}
	switch {
	case strings.HasPrefix(format, "mp3_"):
		a.Mime, a.Ext = "audio/mpeg", ".mp3"
	case strings.HasPrefix(format, "wav_"):
		a.Mime, a.Ext = "audio/wav", ".wav"
	case strings.HasPrefix(format, "opus_"):
		a.Mime, a.Ext = "audio/ogg", ".opus"
	case strings.HasPrefix(format, "pcm_"):
		a.Mime, a.Ext = "application/octet-stream", ".pcm"
	case strings.HasPrefix(format, "ulaw_"):
		a.Mime, a.Ext = "audio/basic", ".ulaw"
	case strings.HasPrefix(format, "alaw_"):
		a.Mime, a.Ext = "application/octet-stream", ".alaw"
	default:
		a.Mime, a.Ext = "application/octet-stream", ".bin"
	}
	return a
}

func measure(format string, data []byte) int64 {
	switch {
	case strings.HasPrefix(format, "mp3_"):
		return mp3DurationMS(data)
	case strings.HasPrefix(format, "wav_"):
		return wavDurationMS(data)
	}
	return 0
}

var (
	bitrateV1L1 = [16]int{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448, 0}
	bitrateV1L2 = [16]int{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384, 0}
	bitrateV1L3 = [16]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
	bitrateV2L1 = [16]int{0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256, 0}
	bitrateV2L3 = [16]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}
	sampleRates = [4][3]int{{11025, 12000, 8000}, {0, 0, 0}, {22050, 24000, 16000}, {44100, 48000, 32000}}
)

type mpegFrame struct {
	size    int
	samples int
	rate    int
	side    int
}

func parseFrame(h []byte) (mpegFrame, bool) {
	if len(h) < 4 || h[0] != 0xFF || h[1]&0xE0 != 0xE0 {
		return mpegFrame{}, false
	}
	version := int(h[1]>>3) & 3
	layer := int(h[1]>>1) & 3
	brIndex := int(h[2] >> 4)
	srIndex := int(h[2]>>2) & 3
	padding := int(h[2]>>1) & 1
	mono := int(h[3]>>6) == 3
	if version == 1 || layer == 0 || brIndex == 0 || brIndex == 15 || srIndex == 3 {
		return mpegFrame{}, false
	}
	rate := sampleRates[version][srIndex]
	v1 := version == 3
	var kbps int
	switch {
	case layer == 3 && v1:
		kbps = bitrateV1L1[brIndex]
	case layer == 3:
		kbps = bitrateV2L1[brIndex]
	case layer == 2 && v1:
		kbps = bitrateV1L2[brIndex]
	case layer == 1 && v1:
		kbps = bitrateV1L3[brIndex]
	default:
		kbps = bitrateV2L3[brIndex]
	}
	br := kbps * 1000
	f := mpegFrame{rate: rate}
	switch {
	case layer == 3:
		f.samples = 384
		f.size = (12*br/rate + padding) * 4
	case layer == 2:
		f.samples = 1152
		f.size = 144*br/rate + padding
	case v1:
		f.samples = 1152
		f.size = 144*br/rate + padding
	default:
		f.samples = 576
		f.size = 72*br/rate + padding
	}
	if layer == 1 {
		switch {
		case v1 && mono:
			f.side = 17
		case v1:
			f.side = 32
		case mono:
			f.side = 9
		default:
			f.side = 17
		}
	}
	return f, f.size > 4
}

func skipID3(data []byte) int {
	if len(data) < 10 || string(data[:3]) != "ID3" {
		return 0
	}
	size := int(data[6]&0x7F)<<21 | int(data[7]&0x7F)<<14 | int(data[8]&0x7F)<<7 | int(data[9]&0x7F)
	n := 10 + size
	if data[5]&0x10 != 0 {
		n += 10
	}
	if n > len(data) {
		return len(data)
	}
	return n
}

func infoFrame(data []byte, at int, f mpegFrame) bool {
	start := at + 4 + f.side
	if start+4 > len(data) {
		return false
	}
	tag := string(data[start : start+4])
	return tag == "Xing" || tag == "Info"
}

func mp3DurationMS(data []byte) int64 {
	i := skipID3(data)
	var samples int64
	rate := 0
	first := true
	for i+4 <= len(data) {
		f, ok := parseFrame(data[i:])
		if !ok || (rate != 0 && f.rate != rate) {
			i++
			continue
		}
		next := i + f.size
		if next+4 <= len(data) {
			if g, ok := parseFrame(data[next:]); !ok || g.rate != f.rate {
				i++
				continue
			}
		} else if next > len(data) {
			break
		}
		if !(first && infoFrame(data, i, f)) {
			samples += int64(f.samples)
		}
		first = false
		rate = f.rate
		i = next
	}
	if rate == 0 {
		return 0
	}
	return samples * 1000 / int64(rate)
}

func wavDurationMS(data []byte) int64 {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return 0
	}
	var byteRate uint32
	i := 12
	for i+8 <= len(data) {
		id := string(data[i : i+4])
		size := binary.LittleEndian.Uint32(data[i+4 : i+8])
		body := i + 8
		switch id {
		case "fmt ":
			if body+12 <= len(data) {
				byteRate = binary.LittleEndian.Uint32(data[body+8 : body+12])
			}
		case "data":
			if byteRate == 0 {
				return 0
			}
			n := int64(size)
			if rest := int64(len(data) - body); n > rest || size == 0xFFFFFFFF {
				n = rest
			}
			return n * 1000 / int64(byteRate)
		}
		i = body + int(size) + int(size&1)
	}
	return 0
}
