package render

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

type plainError struct{ msg string }

func (e plainError) Error() string { return e.msg }

func plain(format string, a ...any) error { return plainError{fmt.Sprintf(format, a...)} }

func (s *Service) runJob(ctx context.Context, job contract.Job, report func(float64, string)) (any, error) {
	var p payload
	if err := json.Unmarshal([]byte(job.Payload), &p); err != nil {
		return nil, plain("The render job could not be read.")
	}
	s.mark(p.RenderID, "running", "", "")
	res, err := s.work(ctx, p, report)
	if err != nil {
		msg := err.Error()
		if errors.Is(err, context.Canceled) {
			msg = "The render was cancelled."
		}
		s.mark(p.RenderID, "failed", msg, "")
		return nil, err
	}
	s.keepPrint(p.RenderID, p.Print)
	s.mark(p.RenderID, "ready", "", res.Render.OutputAssetID)
	if r, err := s.getRender(context.Background(), p.RenderID); err == nil {
		res.Render = r
		if h := s.d.Services.Hooks; h != nil {
			h.Emit(ctx, contract.EventRenderReady, r)
		}
	}
	s.afterReady(context.Background(), p.PostID, p.Mix.ScriptID)
	return res, nil
}

func (s *Service) work(ctx context.Context, p payload, report func(float64, string)) (result, error) {
	ffmpeg, ffprobe, err := s.Tooling(ctx)
	if err != nil {
		return result{}, err
	}
	media := s.d.Services.Media
	asset, err := media.Get(ctx, p.SourceAssetID)
	if err != nil {
		return result{}, plain("The source clip is no longer in the library.")
	}
	src, err := media.Path(ctx, p.SourceAssetID)
	if err != nil {
		return result{}, plain("The file of the source clip cannot be found.")
	}
	report(0.05, "Reading the clip")
	in, err := probe(ctx, ffprobe, src)
	if err != nil {
		return result{}, err
	}
	vs := in.of("video")
	if len(vs) == 0 {
		return result{}, plain("The source clip %s has no video stream.", asset.Name)
	}
	v := vs[0]
	dur := seconds(v.Duration)
	if dur <= 0 {
		dur = seconds(in.Format.Duration)
	}
	if dur <= 0 {
		return result{}, plain("The length of the source clip %s could not be read.", asset.Name)
	}
	pl := plan{source: src, durMS: int64(math.Round(dur * 1000))}
	for _, l := range p.Mix.Layers {
		if l.StartMS >= pl.durMS {
			continue
		}
		t, err := s.d.Services.Voice.Take(ctx, l.TakeID)
		if err != nil || t.AssetID == "" {
			return result{}, plain("A take in the mix is missing. Reload the mix and try again.")
		}
		path, err := media.Path(ctx, t.AssetID)
		if err != nil {
			return result{}, plain("The audio file of a %s take cannot be found.", l.Kind)
		}
		f, err := probe(ctx, ffprobe, path)
		if err != nil {
			return result{}, err
		}
		if len(f.of("audio")) == 0 {
			return result{}, plain("A %s take in the mix has no audio in it.", l.Kind)
		}
		pl.layers = append(pl.layers, placed{layer: l, path: path, lenMS: int64(math.Round(seconds(f.Format.Duration) * 1000))})
	}
	if len(pl.layers) == 0 {
		return result{}, plain("Nothing in the mix starts before the clip ends.")
	}
	if pl.wantsDuck() {
		report(0.15, "Measuring the voice")
		out, err := runFFmpeg(ctx, ffmpeg, pl.measureArgs(stageVoice))
		if err != nil {
			return result{}, err
		}
		lv, err := parseLoudness(out)
		if err != nil {
			return result{}, plain("The loudness of the voice could not be measured.")
		}
		pl.threshold = duckThreshold(lv.Integrated, p.Mix.DuckDB)
	}
	report(0.3, "Measuring the mix")
	out, err := runFFmpeg(ctx, ffmpeg, pl.measureArgs(stageMix))
	if err != nil {
		return result{}, err
	}
	lm, err := parseLoudness(out)
	if err != nil {
		return result{}, plain("The loudness of the mix could not be measured.")
	}
	pl.gainDB = loudnessGain(lm, p.Mix.TargetLUFS, p.Mix.PeakDB)
	dir := s.renderDir(p.RenderID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return result{}, err
	}
	name := stem(asset.Name) + "-vo.mp4"
	target := filepath.Join(dir, name)
	args := pl.finalArgs(target)
	line := commandLine(ffmpeg, args)
	_, _ = s.d.Store.Write.ExecContext(context.Background(), `UPDATE renders SET command = ? WHERE id = ?`, line, p.RenderID)
	report(0.5, "Mixing and muxing")
	if _, err := runFFmpeg(ctx, ffmpeg, args); err != nil {
		return result{}, err
	}
	_ = os.Chmod(target, 0o600)
	report(0.8, "Checking the result")
	if err := verify(ctx, ffprobe, v, dur, target); err != nil {
		return result{}, err
	}
	var final loudness
	if o, err := runFFmpeg(ctx, ffmpeg, []string{"-hide_banner", "-nostdin", "-nostats", "-i", target, "-map", "0:a:0", "-af", "ebur128=peak=true", "-f", "null", "-"}); err == nil {
		final, _ = parseLoudness(o)
	}
	report(0.9, "Adding the result to the library")
	made, err := media.ImportFile(ctx, target, name, "render")
	if err != nil {
		return result{}, err
	}
	_ = os.Remove(target)
	if err := s.writeSubtitles(ctx, p.Mix.ScriptID, dir, pl.durMS); err != nil {
		s.d.Log.Warn("could not write subtitles", "render", p.RenderID, "err", err)
	}
	return result{Render: contract.Render{ID: p.RenderID, OutputAssetID: made.ID}, GainDB: pl.gainDB, Loudness: final, Command: line}, nil
}

func verify(ctx context.Context, ffprobe string, src stream, dur float64, path string) error {
	f, err := probe(ctx, ffprobe, path)
	if err != nil {
		return err
	}
	vs, as := f.of("video"), f.of("audio")
	if len(vs) != 1 || len(as) != 1 {
		return plain("The rendered file should have one video and one audio stream, but it has %d video and %d audio.", len(vs), len(as))
	}
	v := vs[0]
	if v.Codec != src.Codec || v.Width != src.Width || v.Height != src.Height {
		return plain("The rendered video is %s %dx%d but the source is %s %dx%d, so the picture was changed.", v.Codec, v.Width, v.Height, src.Codec, src.Width, src.Height)
	}
	if v.packets() != src.packets() {
		return plain("The rendered video has %d frames but the source has %d.", v.packets(), src.packets())
	}
	frame := 1 / 30.0
	if fps := src.fps(); fps > 0 {
		frame = 1 / fps
	}
	if d := seconds(v.Duration); math.Abs(d-dur) >= frame {
		return plain("The rendered video lasts %.3f s but the source lasts %.3f s.", d, dur)
	}
	if d := seconds(as[0].Duration); math.Abs(d-dur) >= frame {
		return plain("The rendered audio lasts %.3f s but the video lasts %.3f s.", d, dur)
	}
	return nil
}
