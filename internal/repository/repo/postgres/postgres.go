package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"sqldelta/internal/config"

	_ "github.com/lib/pq"
)

type Postgres struct {
	db     *sql.DB
	schema string
}

func NewPostgres(cfg config.DatabaseConfig) (*Postgres, error) {
	params := url.Values{}
	params.Set("sslmode", "prefer") // 서버가 TLS 를 지원하면 쓰고, 아니면 평문으로 접속
	params.Set("connect_timeout", strconv.Itoa(cfg.Timeout))
	// 자기 스키마 객체는 이름만, 다른 스키마 객체는 한정된 이름으로 정의가 나온다
	params.Set("search_path", `"`+strings.ReplaceAll(cfg.Schema, `"`, `""`)+`"`)
	params.Set("TimeZone", "UTC") // timestamptz 파티션 경계값 표기를 서버 설정과 무관하게 맞춘다
	dsn := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(cfg.User, cfg.Passwd),
		Host:     net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		Path:     "/" + cfg.Name,
		RawQuery: params.Encode(),
	}

	db, err := sql.Open("postgres", dsn.String())
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.Timeout)*time.Second)
	defer cancel()

	// 없는 스키마는 빈 결과가 되어 전체 삭제/생성으로 보이므로 미리 막는다
	var exists bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = $1)", cfg.Schema).Scan(&exists); err != nil {
		db.Close()
		return nil, err
	}
	if !exists {
		db.Close()
		return nil, fmt.Errorf("schema %q does not exist", cfg.Schema)
	}

	db.SetMaxOpenConns(2)
	return &Postgres{db: db, schema: cfg.Schema}, nil
}

func (p *Postgres) Close() error {
	return p.db.Close()
}
