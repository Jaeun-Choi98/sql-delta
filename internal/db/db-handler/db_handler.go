// Package dbhandler 는 DB 종류별 카탈로그 추출기를 고른다.
package dbhandler

import (
	"context"
	"fmt"

	"sqldelta/internal/config"
	"sqldelta/internal/db/db-handler/maria"
	"sqldelta/internal/db/db-handler/oracle"
	"sqldelta/internal/db/db-handler/postgres"
	"sqldelta/internal/db/db-handler/tibero"
	"sqldelta/internal/db/entity"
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
