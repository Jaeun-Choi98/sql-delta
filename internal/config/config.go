package config

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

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

// 세션 쿠키 이름 기본값. 쿠키는 포트를 구분하지 않으므로 같은 호스트에 여러 개 띄우면 인스턴스마다 바꾼다.
const DefaultSessionName = "sqldelta-session"

// <프로젝트명>-session. 프로젝트명은 영문 소문자, 숫자, 하이픈
var sessionNamePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*-session$`)

// 데이터 저장 방식 ([STORAGE] MODE)
const (
	StorageFile = "file"
	StorageDB   = "db"
)

type Configuration struct {
	// 웹 서버 (cmd/server)
	RestIp     string
	RestPort   string
	DeployMode int

	BaseDir     string        // env.ini, data/, log/, build/ 의 기준 폴더 (웹 서버: 실행 파일 폴더)
	StorageMode string        // file, db
	DataDir     string        // file 모드 데이터 폴더 (절대 경로)
	SessionTTL  time.Duration // 로그인 세션 유효 시간
	SessionName string        // 세션 쿠키 이름 (같은 호스트의 다른 포트 서버와 겹치지 않게)

	// CLI (cmd/sqldelta)
	Source DatabaseConfig // 기준 DB: 이 상태로 맞춘다
	Target DatabaseConfig // 변경 대상 DB: 생성된 스크립트를 실행할 곳

	OutputDir   string
	DropMode    string
	Tablespaces Tablespaces // oracle: 새로 만드는 테이블/인덱스의 TABLESPACE

	Tibero TiberoConfig

	LogLevel string
}

// 티베로 접속은 ODBC 를 링크한 별도 실행 파일(cmd/sqldelta-tibero)이 맡는다.
type TiberoConfig struct {
	Helper     string // 접속 프로그램 경로. 비우면 본체 실행 파일과 같은 폴더
	Connection string // ODBC 접속 문자열. %HOST% %PORT% %DB% %USER% %PASSWORD% 를 채운다
}

const DefaultTiberoConnection = "DRIVER={Tibero 7 ODBC Driver};SERVER=%HOST%;PORT=%PORT%;DB=%DB%;UID=%USER%;PWD=%PASSWORD%"

type DatabaseConfig struct {
	Type        string // maria, oracle, postgres, tibero
	Host        string
	Port        int
	User        string
	Passwd      string
	Name        string // maria, postgres, tibero: database
	ServiceName string // oracle: service name
	Schema      string // oracle, tibero: 비교할 owner. 비우면 USER / postgres: 비우면 public
	Timeout     int    // 접속 타임아웃(초)
}

// path 의 폴더를 기준 폴더(BaseDir)로 삼는다. 상대 경로 설정(DATADIR)은 이 폴더를 기준으로 푼다.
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
		Tibero: TiberoConfig{
			Helper:     cfgFile.Section("TIBERO").Key("HELPER").MustString(""),
			Connection: cfgFile.Section("TIBERO").Key("CONNECTION").MustString(DefaultTiberoConnection),
		},
		LogLevel: cfgFile.Section("LOG").Key("LEVEL").MustString("INFO"),

		StorageMode: strings.ToLower(strings.TrimSpace(cfgFile.Section("STORAGE").Key("MODE").MustString(StorageFile))),
		SessionTTL:  time.Duration(cfgFile.Section("AUTH").Key("SESSION_HOURS").MustInt(8)) * time.Hour,
		SessionName: strings.TrimSpace(cfgFile.Section("AUTH").Key("SESSION_COOKIE").MustString(DefaultSessionName)),
	}

	base, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	config.BaseDir = base
	config.DataDir = filepath.Clean(cfgFile.Section("STORAGE").Key("DATADIR").MustString("./data"))
	if !filepath.IsAbs(config.DataDir) {
		config.DataDir = filepath.Join(base, config.DataDir)
	}
	if config.StorageMode != StorageFile && config.StorageMode != StorageDB {
		return nil, fmt.Errorf("[STORAGE] MODE must be file or db, got %q", config.StorageMode)
	}
	if !sessionNamePattern.MatchString(config.SessionName) {
		return nil, fmt.Errorf("[AUTH] SESSION_COOKIE must be <project>-session (lowercase letters, digits, hyphens), got %q", config.SessionName)
	}
	if config.SessionTTL <= 0 {
		return nil, fmt.Errorf("[AUTH] SESSION_HOURS must be greater than 0")
	}

	// 따옴표 없이 쓰면 ini 가 첫 ; 뒤를 주석으로 버린다
	if c := config.Tibero.Connection; !strings.Contains(c, "%USER%") || !strings.Contains(c, "%PASSWORD%") {
		return nil, fmt.Errorf("[TIBERO] CONNECTION must contain %%USER%% and %%PASSWORD%% (wrap the whole value in backquotes)")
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

// 종류를 소문자로 맞추고, 비어 있는 스키마를 기본값(oracle, tibero: USER, postgres: public)으로 채운다.
func (d *DatabaseConfig) Normalize() {
	d.Type = strings.ToLower(strings.TrimSpace(d.Type))
	if (d.Type == "oracle" || d.Type == "tibero") && d.Schema == "" {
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
	case "maria", "postgres", "tibero":
		if d.Name == "" {
			return fmt.Errorf("NAME is required for %s", d.Type)
		}
	case "oracle":
		if d.ServiceName == "" {
			return fmt.Errorf("SERVICENAME is required for oracle")
		}
	default:
		return fmt.Errorf("TYPE must be maria, oracle, postgres or tibero, got %q", d.Type)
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

// 비교 대상 스키마 이름 (maria: database, oracle, tibero: owner, postgres: schema)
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
	if d.Type == "postgres" || d.Type == "tibero" {
		return fmt.Sprintf("%s %s@%s:%d/%s (schema %s)", d.Type, d.User, d.Host, d.Port, d.Name, d.Schema)
	}
	return fmt.Sprintf("maria %s@%s:%d/%s", d.User, d.Host, d.Port, d.Name)
}
