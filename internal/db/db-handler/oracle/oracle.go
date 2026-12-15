package oracle

import (
	"context"
	"database/sql"
	"strconv"
	"time"

	"sqldelta/internal/config"

	go_ora "github.com/sijms/go-ora/v2"
)

type Oracle struct {
	db     *sql.DB
	schema string
}

func NewOracle(cfg config.DatabaseConfig) (*Oracle, error) {
	url := go_ora.BuildUrl(cfg.Host, cfg.Port, cfg.ServiceName, cfg.User, cfg.Passwd, map[string]string{
		"CONNECTION TIMEOUT": strconv.Itoa(cfg.Timeout),
	})

	db, err := sql.Open("oracle", url)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.Timeout)*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}

	db.SetMaxOpenConns(2)
	return &Oracle{db: db, schema: cfg.Schema}, nil
}

func (o *Oracle) Close() error {
	return o.db.Close()
}
