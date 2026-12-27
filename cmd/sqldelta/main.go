// sqldelta: 두 DB 스키마(maria-maria, oracle-oracle, postgres-postgres, tibero-tibero)를 비교해 타겟을 소스와 같게 만드는 DDL 스크립트를 생성한다.
//
//	sqldelta -config env.ini [-out output/sync.sql]                        비교 ([SOURCE] → [TARGET])
//	sqldelta -mode extract -config env.ini [-out ...] [-erd-columns] [변환 옵션]  [SOURCE] 스키마 DDL, ERD 추출
//	sqldelta -mode transform -type oracle -in a.sql [-out b.sql] 변환 옵션  스크립트 변환
//
// 변환 옵션: -table-ts, -index-ts (oracle, tibero), -schema
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"sqldelta/internal/config"
	"sqldelta/internal/repository/repo/tibero"
	diffservice "sqldelta/internal/service/diff-service"
	transformservice "sqldelta/internal/service/transform-service"

	"github.com/Jaeun-Choi98/modules/logger"
)

type flags struct {
	mode, cfgPath, outPath, inPath, dbType, schema, tableTS, indexTS string
	erdColumns                                                       bool
}

func main() {
	os.Exit(run())
}

func run() int {
	var f flags
	flag.StringVar(&f.mode, "mode", "compare", "compare: 비교, extract: [SOURCE] 스키마 DDL 추출, transform: 스크립트 변환")
	flag.StringVar(&f.cfgPath, "config", "env.ini", "설정 파일 경로 (compare, extract)")
	flag.StringVar(&f.outPath, "out", "", "출력 스크립트 경로 (기본: compare/extract 는 [OUTPUT] DIR 아래, transform 은 <입력>.transformed.sql)")
	flag.StringVar(&f.inPath, "in", "", "transform: 입력 스크립트 경로")
	flag.StringVar(&f.dbType, "type", "", "transform: maria, oracle, tibero")
	flag.StringVar(&f.schema, "schema", "", "extract/transform: DDL 대상 이름에 붙일 스키마(oracle, tibero)/데이터베이스(maria)")
	flag.StringVar(&f.tableTS, "table-ts", "", "extract/transform: 테이블 TABLESPACE (oracle, tibero)")
	flag.StringVar(&f.indexTS, "index-ts", "", "extract/transform: 인덱스 TABLESPACE (oracle, tibero)")
	flag.BoolVar(&f.erdColumns, "erd-columns", false, "extract: ERD 에 컬럼(타입, PK/FK/UK, 설명)도 넣는다")
	flag.Parse()

	switch f.mode {
	case "compare", "extract":
		return runWithConfig(f)
	case "transform":
		if err := runTransform(f); err != nil {
			log.Printf("[Main] %v", err)
			return 1
		}
		return 0
	}
	log.Printf("[Main] -mode must be compare, extract or transform, got %q", f.mode)
	return 1
}

func runWithConfig(f flags) int {
	cfg, err := config.NewConfiguration(f.cfgPath)
	if err == nil {
		if f.mode == "compare" {
			err = config.ValidatePair(cfg.Source, cfg.Target)
		} else if err = cfg.Source.Validate(); err != nil {
			err = fmt.Errorf("[SOURCE] %w", err)
		}
	}
	if err != nil {
		log.Printf("[Main] failed to load configuration: %v", err)
		return 1
	}

	level, levelErr := logger.ParseLevel(cfg.LogLevel)
	if _, err := logger.Init(logger.Options{
		Dir:        logger.DefaultDir,
		Level:      level,
		MaxAgeDays: logger.DefaultMaxAgeDays,
		Console:    os.Stderr,
	}); err != nil {
		log.Printf("[Main] failed to init logger: %v", err)
		return 1
	}
	defer logger.Close()
	if levelErr != nil {
		logger.Warnf("[Main] %v, fallback to %s", levelErr, level)
	}

	tibero.Configure(cfg.Tibero)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if f.mode == "extract" {
		if err := runExtract(ctx, cfg, f); err != nil {
			logger.Errorf("[Main] %v", err)
			return 1
		}
		return 0
	}

	out, path, err := diffservice.Run(ctx, cfg, f.outPath)
	if err != nil {
		logger.Errorf("[Main] %v", err)
		return 1
	}

	for _, line := range diffservice.Summary(out.Result) {
		fmt.Println(line)
	}
	if out.Result.Empty() {
		fmt.Println("차이가 없습니다.")
	}
	fmt.Printf("스크립트를 저장했습니다: %s\n", path)
	return 0
}

