// Package diffservice 는 두 스키마를 비교해 동기화 DDL 스크립트를 만든다.
package diffservice

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"sqldelta/internal/config"
	"sqldelta/internal/repository/entity"
	"sqldelta/internal/repository/repo"

	"github.com/Jaeun-Choi98/modules/logger"
)

type Output struct {
	Result      *Result
	Script      string
	Warnings    []string
	FileName    string    // 기본 파일 이름 sync_<source>_to_<target>_<시각>.sql
	ERDs        []ERDFile // 추출만: Mermaid ERD (테이블과 관계). 한도를 넘으면 여러 개
	ERDColumns  []ERDFile // 추출만: 컬럼까지 넣은 ERD
	GeneratedAt time.Time
	meta        scriptMeta
}

type ERDFile struct {
	ERDDiagram
	FileName string // <base>.mmd, 여러 개면 <base><n>.mmd
}

func erdFiles(base string, diagrams []ERDDiagram) []ERDFile {
	files := make([]ERDFile, len(diagrams))
	for i, d := range diagrams {
		files[i] = ERDFile{ERDDiagram: d, FileName: base + ".mmd"}
		if len(diagrams) > 1 {
			files[i].FileName = fmt.Sprintf("%s%d.mmd", base, i+1)
		}
	}
	return files
}

// 메타데이터 추출 → 비교 → 스크립트 생성
func Generate(ctx context.Context, source, target config.DatabaseConfig, dropMode string, ts config.Tablespaces) (*Output, error) {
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
	out := &Output{
		Result:      result,
		FileName:    fmt.Sprintf("sync_%s_to_%s_%s.sql", source.SchemaName(), target.SchemaName(), now.Format("20060102_150405")),
		GeneratedAt: now,
		meta: scriptMeta{
			Source:      source.Describe(),
			Target:      target.Describe(),
			DropMode:    dropMode,
			Tablespaces: ts,
			GeneratedAt: now,
		},
	}
	out.Script, out.Warnings = Render(result, out.meta)
	return out, nil
}

// 한 스키마의 객체를 생성 순서대로 DDL 로 만든다 (빈 스키마와 비교한 결과).
// 스키마 접두어와 TABLESPACE 는 붙이지 않는다.
func Extract(ctx context.Context, db config.DatabaseConfig) (*Output, error) {
	src, err := extract(ctx, "SOURCE", db)
	if err != nil {
		return nil, err
	}
	result := Compare(src, entity.NewSchema(src.DBType, ""))
	now := time.Now()
	out := &Output{
		Result:      result,
		FileName:    fmt.Sprintf("extract_%s_%s.sql", db.SchemaName(), now.Format("20060102_150405")),
		GeneratedAt: now,
		meta:        scriptMeta{Source: db.Describe(), DropMode: config.DropComment, GeneratedAt: now, Extract: true},
	}
	out.Script, out.Warnings = Render(result, out.meta)
	base := fmt.Sprintf("extract_%s_%s", db.SchemaName(), now.Format("20060102_150405"))
	erdTitle := fmt.Sprintf("sqldelta ERD: %s (%s)", db.Describe(), now.Format("2006-01-02 15:04:05"))
	out.ERDs = erdFiles(base+"_erd", ERD(src, erdTitle, false))
	out.ERDColumns = erdFiles(base+"_erd_columns", ERD(src, erdTitle, true))
	return out, nil
}

// DB 를 다시 읽지 않고 같은 비교 결과로 TABLESPACE 만 바꿔 스크립트를 다시 만든다.
func (o *Output) WithTablespaces(ts config.Tablespaces) *Output {
	n := *o
	n.meta.Tablespaces = ts
	n.Script, n.Warnings = Render(o.Result, n.meta)
	return &n
}

func (o *Output) Tablespaces() config.Tablespaces {
	return o.meta.Tablespaces
}

// CLI: 스크립트를 파일로 저장하고 저장 경로를 돌려준다. outPath 가 비면 [OUTPUT] DIR 아래 기본 이름으로 저장한다.
func Run(ctx context.Context, cfg *config.Configuration, outPath string) (*Output, string, error) {
	out, err := Generate(ctx, cfg.Source, cfg.Target, cfg.DropMode, cfg.Tablespaces)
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
	ex, err := repo.NewExtractor(cfg)
	if err != nil {
		return err
	}
	return ex.Close()
}

func extract(ctx context.Context, label string, cfg config.DatabaseConfig) (*entity.Schema, error) {
	logger.Infof("[%s] connecting %s", label, cfg.Describe())
	ex, err := repo.NewExtractor(cfg)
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
