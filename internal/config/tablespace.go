package config

import (
	"fmt"
	"regexp"
	"strings"
)

// oracle 에서 새로 만드는 객체에 붙일 TABLESPACE. 비어 있으면 절을 생략한다(계정 기본 테이블스페이스).
type Tablespaces struct {
	Table string // CREATE TABLE
	Index string // CREATE INDEX, PK/UNIQUE 제약의 USING INDEX
}

// 따옴표 없는 oracle 식별자만 허용한다 (스크립트에 그대로 들어가므로).
var reTablespace = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_$#]{0,127}$`)

// 공백을 지우고 대문자로 맞춘다.
func (t Tablespaces) Normalize() Tablespaces {
	return Tablespaces{
		Table: strings.ToUpper(strings.TrimSpace(t.Table)),
		Index: strings.ToUpper(strings.TrimSpace(t.Index)),
	}
}

func (t Tablespaces) Empty() bool {
	return t.Table == "" && t.Index == ""
}

func (t Tablespaces) Validate() error {
	if t.Table != "" && !reTablespace.MatchString(t.Table) {
		return fmt.Errorf("TABLE_TABLESPACE %q is not a valid name", t.Table)
	}
	if t.Index != "" && !reTablespace.MatchString(t.Index) {
		return fmt.Errorf("INDEX_TABLESPACE %q is not a valid name", t.Index)
	}
	return nil
}
