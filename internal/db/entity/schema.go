// Package entity 는 DB 종류와 무관한 스키마 메타데이터 모델이다.
// 추출기(db-handler)가 채우고, 비교/스크립트 생성(diff-service)이 읽는다.
package entity

import "strings"

type DBType string

const (
	Maria  DBType = "maria"
	Oracle DBType = "oracle"
)

// 코드성 객체 종류
type CodeKind string

const (
	KindView        CodeKind = "VIEW"
	KindFunction    CodeKind = "FUNCTION"
	KindProcedure   CodeKind = "PROCEDURE"
	KindPackage     CodeKind = "PACKAGE"      // oracle
	KindPackageBody CodeKind = "PACKAGE BODY" // oracle
	KindTrigger     CodeKind = "TRIGGER"
	KindEvent       CodeKind = "EVENT" // maria
	KindJob         CodeKind = "JOB"   // oracle DBMS_SCHEDULER (maria EVENT 대응)
)

// 제약조건 종류
const (
	ConPrimary = "PRIMARY KEY"
	ConUnique  = "UNIQUE"
	ConCheck   = "CHECK"
	ConForeign = "FOREIGN KEY"
)

type Schema struct {
	DBType    DBType
	Name      string // maria: database, oracle: owner
	Tables    map[string]*Table
	Sequences map[string]*Sequence
	Codes     map[string]*CodeObject // key: Schema.CodeKey(kind, name)
	Warnings  []string               // 추출 중 지원하지 않아 건너뛴 항목
}

func NewSchema(dbType DBType, name string) *Schema {
	return &Schema{
		DBType:    dbType,
		Name:      name,
		Tables:    map[string]*Table{},
		Sequences: map[string]*Sequence{},
		Codes:     map[string]*CodeObject{},
	}
}

// 이름 대조용 키. maria 는 대소문자를 구분하지 않고, oracle 은 카탈로그에 저장된 이름 그대로 비교한다.
func (t DBType) Fold(name string) string {
	if t == Maria {
		return strings.ToLower(name)
	}
	return name
}

func (s *Schema) CodeKey(kind CodeKind, name string) string {
	return string(kind) + ":" + s.DBType.Fold(name)
}

type Table struct {
	Name        string
	Comment     string
	Columns     []*Column // 정의 순서
	PrimaryKey  *Constraint
	Constraints []*Constraint // UNIQUE, CHECK, FOREIGN KEY (PK 제외)
	Indexes     []*Index      // PK/UK 제약이 만든 인덱스 제외
	Partition   *Partition    // nil 이면 비파티션
}

type Column struct {
	Name      string
	Type      string // 전체 타입 표기. ex) varchar(100), int(11) unsigned, VARCHAR2(100 BYTE), NUMBER(10,2)
	Nullable  bool
	Default   string // 기본값 식 원문. "" 이면 없음
	Extra     string // maria: auto_increment, on update ... / oracle: GENERATED ... AS IDENTITY
	Generated string // 가상(계산) 컬럼 식. "" 이면 일반 컬럼
	Stored    bool   // maria: STORED/PERSISTENT 계산 컬럼
	Comment   string
}

type Constraint struct {
	Name        string
	Type        string // ConPrimary, ConUnique, ConCheck, ConForeign
	Columns     []string
	Check       string // CHECK 식
	RefSchema   string // 다른 스키마를 참조할 때만 채움
	RefTable    string
	RefColumns  []string
	OnDelete    string
	OnUpdate    string
	SystemNamed bool   // 이름이 DB 자동 생성(oracle SYS_C...)이면 이름 대신 정의로 대조
	Index       *Index // oracle PK/UNIQUE: 제약 이름과 다른 이름의 인덱스를 쓸 때만 채움 (USING INDEX)
}

type Index struct {
	Name        string
	Unique      bool
	Kind        string   // maria: BTREE/HASH/FULLTEXT/SPATIAL, oracle: NORMAL/BITMAP
	Columns     []string // 컬럼명 또는 식. 정렬/길이 포함 ex) "name(10)", "\"COL\" DESC", "UPPER(\"NAME\")"
	Local       bool     // oracle LOCAL 파티션 인덱스
	SystemNamed bool
}

type Partition struct {
	Method   string // RANGE, LIST, HASH, KEY, RANGE COLUMNS, LIST COLUMNS, LINEAR HASH ...
	Expr     string // 파티션 키 식/컬럼 목록
	Interval string // oracle INTERVAL 식
	Parts    []PartitionItem
}

type PartitionItem struct {
	Name  string
	Value string // maria PARTITION_DESCRIPTION, oracle HIGH_VALUE. HASH 는 ""
}

type Sequence struct {
	Name      string
	Start     string
	Increment string
	Min       string
	Max       string
	Cache     string // "0" 이면 NOCACHE
	Cycle     bool
}

// 코드성 객체. DDL 은 그대로 실행 가능한 CREATE OR REPLACE 구문(종결자 제외)이다.
type CodeObject struct {
	Kind CodeKind
	Name string
	DDL  string
}
