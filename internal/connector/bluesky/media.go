package bluesky

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

const (
	imageLimit = 2000000
	videoLimit = 300000000
)

var (
	pollEvery = time.Second
	errNoPDS  = errors.New("no pds host")
)

func itoa(n int) string { return strconv.Itoa(n) }

func nowUTC() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

func jsonBody(v any) func() io.Reader {
	b, _ := json.Marshal(v)
	return func() io.Reader { return bytes.NewReader(b) }
}

func attach(ctx context.Context, s *session, req contract.PublishRequest) (map[string]any, error) {
	a := req.Asset
	if req.AssetPath == "" {
		return nil, errors.New("Bluesky could not find the file to attach. Render it again and publish again.")
	}
	fi, err := os.Stat(req.AssetPath)
	if err != nil {
		return nil, errors.New("Bluesky could not read the file to attach. Render it again and publish again.")
	}
	ratio := map[string]int{}
	if a.Width > 0 && a.Height > 0 {
		ratio = map[string]int{"width": a.Width, "height": a.Height}
	}
	switch a.Kind {
	case "image":
		if fi.Size() > imageLimit {
			return nil, errors.New("Bluesky accepts pictures up to 2 MB and this one is bigger. Make a smaller picture and publish again.")
		}
		mime := a.Mime
		if !strings.HasPrefix(mime, "image/") {
			return nil, errors.New("Bluesky could not tell what kind of picture this is. Use a JPEG or PNG and publish again.")
		}
		blob, err := uploadBlob(ctx, s, req.AssetPath, mime)
		if err != nil {
			return nil, err
		}
		alt := strings.TrimSpace(req.Post.Title)
		if alt == "" {
			alt = "Picture"
		}
		img := map[string]any{"alt": alt, "image": blob}
		if len(ratio) > 0 {
			img["aspectRatio"] = ratio
		}
		return map[string]any{"$type": "app.bsky.embed.images", "images": []any{img}}, nil
	case "video":
		if fi.Size() > videoLimit {
			return nil, errors.New("Bluesky accepts videos up to 300 MB and this one is larger. Render a smaller video and publish again.")
		}
		if a.Mime != "video/mp4" {
			return nil, errors.New("Bluesky takes video as MP4 only. Use the MP4 render and publish again.")
		}
		blob, err := uploadVideo(ctx, s, req.AssetPath, fi.Size())
		if err != nil {
			return nil, err
		}
		v := map[string]any{"$type": "app.bsky.embed.video", "video": blob}
		if len(ratio) > 0 {
			v["aspectRatio"] = ratio
		}
		return v, nil
	}
	return nil, errors.New("Bluesky takes pictures and video only. Choose one of those and publish again.")
}

func fileBody(path string) func() io.Reader {
	return func() io.Reader {
		f, err := os.Open(path)
		if err != nil {
			return bytes.NewReader(nil)
		}
		return f
	}
}

func uploadBlob(ctx context.Context, s *session, path, mime string) (json.RawMessage, error) {
	var out struct {
		Blob json.RawMessage `json:"blob"`
	}
	if err := s.authed(ctx, "POST", s.base+"/xrpc/com.atproto.repo.uploadBlob", mime, fileBody(path), &out); err != nil {
		return nil, err
	}
	if len(out.Blob) == 0 {
		return nil, errors.New("Bluesky did not return the uploaded file. Try again.")
	}
	return out.Blob, nil
}

type jobReply struct {
	JobStatus *struct {
		JobID   string          `json:"jobId"`
		State   string          `json:"state"`
		Blob    json.RawMessage `json:"blob"`
		Error   string          `json:"error"`
		Message string          `json:"message"`
	} `json:"jobStatus"`
	Blob json.RawMessage `json:"blob"`
}

func (j jobReply) blob() json.RawMessage {
	if len(j.Blob) > 0 {
		return j.Blob
	}
	if j.JobStatus != nil {
		return j.JobStatus.Blob
	}
	return nil
}

func uploadVideo(ctx context.Context, s *session, path string, size int64) (json.RawMessage, error) {
	host := s.cred["pds_host"]
	if host == "" {
		return nil, errNoPDS
	}
	q := url.Values{"aud": {"did:web:" + host}, "lxm": {"com.atproto.repo.uploadBlob"}, "exp": {strconv.FormatInt(time.Now().Add(35*time.Minute).Unix(), 10)}}
	var auth struct {
		Token string `json:"token"`
	}
	if err := s.authed(ctx, "GET", s.base+"/xrpc/com.atproto.server.getServiceAuth?"+q.Encode(), "", nil, &auth); err != nil {
		return nil, err
	}
	vb := videoBase()
	up := url.Values{"did": {s.cred["did"]}, "name": {baseName(path)}}
	var job jobReply
	err := s.do(ctx, "POST", vb+"/xrpc/app.bsky.video.uploadVideo?"+up.Encode(), "video/mp4", auth.Token, fileBody(path), &job)
	if err != nil {
		var ae *apiError
		if errors.As(err, &ae) && ae.Code == "already_exists" {
			return nil, errors.New("Bluesky already has this video but did not say which one. Post without the video or try a re-render.")
		}
		return nil, err
	}
	if b := job.blob(); len(b) > 0 {
		return b, nil
	}
	if job.JobStatus == nil || job.JobStatus.JobID == "" {
		return nil, errors.New("Bluesky did not start processing the video. Try again.")
	}
	id := job.JobStatus.JobID
	for i := 0; i < 600; i++ {
		var st jobReply
		err := s.do(ctx, "GET", vb+"/xrpc/app.bsky.video.getJobStatus?"+url.Values{"jobId": {id}}.Encode(), "", auth.Token, nil, &st)
		if err != nil {
			return nil, err
		}
		if b := st.blob(); len(b) > 0 {
			return b, nil
		}
		if st.JobStatus != nil && st.JobStatus.State == "JOB_STATE_FAILED" {
			m := st.JobStatus.Message
			if m == "" {
				m = st.JobStatus.Error
			}
			return nil, errors.New("Bluesky could not process the video: " + m + ". The account email must also be verified. Fix that and publish again.")
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(pollEvery):
		}
	}
	return nil, errors.New("Bluesky is still processing the video after ten minutes. Publish again later.")
}

func baseName(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}
