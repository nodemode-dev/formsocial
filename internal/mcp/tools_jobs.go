package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

const (
	waitDefault = 60 * time.Second
	waitMax     = 120 * time.Second
	waitStep    = 500 * time.Millisecond
)

func finished(status string) bool {
	return status == "done" || status == "failed" || status == "cancelled"
}

func jobSummary(j contract.Job) string {
	switch j.Status {
	case "done":
		return fmt.Sprintf("Job %s (%s) is done.", j.ID, j.Kind)
	case "failed":
		return fmt.Sprintf("Job %s (%s) failed: %s", j.ID, j.Kind, j.Error)
	case "cancelled":
		return fmt.Sprintf("Job %s (%s) was cancelled.", j.ID, j.Kind)
	}
	line := fmt.Sprintf("Job %s (%s) is %s, %.0f%% done.", j.ID, j.Kind, j.Status, j.Progress*100)
	if note := strings.TrimSpace(j.Note); note != "" {
		line += " " + strings.TrimRight(note, ".") + "."
	}
	return line
}

func jobData(j contract.Job) map[string]any {
	out := map[string]any{"job": j}
	if r := strings.TrimSpace(j.Result); r != "" && r != "{}" && json.Valid([]byte(r)) {
		out["result"] = json.RawMessage(r)
	}
	return out
}

func (s *Service) jobGet(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in idArg
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the job id", in.ID); err != nil {
		return nil, "", err
	}
	svc, err := s.jobs()
	if err != nil {
		return nil, "", err
	}
	j, err := svc.Get(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	return jobData(j), jobSummary(j), nil
}

func (s *Service) jobWait(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		ID      string `json:"id"`
		Timeout int    `json:"timeout_seconds"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if err := need("the job id", in.ID); err != nil {
		return nil, "", err
	}
	limit := waitDefault
	if in.Timeout > 0 {
		limit = min(time.Duration(in.Timeout)*time.Second, waitMax)
	}
	svc, err := s.jobs()
	if err != nil {
		return nil, "", err
	}
	deadline := time.Now().Add(limit)
	tick := time.NewTicker(waitStep)
	defer tick.Stop()
	for {
		j, err := svc.Get(ctx, in.ID)
		if err != nil {
			return nil, "", err
		}
		if finished(j.Status) {
			return jobData(j), jobSummary(j), nil
		}
		if time.Now().After(deadline) {
			return jobData(j), jobSummary(j) + " It has not finished yet; call job_wait again.", nil
		}
		select {
		case <-ctx.Done():
			return jobData(j), jobSummary(j) + " Stopped waiting; call job_wait again.", nil
		case <-tick.C:
		}
	}
}

func (s *Service) reviewExport(ctx context.Context, raw json.RawMessage) (any, string, error) {
	var in struct {
		PostIDs []string `json:"post_ids"`
	}
	if err := decode(raw, &in); err != nil {
		return nil, "", err
	}
	if len(in.PostIDs) == 0 {
		return nil, "", fail("give at least one post id")
	}
	svc, err := s.reviews()
	if err != nil {
		return nil, "", err
	}
	var buf bytes.Buffer
	if err := svc.ExportMarkdown(ctx, &buf, in.PostIDs); err != nil {
		return nil, "", err
	}
	return map[string]any{"markdown": buf.String()}, fmt.Sprintf("Markdown for %s, %d characters.", plural(len(in.PostIDs), "post", "posts"), buf.Len()), nil
}
