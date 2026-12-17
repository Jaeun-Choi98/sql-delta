package transformservice

import "strings"

// CREATE 와 종류 사이에 올 수 있는 수식어
var oracleCreateModifiers = map[string]bool{
	"GLOBAL": true, "PRIVATE": true, "TEMPORARY": true, "SHARDED": true, "DUPLICATED": true,
	"IMMUTABLE": true, "BLOCKCHAIN": true, "UNIQUE": true, "BITMAP": true, "MULTIVALUE": true,
	"FORCE": true, "NOFORCE": true, "EDITIONABLE": true, "NONEDITIONABLE": true, "EDITIONING": true,
	"NO": true, "PUBLIC": true, "SECURE": true,
}

// USING INDEX 뒤에 인덱스 이름 대신 올 수 있는 속성
var oracleIndexAttrs = map[string]bool{
	"TABLESPACE": true, "PCTFREE": true, "INITRANS": true, "MAXTRANS": true, "STORAGE": true,
	"LOCAL": true, "GLOBAL": true, "COMPUTE": true, "LOGGING": true, "NOLOGGING": true,
	"COMPRESS": true, "NOCOMPRESS": true, "SORT": true, "NOSORT": true, "REVERSE": true,
	"VISIBLE": true, "INVISIBLE": true, "PARALLEL": true, "NOPARALLEL": true, "ONLINE": true,
}

func (t *transformer) oracleStatement(s *statement) {
	switch s.word(0) {
	case "CREATE":
		t.oracleCreate(s, 0, s.n())
	case "ALTER":
		t.oracleAlter(s)
	case "DROP", "TRUNCATE":
		t.oracleDrop(s)
	case "COMMENT":
		// COMMENT ON TABLE t / COMMENT ON COLUMN t.c / COMMENT ON MATERIALIZED VIEW v
		i := s.skip(1, "ON")
		switch s.word(i) {
		case "TABLE":
			t.qualifyAt(s, i+1)
		case "COLUMN":
			parts, _ := s.name(i + 1)
			t.qualify(s, parts, 2)
		case "MATERIALIZED":
			t.qualifyAt(s, s.skip(i, "MATERIALIZED", "VIEW"))
		}
	case "DECLARE", "BEGIN":
		if !t.schedulerJob(s) {
			t.blocks++
		}
	}
}

// DBMS_SCHEDULER.CREATE_JOB / DROP_JOB 의 job_name => '이름' 에 스키마를 붙인다. 바꿨으면 true.
func (t *transformer) schedulerJob(s *statement) bool {
	if t.opt.Schema == "" {
		return false
	}
	changed := false
	for i := 0; i+2 < s.n(); i++ {
		if s.word(i) != "DBMS_SCHEDULER" || !s.punct(i+1, ".") || (s.word(i+2) != "CREATE_JOB" && s.word(i+2) != "DROP_JOB") {
			continue
		}
		for j := i + 3; j+3 < s.n() && !s.punct(j, ";"); j++ {
			if s.word(j) != "JOB_NAME" || !s.punct(j+1, "=") || !s.punct(j+2, ">") {
				continue
			}
			lit := s.tok(j + 3)
			if lit.kind != tString || len(lit.text) < 2 || lit.text[0] != '\'' {
				break
			}
			name := lit.text[1 : len(lit.text)-1]
			if i := strings.LastIndexByte(name, '.'); i >= 0 {
				name = name[i+1:]
			}
			t.replace(lit, "'"+t.opt.Schema+"."+name+"'")
			changed = true
			break
		}
	}
	return changed
}

