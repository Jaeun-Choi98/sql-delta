package transformservice

import (
	"fmt"
	"sort"
	"strings"

	"sqldelta/internal/config"
)

type Options struct {
	DBType      string             // maria, oracle
	Tablespaces config.Tablespaces // oracle 만. 비어 있는 항목은 바꾸지 않는다
	Schema      string             // DDL 대상 이름에 붙일 스키마(oracle)/데이터베이스(maria). 비면 바꾸지 않는다
}

type Result struct {
	Script     string
	Statements int      // 전체 문장 수 (SQL*Plus 명령, DELIMITER 제외)
	Changed    int      // 바뀐 문장 수
	Warnings   []string // 건너뛴 부분
}

type edit struct {
	start, end int
	text       string
}

type transformer struct {
	opt      Options
	oracle   bool
	edits    []edit
	warnings []string
	warned   map[string]bool
	blocks   int  // 바꾸지 않은 PL/SQL 블록 (BEGIN/DECLARE)
	sawUse   bool // maria: USE 문이 있었는지
}

// 지원하는 DDL 의 대상 이름에 스키마를 붙이고, oracle 테이블/인덱스에 TABLESPACE 를 넣는다(있으면 바꾼다).
// 해석하지 못한 문장은 그대로 둔다.
func Transform(script string, opt Options) (*Result, error) {
	opt.DBType = strings.ToLower(strings.TrimSpace(opt.DBType))
	if opt.DBType == "tibero" {
		opt.DBType = "oracle" // 같은 문법
	}
	if opt.DBType != "maria" && opt.DBType != "oracle" {
		return nil, fmt.Errorf("DB 종류는 maria, oracle, tibero 중 하나여야 합니다")
	}
	t := &transformer{opt: opt, oracle: opt.DBType == "oracle", warned: map[string]bool{}}
	if !t.oracle {
		if !opt.Tablespaces.Empty() {
			t.warn("TABLESPACE 지정은 Oracle 에서만 사용합니다 (무시함)")
		}
		t.opt.Tablespaces = config.Tablespaces{}
	}

	res := &Result{}
	for _, s := range split(lex(script, t.oracle), script, t.oracle) {
		if s.n() == 0 || s.tok(0).kind == tDirective || s.n() == 1 && s.tok(0).kind == tDelim {
			continue
		}
		res.Statements++
		before := len(t.edits)
		if t.oracle {
			t.oracleStatement(s)
		} else {
			t.mariaStatement(s)
		}
		if len(t.edits) > before {
			res.Changed++
		}
	}
	if t.blocks > 0 && opt.Schema != "" {
		t.warn(fmt.Sprintf("PL/SQL 블록(BEGIN/DECLARE) %d개는 바꾸지 않았습니다 (DBMS_SCHEDULER.CREATE_JOB/DROP_JOB 의 잡 이름만 바꿉니다)", t.blocks))
	}
	if !t.oracle && t.opt.Schema != "" && !t.sawUse {
		// 뷰 정의 안의 이름은 실행 시점의 기본 데이터베이스로 해석되므로 맨 앞에서 지정한다
		use := "USE `" + t.opt.Schema + "`;\n"
		t.insert(0, use)
		t.warn("스크립트 맨 앞에 " + strings.TrimSpace(use) + " 를 넣었습니다 (뷰 정의 안의 이름을 이 데이터베이스에서 찾도록)")
	}
	res.Script = apply(script, t.edits)
	res.Warnings = t.warnings
	return res, nil
}

func apply(src string, edits []edit) string {
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].start < edits[j].start })
	var b strings.Builder
	pos := 0
	for _, e := range edits {
		if e.start < pos {
			continue // 겹치는 편집은 앞의 것만
		}
		b.WriteString(src[pos:e.start])
		b.WriteString(e.text)
		pos = e.end
	}
	b.WriteString(src[pos:])
	return b.String()
}

func (t *transformer) warn(msg string) {
	if !t.warned[msg] {
		t.warned[msg] = true
		t.warnings = append(t.warnings, msg)
	}
}

func (t *transformer) insert(pos int, text string) {
	t.edits = append(t.edits, edit{start: pos, end: pos, text: text})
}

func (t *transformer) replace(tok *token, text string) {
	if tok.text != text {
		t.edits = append(t.edits, edit{start: tok.start, end: tok.end, text: text})
	}
}

// 스키마 이름 표기: 원래 이름이 따옴표로 감싸여 있으면 스키마도 감싼다.
func (t *transformer) schemaText(ref *token) string {
	if ref.kind == tQuoted {
		if t.oracle {
			return `"` + t.opt.Schema + `"`
		}
		return "`" + t.opt.Schema + "`"
	}
	return t.opt.Schema
}

// 이름(parts)에 스키마를 붙인다. objParts 는 스키마를 뺀 이름 조각 수 (보통 1, COMMENT ON COLUMN 은 2).
func (t *transformer) qualify(s *statement, parts []int, objParts int) {
	if t.opt.Schema == "" || len(parts) == 0 {
		return
	}
	first := s.tok(parts[0])
	switch len(parts) {
	case objParts:
		t.insert(first.start, t.schemaText(first)+".")
	case objParts + 1:
		t.replace(first, t.schemaText(first))
	}
}

// i 부터 이름을 읽어 스키마를 붙이고 다음 위치를 돌려준다.
func (t *transformer) qualifyAt(s *statement, i int) int {
	parts, next := s.name(i)
	t.qualify(s, parts, 1)
	return next
}

// from~to 사이의 REFERENCES 대상 테이블에 스키마를 붙인다.
func (t *transformer) references(s *statement, from, to int) {
	for i := from; i < to; i++ {
		if s.word(i) == "REFERENCES" {
			t.qualifyAt(s, i+1)
		}
	}
}

// IF [NOT] EXISTS 건너뛰기
func skipIfExists(s *statement, i int) int {
	if j := s.skip(i, "IF", "NOT", "EXISTS"); j != i {
		return j
	}
	return s.skip(i, "IF", "EXISTS")
}
