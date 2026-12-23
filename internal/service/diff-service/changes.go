package diffservice

import (
	"fmt"
	"strings"

	"sqldelta/internal/repository/entity"
)

// 변경 동작
const (
	ActionCreate = "create"
	ActionAlter  = "alter"
	ActionDrop   = "drop"
)

// 화면 표시용 변경 항목 하나
type Change struct {
	Action string `json:"action"`          // create, alter, drop
	Kind   string `json:"kind"`            // TABLE, COLUMN, INDEX, CONSTRAINT, PARTITION, SEQUENCE, VIEW ...
	Table  string `json:"table,omitempty"` // 테이블 하위 객체일 때 소속 테이블
	Name   string `json:"name"`
	Detail string `json:"detail,omitempty"`
}

// 비교 결과를 객체 단위 변경 목록으로 펼친다.
func Changes(r *Result) []Change {
	var out []Change
	add := func(action, kind, table, name, detail string) {
		out = append(out, Change{Action: action, Kind: kind, Table: table, Name: name, Detail: detail})
	}

	for _, t := range r.NewTables {
		add(ActionCreate, "TABLE", "", t.Name, fmt.Sprintf("컬럼 %d개", len(t.Columns)))
	}
	for _, td := range r.AlterTables {
		if td.CommentChanged {
			add(ActionAlter, "TABLE", "", td.Name, fmt.Sprintf("코멘트 %q → %q", td.Target.Comment, td.Source.Comment))
		}
		for _, a := range td.AddColumns {
			add(ActionCreate, "COLUMN", td.Name, a.Column.Name, a.Column.Type)
		}
		for _, ch := range td.ModColumns {
			add(ActionAlter, "COLUMN", td.Name, ch.Source.Name, columnDetail(ch))
		}
		for _, c := range td.DropColumns {
			add(ActionDrop, "COLUMN", td.Name, c.Name, c.Type)
		}
		for _, rn := range td.RenameIndexes {
			add(ActionAlter, "INDEX", td.Name, rn.To, fmt.Sprintf("제약 %s 의 인덱스 이름 %s → %s", rn.Constraint, rn.From, rn.To))
		}
		if td.PrimaryKeyChanged {
			add(ActionAlter, "PRIMARY KEY", td.Name, pkName(td.Source.PrimaryKey, td.Target.PrimaryKey),
				fmt.Sprintf("(%s) → (%s)", pkColumns(td.Target.PrimaryKey), pkColumns(td.Source.PrimaryKey)))
		}

		for _, c := range td.AddConstraints {
			action := ActionCreate
			for _, m := range td.ModConstraints {
				if m.Type == c.Type && strings.EqualFold(m.Name, c.Name) {
					action = ActionAlter
				}
			}
			add(action, "CONSTRAINT", td.Name, c.Name, constraintDetail(c))
		}
		for _, c := range td.DropConstraints {
			add(ActionDrop, "CONSTRAINT", td.Name, c.Name, constraintDetail(c))
		}

		for _, idx := range td.AddIndexes {
			action := ActionCreate
			for _, m := range td.ModIndexes {
				if strings.EqualFold(m.Name, idx.Name) {
					action = ActionAlter
				}
			}
			add(action, "INDEX", td.Name, idx.Name, indexDetail(idx))
		}
		for _, idx := range td.DropIndexes {
			add(ActionDrop, "INDEX", td.Name, idx.Name, indexDetail(idx))
		}

		if p := td.Partition; p != nil {
			switch {
			case td.Source.Partition == nil:
				add(ActionDrop, "PARTITION", td.Name, "(전체)", "파티션 해제")
			case p.Repartition:
				add(ActionAlter, "PARTITION", td.Name, "(전체)", "파티션 방식/키 재정의: "+td.Source.Partition.Method)
			case p.CountOnly:
				add(ActionAlter, "PARTITION", td.Name, "(전체)",
					fmt.Sprintf("파티션 개수 %d → %d", len(td.Target.Partition.Parts), len(td.Source.Partition.Parts)))
			default:
				for _, part := range p.AddParts {
					add(ActionCreate, "PARTITION", td.Name, part.Name, part.Value)
				}
				for _, name := range p.ChangedPart {
					add(ActionAlter, "PARTITION", td.Name, name, "경계값 변경")
				}
				for _, part := range p.DropParts {
					add(ActionDrop, "PARTITION", td.Name, part.Name, part.Value)
				}
			}
		}
	}
	for _, t := range r.DropTables {
		add(ActionDrop, "TABLE", "", t.Name, fmt.Sprintf("컬럼 %d개", len(t.Columns)))
	}

	for _, s := range r.NewSequences {
		add(ActionCreate, "SEQUENCE", "", s.Name, "")
	}
	for _, ch := range r.AlterSequences {
		add(ActionAlter, "SEQUENCE", "", ch.Source.Name, seqOptions(ch.Source, ch.Target))
	}
	for _, s := range r.DropSequences {
		add(ActionDrop, "SEQUENCE", "", s.Name, "")
	}

	for _, c := range r.NewCodes {
		add(ActionCreate, string(c.Kind), "", c.Name, "")
	}
	for _, c := range r.ModCodes {
		add(ActionAlter, string(c.Kind), "", c.Name, "본문 변경")
	}
	for _, c := range r.DropCodes {
		add(ActionDrop, string(c.Kind), "", c.Name, "")
	}
	return out
}