// i 의 CREATE 부터 end 전까지. USING INDEX (CREATE INDEX ...) 안쪽도 이 함수로 처리한다.
func (t *transformer) oracleCreate(s *statement, i, end int) {
	i = s.skip(i+1, "OR", "REPLACE")
	temporary := false
	for oracleCreateModifiers[s.word(i)] {
		if s.word(i) == "TEMPORARY" || s.word(i) == "PRIVATE" {
			temporary = true
		}
		i++
	}

	switch kind := s.word(i); kind {
	case "TABLE":
		t.oracleCreateTable(s, i+1, end, temporary)
	case "INDEX":
		t.oracleCreateIndex(s, i+1, end)
	case "VIEW", "SEQUENCE", "PROCEDURE", "FUNCTION", "SYNONYM":
		t.qualifyAt(s, i+1)
	case "PACKAGE", "TYPE":
		t.qualifyAt(s, s.skip(i+1, "BODY"))
	case "MATERIALIZED":
		t.qualifyAt(s, s.skip(i, "MATERIALIZED", "VIEW"))
	case "TRIGGER":
		next := t.qualifyAt(s, i+1)
		t.triggerTable(s, next, end)
	}
}

func (t *transformer) oracleCreateTable(s *statement, i, end int, temporary bool) {
	parts, i := s.name(i)
	if parts == nil {
		return
	}
	t.qualify(s, parts, 1)
	name := s.tok(parts[len(parts)-1]).text

	if !s.punct(i, "(") {
		if !t.opt.Tablespaces.Empty() {
			t.warn("CREATE TABLE " + name + ": 컬럼 목록이 없는 형식(AS SELECT 등)이라 TABLESPACE 를 넣지 않았습니다")
		}
		return
	}
	closeIdx := s.closeParen(i)
	if closeIdx < 0 {
		return
	}
	t.references(s, i+1, closeIdx)
	t.constraintIndexes(s, i+1, closeIdx)

	ts := t.opt.Tablespaces.Table
	if ts == "" {
		return
	}
	if temporary {
		t.warn("CREATE TABLE " + name + ": 임시 테이블이라 TABLESPACE 를 넣지 않았습니다")
		return
	}
	base := s.tok(i).depth
	nested := false
	for j := closeIdx + 1; j < end; j++ {
		if s.word(j) != "TABLESPACE" {
			continue
		}
		if s.tok(j).depth == base {
			if s.isIdent(j + 1) {
				t.replace(s.tok(j+1), ts)
				return
			}
		} else {
			nested = true
		}
	}
	t.insert(s.tok(closeIdx).end, "\nTABLESPACE "+ts)
	if nested {
		t.warn("CREATE TABLE " + name + ": 파티션/LOB 에 따로 지정한 TABLESPACE 는 그대로 두었습니다")
	}
}

// CREATE [UNIQUE|BITMAP] INDEX 이름 ON 테이블 (컬럼) [속성]
func (t *transformer) oracleCreateIndex(s *statement, i, end int) {
	i = t.qualifyAt(s, i)
	if s.word(i) != "ON" {
		return
	}
	if s.word(i+1) == "CLUSTER" {
		return
	}
	i = t.qualifyAt(s, i+1)
	if s.isIdent(i) && !s.punct(i, "(") {
		i++ // 테이블 별칭
	}
	if !s.punct(i, "(") {
		return
	}
	closeIdx := s.closeParen(i)
	ts := t.opt.Tablespaces.Index
	if closeIdx < 0 || ts == "" {
		return
	}
	base := s.tok(i).depth
	for j := closeIdx + 1; j < end; j++ {
		if s.tok(j).depth != base {
			continue
		}
		switch s.word(j) {
		case "INDEXTYPE", "FROM":
			return // 도메인 인덱스, 비트맵 조인 인덱스
		case "TABLESPACE":
			if s.isIdent(j + 1) {
				t.replace(s.tok(j+1), ts)
				return
			}
		}
	}
	t.insert(s.tok(closeIdx).end, " TABLESPACE "+ts)
}

