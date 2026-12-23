package diffservice

import (
	"fmt"
	"strings"
	"time"

	"sqldelta/internal/config"
	"sqldelta/internal/repository/entity"
)

type scriptMeta struct {
	Source, Target string // 접속 요약
	DropMode       string
	Tablespaces    config.Tablespaces // oracle 만 사용
	GeneratedAt    time.Time
	Extract        bool // 스키마 DDL 추출 (빈 스키마와 비교한 결과)
}

// 비교 결과를 실행 가능한 스크립트 텍스트로 만든다. 스크립트 헤더에 넣은 주의 사항도 함께 돌려준다.
func Render(r *Result, meta scriptMeta) (string, []string) {
	ts := meta.Tablespaces
	if !r.Source.DBType.OracleLike() {
		ts = config.Tablespaces{}
	}
	d := newDialect(r.Source.DBType, ts)
	sections, warnings := buildSections(r, d)
	warnings = append(append(append([]string{}, r.Source.Warnings...), r.Target.Warnings...), warnings...)
	if !r.Source.DBType.OracleLike() && !meta.Tablespaces.Empty() {
		warnings = append(warnings, "TABLESPACE 지정은 Oracle, Tibero 에서만 사용합니다 (무시함)")
	}

	var b strings.Builder
	line := strings.Repeat("=", 72)
	fmt.Fprintf(&b, "-- %s\n", line)
	if meta.Extract {
		b.WriteString("-- sqldelta 스키마 DDL 추출\n")
		fmt.Fprintf(&b, "-- 생성 시각 : %s\n", meta.GeneratedAt.Format("2006-01-02 15:04:05"))
		fmt.Fprintf(&b, "-- 추출 대상 : %s\n", meta.Source)
		if r.Source.DBType == entity.Postgres {
			b.WriteString("-- 객체 이름에 스키마를 붙이지 않았습니다. search_path 의 첫 스키마에 만들어집니다.\n")
		} else {
			b.WriteString("-- 객체 이름에 스키마와 테이블스페이스를 붙이지 않았습니다. 실행하는 계정(데이터베이스)에 만들어집니다.\n")
		}
	} else {
		b.WriteString("-- sqldelta 스키마 동기화 스크립트\n")
		fmt.Fprintf(&b, "-- 생성 시각 : %s\n", meta.GeneratedAt.Format("2006-01-02 15:04:05"))
		fmt.Fprintf(&b, "-- 기준(SOURCE): %s\n", meta.Source)
		fmt.Fprintf(&b, "-- 대상(TARGET): %s  ← 이 DB 에서 실행\n", meta.Target)
	}
	if meta.Extract {
		// 삭제 대상 없음
	} else if meta.DropMode == config.DropComment {
		b.WriteString("-- 삭제 처리 : 타겟에만 있는 객체의 DROP 문은 주석으로 출력됩니다. 검토 후 주석을 해제해 실행하십시오.\n")
	} else {
		b.WriteString("-- 삭제 처리 : 타겟에만 있는 객체의 DROP 문이 실행문으로 포함되어 있습니다.\n")
	}
	if !ts.Empty() {
		fmt.Fprintf(&b, "-- 테이블스페이스: 테이블 %s / 인덱스 %s (새로 만드는 객체에만 적용)\n", orDefault(ts.Table), orDefault(ts.Index))
	}
	b.WriteString("-- 요약\n")
	summary := Summary(r)
	if meta.Extract {
		summary = nil
		for _, c := range ObjectCounts(r) {
			summary = append(summary, fmt.Sprintf("%-14s %d", c.Kind, c.Count))
		}
	}
	for _, s := range summary {
		fmt.Fprintf(&b, "--   %s\n", s)
	}
	if len(warnings) > 0 {
		b.WriteString("-- 주의\n")
		for _, w := range warnings {
			fmt.Fprintf(&b, "--   - %s\n", w)
		}
	}
	fmt.Fprintf(&b, "-- %s\n", line)

	if r.Empty() {
		b.WriteString("\n-- 차이가 없습니다.\n")
		return b.String(), warnings
	}

	no := 0
	for _, sec := range sections {
		if len(sec.stmts) == 0 {
			continue
		}
		no++
		fmt.Fprintf(&b, "\n-- [%d] %s\n-- %s\n", no, sec.title, strings.Repeat("-", 72))
		for _, s := range sec.stmts {
			switch {
			case s.note:
				b.WriteString(commentOut(s.sql))
			case s.drop && meta.DropMode == config.DropComment:
				b.WriteString(commentOut(d.format(s)))
			default:
				b.WriteString(d.format(s))
			}
			b.WriteString("\n")
		}
	}
	return b.String(), warnings
}