func columnDetail(ch ColumnChange) string {
	s, t := ch.Source, ch.Target
	var parts []string
	if ch.Type {
		parts = append(parts, fmt.Sprintf("타입 %s → %s", t.Type, s.Type))
	}
	if ch.Nullable {
		parts = append(parts, fmt.Sprintf("NULL 허용 %s → %s", yesNo(t.Nullable), yesNo(s.Nullable)))
	}
	if ch.Default {
		parts = append(parts, fmt.Sprintf("기본값 %s → %s", orNone(t.Default), orNone(s.Default)))
	}
	if ch.Extra {
		if s.Extra != t.Extra {
			parts = append(parts, fmt.Sprintf("속성 %s → %s", orNone(t.Extra), orNone(s.Extra)))
		}
		if s.OwnedSeq != t.OwnedSeq {
			parts = append(parts, fmt.Sprintf("소유 시퀀스 %s → %s", orNone(t.OwnedSeq), orNone(s.OwnedSeq)))
		}
	}
	if ch.Generated {
		parts = append(parts, fmt.Sprintf("계산식 %s → %s", orNone(t.Generated), orNone(s.Generated)))
	}
	if ch.Comment {
		parts = append(parts, fmt.Sprintf("코멘트 %q → %q", t.Comment, s.Comment))
	}
	return strings.Join(parts, ", ")
}

func constraintDetail(c *entity.Constraint) string {
	if c.Def != "" {
		return c.Def
	}
	switch c.Type {
	case entity.ConCheck:
		return "CHECK (" + c.Check + ")"
	case entity.ConForeign:
		return fmt.Sprintf("FOREIGN KEY (%s) → %s (%s)", strings.Join(c.Columns, ", "), c.RefTable, strings.Join(c.RefColumns, ", "))
	}
	s := fmt.Sprintf("%s (%s)", c.Type, strings.Join(c.Columns, ", "))
	if c.Index != nil {
		s += " / 인덱스 " + c.Index.Name
	}
	return s
}

func indexDetail(idx *entity.Index) string {
	kind := ""
	if idx.Unique {
		kind = "UNIQUE "
	}
	return kind + "(" + strings.Join(idx.Columns, ", ") + ")"
}

func pkName(src, tgt *entity.Constraint) string {
	if src != nil && src.Name != "" && !src.SystemNamed {
		return src.Name
	}
	if tgt != nil && tgt.Name != "" && !tgt.SystemNamed {
		return tgt.Name
	}
	return "PRIMARY KEY"
}

func pkColumns(c *entity.Constraint) string {
	if c == nil {
		return "없음"
	}
	s := strings.Join(c.Columns, ", ")
	if c.Index != nil {
		s += " / 인덱스 " + c.Index.Name
	}
	return s
}

func yesNo(b bool) string {
	if b {
		return "예"
	}
	return "아니오"
}

func orNone(s string) string {
	if s == "" {
		return "없음"
	}
	return s
}
