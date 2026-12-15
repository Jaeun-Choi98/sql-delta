package maria

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"sqldelta/internal/config"

	"github.com/go-sql-driver/mysql"
)

type Maria struct {
	db     *sql.DB
	schema string
}

func NewMaria(cfg config.DatabaseConfig) (*Maria, error) {
	dsn := mysql.NewConfig()
	dsn.User = cfg.User
	dsn.Passwd = cfg.Passwd
	dsn.Net = "tcp"
	dsn.Addr = fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	dsn.DBName = cfg.Name
	dsn.Timeout = time.Duration(cfg.Timeout) * time.Second
	dsn.Params = map[string]string{"charset": "utf8mb4"}

	db, err := sql.Open("mysql", dsn.FormatDSN())
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), dsn.Timeout)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}

	db.SetMaxOpenConns(2)
	return &Maria{db: db, schema: cfg.Name}, nil
}

func (m *Maria) Close() error {
	return m.db.Close()
}
