package crud

import (
	"context"

	"github.com/google/uuid"
)

type Service struct {
	repository *Repository
}

func NewService(repository *Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) List(ctx context.Context, resource Resource, tenantID *uuid.UUID, limit, offset int, query string) ([]map[string]any, int, error) {
	return s.repository.List(ctx, resource, tenantID, limit, offset, query)
}

func (s *Service) Get(ctx context.Context, resource Resource, tenantID *uuid.UUID, id uuid.UUID) (map[string]any, error) {
	return s.repository.Get(ctx, resource, tenantID, id)
}

func (s *Service) Create(ctx context.Context, resource Resource, tenantID *uuid.UUID, payload map[string]any) (map[string]any, error) {
	return s.repository.Create(ctx, resource, tenantID, payload)
}

func (s *Service) Update(ctx context.Context, resource Resource, tenantID *uuid.UUID, id uuid.UUID, payload map[string]any) (map[string]any, error) {
	return s.repository.Update(ctx, resource, tenantID, id, payload)
}

func (s *Service) Delete(ctx context.Context, resource Resource, tenantID *uuid.UUID, id uuid.UUID) error {
	return s.repository.Delete(ctx, resource, tenantID, id)
}
