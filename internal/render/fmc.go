package render

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/app"
	"github.com/nodemode-dev/formsocial/internal/contract"
	"github.com/nodemode-dev/formsocial/internal/httpx"
)

const mib = 1 << 20

func hexID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func fingerprint(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	size := st.Size()
	h := sha256.New()
	fmt.Fprintf(h, "%d", size)
	if _, err := io.CopyN(h, f, mib); err != nil && err != io.EOF {
		return "", err
	}
	if size > 2*mib {
		if _, err := f.Seek(size-mib, io.SeekStart); err != nil {
			return "", err
		}
		if _, err := io.CopyN(h, f, mib); err != nil && err != io.EOF {
			return "", err
		}
	}
	return fmt.Sprintf("%d:%s", size, hex.EncodeToString(h.Sum(nil))[:32]), nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

type fmcBuild struct {
	dir   string
	used  map[string]bool
	media map[string]map[string]any
}

func (b *fmcBuild) add(ctx context.Context, m contract.Media, assetID string) (string, contract.Asset, error) {
	a, err := m.Get(ctx, assetID)
	if err != nil {
		return "", a, err
	}
	from, err := m.Path(ctx, assetID)
	if err != nil {
		return "", a, err
	}
	name := filepath.Base(a.Name)
	if name == "" || name == "." {
		name = assetID + filepath.Ext(from)
	}
	base, ext := strings.TrimSuffix(name, filepath.Ext(name)), filepath.Ext(name)
	for n := 2; b.used[strings.ToLower(name)]; n++ {
		name = fmt.Sprintf("%s %d%s", base, n, ext)
	}
	b.used[strings.ToLower(name)] = true
	to := filepath.Join(b.dir, name)
	if err := copyFile(from, to); err != nil {
		return "", a, err
	}
	st, err := os.Stat(to)
	if err != nil {
		return "", a, err
	}
	mark, err := fingerprint(to)
	if err != nil {
		return "", a, err
	}
	id := hexID()
	entry := map[string]any{
		"name": a.Name, "kind": a.Kind, "duration": float64(a.DurationMS) / 1000,
		"size": st.Size(), "mtime": float64(st.ModTime().UnixNano()) / 1e9, "fingerprint": mark,
		"linked": true, "path": to, "relative": name,
	}
	if a.Width > 0 && a.Height > 0 {
		entry["width"], entry["height"] = a.Width, a.Height
	}
	b.media[id] = entry
	return id, a, nil
}

func secs(ms int64) float64 { return math.Round(float64(ms)) / 1000 }

func (s *Service) ExportFMC(ctx context.Context, postID, sourceAssetID string) (string, error) {
	p, err := s.d.Services.Posts.Get(ctx, postID)
	if err != nil {
		return "", err
	}
	ok := false
	for _, a := range clips(p) {
		ok = ok || a.ID == sourceAssetID
	}
	if !ok {
		return "", httpx.Fail(http.StatusNotFound, "not_a_clip", "That video is not attached to this post as a clip.")
	}
	mix, err := s.Mix(ctx, postID)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(s.d.Config.RenderDir(), "fmc", postID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	b := &fmcBuild{dir: dir, used: map[string]bool{}, media: map[string]map[string]any{}}
	clipMedia, clip, err := b.add(ctx, s.d.Services.Media, sourceAssetID)
	if err != nil {
		return "", err
	}
	dur := clip.DurationMS
	video := map[string]any{"id": hexID(), "kind": "video", "start": 0.0, "duration": secs(dur), "sourceIn": 0.0, "mediaId": clipMedia, "label": clip.Name}
	if clip.HasAudio {
		video["volume"] = 0.0
	}
	groups := map[string][]map[string]any{}
	for _, l := range mix.Layers {
		if l.StartMS >= dur {
			continue
		}
		t, err := s.d.Services.Voice.Take(ctx, l.TakeID)
		if err != nil || t.AssetID == "" {
			return "", httpx.Fail(http.StatusConflict, "take_missing", "A take in the mix is missing. Reload the mix and try again.")
		}
		id, a, err := b.add(ctx, s.d.Services.Media, t.AssetID)
		if err != nil {
			return "", err
		}
		groups[l.Kind] = append(groups[l.Kind], audioClips(l, id, a, t, dur)...)
	}
	tracks := []map[string]any{{"id": hexID(), "name": "Video", "clips": []map[string]any{video}}}
	for _, k := range []struct{ kind, name string }{{"voice", "Voice"}, {"music", "Music"}, {"sfx", "Sound effects"}} {
		if len(groups[k.kind]) > 0 {
			tracks = append(tracks, map[string]any{"id": hexID(), "name": k.name, "clips": groups[k.kind]})
		}
	}
	width, height, fps := clip.Width, clip.Height, clip.FPS
	if fps <= 0 {
		fps = 30
	}
	project := map[string]any{
		"id": hexID(), "revision": 1, "title": fmt.Sprintf("%s (%s)", p.Title, stem(clip.Name)),
		"width": width, "height": height, "fps": fps, "activeTimeline": 0,
		"timelines": []map[string]any{{"id": hexID(), "name": "Timeline 1", "tracks": tracks}},
	}
	doc := map[string]any{
		"format": "formcut-project-file", "version": 1, "app": app.Name + " " + app.Version,
		"saved": time.Now().Format("2006-01-02T15:04:05-0700"), "collected": true,
		"project": project, "media": b.media,
	}
	body, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, stem(clip.Name)+".fmc")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func audioClips(l contract.MixLayer, mediaID string, a contract.Asset, t contract.Take, dur int64) []map[string]any {
	length := a.DurationMS
	if length <= 0 {
		length = t.DurationMS
	}
	span := dur - l.StartMS
	if length <= 0 {
		length = span
	}
	volume := math.Min(4, math.Pow(10, l.GainDB/20))
	var out []map[string]any
	for at := l.StartMS; at < dur; at += length {
		d := min(length, dur-at)
		c := map[string]any{"id": hexID(), "kind": "audio", "start": secs(at), "duration": secs(d), "sourceIn": 0.0, "mediaId": mediaID, "volume": math.Round(volume*1000) / 1000, "label": a.Name}
		if at == l.StartMS && l.FadeIn > 0 {
			c["fadeIn"] = secs(min(l.FadeIn, d))
		}
		out = append(out, c)
		if !l.Loop {
			break
		}
	}
	if n := len(out); n > 0 && l.FadeOut > 0 {
		out[n-1]["fadeOut"] = secs(min(l.FadeOut, int64(out[n-1]["duration"].(float64)*1000)))
	}
	return out
}
