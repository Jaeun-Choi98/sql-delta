// Package repo 는 DB 종류별 카탈로그 추출기를 고른다.
package repo

import (
	"context"
	"fmt"

	"sqldelta/internal/config"
	"sqldelta/internal/repository/entity"
	"sqldelta/internal/repository/repo/maria"
	"sqldelta/internal/repository/repo/oracle"
	"sqldelta/internal/repository/repo/postgres"
	"sqldelta/internal/repository/repo/tibero"
)

// 시스템 카탈로그에서 스키마 메타데이터를 읽는다.
type Extractor interface {
	Extract(ctx context.Context) (*entity.Schema, error)
	Close() error
}

func NewExtractor(cfg config.DatabaseConfig) (Extractor, error) {
	switch cfg.Type {
	case "maria":
		return maria.NewMaria(cfg)
	case "oracle":
		return oracle.NewOracle(cfg)
	case "postgres":
		return postgres.NewPostgres(cfg)
	case "tibero":
		return tibero.NewTibero(cfg)
	}
	return nil, fmt.Errorf("unsupported db type: %s", cfg.Type)
}
