package voice

import (
	"fmt"
	"math"
	"net/http"
	"sort"
	"unicode"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

func ordered(beats []contract.Beat) []contract.Beat {
	out := append([]contract.Beat(nil), beats...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Position < out[j].Position })
	return out
}

func neighbours(sc contract.Script, beatID string) (prev, next string) {
	beats := ordered(sc.Beats)
	for i := range beats {
		if beats[i].ID != beatID {
			continue
		}
		for j := i - 1; j >= 0; j-- {
			if spoken(beats[j].Line) {
				prev = beats[j].Line
				break
			}
		}
		for j := i + 1; j < len(beats); j++ {
			if spoken(beats[j].Line) {
				next = beats[j].Line
				break
			}
		}
	}
	return prev, next
}

func measure(align []contract.CharTime, fallback int64) int64 {
	first, last := -1, -1
	for i, c := range align {
		voiced := false
		for _, r := range c.Char {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				voiced = true
			}
		}
		if voiced && first < 0 {
			first = i
		}
		if !isBlank(c.Char) {
			last = i
		}
	}
	if first < 0 || last < first {
		return fallback
	}
	return align[last].EndMS - align[first].StartMS
}

func isBlank(s string) bool {
	for _, r := range s {
		if !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

func checkSettings(v *contract.VoiceSettings) error {
	if v == nil || v.Speed == nil {
		return nil
	}
	if *v.Speed < speedMin || *v.Speed > speedMax {
		return httpx.Fail(http.StatusBadRequest, "bad_speed", fmt.Sprintf("Speed must be between %.1f and %.1f.", speedMin, speedMax))
	}
	return nil
}

func neededSpeed(current float64, spokenMS, windowMS int64) float64 {
	need := current * float64(spokenMS) / float64(windowMS)
	need = math.Ceil(need*100) / 100
	return math.Max(1.0, math.Min(speedMax, math.Max(speedMin, need)))
}
