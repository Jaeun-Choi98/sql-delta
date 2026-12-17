package service

import (
	"context"
	"errors"

	"sqldelta/internal/config"
	dbhandler "sqldelta/internal/db/db-handler"
	diffservice "sqldelta/internal/service/diff-service"
	transformservice "sqldelta/internal/service/transform-service"
)

// 보관 기간이 지났거나 없는 비교 결과
var ErrCompareNotFound = errors.New("compare result not found")

type APIServiceInterface interface {
	TestConnection(ctx context.Context, db config.DatabaseConfig) error
	// 비교하고 결과를 보관한다. 돌려준 ID 로 RenderScript 를 호출할 수 있다.
	Compare(ctx context.Context, source, target config.DatabaseConfig, dropMode string, ts config.Tablespaces) (string, *diffservice.Output, error)
	// 보관한 비교 결과로 TABLESPACE 만 바꿔 스크립트를 다시 만든다.
	RenderScript(id string, ts config.Tablespaces) (*diffservice.Output, error)
	// 한 스키마의 DDL 을 추출한다 (스키마 접두어, TABLESPACE 없음).
	Extract(ctx context.Context, db config.DatabaseConfig) (*diffservice.Output, error)
	// 스크립트에 TABLESPACE(oracle)와 스키마 식별자를 넣는다.
	Transform(script string, opt transformservice.Options) (*transformservice.Result, error)
	// 비교/추출에 쓰는 카탈로그 조회 쿼리 (queries/*.sql)
	Queries(dbType string) ([]dbhandler.Query, error)
}
