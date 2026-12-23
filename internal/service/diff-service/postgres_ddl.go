package diffservice

import (
	"fmt"
	"regexp"
	"strings"

	"sqldelta/internal/repository/entity"
)

type postgresDialect struct {
	warns []string
}

func (p *postgresDialect) q(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func (p *postgresDialect) lit(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func (p *postgresDialect) warn(format string, args ...any) stmt {
	msg := fmt.Sprintf(format, args...)
	p.warns = append(p.warns, msg)
	return note("[주의] %s", msg)
}

// 정의는 search_path 기준 이름으로 추출되므로 실행할 때도 타겟 스키마로 맞춘다.
// 함수 본문은 뒤에 만드는 객체를 참조할 수 있어 생성 시점 검사를 끈다.
func (p *postgresDialect) prelude(r *Result) []stmt {
	var out []stmt
	if r.Target.Name != "" {
		out = append(out, stmt{sql: "SET search_path TO " + p.q(r.Target.Name)})
	}
	return append(out, stmt{sql: "SET check_function_bodies = off"})
}

// 테이블보다 먼저 있어야 하는 객체: 타입, 그리고 기본값/제약/인덱스 식이 호출하는 함수
func (p *postgresDialect) earlyCodes(r *Result) map[*entity.CodeObject]bool {
	refs := map[string]bool{}
	collect := func(sql string) {
		for ref := range normalize(sql, entity.Postgres, r.Source.Name).refs {
			refs[ref] = true
		}
	}
	tables := append([]*entity.Table{}, r.NewTables...)
	for _, td := range r.AlterTables {
		tables = append(tables, td.Source)
	}
	for _, t := range tables {
		for _, c := range t.Columns {
			collect(c.Default)
			collect(c.Generated)
		}
		for _, c := range t.Constraints {
			collect(c.Def)
		}
		for _, idx := range t.Indexes {
			collect(idx.Def)
		}
	}

	early := map[*entity.CodeObject]bool{}
	codes := append(append([]*entity.CodeObject{}, r.NewCodes...), r.ModCodes...)
	for _, c := range codes {
		if c.Kind == entity.KindType || c.Kind == entity.KindDomain {
			early[c] = true
			collect(c.DDL)
		}
	}
	for changed := true; changed; { // 먼저 만드는 함수가 부르는 함수까지
		changed = false
		for _, c := range codes {
			if c.Kind == entity.KindFunction && !early[c] && refs[strings.ToLower(c.BaseName())] {
				early[c] = true
				collect(c.DDL)
				changed = true
			}
		}
	}
	return early
}

func isView(c *entity.CodeObject) bool {
	return c.Kind == entity.KindView || c.Kind == entity.KindMatView
}

// 뷰 컬럼을 뒤에 추가하는 것만 CREATE OR REPLACE VIEW 로 바꿀 수 있다.
func viewReplaceable(src, tgt *entity.CodeObject) bool {
	return src.Kind == entity.KindView && (src.Header == tgt.Header || strings.HasPrefix(src.Header, tgt.Header+", "))
}

// 삭제했다가 다시 만들어야 하는 뷰. 타입이 바뀌는 컬럼을 쓰는 뷰, 교체할 수 없는 뷰, 그리고 이들을 참조하는 뷰.
// drops 는 Target 정의(삭제 순서), recreates 는 Source 정의(뷰에 걸린 트리거 포함).
func (p *postgresDialect) rebuildCodes(r *Result) (drops, recreates []*entity.CodeObject) {
	refs := map[string]map[string]bool{}
	for k, c := range r.Target.Codes {
		if isView(c) {
			refs[k] = normalize(c.DDL, entity.Postgres, r.Target.Name).refs
		}
	}

	hit := map[string]bool{}
	for _, c := range r.ModCodes {
		k := r.Source.CodeKey(c.Kind, c.Name)
		if isView(c) && !viewReplaceable(c, r.Target.Codes[k]) {
			hit[k] = true
		}
	}
	for _, td := range r.AlterTables {
		for _, ch := range td.ModColumns {
			if !ch.Type {
				continue
			}
			for k, rs := range refs {
				if rs[identRef(td.Name)] && rs[identRef(ch.Source.Name)] {
					hit[k] = true
				}
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for k, rs := range refs {
			if hit[k] {
				continue
			}
			for h := range hit {
				if rs[identRef(r.Target.Codes[h].Name)] {
					hit[k] = true
					changed = true
					break
				}
			}
		}
	}

	var list []*entity.CodeObject
	names := map[string]bool{}
	for _, k := range sortedKeys(hit) {
		src := r.Source.Codes[k]
		if src == nil {
			p.warn("타겟에만 있는 %s %s 가 변경 대상 컬럼이나 뷰를 참조해 변경이 실패할 수 있습니다 (먼저 삭제 필요)", r.Target.Codes[k].Kind, r.Target.Codes[k].Name)
			continue
		}
		list = append(list, r.Target.Codes[k])
		recreates = append(recreates, src)
		names[src.Name] = true
	}
	if len(list) == 0 {
		return nil, nil
	}
	ordered, _ := orderCodes(list, r.Target, p.codeRank)
	var label []string
	for i := len(ordered) - 1; i >= 0; i-- {
		drops = append(drops, ordered[i])
		label = append(label, ordered[i].Name)
	}
	p.warn("다시 만드는 뷰: %s (뷰에 부여한 GRANT 와 코멘트는 없어지므로 다시 지정해야 합니다)", strings.Join(label, ", "))

	for _, k := range sortedKeys(r.Source.Codes) {
		if c := r.Source.Codes[k]; c.Kind == entity.KindTrigger && names[c.Table] {
			recreates = append(recreates, c)
		}
	}
	return drops, recreates
}

// normalize 의 refs 에 들어가는 형태의 식별자
func identRef(name string) string {
	if isPlainLower(name) {
		return name
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func (p *postgresDialect) replaceCode(src, tgt *entity.CodeObject, ddl string) []stmt {
	switch src.Kind {
	case entity.KindType, entity.KindDomain:
		if len(src.Labels) > 0 && len(tgt.Labels) > 0 {
			if out, ok := p.addLabels(src, tgt); ok {
				return out
			}
		}
		return []stmt{p.warn("%s %s: 정의가 다릅니다. 값 추가 외의 타입 변경은 자동 변환하지 않습니다", src.Kind, src.Name)}
	case entity.KindTrigger: // CREATE OR REPLACE TRIGGER 는 14 부터
		return []stmt{p.dropTrigger(src), p.createCode(src, ddl)}
	case entity.KindFunction, entity.KindProcedure:
		if src.Header != tgt.Header {
			ds := p.dropCode(tgt)
			ds.drop = false
			return []stmt{
				p.warn("%s %s: 인자 이름/기본값이나 반환 타입이 달라 삭제 후 다시 만듭니다. 이 함수를 쓰는 객체가 있으면 삭제가 실패할 수 있습니다", src.Kind, src.Name),
				ds, p.createCode(src, ddl),
			}
		}
	}
	return []stmt{p.createCode(src, ddl)}
}

// ENUM 은 값 추가만 ALTER 로 된다. 기존 값이 순서대로 모두 남아 있을 때만 ok.
func (p *postgresDialect) addLabels(src, tgt *entity.CodeObject) ([]stmt, bool) {
	var out []stmt
	i := 0
	for n, l := range src.Labels {
		if i < len(tgt.Labels) && tgt.Labels[i] == l {
			i++
			continue
		}
		pos := " BEFORE " + p.lit(tgt.Labels[0])
		if n > 0 {
			pos = " AFTER " + p.lit(src.Labels[n-1])
		}
		out = append(out, stmt{sql: fmt.Sprintf("ALTER TYPE %s ADD VALUE %s%s", p.q(src.Name), p.lit(l), pos)})
	}
	return out, i == len(tgt.Labels)
}

func (p *postgresDialect) columnDef(c *entity.Column) string {
	s := p.q(c.Name) + " " + c.Type
	switch {
	case c.Generated != "":
		s += " GENERATED ALWAYS AS (" + c.Generated + ")"
		if c.Stored {
			s += " STORED"
		} else {
			s += " VIRTUAL" // 18 이상
		}
	case c.Extra != "":
		s += " " + c.Extra
	case c.Default != "":
		s += " DEFAULT " + c.Default
	}
	if !c.Nullable {
		s += " NOT NULL"
	}
	return s
}

func (p *postgresDialect) constraintClause(c *entity.Constraint) string {
	return "CONSTRAINT " + p.q(c.Name) + " " + c.Def
}

func (p *postgresDialect) createTable(t *entity.Table) []stmt {
	var lines []string
	for _, c := range t.Columns {
		lines = append(lines, "  "+p.columnDef(c))
	}
	if t.PrimaryKey != nil {
		lines = append(lines, "  "+p.constraintClause(t.PrimaryKey))
	}
	for _, c := range t.Constraints {
		if c.Type != entity.ConForeign {
			lines = append(lines, "  "+p.constraintClause(c))
		}
	}
	sql := fmt.Sprintf("CREATE TABLE %s (\n%s\n)", p.q(t.Name), strings.Join(lines, ",\n"))
	if t.Partition != nil {
		sql += fmt.Sprintf("\nPARTITION BY %s (%s)", t.Partition.Method, t.Partition.Expr)
	}
	out := []stmt{{sql: sql}}
	if t.Partition != nil {
		for _, part := range t.Partition.Parts {
			out = append(out, p.createPart(t.Name, part))
		}
	}
	if t.Comment != "" {
		out = append(out, p.tableComment(t))
	}
	for _, c := range t.Columns {
		out = append(out, p.columnExtras(t.Name, c)...)
	}
	return out
}

func (p *postgresDialect) createPart(table string, part entity.PartitionItem) stmt {
	return stmt{sql: fmt.Sprintf("CREATE TABLE %s PARTITION OF %s %s", p.q(part.Name), p.q(table), part.Value)}
}

// 새 컬럼의 시퀀스 소유 관계와 코멘트
func (p *postgresDialect) columnExtras(table string, c *entity.Column) []stmt {
	var out []stmt
	if c.OwnedSeq != "" {
		out = append(out, p.ownSequence(table, c))
	}
	if c.Comment != "" {
		out = append(out, p.columnComment(table, c))
	}
	return out
}

func (p *postgresDialect) ownSequence(table string, c *entity.Column) stmt {
	return stmt{sql: fmt.Sprintf("ALTER SEQUENCE %s OWNED BY %s.%s", p.q(c.OwnedSeq), p.q(table), p.q(c.Name))}
}

func (p *postgresDialect) tableComment(t *entity.Table) stmt {
	return stmt{sql: fmt.Sprintf("COMMENT ON TABLE %s IS %s", p.q(t.Name), p.lit(t.Comment))}
}

func (p *postgresDialect) columnComment(table string, c *entity.Column) stmt {
	return stmt{sql: fmt.Sprintf("COMMENT ON COLUMN %s.%s IS %s", p.q(table), p.q(c.Name), p.lit(c.Comment))}
}

func (p *postgresDialect) alterTable(d *TableDiff) []stmt {
	var out []stmt
	table := p.q(d.Name)

	for _, ch := range d.ModColumns {
		s, t := ch.Source, ch.Target
		alter := func(action string) {
			out = append(out, stmt{sql: fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s %s", table, p.q(s.Name), action)})
		}

		if ch.Generated && (s.Generated != "" || t.Generated == "") {
			out = append(out, p.warn("%s.%s: 계산식 변경이나 일반 컬럼을 계산 컬럼으로 바꾸는 것은 컬럼 재생성이 필요합니다", d.Name, s.Name))
		} else if ch.Generated {
			alter("DROP EXPRESSION") // 13 이상
		}
		if ch.Type {
			for _, gc := range d.Target.Columns {
				if gc.Generated != "" && normalize(gc.Generated, entity.Postgres, "").refs[identRef(s.Name)] {
					out = append(out, p.warn("%s.%s: 계산 컬럼 %s 가 참조하고 있어 타입 변경이 실패할 수 있습니다 (계산 컬럼 삭제 후 재생성 필요)", d.Name, s.Name, gc.Name))
				}
			}
		}

		// 기본값과 IDENTITY 는 타입 변경을 막을 수 있어 먼저 떼고 마지막에 다시 붙인다
		identity := s.Extra != t.Extra
		if identity && t.Extra != "" && s.Extra == "" {
			alter("DROP IDENTITY")
		}
		setDefault := ch.Default
		if t.Default != "" && (ch.Type || s.Default == "") {
			alter("DROP DEFAULT")
			setDefault = true
		}
		if ch.Type {
			action := "TYPE " + s.Type
			if s.Generated == "" {
				action += " USING " + p.q(s.Name) + "::" + s.Type
			}
			alter(action)
		}
		if ch.Nullable {
			if s.Nullable {
				alter("DROP NOT NULL")
			} else {
				alter("SET NOT NULL")
			}
		}
		if identity && s.Extra != "" {
			if t.Extra == "" {
				alter("ADD " + s.Extra)
			} else {
				alter("SET " + strings.TrimSuffix(s.Extra, " AS IDENTITY"))
			}
		}
		if setDefault && s.Default != "" {
			alter("SET DEFAULT " + s.Default)
		}
		if identity && t.Extra == "" || s.OwnedSeq != "" && t.OwnedSeq == "" {
			out = append(out, p.warn("%s.%s: 자동 번호가 처음 값부터 시작합니다. 기존 데이터가 있으면 setval 로 현재 최댓값에 맞춰야 합니다", d.Name, s.Name))
		}
		if s.OwnedSeq != t.OwnedSeq {
			if s.OwnedSeq != "" {
				out = append(out, p.ownSequence(d.Name, s))
			} else if identity {
				// IDENTITY 로 바뀌면 이전 시퀀스는 삭제 대상으로 따로 나온다
			} else {
				out = append(out, stmt{sql: fmt.Sprintf("ALTER SEQUENCE %s OWNED BY NONE", p.q(t.OwnedSeq))})
			}
		}
		if ch.Comment {
			out = append(out, p.columnComment(d.Name, s))
		}
	}

	for _, a := range d.AddColumns {
		out = append(out, stmt{sql: fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s", table, p.columnDef(a.Column))})
		out = append(out, p.columnExtras(d.Name, a.Column)...)
	}
	if d.CommentChanged {
		out = append(out, p.tableComment(d.Source))
	}
	return out
}

func (p *postgresDialect) pkInAlter() bool { return false }

func (p *postgresDialect) dropPrimaryKey(t *entity.Table) stmt {
	return p.dropConstraint(t.Name, t.PrimaryKey)
}

func (p *postgresDialect) addPrimaryKey(table string, pk *entity.Constraint) stmt {
	return p.addConstraint(table, pk)
}

// postgres 는 제약과 인덱스 이름이 같아 쓰이지 않지만 인터페이스를 맞춘다.
func (p *postgresDialect) renameIndex(_ string, r IndexRename) stmt {
	return stmt{sql: fmt.Sprintf("ALTER INDEX %s RENAME TO %s", p.q(r.From), p.q(r.To))}
}

func (p *postgresDialect) dropColumn(table string, c *entity.Column) stmt {
	return stmt{sql: fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", p.q(table), p.q(c.Name)), drop: true}
}

func (p *postgresDialect) partition(d *TableDiff) []stmt {
	if d.Partition.Repartition {
		return []stmt{p.warn("%s: 파티션 적용/해제와 방식/키 변경은 ALTER 로 지원되지 않아 테이블 재생성이 필요합니다", d.Name)}
	}
	var out []stmt
	for _, name := range d.Partition.ChangedPart {
		out = append(out, p.warn("%s: 파티션 %s 의 경계값이 다릅니다. DETACH/ATTACH PARTITION 으로 직접 조정이 필요합니다", d.Name, name))
	}
	for _, part := range d.Partition.AddParts {
		out = append(out, p.createPart(d.Name, part))
	}
	for _, part := range d.Partition.DropParts {
		out = append(out, stmt{sql: "DROP TABLE " + p.q(part.Name), drop: true})
	}
	return out
}

func (p *postgresDialect) dropTable(t *entity.Table) stmt {
	return stmt{sql: "DROP TABLE " + p.q(t.Name), drop: true}
}

func (p *postgresDialect) createIndex(_ string, idx *entity.Index) stmt { return stmt{sql: idx.Def} }

func (p *postgresDialect) dropIndex(_ string, idx *entity.Index) stmt {
	return stmt{sql: "DROP INDEX " + p.q(idx.Name)}
}

func (p *postgresDialect) addConstraint(table string, c *entity.Constraint) stmt {
	return stmt{sql: fmt.Sprintf("ALTER TABLE %s ADD %s", p.q(table), p.constraintClause(c))}
}

func (p *postgresDialect) dropConstraint(table string, c *entity.Constraint) stmt {
	return stmt{sql: fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", p.q(table), p.q(c.Name))}
}

// 공통 옵션 표기(NOCYCLE)를 postgres 문법으로 바꾼다.
func (p *postgresDialect) seqOptions(s, tgt *entity.Sequence) string {
	opts := strings.Replace(seqOptions(s, tgt), "NOCYCLE", "NO CYCLE", 1)
	if tgt == nil || s.Type != tgt.Type {
		opts = strings.TrimSpace("AS " + s.Type + " " + opts)
	}
	return opts
}

func (p *postgresDialect) createSequence(s *entity.Sequence) stmt {
	return stmt{sql: fmt.Sprintf("CREATE SEQUENCE %s %s START WITH %s", p.q(s.Name), p.seqOptions(s, nil), s.Start)}
}

func (p *postgresDialect) alterSequence(ch SequenceChange) stmt {
	return stmt{sql: fmt.Sprintf("ALTER SEQUENCE %s %s", p.q(ch.Source.Name), p.seqOptions(ch.Source, ch.Target))}
}

// 컬럼이 소유한 시퀀스는 테이블/컬럼과 함께 지워지므로 IF EXISTS 를 붙인다.
func (p *postgresDialect) dropSequence(s *entity.Sequence) stmt {
	return stmt{sql: "DROP SEQUENCE IF EXISTS " + p.q(s.Name), drop: true}
}

func (p *postgresDialect) createCode(_ *entity.CodeObject, ddl string) stmt { return stmt{sql: ddl} }

// 테이블과 함께 지워졌을 수 있어 IF EXISTS 를 붙인다.
func (p *postgresDialect) dropTrigger(c *entity.CodeObject) stmt {
	return stmt{sql: fmt.Sprintf("DROP TRIGGER IF EXISTS %s ON %s", p.q(c.Base), p.q(c.Table))}
}

func (p *postgresDialect) dropCode(c *entity.CodeObject) stmt {
	s := stmt{sql: fmt.Sprintf("DROP %s %s", c.Kind, p.q(c.Name))}
	switch c.Kind {
	case entity.KindTrigger:
		s = p.dropTrigger(c)
	case entity.KindFunction, entity.KindProcedure: // "이름(인자 타입)"
		s.sql = fmt.Sprintf("DROP %s %s%s", c.Kind, p.q(c.Base), strings.TrimPrefix(c.Name, c.Base))
	}
	s.drop = true
	return s
}

func (p *postgresDialect) replaceNeedsDrop(entity.CodeKind) bool { return false } // replaceCode 가 처리

func (p *postgresDialect) codeRank(kind entity.CodeKind) int {
	switch kind {
	case entity.KindType, entity.KindDomain:
		return 1
	case entity.KindFunction:
		return 2
	case entity.KindProcedure:
		return 3
	case entity.KindView:
		return 4
	case entity.KindMatView:
		return 5
	case entity.KindTrigger:
		return 6
	}
	return 9
}

func (p *postgresDialect) qualifierPattern(schema string) string {
	q := regexp.QuoteMeta(schema)
	return `("` + q + `"|\b` + q + `)\s*\.\s*`
}

func (p *postgresDialect) format(s stmt) string { return s.sql + ";\n" }

func (p *postgresDialect) warnings() []string { return p.warns }
