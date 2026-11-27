package script

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

func seconds(ms int64) string {
	text := strconv.FormatFloat(float64(ms)/1000, 'f', 1, 64)
	return text + " s"
}

func badBeat(format string, args ...any) error {
	return httpx.Fail(http.StatusBadRequest, "bad_beat", fmt.Sprintf(format, args...))
}

func checkBeats(lengthMS int64, beats []contract.Beat) error {
	for i, b := range beats {
		n := i + 1
		if b.StartMS < 0 {
			return badBeat("Beat %d starts before zero. Set its start to 0 s or later.", n)
		}
		if b.StartMS >= b.EndMS {
			return badBeat("Beat %d must end after it starts. It starts at %s and ends at %s, so move its end later.", n, seconds(b.StartMS), seconds(b.EndMS))
		}
		if lengthMS > 0 && b.EndMS > lengthMS {
			return badBeat("Beat %d ends at %s, after the end of the script at %s. Shorten the beat or make the script longer.", n, seconds(b.EndMS), seconds(lengthMS))
		}
	}
	order := make([]int, len(beats))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return beats[order[a]].StartMS < beats[order[b]].StartMS })
	for k := 1; k < len(order); k++ {
		prev, cur := beats[order[k-1]], beats[order[k]]
		if cur.StartMS < prev.EndMS {
			return badBeat("Beat %d starts at %s, before beat %d ends at %s. Move one of them so they do not overlap.", order[k]+1, seconds(cur.StartMS), order[k-1]+1, seconds(prev.EndMS))
		}
	}
	return nil
}

func cleanScript(sc *contract.Script) error {
	sc.Title = strings.TrimSpace(sc.Title)
	if sc.Title == "" {
		return httpx.Fail(http.StatusBadRequest, "no_title", "the script needs a title")
	}
	if sc.LengthMS < 0 {
		return httpx.Fail(http.StatusBadRequest, "bad_length", "the script length cannot be negative")
	}
	if sc.Status != "" && !statuses[sc.Status] {
		return httpx.Fail(http.StatusBadRequest, "bad_status", "the status must be proposed, approved, voiced or rendered")
	}
	return nil
}
