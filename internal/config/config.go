package config

import (
	"fmt"
	"strings"

	"github.com/go-ini/ini"
)

// 배포 모드
const (
	TEST    = 0
	PRODUCT = 1
)

// 드롭(타겟에만 있는 객체) 출력 방식
const (
	DropComment = "comment" // 주석으로 출력 (기본)
	DropExecute = "execute" // 실행문으로 출력
)

type Configuration struct {
	// 웹 서버 (cmd/server)
	RestIp     string
	RestPort   string
	DeployMode int

	// CLI (cmd/sqldelta)
	Source DatabaseConfig // 기준 DB: 이 상태로 맞춘다
	Target DatabaseConfig // 변경 대상 DB: 생성된 스크립트를 실행할 곳

	OutputDir   string
	DropMode    string
	Tablespaces Tablespaces // oracle: 새로 만드는 테이블/인덱스의 TABLESPACE

	LogLevel string
}

type DatabaseConfig struct {
	Type        string // maria, oracle, postgres
	Host        string
	Port        int
	User        string
	Passwd      string
	Name        string // maria, postgres: database
	ServiceName string // oracle: service name
	Schema      string // oracle: 비교할 owner. 비우면 USER / postgres: 비우면 public
	Timeout     int    // 접속 타임아웃(초)
}

func NewConfiguration(path string) (*Configuration, error) {
	cfgFile, err := ini.Load(path)
	if err != nil {
		return nil, err
	}

	config := &Configuration{
		RestIp:     cfgFile.Section("REST").Key("IP").MustString(""),
		RestPort:   cfgFile.Section("REST").Key("PORT").MustString("8080"),
		DeployMode: cfgFile.Section("DEPLOY_STAGE").Key("MODE").MustInt(TEST),
		Source:     loadDatabase(cfgFile.Section("SOURCE")),
		Target:     loadDatabase(cfgFile.Section("TARGET")),
		OutputDir:  cfgFile.Section("OUTPUT").Key("DIR").MustString("output"),
		DropMode:   strings.ToLower(cfgFile.Section("OUTPUT").Key("DROP_MODE").MustString(DropComment)),
		Tablespaces: Tablespaces{
			Table: cfgFile.Section("OUTPUT").Key("TABLE_TABLESPACE").MustString(""),
			Index: cfgFile.Section("OUTPUT").Key("INDEX_TABLESPACE").MustString(""),
		}.Normalize(),
		LogLevel: cfgFile.Section("LOG").Key("LEVEL").MustString("INFO"),
	}

	if err := ValidateDropMode(config.DropMode); err != nil {
		return nil, fmt.Errorf("[OUTPUT] %w", err)
	}
	if err := config.Tablespaces.Validate(); err != nil {
		return nil, fmt.Errorf("[OUTPUT] %w", err)
	}
	return config, nil
}

func loadDatabase(sec *ini.Section) DatabaseConfig {
	db := DatabaseConfig{
		Type:        sec.Key("TYPE").MustString(""),
		Host:        sec.Key("HOST").MustString(""),
		Port:        sec.Key("PORT").MustInt(0),
		User:        sec.Key("USER").MustString(""),
		Passwd:      sec.Key("PASSWD").MustString(""),
		Name:        sec.Key("NAME").MustString(""),
		ServiceName: sec.Key("SERVICENAME").MustString(""),
		Schema:      sec.Key("SCHEMA").MustString(""),
		Timeout:     sec.Key("TIMEOUT").MustInt(10),
	}
	db.Normalize()
	return db
}

// 종류를 소문자로 맞추고, 비어 있는 스키마를 기본값(oracle: USER, postgres: public)으로 채운다.
func (d *DatabaseConfig) Normalize() {
	d.Type = strings.ToLower(strings.TrimSpace(d.Type))
	if d.Type == "oracle" && d.Schema == "" {
		d.Schema = strings.ToUpper(d.User)
	}
	if d.Type == "postgres" && d.Schema == "" {
		d.Schema = "public"
	}
	if d.Timeout <= 0 {
		d.Timeout = 10
	}
}

func (d DatabaseConfig) Validate() error {
	switch d.Type {
	case "maria", "postgres":
		if d.Name == "" {
			return fmt.Errorf("NAME is required for %s", d.Type)
		}
	case "oracle":
		if d.ServiceName == "" {
			return fmt.Errorf("SERVICENAME is required for oracle")
		}
	default:
		return fmt.Errorf("TYPE must be maria, oracle or postgres, got %q", d.Type)
	}
	if d.Host == "" || d.Port <= 0 || d.Port > 65535 || d.User == "" {
		return fmt.Errorf("HOST, PORT, USER are required")
	}
	return nil
}

// 두 DB 가 각각 유효하고 같은 종류인지 확인한다.
func ValidatePair(source, target DatabaseConfig) error {
	if err := source.Validate(); err != nil {
		return fmt.Errorf("[SOURCE] %w", err)
	}
	if err := target.Validate(); err != nil {
		return fmt.Errorf("[TARGET] %w", err)
	}
	if source.Type != target.Type {
		return fmt.Errorf("SOURCE(%s) and TARGET(%s) must be the same db type", source.Type, target.Type)
	}
	return nil
}

func ValidateDropMode(mode string) error {
	if mode != DropComment && mode != DropExecute {
		return fmt.Errorf("DROP_MODE must be comment or execute, got %q", mode)
	}
	return nil
}

// 비교 대상 스키마 이름 (maria: database, oracle: owner, postgres: schema)
func (d DatabaseConfig) SchemaName() string {
	if d.Type != "maria" {
		return d.Schema
	}
	return d.Name
}

// 로그/스크립트 헤더용 접속 요약 (비밀번호 제외)
func (d DatabaseConfig) Describe() string {
	if d.Type == "oracle" {
		return fmt.Sprintf("oracle %s@%s:%d/%s (schema %s)", d.User, d.Host, d.Port, d.ServiceName, d.Schema)
	}
	if d.Type == "postgres" {
		return fmt.Sprintf("postgres %s@%s:%d/%s (schema %s)", d.User, d.Host, d.Port, d.Name, d.Schema)
	}
	return fmt.Sprintf("maria %s@%s:%d/%s", d.User, d.Host, d.Port, d.Name)
}