func runExtract(ctx context.Context, cfg *config.Configuration, f flags) error {
	out, err := diffservice.Extract(ctx, cfg.Source)
	if err != nil {
		return err
	}
	script := out.Script
	if f.schema != "" || f.tableTS != "" || f.indexTS != "" {
		opt, err := transformOptions(cfg.Source.Type, f)
		if err != nil {
			return err
		}
		res, err := transformservice.Transform(script, opt)
		if err != nil {
			return err
		}
		printWarnings(res.Warnings)
		script = res.Script
	}

	path := f.outPath
	if path == "" {
		path = filepath.Join(cfg.OutputDir, out.FileName)
	}
	if err := writeFile(path, script); err != nil {
		return err
	}
	// ERD 는 스크립트와 같은 폴더에 저장한다. 하나면 <이름>_erd.mmd, 여러 개면 <이름>_erd<n>.mmd (-erd-columns 면 _erd_columns)
	erds, suffix := out.ERDs, "_erd"
	if f.erdColumns {
		erds, suffix = out.ERDColumns, "_erd_columns"
	}
	base := strings.TrimSuffix(path, filepath.Ext(path)) + suffix
	var erdPaths []string
	for i, d := range erds {
		p := base + ".mmd"
		if len(erds) > 1 {
			p = fmt.Sprintf("%s%d.mmd", base, i+1)
		}
		if err := writeFile(p, d.Code); err != nil {
			return err
		}
		erdPaths = append(erdPaths, p)
	}
	for _, c := range diffservice.ObjectCounts(out.Result) {
		fmt.Printf("%-14s %d\n", c.Kind, c.Count)
	}
	fmt.Printf("스크립트를 저장했습니다: %s\n", path)
	if len(erdPaths) > 1 {
		fmt.Printf("ERD 가 Mermaid 한도를 넘어 %d개로 나눴습니다.\n", len(erdPaths))
	}
	for i, p := range erdPaths {
		fmt.Printf("ERD(Mermaid)를 저장했습니다: %s (%s)\n", p, erds[i].Title)
	}
	return nil
}

func runTransform(f flags) error {
	if f.inPath == "" {
		return errors.New("-in 으로 입력 스크립트를 지정하십시오")
	}
	opt, err := transformOptions(f.dbType, f)
	if err != nil {
		return err
	}
	if opt.Tablespaces.Empty() && opt.Schema == "" {
		return errors.New("-table-ts, -index-ts, -schema 중 하나 이상 지정하십시오")
	}
	src, err := os.ReadFile(f.inPath)
	if err != nil {
		return err
	}
	res, err := transformservice.Transform(string(src), opt)
	if err != nil {
		return err
	}

	path := f.outPath
	if path == "" {
		path = strings.TrimSuffix(f.inPath, filepath.Ext(f.inPath)) + ".transformed.sql"
	}
	if err := writeFile(path, res.Script); err != nil {
		return err
	}
	printWarnings(res.Warnings)
	fmt.Printf("문장 %d개 중 %d개를 변환했습니다.\n", res.Statements, res.Changed)
	fmt.Printf("스크립트를 저장했습니다: %s\n", path)
	return nil
}

func transformOptions(dbType string, f flags) (transformservice.Options, error) {
	dbType = strings.ToLower(strings.TrimSpace(dbType))
	if dbType != "maria" && dbType != "oracle" && dbType != "tibero" {
		return transformservice.Options{}, fmt.Errorf("-type must be maria, oracle or tibero, got %q", dbType)
	}
	ts := config.Tablespaces{Table: f.tableTS, Index: f.indexTS}.Normalize()
	if err := ts.Validate(); err != nil {
		return transformservice.Options{}, err
	}
	schema, err := config.NormalizeSchema(dbType, f.schema)
	if err != nil {
		return transformservice.Options{}, err
	}
	return transformservice.Options{DBType: dbType, Tablespaces: ts, Schema: schema}, nil
}

func printWarnings(warnings []string) {
	for _, w := range warnings {
		fmt.Println("주의: " + w)
	}
}

func writeFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}