// from~to 안의 PRIMARY KEY / UNIQUE 제약에 인덱스 TABLESPACE 를 넣는다.
func (t *transformer) constraintIndexes(s *statement, from, to int) {
	ts := t.opt.Tablespaces.Index
	for k := from; k < to; k++ {
		kwEnd := -1
		switch {
		case s.word(k) == "PRIMARY" && s.word(k+1) == "KEY":
			kwEnd = k + 1
		case s.word(k) == "UNIQUE":
			kwEnd = k
		default:
			continue
		}
		switch s.word(k - 1) {
		case "DROP", "ENABLE", "DISABLE", "MODIFY", "VALIDATE", "NOVALIDATE":
			k = kwEnd
			continue
		}

		after := kwEnd + 1
		insertAt := s.tok(kwEnd).end
		if s.punct(after, "(") {
			c := s.closeParen(after)
			if c < 0 {
				return
			}
			insertAt = s.tok(c).end
			after = c + 1
		}
		k = after - 1

		if s.word(after) == "USING" && s.word(after+1) == "INDEX" {
			n := after + 2
			switch {
			case s.punct(n, "("):
				c := s.closeParen(n)
				if c < 0 {
					return
				}
				if s.word(n+1) == "CREATE" {
					t.oracleCreate(s, n+1, c)
				}
				k = c
			case oracleIndexAttrs[s.word(n)]:
				if ts == "" {
					continue
				}
				depth := s.tok(n).depth
				found := false
				for j := n; j < to && s.tok(j).depth >= depth; j++ {
					if s.tok(j).depth == depth && (s.punct(j, ",") || s.word(j) == "CONSTRAINT") {
						break
					}
					if s.word(j) == "TABLESPACE" && s.tok(j).depth == depth && s.isIdent(j+1) {
						t.replace(s.tok(j+1), ts)
						found = true
						break
					}
				}
				if !found {
					t.insert(s.tok(after+1).end, " TABLESPACE "+ts)
				}
			}
			// 그 밖: USING INDEX 기존인덱스명 → 그대로
			continue
		}
		if ts != "" {
			t.insert(insertAt, " USING INDEX TABLESPACE "+ts)
		}
	}
}

func (t *transformer) oracleAlter(s *statement) {
	i := 1
	switch s.word(i) {
	case "TABLE":
		next := t.qualifyAt(s, i+1)
		t.references(s, next, s.n())
		t.constraintIndexes(s, next, s.n())
	case "MATERIALIZED":
		t.qualifyAt(s, s.skip(i, "MATERIALIZED", "VIEW"))
	case "PACKAGE", "TYPE":
		t.qualifyAt(s, s.skip(i+1, "BODY"))
	case "INDEX", "VIEW", "SEQUENCE", "TRIGGER", "PROCEDURE", "FUNCTION", "SYNONYM":
		t.qualifyAt(s, i+1)
	}
}

func (t *transformer) oracleDrop(s *statement) {
	i := 1
	if s.word(0) == "DROP" && s.word(1) == "PUBLIC" {
		return
	}
	switch s.word(i) {
	case "MATERIALIZED":
		t.qualifyAt(s, s.skip(i, "MATERIALIZED", "VIEW"))
	case "PACKAGE", "TYPE":
		t.qualifyAt(s, s.skip(i+1, "BODY"))
	case "TABLE", "INDEX", "VIEW", "SEQUENCE", "TRIGGER", "PROCEDURE", "FUNCTION", "SYNONYM":
		t.qualifyAt(s, skipIfExists(s, i+1))
	}
}

// 트리거 머리의 ON 테이블. ON SCHEMA/DATABASE 는 건너뛴다.
func (t *transformer) triggerTable(s *statement, i, end int) {
	for j := i; j < end && j < i+60; j++ {
		switch s.word(j) {
		case "BEGIN", "DECLARE", "WHEN", "COMPOUND", "CALL":
			return
		case "ON":
			switch s.word(j + 1) {
			case "SCHEMA", "DATABASE", "PLUGGABLE", "NESTED":
				return
			}
			t.qualifyAt(s, j+1)
			return
		}
		if s.word(j) == "FOR" && s.word(j+1) == "EACH" {
			return
		}
	}
}
