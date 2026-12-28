package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

type videoSnippet struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	CategoryID  string `json:"categoryId,omitempty"`
}

type videoStatus struct {
	PrivacyStatus           string `json:"privacyStatus"`
	SelfDeclaredMadeForKids bool   `json:"selfDeclaredMadeForKids"`
}

type videoResource struct {
	Snippet videoSnippet `json:"snippet"`
	Status  videoStatus  `json:"status"`
}

var errExpired = errors.New("The YouTube upload session expired before the video finished. Publish again to start a fresh upload.")

type chunkState struct {
	offset int64
	done   bool
	id     string
	unsure bool
}

func (t *tokens) upload(ctx context.Context, file io.ReaderAt, size int64, mime string, meta videoResource) (id string, err error) {
	session, err := t.startSession(ctx, size, mime, meta)
	if err != nil {
		return "", err
	}
	chunk := chunkSize(size)
	var offset int64
	failures := 0
	unsure := false
	defer func() {
		if err != nil && unsure {
			err = contract.LostPost("YouTube", "did not confirm the video after all of it was sent")
		}
	}()
	for {
		end := min(offset+chunk, size)
		st, err := t.sendChunk(ctx, session, file, offset, end, size)
		if end == size && st.unsure {
			unsure = true
		}
		if err == nil && !st.done && st.offset < size {
			unsure = false
		}
		if err == nil && st.done {
			return st.id, nil
		}
		if err == nil && st.offset > offset {
			failures = 0
			offset = st.offset
			continue
		}
		if err == nil {
			err = &retryErr{why: "YouTube did not record the last part"}
			offset = st.offset
		}
		var retry *retryErr
		if !errors.As(err, &retry) {
			return "", err
		}
		failures++
		if failures > maxRetries {
			return "", fmt.Errorf("The YouTube upload kept failing after %d tries (%s). Check the internet connection and publish again.", maxRetries, retry.why)
		}
		if err := sleep(ctx, backoff(failures, retry.after)); err != nil {
			return "", err
		}
		st, err = t.querySession(ctx, session, size)
		for unsure && failures < maxRetries && errors.As(err, &retry) {
			failures++
			if err := sleep(ctx, backoff(failures, retry.after)); err != nil {
				return "", err
			}
			st, err = t.querySession(ctx, session, size)
		}
		if err != nil {
			if !unsure && errors.As(err, &retry) {
				continue
			}
			return "", err
		}
		if st.done {
			return st.id, nil
		}
		if st.offset < size {
			unsure = false
		}
		offset = st.offset
	}
}

type retryErr struct {
	why   string
	after time.Duration
}

func (e *retryErr) Error() string { return e.why }

func (t *tokens) startSession(ctx context.Context, size int64, mime string, meta videoResource) (string, error) {
	body, err := json.Marshal(meta)
	if err != nil {
		return "", err
	}
	q := url.Values{}
	q.Set("uploadType", "resumable")
	q.Set("part", "snippet,status")
	resp, err := t.do(ctx, func(token string) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, uploadBase()+pathUpload+"?"+q.Encode(), bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json; charset=UTF-8")
		req.Header.Set("X-Upload-Content-Length", strconv.FormatInt(size, 10))
		req.Header.Set("X-Upload-Content-Type", mime)
		return req, nil
	})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		status, reason, message := readAPIError(resp)
		return "", mapAPIError("start the upload", status, reason, message)
	}
	loc := strings.TrimSpace(resp.Header.Get("Location"))
	if loc == "" {
		return "", errors.New("YouTube did not give FormSocial an upload address. Publish again in a minute.")
	}
	return loc, nil
}

func (t *tokens) sendChunk(ctx context.Context, session string, file io.ReaderAt, start, end, size int64) (chunkState, error) {
	n := end - start
	return t.sessionPut(ctx, session, func() (io.Reader, int64, string) {
		return io.NewSectionReader(file, start, n), n, fmt.Sprintf("bytes %d-%d/%d", start, end-1, size)
	})
}

func (t *tokens) querySession(ctx context.Context, session string, size int64) (chunkState, error) {
	return t.sessionPut(ctx, session, func() (io.Reader, int64, string) {
		return http.NoBody, 0, fmt.Sprintf("bytes */%d", size)
	})
}

func (t *tokens) sessionPut(ctx context.Context, session string, body func() (io.Reader, int64, string)) (chunkState, error) {
	for attempt := 0; ; attempt++ {
		token, err := t.access(ctx)
		if err != nil {
			return chunkState{}, err
		}
		r, n, rng := body()
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, session, r)
		if err != nil {
			return chunkState{}, err
		}
		req.ContentLength = n
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Range", rng)
		req, sent := contract.Watch(req)
		resp, err := t.client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return chunkState{unsure: sent()}, ctx.Err()
			}
			return chunkState{unsure: sent()}, &retryErr{why: plainNetErr(err)}
		}
		st, err := readChunkReply(resp)
		st.unsure = resp.StatusCode >= 500 || resp.StatusCode/100 == 2 && err != nil
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			if err := t.refresh(ctx); err != nil {
				return chunkState{}, err
			}
			continue
		}
		return st, err
	}
}

func readChunkReply(resp *http.Response) (chunkState, error) {
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusCreated:
		var v struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, maxErrorBodyLen)).Decode(&v); err != nil || v.ID == "" {
			return chunkState{}, errors.New("YouTube took the video but sent back no video ID. Look for it in YouTube Studio before publishing again, so it is not uploaded twice.")
		}
		return chunkState{done: true, id: v.ID}, nil
	case resp.StatusCode == http.StatusPermanentRedirect:
		return chunkState{offset: rangeNext(resp.Header.Get("Range"))}, nil
	case resp.StatusCode == http.StatusNotFound:
		return chunkState{}, errExpired
	case retryable(resp.StatusCode):
		io.Copy(io.Discard, io.LimitReader(resp.Body, maxErrorBodyLen))
		return chunkState{}, &retryErr{why: fmt.Sprintf("YouTube answered %d", resp.StatusCode), after: retryAfter(resp.Header.Get("Retry-After"))}
	}
	status, reason, message := readAPIError(resp)
	return chunkState{}, mapAPIError("take the video", status, reason, message)
}

func rangeNext(h string) int64 {
	h = strings.TrimSpace(h)
	if h == "" {
		return 0
	}
	_, last, ok := strings.Cut(strings.TrimPrefix(h, "bytes="), "-")
	if !ok {
		return 0
	}
	n, err := strconv.ParseInt(strings.TrimSpace(last), 10, 64)
	if err != nil {
		return 0
	}
	return n + 1
}

func retryAfter(h string) time.Duration {
	if s, err := strconv.Atoi(strings.TrimSpace(h)); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	if at, err := http.ParseTime(h); err == nil {
		return time.Until(at)
	}
	return 0
}

func backoff(n int, after time.Duration) time.Duration {
	d := firstBackoff << (n - 1)
	return max(d, after)
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func chunkSize(size int64) int64 {
	c := (size/targetChunks + chunkUnit - 1) / chunkUnit * chunkUnit
	return min(max(c, chunkUnit), chunkMax)
}
