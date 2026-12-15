// sqldelta: 두 DB 스키마(maria-maria, oracle-oracle)를 비교해 타겟을 소스와 같게 만드는 DDL 스크립트를 생성한다.
//
//	sqldelta -config env.ini [-out output/sync.sql]
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"sqldelta/internal/config"
	diffservice "sqldelta/internal/service/diff-service"

	"github.com/Jaeun-Choi98/modules/logger"
)

func main() {
	os.Exit(run())
}

func run() int {
	cfgPath := flag.String("config", "env.ini", "설정 파일 경로")
	outPath := flag.String("out", "", "출력 스크립트 경로 (기본: [OUTPUT] DIR/sync_<source>_to_<target>_<시각>.sql)")
	flag.Parse()

	cfg, err := config.NewConfiguration(*cfgPath)
	if err == nil {
		err = config.ValidatePair(cfg.Source, cfg.Target)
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

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	out, path, err := diffservice.Run(ctx, cfg, *outPath)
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
