// sqldelta 웹 서버: 브라우저에서 두 DB 스키마를 비교하고 동기화 스크립트를 받는다.
// env.ini, data/, log/, build/ 는 실행 파일이 있는 폴더를 기준으로 찾는다 (작업 디렉터리와 무관).
// go run 은 실행 파일을 임시 폴더에 만들므로 개발할 때는 cmd/server/ 에서 -base-dir . 를 지정한다.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"sqldelta/internal/app"
	"sqldelta/internal/config"
	"sqldelta/internal/container"

	"github.com/Jaeun-Choi98/modules/logger"
	"github.com/gin-gonic/gin"
)

const restartDelay = 3 * time.Second

func main() {
	baseDir := flag.String("base-dir", "", "env.ini, data/, log/, build/ 의 기준 폴더. 비우면 실행 파일이 있는 폴더")
	flag.Parse()

	base, err := resolveBaseDir(*baseDir)
	if err != nil {
		log.Printf("[Main] failed to resolve base dir, err: %v", err)
		os.Exit(1)
	}
	cfg, err := config.NewConfiguration(filepath.Join(base, "env.ini"))
	if err != nil {
		log.Printf("[Main] failed to create new configuration, err: %v", err)
		os.Exit(1)
	}

	level, levelErr := logger.ParseLevel(cfg.LogLevel)
	if _, err := logger.Init(logger.Options{
		Dir:        filepath.Join(cfg.BaseDir, logger.DefaultDir),
		Level:      level,
		MaxAgeDays: logger.DefaultMaxAgeDays,
		Console:    os.Stderr,
	}); err != nil {
		log.Printf("[Main] failed to init logger, err: %v", err)
		os.Exit(1)
	}
	if levelErr != nil {
		logger.Warnf("[Main] %v, fallback to %s", levelErr, level)
	}
	logger.Infof("[Main] log level: %s, base dir: %s", level, cfg.BaseDir)

	if cfg.DeployMode == config.PRODUCT {
		gin.SetMode(gin.ReleaseMode)
	}

	var code int
	switch cfg.DeployMode {
	case config.TEST:
		code = Test(cfg)
	case config.PRODUCT:
		code = Product(cfg)
	default:
		log.Printf("[Main] undefined deploy stage, deploy mode: %v", cfg.DeployMode)
		code = 1
	}

	if err := logger.Close(); err != nil {
		log.Printf("[Main] failed to close logger: %v", err)
	}
	os.Exit(code)
}

func run(cfg *config.Configuration) (cause error, err error) {
	if err := container.NewContainer(cfg); err != nil {
		return nil, err
	}
	defer container.DelContainer()

	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)

	a := app.NewApplication(cancel)
	a.Start()
	<-ctx.Done()

	return context.Cause(ctx), nil
}

func Product(cfg *config.Configuration) int {
	for {
		cause, err := run(cfg)
		if err != nil {
			log.Printf("[Main] failed to create container, err: %v", err)
			return 1
		}

		if errors.Is(cause, app.ErrSignal) {
			log.Printf("[Main] main process terminated by user (%v)", cause)
			return 0
		}

		log.Printf("[Main] main process terminated abnormally (%v). restarting in %v.", cause, restartDelay)
		if !waitRestart(restartDelay) {
			log.Printf("[Main] received signal while waiting to restart. exit.")
			return 0
		}
	}
}

func Test(cfg *config.Configuration) int {
	cause, err := run(cfg)
	if err != nil {
		log.Printf("[Main] failed to create container, err: %v", err)
		return 1
	}

	if errors.Is(cause, app.ErrSignal) {
		log.Printf("[Main] main process terminated by user (%v)", cause)
		return 0
	}
	log.Printf("[Main] main process terminated abnormally (%v)", cause)
	return 1
}

func waitRestart(d time.Duration) bool {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	select {
	case <-time.After(d):
		return true
	case <-ctx.Done():
		return false
	}
}

func resolveBaseDir(dir string) (string, error) {
	if dir != "" {
		return filepath.Abs(dir)
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Dir(exe), nil
}
