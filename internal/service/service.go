package service

import (
	"context"

	"sqldelta/internal/config"
	diffservice "sqldelta/internal/service/diff-service"
)

type APIServiceInterface interface {
	TestConnection(ctx context.Context, db config.DatabaseConfig) error
	Compare(ctx context.Context, source, target config.DatabaseConfig, dropMode string) (*diffservice.Output, error)
}
