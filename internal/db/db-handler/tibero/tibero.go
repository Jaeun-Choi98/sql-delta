// Package tibero 는 티베로 스키마를 읽는다.
//
// 티베로는 ODBC 로만 접속할 수 있는데, ODBC 를 링크한 실행 파일은 리눅스에서 libodbc.so 가 없으면 시작조차 못 한다.
// 그래서 ODBC 는 별도 실행 파일(cmd/sqldelta-tibero)에만 링크하고, 본체는 설정이 켜졌을 때만 그 파일을 실행한다.
// 이 패키지는 ODBC 드라이버를 import 하지 않는다.
package tibero

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"sqldelta/internal/config"
	"sqldelta/internal/db/entity"
)

// 본체 → 접속 프로그램 (stdin). 비밀번호가 있으므로 인자나 환경변수로 넘기지 않는다.
type Request struct {
	Database   config.DatabaseConfig
	Connection string // ODBC 접속 문자열 형식
	Extract    bool   // false 면 접속만 확인
}

// 접속 프로그램 → 본체 (stdout)
type Response struct {
	Schema *entity.Schema `json:",omitempty"`
	Error  string         `json:",omitempty"`
}

var settings config.TiberoConfig

// [TIBERO] 설정을 적용한다. 시작할 때 한 번 부른다.
func Configure(cfg config.TiberoConfig) { settings = cfg }

type Tibero struct {
	cfg config.DatabaseConfig
}

// 설정이 켜져 있는지, 접속되는지 확인한다.
func NewTibero(cfg config.DatabaseConfig) (*Tibero, error) {
	if !settings.Enable {
		return nil, errors.New("티베로 사용이 꺼져 있습니다. env.ini 의 [TIBERO] ENABLE 을 1 로 바꾸고 다시 시작하십시오")
	}
	t := &Tibero{cfg: cfg}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.Timeout)*time.Second)
	defer cancel()
	if _, err := t.run(ctx, false); err != nil {
		return nil, err
	}
	return t, nil
}

func (t *Tibero) Extract(ctx context.Context) (*entity.Schema, error) {
	s, err := t.run(ctx, true)
	if err == nil && s == nil {
		err = errors.New("티베로 접속 프로그램이 결과를 돌려주지 않았습니다")
	}
	return s, err
}

func (t *Tibero) Close() error { return nil }

// 접속 프로그램 경로. 설정이 비면 본체 실행 파일과 같은 폴더에서 찾는다.
func helperPath() (string, error) {
	if settings.Helper != "" {
		return filepath.Abs(settings.Helper)
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	name := "sqldelta-tibero"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(filepath.Dir(exe), name), nil
}

func (t *Tibero) run(ctx context.Context, extract bool) (*entity.Schema, error) {
	path, err := helperPath()
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("티베로 접속 프로그램이 없습니다: %s", path)
	}
	in, err := json.Marshal(Request{Database: t.cfg, Connection: settings.Connection, Extract: extract})
	if err != nil {
		return nil, err
	}

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, path)
	cmd.Stdin = bytes.NewReader(in)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.WaitDelay = time.Second
	cmd.Env = os.Environ()
	if os.Getenv("TB_NLS_LANG") == "" {
		cmd.Env = append(cmd.Env, "TB_NLS_LANG=UTF8") // 한글 코멘트/소스를 UTF-8 로 받는다
	}
	runErr := cmd.Run()
	if ctx.Err() != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, errors.New("티베로 접속 시간이 초과되었습니다")
		}
		return nil, ctx.Err()
	}

	var res Response
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		// 시작하지 못한 경우. 리눅스에 unixODBC 가 없으면 stderr 에 libodbc.so 오류가 남는다
		msg := strings.TrimSpace(stderr.String())
		if strings.Contains(msg, "libodbc") {
			msg += " (unixODBC 를 설치하십시오)"
		}
		if msg == "" && runErr != nil {
			msg = runErr.Error()
		}
		return nil, fmt.Errorf("티베로 접속 프로그램을 실행하지 못했습니다: %s", msg)
	}
	if res.Error != "" {
		return nil, errors.New(res.Error)
	}
	return res.Schema, nil
}

// 접속 문자열의 %HOST% 같은 자리를 채운다.
func ConnectionString(format string, cfg config.DatabaseConfig) string {
	return strings.NewReplacer(
		"%HOST%", odbcValue(cfg.Host),
		"%PORT%", fmt.Sprint(cfg.Port),
		"%DB%", odbcValue(cfg.Name),
		"%USER%", odbcValue(cfg.User),
		"%PASSWORD%", odbcValue(cfg.Passwd),
	).Replace(format)
}

// 값에 접속 문자열의 특수 문자가 있으면 {} 로 감싼다.
func odbcValue(v string) string {
	if strings.ContainsAny(v, "[]{}(),;?*=!@") || strings.TrimSpace(v) != v {
		return "{" + strings.ReplaceAll(v, "}", "}}") + "}"
	}
	return v
}