func orDefault(ts string) string {
	if ts == "" {
		return "(계정 기본값)"
	}
	return ts
}

func commentOut(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i, l := range lines {
		lines[i] = "-- " + l
	}
	return strings.Join(lines, "\n") + "\n"
}

// 객체 종류별 생성/변경/삭제 건수
type KindCount struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

// 요약에 표시할 코드 객체 종류
func codeKinds(t entity.DBType) []string {
	switch t {
	case entity.Oracle, entity.Tibero:
		return []string{"VIEW", "FUNCTION", "PROCEDURE", "PACKAGE", "PACKAGE BODY", "TRIGGER", "JOB"}
	case entity.Postgres:
		return []string{"TYPE", "DOMAIN", "VIEW", "MATERIALIZED VIEW", "FUNCTION", "PROCEDURE", "TRIGGER"}
	}
	return []string{"VIEW", "FUNCTION", "PROCEDURE", "TRIGGER", "EVENT"}
}

// 새로 만드는 객체 수 (추출 요약). 0 인 종류는 뺀다.
func ObjectCounts(r *Result) []KindCount {
	indexes := 0
	for _, t := range r.NewTables {
		indexes += len(t.Indexes)
	}
	out := []KindCount{{"TABLE", len(r.NewTables)}, {"INDEX", indexes}, {"SEQUENCE", len(r.NewSequences)}}
	for _, k := range codeKinds(r.Source.DBType) {
		n := 0
		for _, c := range r.NewCodes {
			if string(c.Kind) == k {
				n++
			}
		}
		out = append(out, KindCount{k, n})
	}
	var nonZero []KindCount
	for _, c := range out {
		if c.Count > 0 {
			nonZero = append(nonZero, c)
		}
	}
	return nonZero
}

func Summary(r *Result) []string {
	alterCols := 0
	for _, t := range r.AlterTables {
		alterCols += len(t.AddColumns) + len(t.ModColumns) + len(t.DropColumns)
	}
	count := func(kind string) (n [3]int) {
		for _, c := range r.NewCodes {
			if string(c.Kind) == kind {
				n[0]++
			}
		}
		for _, c := range r.ModCodes {
			if string(c.Kind) == kind {
				n[1]++
			}
		}
		for _, c := range r.DropCodes {
			if string(c.Kind) == kind {
				n[2]++
			}
		}
		return n
	}

	out := []string{
		fmt.Sprintf("%-14s 생성 %d / 변경 %d (컬럼 변경 %d건) / 삭제 %d", "TABLE", len(r.NewTables), len(r.AlterTables), alterCols, len(r.DropTables)),
		fmt.Sprintf("%-14s 생성 %d / 변경 %d / 삭제 %d", "SEQUENCE", len(r.NewSequences), len(r.AlterSequences), len(r.DropSequences)),
	}
	for _, k := range codeKinds(r.Source.DBType) {
		n := count(k)
		out = append(out, fmt.Sprintf("%-14s 생성 %d / 교체 %d / 삭제 %d", k, n[0], n[1], n[2]))
	}
	return out
}
