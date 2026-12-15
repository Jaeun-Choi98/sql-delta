// Package diffservice 는 두 스키마를 비교해 동기화 DDL 스크립트를 만든다.
package diffservice

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"sqldelta/internal/config"
	dbhandler "sqldelta/internal/db/db-handler"
	"sqldelta/internal/db/entity"

	"github.com/Jaeun-Choi98/modules/logger"
)

type Output struct {
	Result      *Result
	Script      string
	Warnings    []string
	FileName    string // 기본 파일 이름 sync_<source>_to_<target>_<시각>.sql
	GeneratedAt time.Time
}

// 메타데이터 추출 → 비교 → 스크립트 생성
func Generate(ctx context.Context, source, target config.DatabaseConfig, dropMode string) (*Output, error) {
	src, err := extract(ctx, "SOURCE", source)
	if err != nil {
		return nil, err
	}
	tgt, err := extract(ctx, "TARGET", target)
	if err != nil {
		return nil, err
	}

	result := Compare(src, tgt)
	now := time.Now()
	script, warnings := Render(result, scriptMeta{
		Source:      source.Describe(),
		Target:      target.Describe(),
		DropMode:    dropMode,
		GeneratedAt: now,
	})

	return &Output{
		Result:      result,
		Script:      script,
		Warnings:    warnings,
		FileName:    fmt.Sprintf("sync_%s_to_%s_%s.sql", source.SchemaName(), target.SchemaName(), now.Format("20060102_150405")),
		GeneratedAt: now,
	}, nil
}

// CLI: 스크립트를 파일로 저장하고 저장 경로를 돌려준다. outPath 가 비면 [OUTPUT] DIR 아래 기본 이름으로 저장한다.
func Run(ctx context.Context, cfg *config.Configuration, outPath string) (*Output, string, error) {
	out, err := Generate(ctx, cfg.Source, cfg.Target, cfg.DropMode)
	if err != nil {
		return nil, "", err
	}

	if outPath == "" {
		outPath = filepath.Join(cfg.OutputDir, out.FileName)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return nil, "", err
	}
	if err := os.WriteFile(outPath, []byte(out.Script), 0o644); err != nil {
		return nil, "", err
	}
	return out, outPath, nil
}

// 접속만 확인한다.
func TestConnection(cfg config.DatabaseConfig) error {
	ex, err := dbhandler.NewExtractor(cfg)
	if err != nil {
		return err
	}
	return ex.Close()
}

func extract(ctx context.Context, label string, cfg config.DatabaseConfig) (*entity.Schema, error) {
	logger.Infof("[%s] connecting %s", label, cfg.Describe())
	ex, err := dbhandler.NewExtractor(cfg)
	if err != nil {
		return nil, fmt.Errorf("%s connect: %w", label, err)
	}
	defer ex.Close()

	start := time.Now()
	s, err := ex.Extract(ctx)
	if err != nil {
		return nil, fmt.Errorf("%s extract: %w", label, err)
	}
	logger.Infof("[%s] extracted tables=%d sequences=%d code objects=%d (%s)",
		label, len(s.Tables), len(s.Sequences), len(s.Codes), time.Since(start).Round(time.Millisecond))
	for _, w := range s.Warnings {
		logger.Warnf("[%s] %s", label, w)
	}
	return s, nil
}
