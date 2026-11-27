package mcp

import (
	"context"
	"fmt"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

func (s *Service) posts() (contract.Posts, error) {
	if v := s.d.Services.Posts; v != nil {
		return v, nil
	}
	return nil, errMissing
}

func (s *Service) media() (contract.Media, error) {
	if v := s.d.Services.Media; v != nil {
		return v, nil
	}
	return nil, errMissing
}

func (s *Service) scripts() (contract.Scripts, error) {
	if v := s.d.Services.Scripts; v != nil {
		return v, nil
	}
	return nil, errMissing
}

func (s *Service) importer() (contract.Importer, error) {
	if v := s.d.Services.Importer; v != nil {
		return v, nil
	}
	return nil, errMissing
}

func (s *Service) speech() (contract.Speech, error) {
	if v := s.d.Services.Speech; v != nil {
		return v, nil
	}
	return nil, errMissing
}

func (s *Service) voice() (contract.VoiceWork, error) {
	if v := s.d.Services.Voice; v != nil {
		return v, nil
	}
	return nil, errMissing
}

func (s *Service) rendering() (contract.Rendering, error) {
	if v := s.d.Services.Rendering; v != nil {
		return v, nil
	}
	return nil, errMissing
}

func (s *Service) reviews() (contract.Reviews, error) {
	if v := s.d.Services.Reviews; v != nil {
		return v, nil
	}
	return nil, errMissing
}

func (s *Service) accounts() (contract.Accounts, error) {
	if v := s.d.Services.Accounts; v != nil {
		return v, nil
	}
	return nil, errMissing
}

func (s *Service) jobs() (contract.Jobs, error) {
	if v := s.d.Services.Jobs; v != nil {
		return v, nil
	}
	return nil, errMissing
}

func caller(ctx context.Context) *contract.Principal {
	if p := contract.PrincipalFrom(ctx); p != nil {
		return p
	}
	return &contract.Principal{}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func jobLine(j contract.Job) string {
	return fmt.Sprintf("Job %s (%s) is %s. Call job_wait with job_id %s to see how it ends.", j.ID, j.Kind, j.Status, j.ID)
}
