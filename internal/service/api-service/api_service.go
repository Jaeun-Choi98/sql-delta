package apiservice

import (
	"context"

	"sqldelta/internal/config"
	diffservice "sqldelta/internal/service/diff-service"
)

type APIService struct{}

func NewAPIService() *APIService {
	return &APIService{}
}

func (s *APIService) TestConnection(_ context.Context, db config.DatabaseConfig) error {
	return diffservice.TestConnection(db)
}

func (s *APIService) Compare(ctx context.Context, source, target config.DatabaseConfig, dropMode string) (*diffservice.Output, error) {
	return diffservice.Generate(ctx, source, target, dropMode)
}
