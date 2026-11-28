package render

import (
	"fmt"
	"math"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

type placed struct {
	layer contract.MixLayer
	path  string
	lenMS int64
}

type plan struct {
	source    string
	durMS     int64
	layers    []placed
	threshold float64
	gainDB    float64
}

const (
	stageVoice = "voice"
	stageMix   = "mix"
	stageFinal = "final"

	duckRatio   = 20.0
	duckAttack  = 20
	duckRelease = 400
	minThresh   = 0.000976563
)

func sec(ms int64) string { return fmt.Sprintf("%.3f", float64(ms)/1000) }

func (p plan) hasVoice() bool {
	for _, l := range p.layers {
		if l.layer.Kind == "voice" {
			return true
		}
	}
	return false
}

func (p plan) ducking() bool {
	return p.threshold > 0 && p.wantsDuck()
}

func (p plan) wantsDuck() bool {
	if !p.hasVoice() {
		return false
	}
	for _, l := range p.layers {
		if l.layer.Duck && l.layer.Kind != "voice" {
			return true
		}
	}
	return false
}

func (p plan) chain(i int, pl placed) string {
	span := p.durMS - pl.layer.StartMS
	length := span
	if !pl.layer.Loop && pl.lenMS > 0 && pl.lenMS < span {
		length = pl.lenMS
	}
	f := []string{
		"aformat=sample_rates=48000:channel_layouts=stereo",
		"asetpts=N/SR/TB",
		"atrim=end=" + sec(span),
		fmt.Sprintf("volume=%.2fdB", pl.layer.GainDB),
	}
	if pl.layer.FadeIn > 0 {
		f = append(f, "afade=t=in:st=0:d="+sec(min(pl.layer.FadeIn, length)))
	}
	if pl.layer.FadeOut > 0 {
		d := min(pl.layer.FadeOut, length)
		f = append(f, fmt.Sprintf("afade=t=out:st=%s:d=%s", sec(length-d), sec(d)))
	}
	if pl.layer.StartMS > 0 {
		f = append(f, fmt.Sprintf("adelay=%d:all=1", pl.layer.StartMS))
	}
	return fmt.Sprintf("[%d:a]%s[l%d]", i+1, strings.Join(f, ","), i)
}

func mixOf(parts *[]string, labels []string, out string) string {
	if len(labels) == 1 {
		return labels[0]
	}
	*parts = append(*parts, fmt.Sprintf("%samix=inputs=%d:normalize=0:duration=longest[%s]", strings.Join(labels, ""), len(labels), out))
	return "[" + out + "]"
}

func (p plan) graph(stage string) string {
	var parts, voices, ducks, rest []string
	for i, pl := range p.layers {
		if stage == stageVoice && pl.layer.Kind != "voice" {
			continue
		}
		parts = append(parts, p.chain(i, pl))
		label := fmt.Sprintf("[l%d]", i)
		switch {
		case pl.layer.Kind == "voice":
			voices = append(voices, label)
		case pl.layer.Duck:
			ducks = append(ducks, label)
		default:
			rest = append(rest, label)
		}
	}
	end := sec(p.durMS)
	measure := "apad=whole_dur=" + end + ",atrim=end=" + end + ",ebur128=peak=true[out]"
	if stage == stageVoice {
		bus := mixOf(&parts, voices, "vbus")
		parts = append(parts, bus+measure)
		return strings.Join(parts, ";")
	}
	var final []string
	if len(voices) > 0 {
		bus := mixOf(&parts, voices, "vbus")
		if p.ducking() {
			parts = append(parts, bus+"asplit=2[vmix][vkey0]", "[vkey0]apad[vkey]")
			bed := mixOf(&parts, ducks, "bed")
			parts = append(parts, fmt.Sprintf("%s[vkey]sidechaincompress=threshold=%.6f:ratio=%g:attack=%d:release=%d[ducked]", bed, p.threshold, duckRatio, duckAttack, duckRelease))
			final = append(final, "[vmix]", "[ducked]")
		} else {
			final = append(final, bus)
			final = append(final, ducks...)
		}
	} else {
		final = append(final, ducks...)
	}
	final = append(final, rest...)
	all := mixOf(&parts, final, "mix")
	if stage == stageMix {
		parts = append(parts, all+measure)
	} else {
		parts = append(parts, fmt.Sprintf("%svolume=%.2fdB,apad=whole_dur=%s[out]", all, p.gainDB, end))
	}
	return strings.Join(parts, ";")
}

func (p plan) inputs() []string {
	args := []string{"-i", p.source}
	for _, pl := range p.layers {
		if pl.layer.Loop {
			args = append(args, "-stream_loop", "-1")
		}
		args = append(args, "-i", pl.path)
	}
	return args
}

func (p plan) measureArgs(stage string) []string {
	args := []string{"-hide_banner", "-nostdin", "-nostats"}
	args = append(args, p.inputs()...)
	return append(args, "-filter_complex", p.graph(stage), "-map", "[out]", "-t", sec(p.durMS), "-f", "null", "-")
}

func (p plan) finalArgs(out string) []string {
	args := []string{"-hide_banner", "-nostdin", "-nostats", "-y"}
	args = append(args, p.inputs()...)
	return append(args, "-filter_complex", p.graph(stageFinal),
		"-map", "0:v:0", "-map", "[out]",
		"-c:v", "copy", "-c:a", "aac", "-b:a", "192k",
		"-t", sec(p.durMS), "-movflags", "+faststart", out)
}

func duckThreshold(voiceLUFS, duckDB float64) float64 {
	depth := math.Abs(duckDB)
	if depth == 0 || voiceLUFS <= -70 {
		return 0
	}
	t := math.Pow(10, (voiceLUFS-depth/(1-1/duckRatio))/20)
	return math.Min(1, math.Max(minThresh, t))
}

func loudnessGain(m loudness, target, ceiling float64) float64 {
	if m.Integrated <= -70 {
		return 0
	}
	return math.Min(target-m.Integrated, ceiling-m.TruePeak)
}
