package x

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

type processingInfo struct {
	State          string `json:"state"`
	CheckAfterSecs int    `json:"check_after_secs"`
	Error          struct {
		Name    string `json:"name"`
		Message string `json:"message"`
	} `json:"error"`
}

type mediaAnswer struct {
	Data struct {
		ID             string          `json:"id"`
		MediaKey       string          `json:"media_key"`
		ProcessingInfo *processingInfo `json:"processing_info"`
	} `json:"data"`
	Errors []problem `json:"errors"`
}

func mediaType(a *contract.Asset, path string) string {
	if a != nil && a.Mime != "" {
		return a.Mime
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4":
		return "video/mp4"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	}
	return "image/jpeg"
}

func category(mt string) string {
	switch {
	case strings.HasPrefix(mt, "video/"):
		return "tweet_video"
	case mt == "image/gif":
		return "tweet_gif"
	}
	return "tweet_image"
}

func kindWord(mt string) string {
	if strings.HasPrefix(mt, "video/") {
		return "video"
	}
	return "image"
}

func (s *session) upload(ctx context.Context, a *contract.Asset, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("FormSocial could not open the file to send to X: %w. Render the post again, then publish.", err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	total := st.Size()
	mt := mediaType(a, path)
	base := s.c.uploadBase + "/2/media/upload"

	resp, raw, err := s.do(ctx, http.MethodPost, base+"/initialize", jsonBody(map[string]any{
		"media_type":     mt,
		"total_bytes":    total,
		"media_category": category(mt),
	}))
	if err != nil {
		return "", err
	}
	if resp.StatusCode/100 != 2 {
		return "", s.c.mediaError(kindWord(mt), "starting the upload", resp, raw)
	}
	var init mediaAnswer
	if err := json.Unmarshal(raw, &init); err != nil || init.Data.ID == "" {
		return "", errors.New("X answered the upload start without a media id. Try publishing again.")
	}
	id := init.Data.ID

	for seg, off := 0, int64(0); off < total; seg, off = seg+1, off+s.c.chunkSize {
		n := min(s.c.chunkSize, total-off)
		resp, raw, err := s.do(ctx, http.MethodPost, base+"/"+url.PathEscape(id)+"/append", chunkBody(f, off, n, seg))
		if err != nil {
			return "", err
		}
		if resp.StatusCode/100 != 2 {
			return "", s.c.mediaError(kindWord(mt), "sending part "+strconv.Itoa(seg+1), resp, raw)
		}
	}

	resp, raw, err = s.do(ctx, http.MethodPost, base+"/"+url.PathEscape(id)+"/finalize", nil)
	if err != nil {
		return "", err
	}
	if resp.StatusCode/100 != 2 {
		return "", s.c.mediaError(kindWord(mt), "finishing the upload", resp, raw)
	}
	var fin mediaAnswer
	_ = json.Unmarshal(raw, &fin)
	if err := s.wait(ctx, id, kindWord(mt), fin.Data.ProcessingInfo); err != nil {
		return "", err
	}
	return id, nil
}

func chunkBody(f *os.File, off, n int64, seg int) bodyFunc {
	return func() (io.Reader, string, error) {
		pr, pw := io.Pipe()
		mw := multipart.NewWriter(pw)
		go func() {
			err := mw.WriteField("segment_index", strconv.Itoa(seg))
			if err == nil {
				var part io.Writer
				if part, err = mw.CreateFormFile("media", "chunk"); err == nil {
					_, err = io.Copy(part, io.NewSectionReader(f, off, n))
				}
			}
			if err == nil {
				err = mw.Close()
			}
			pw.CloseWithError(err)
		}()
		return pr, mw.FormDataContentType(), nil
	}
}

func (s *session) wait(ctx context.Context, id, kind string, info *processingInfo) error {
	deadline := s.c.now().Add(s.c.pollLimit)
	for info != nil {
		switch info.State {
		case "succeeded", "":
			return nil
		case "failed":
			why := strings.TrimSpace(info.Error.Message)
			if why == "" {
				why = strings.TrimSpace(info.Error.Name)
			}
			if why == "" {
				why = "X gave no reason"
			}
			return fmt.Errorf("X rejected the %s: %s. Check that it is H.264 video with AAC sound, between 0.5 seconds and 20 minutes, then render and publish again.", kind, why)
		}
		wait := time.Duration(max(info.CheckAfterSecs, 1)) * time.Second
		if s.c.now().Add(wait).After(deadline) {
			return fmt.Errorf("X is still processing the %s after %s. Try publishing again in a few minutes.", kind, s.c.pollLimit)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		resp, raw, err := s.do(ctx, http.MethodGet, s.c.uploadBase+"/2/media/upload?command=STATUS&media_id="+url.QueryEscape(id), nil)
		if err != nil {
			return err
		}
		if resp.StatusCode/100 != 2 {
			return s.c.mediaError(kind, "checking processing", resp, raw)
		}
		var st mediaAnswer
		if err := json.Unmarshal(raw, &st); err != nil {
			return errors.New("X sent an answer FormSocial could not read while processing the media. Try publishing again.")
		}
		info = st.Data.ProcessingInfo
	}
	return nil
}

func (c *Connector) mediaError(kind, step string, resp *http.Response, raw []byte) error {
	if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnprocessableEntity {
		reason, _ := reasonOf(raw)
		return fmt.Errorf("X rejected the %s while %s: %s. Check the file and publish again.", kind, step, orStatus(reason, resp.StatusCode))
	}
	return c.apiError(step+" of the "+kind, resp, raw)
}
