package apiservice

import (
	"context"

	"sqldelta/internal/config"
	dbhandler "sqldelta/internal/db/db-handler"
	"sqldelta/internal/infra/cache"
	"sqldelta/internal/service"
	diffservice "sqldelta/internal/service/diff-service"
	transformservice "sqldelta/internal/service/transform-service"
)

type APIService struct {
	cache *cache.Cache
}

func NewAPIService(c *cache.Cache) *APIService {
	return &APIService{cache: c}
}

func (s *APIService) TestConnection(_ context.Context, db config.DatabaseConfig) error {
	return diffservice.TestConnection(db)
}

func (s *APIService) Compare(ctx context.Context, source, target config.DatabaseConfig, dropMode string, ts config.Tablespaces) (string, *diffservice.Output, error) {
	out, err := diffservice.Generate(ctx, source, target, dropMode, ts)
	if err != nil {
		return "", nil, err
	}
	id, err := s.cache.PutCompare(out)
	if err != nil {
		return "", nil, err
	}
	return id, out, nil
}

func (s *APIService) RenderScript(id string, ts config.Tablespaces) (*diffservice.Output, error) {
	out := s.cache.GetCompare(id)
	if out == nil {
		return nil, service.ErrCompareNotFound
	}
	return out.WithTablespaces(ts), nil
}

func (s *APIService) Extract(ctx context.Context, db config.DatabaseConfig) (*diffservice.Output, error) {
	return diffservice.Extract(ctx, db)
}

func (s *APIService) Transform(script string, opt transformservice.Options) (*transformservice.Result, error) {
	return transformservice.Transform(script, opt)
}

func (s *APIService) Queries(dbType string) ([]dbhandler.Query, error) {
	return dbhandler.Queries(dbType)
}
