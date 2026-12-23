package request

import (
	"errors"
	"strings"

	"sqldelta/internal/config"
	transformservice "sqldelta/internal/service/transform-service"
)

type LoginRequest struct {
	ID       string `json:"id"`
	Password string `json:"password"`
}

type AddUserRequest struct {
	Name     string `json:"name"`
	ID       string `json:"id"`
	Password string `json:"password"`
}

type PasswordRequest struct {
	Password string `json:"password"`
}

type DatabaseRequest struct {
	Type        string `json:"type"` // maria, oracle, postgres, tibero
	Host        string `json:"host"`
	Port        int    `json:"port"`
	User        string `json:"user"`
	Password    string `json:"password"`
	Name        string `json:"name"`        // maria, postgres, tibero: database
	ServiceName string `json:"serviceName"` // oracle
	Schema      string `json:"schema"`      // oracle, tibero: 비우면 USER, postgres: 비우면 public
}

type ConnectionTestRequest struct {
	Database DatabaseRequest `json:"database"`
}

type TablespaceRequest struct {
	TableTablespace string `json:"tableTablespace"` // oracle: 비우면 계정 기본값
	IndexTablespace string `json:"indexTablespace"`
}

type CompareRequest struct {
	Source   DatabaseRequest `json:"source"`
	Target   DatabaseRequest `json:"target"`
	DropMode string          `json:"dropMode"` // comment, execute
	TablespaceRequest
}

// 비교 결과 화면에서 TABLESPACE 만 바꿔 스크립트를 다시 만든다.
type ScriptRequest struct {
	TablespaceRequest
}

func (r TablespaceRequest) ToConfig() (config.Tablespaces, error) {
	ts := config.Tablespaces{Table: r.TableTablespace, Index: r.IndexTablespace}.Normalize()
	if ts.Validate() != nil {
		return ts, errors.New("테이블스페이스 이름은 영문자로 시작하고 영문자, 숫자, _, $, # 만 사용할 수 있습니다")
	}
	return ts, nil
}

// 화면에 보여줄 한국어 메시지로 검증한다.
func (r DatabaseRequest) ToConfig(label string) (config.DatabaseConfig, error) {
	cfg := config.DatabaseConfig{
		Type:        r.Type,
		Host:        strings.TrimSpace(r.Host),
		Port:        r.Port,
		User:        strings.TrimSpace(r.User),
		Passwd:      r.Password,
		Name:        strings.TrimSpace(r.Name),
		ServiceName: strings.TrimSpace(r.ServiceName),
		Schema:      strings.TrimSpace(r.Schema),
	}
	cfg.Normalize()

	switch {
	case cfg.Type != "maria" && cfg.Type != "oracle" && cfg.Type != "postgres" && cfg.Type != "tibero":
		return cfg, errors.New(label + ": DB 종류를 선택하십시오")
	case cfg.Host == "":
		return cfg, errors.New(label + ": 호스트를 입력하십시오")
	case cfg.Port <= 0 || cfg.Port > 65535:
		return cfg, errors.New(label + ": 포트는 1~65535 사이여야 합니다")
	case cfg.User == "":
		return cfg, errors.New(label + ": 계정을 입력하십시오")
	case cfg.Type != "oracle" && cfg.Name == "":
		return cfg, errors.New(label + ": 데이터베이스 이름을 입력하십시오")
	case cfg.Type == "oracle" && cfg.ServiceName == "":
		return cfg, errors.New(label + ": 서비스명을 입력하십시오")
	}
	return cfg, nil
}

func (r CompareRequest) ToConfig() (source, target config.DatabaseConfig, dropMode string, ts config.Tablespaces, err error) {
	if source, err = r.Source.ToConfig("기준(SOURCE)"); err != nil {
		return
	}
	if target, err = r.Target.ToConfig("대상(TARGET)"); err != nil {
		return
	}
	if source.Type != target.Type {
		err = errors.New("기준과 대상은 같은 DB 종류여야 합니다")
		return
	}
	dropMode = r.DropMode
	if dropMode == "" {
		dropMode = config.DropComment
	}
	if config.ValidateDropMode(dropMode) != nil {
		err = errors.New("삭제 처리 방식이 올바르지 않습니다")
		return
	}
	ts, err = r.TablespaceRequest.ToConfig()
	return
}

type ExtractRequest struct {
	Database DatabaseRequest `json:"database"`
}

type TransformRequest struct {
	DBType string `json:"dbType"` // maria, oracle, tibero
	Script string `json:"script"`
	Schema string `json:"schema"` // 비우면 바꾸지 않음
	TablespaceRequest
}

func (r TransformRequest) ToOptions() (transformservice.Options, error) {
	opt := transformservice.Options{DBType: strings.ToLower(strings.TrimSpace(r.DBType))}
	if opt.DBType != "maria" && opt.DBType != "oracle" && opt.DBType != "tibero" {
		return opt, errors.New("DB 종류를 선택하십시오")
	}
	if strings.TrimSpace(r.Script) == "" {
		return opt, errors.New("스크립트를 입력하십시오")
	}
	ts, err := r.TablespaceRequest.ToConfig()
	if err != nil {
		return opt, err
	}
	if opt.DBType != "maria" {
		opt.Tablespaces = ts
	}
	if opt.Schema, err = config.NormalizeSchema(opt.DBType, r.Schema); err != nil {
		return opt, errors.New("스키마 이름은 영문자, 숫자, _, $ 만 사용할 수 있습니다 (Oracle, Tibero 는 영문자로 시작, # 허용)")
	}
	if opt.Tablespaces.Empty() && opt.Schema == "" {
		return opt, errors.New("테이블스페이스나 스키마 중 하나 이상 입력하십시오")
	}
	return opt, nil
}
