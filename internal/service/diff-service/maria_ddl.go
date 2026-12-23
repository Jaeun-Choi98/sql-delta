package diffservice

import (
	"fmt"
	"regexp"
	"strings"

	"sqldelta/internal/repository/entity"
)

type mariaDialect struct {
	inlined map[*entity.Index]bool // CREATE TABLE 안에 넣은 인덱스
}

func (m *mariaDialect) q(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

func (m *mariaDialect) qList(names []string) string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = m.q(n)
	}
	return strings.Join(out, ", ")
}

func (m *mariaDialect) lit(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func (m *mariaDialect) columnDef(c *entity.Column) string {
	var b strings.Builder
	b.WriteString(m.q(c.Name) + " " + c.Type)
	if c.Generated != "" {
		kind := "VIRTUAL"
		if c.Stored {
			kind = "STORED"
		}
		fmt.Fprintf(&b, " GENERATED ALWAYS AS (%s) %s", c.Generated, kind)
	} else {
		if c.Nullable {
			b.WriteString(" NULL")
		} else {
			b.WriteString(" NOT NULL")
		}
		if c.Default != "" {
			b.WriteString(" DEFAULT " + c.Default)
		}
		if c.Extra != "" {
			b.WriteString(" " + strings.ToUpper(c.Extra))
		}
	}
	if c.Comment != "" {
		b.WriteString(" COMMENT " + m.lit(c.Comment))
	}
	return b.String()
}

// auto_increment 컬럼은 생성 시점에 키가 있어야 하므로, PK 가 아니면 해당 인덱스를 CREATE TABLE 에 넣는다.
func (m *mariaDialect) needsInline(t *entity.Table, idx *entity.Index) bool {
	for _, c := range t.Columns {
		if !strings.Contains(strings.ToLower(c.Extra), "auto_increment") {
			continue
		}
		if t.PrimaryKey != nil && len(t.PrimaryKey.Columns) > 0 && strings.EqualFold(t.PrimaryKey.Columns[0], c.Name) {
			return false
		}
		return len(idx.Columns) > 0 && strings.HasPrefix(strings.ToLower(idx.Columns[0]), strings.ToLower(m.q(c.Name)))
	}
	return false
}

func (m *mariaDialect) createTable(t *entity.Table) []stmt {
	var lines []string
	for _, c := range t.Columns {
		lines = append(lines, "  "+m.columnDef(c))
	}
	if t.PrimaryKey != nil {
		lines = append(lines, "  PRIMARY KEY ("+m.qList(t.PrimaryKey.Columns)+")")
	}
	for _, idx := range t.Indexes {
		if m.needsInline(t, idx) {
			if m.inlined == nil {
				m.inlined = map[*entity.Index]bool{}
			}
			m.inlined[idx] = true
			lines = append(lines, "  "+m.indexClause(idx))
		}
	}
	for _, c := range t.Constraints {
		if c.Type == entity.ConCheck {
			lines = append(lines, fmt.Sprintf("  CONSTRAINT %s CHECK (%s)", m.q(c.Name), c.Check))
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "CREATE TABLE %s (\n%s\n)", m.q(t.Name), strings.Join(lines, ",\n"))
	if t.Comment != "" {
		b.WriteString(" COMMENT=" + m.lit(t.Comment))
	}
	if t.Partition != nil {
		b.WriteString("\n" + m.partitionClause(t.Partition))
	}
	return []stmt{{sql: b.String()}}
}

func (m *mariaDialect) alterTable(d *TableDiff) []stmt {
	var clauses []string
	for _, a := range d.AddColumns {
		pos := " FIRST"
		if a.After != "" {
			pos = " AFTER " + m.q(a.After)
		}
		clauses = append(clauses, "ADD COLUMN "+m.columnDef(a.Column)+pos)
	}
	for _, ch := range d.ModColumns {
		// maria MODIFY 는 전체 정의가 필요하다. 변경 속성은 주석으로 남긴다.
		clauses = append(clauses, "MODIFY COLUMN "+m.columnDef(ch.Source)+" /* "+changedAttrs(ch)+" */")
	}
	if d.PrimaryKeyChanged {
		if d.Target.PrimaryKey != nil {
			clauses = append(clauses, "DROP PRIMARY KEY")
		}
		if d.Source.PrimaryKey != nil {
			clauses = append(clauses, "ADD PRIMARY KEY ("+m.qList(d.Source.PrimaryKey.Columns)+")")
		}
	}
	if d.CommentChanged {
		clauses = append(clauses, "COMMENT = "+m.lit(d.Source.Comment))
	}
	if len(clauses) == 0 {
		return nil
	}
	return []stmt{{sql: fmt.Sprintf("ALTER TABLE %s\n  %s", m.q(d.Name), strings.Join(clauses, ",\n  "))}}
}

func changedAttrs(ch ColumnChange) string {
	var attrs []string
	if ch.Type {
		attrs = append(attrs, fmt.Sprintf("type %s -> %s", ch.Target.Type, ch.Source.Type))
	}
	if ch.Nullable {
		attrs = append(attrs, "nullable")
	}
	if ch.Default {
		attrs = append(attrs, "default")
	}
	if ch.Extra {
		attrs = append(attrs, "extra")
	}
	if ch.Generated {
		attrs = append(attrs, "generated")
	}
	if ch.Comment {
		attrs = append(attrs, "comment")
	}
	return strings.ReplaceAll(strings.Join(attrs, ", "), "*/", "* /")
}

func (m *mariaDialect) pkInAlter() bool { return true }

func (m *mariaDialect) dropPrimaryKey(t *entity.Table) stmt {
	return stmt{sql: fmt.Sprintf("ALTER TABLE %s DROP PRIMARY KEY", m.q(t.Name))}
}

// maria 는 PK/UNIQUE 가 곧 인덱스라 쓰이지 않지만 인터페이스를 맞춘다.
func (m *mariaDialect) renameIndex(table string, r IndexRename) stmt {
	return stmt{sql: fmt.Sprintf("ALTER TABLE %s RENAME INDEX %s TO %s", m.q(table), m.q(r.From), m.q(r.To))}
}

func (m *mariaDialect) addPrimaryKey(table string, pk *entity.Constraint) stmt {
	return stmt{sql: fmt.Sprintf("ALTER TABLE %s ADD PRIMARY KEY (%s)", m.q(table), m.qList(pk.Columns))}
}

func (m *mariaDialect) dropColumn(table string, c *entity.Column) stmt {
	return stmt{sql: fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", m.q(table), m.q(c.Name)), drop: true}
}

func (m *mariaDialect) partitionClause(p *entity.Partition) string {
	method := strings.ToUpper(p.Method)
	var b strings.Builder
	switch method {
	case "RANGE COLUMNS", "LIST COLUMNS":
		fmt.Fprintf(&b, "PARTITION BY %s(%s)", method, p.Expr)
	default:
		fmt.Fprintf(&b, "PARTITION BY %s (%s)", method, p.Expr)
	}
	if strings.Contains(method, "HASH") || strings.Contains(method, "KEY") {
		fmt.Fprintf(&b, " PARTITIONS %d", len(p.Parts))
		return b.String()
	}
	parts := make([]string, len(p.Parts))
	for i, part := range p.Parts {
		parts[i] = "  " + m.partDef(method, part)
	}
	b.WriteString(" (\n" + strings.Join(parts, ",\n") + "\n)")
	return b.String()
}

func (m *mariaDialect) partDef(method string, p entity.PartitionItem) string {
	switch {
	case strings.HasPrefix(method, "RANGE"):
		if method == "RANGE" && strings.EqualFold(p.Value, "MAXVALUE") {
			return fmt.Sprintf("PARTITION %s VALUES LESS THAN MAXVALUE", m.q(p.Name))
		}
		return fmt.Sprintf("PARTITION %s VALUES LESS THAN (%s)", m.q(p.Name), p.Value)
	case strings.HasPrefix(method, "LIST"):
		if strings.EqualFold(p.Value, "DEFAULT") {
			return fmt.Sprintf("PARTITION %s DEFAULT", m.q(p.Name))
		}
		return fmt.Sprintf("PARTITION %s VALUES IN (%s)", m.q(p.Name), p.Value)
	}
	return "PARTITION " + m.q(p.Name)
}

func (m *mariaDialect) partition(d *TableDiff) []stmt {
	pd, s, t := d.Partition, d.Source.Partition, d.Target.Partition
	table := m.q(d.Name)

	if s == nil {
		return []stmt{{sql: fmt.Sprintf("ALTER TABLE %s REMOVE PARTITIONING", table)}}
	}
	if pd.Repartition {
		return []stmt{{sql: fmt.Sprintf("ALTER TABLE %s\n%s", table, m.partitionClause(s))}}
	}
	if pd.CountOnly {
		if diff := len(s.Parts) - len(t.Parts); diff > 0 {
			return []stmt{{sql: fmt.Sprintf("ALTER TABLE %s ADD PARTITION PARTITIONS %d", table, diff)}}
		} else {
			return []stmt{{sql: fmt.Sprintf("ALTER TABLE %s COALESCE PARTITION %d", table, -diff)}}
		}
	}

	method := strings.ToUpper(s.Method)
	var out []stmt
	if len(pd.ChangedPart) == 0 && len(pd.AddParts) > 0 && m.appendOnly(s, t, pd) {
		defs := make([]string, len(pd.AddParts))
		for i, p := range pd.AddParts {
			defs[i] = "  " + m.partDef(method, p)
		}
		out = append(out, stmt{sql: fmt.Sprintf("ALTER TABLE %s ADD PARTITION (\n%s\n)", table, strings.Join(defs, ",\n"))})
	} else if len(pd.ChangedPart) > 0 || len(pd.AddParts) > 0 {
		// 경계값 변경이나 중간 삽입은 전체 재정의로 맞춘다 (기존 데이터는 재분배)
		out = append(out, note("파티션 구성 변경: 전체 파티션을 재정의합니다 (데이터 재분배, 대상 범위 밖의 행이 있으면 실패)"))
		out = append(out, stmt{sql: fmt.Sprintf("ALTER TABLE %s\n%s", table, m.partitionClause(s))})
		return out
	}
	for _, p := range pd.DropParts {
		out = append(out, stmt{sql: fmt.Sprintf("ALTER TABLE %s DROP PARTITION %s", table, m.q(p.Name)), drop: true})
	}
	return out
}

// 추가 파티션이 기존 파티션 뒤에만 붙고, 타겟 마지막 파티션이 MAXVALUE/DEFAULT 가 아니면 ADD PARTITION 으로 충분하다.
func (m *mariaDialect) appendOnly(s, t *entity.Partition, pd *PartitionDiff) bool {
	if len(t.Parts) > 0 {
		last := strings.ToUpper(t.Parts[len(t.Parts)-1].Value)
		if strings.Contains(last, "MAXVALUE") || last == "DEFAULT" {
			return false
		}
	}
	if !strings.HasPrefix(strings.ToUpper(s.Method), "RANGE") {
		return true // LIST 는 순서 무관
	}
	n := len(pd.AddParts)
	for i, p := range pd.AddParts {
		if !strings.EqualFold(s.Parts[len(s.Parts)-n+i].Name, p.Name) {
			return false
		}
	}
	return true
}

func (m *mariaDialect) dropTable(t *entity.Table) stmt {
	return stmt{sql: "DROP TABLE " + m.q(t.Name), drop: true}
}

func (m *mariaDialect) indexClause(idx *entity.Index) string {
	prefix := "KEY"
	switch {
	case strings.EqualFold(idx.Kind, "FULLTEXT"):
		prefix = "FULLTEXT KEY"
	case strings.EqualFold(idx.Kind, "SPATIAL"):
		prefix = "SPATIAL KEY"
	case idx.Unique:
		prefix = "UNIQUE KEY"
	}
	s := fmt.Sprintf("%s %s (%s)", prefix, m.q(idx.Name), strings.Join(idx.Columns, ", "))
	if strings.EqualFold(idx.Kind, "HASH") {
		s += " USING HASH"
	}
	return s
}

func (m *mariaDialect) createIndex(table string, idx *entity.Index) stmt {
	if m.inlined[idx] {
		return stmt{}
	}
	kind := ""
	switch {
	case strings.EqualFold(idx.Kind, "FULLTEXT"):
		kind = "FULLTEXT "
	case strings.EqualFold(idx.Kind, "SPATIAL"):
		kind = "SPATIAL "
	case idx.Unique:
		kind = "UNIQUE "
	}
	s := fmt.Sprintf("CREATE %sINDEX %s ON %s (%s)", kind, m.q(idx.Name), m.q(table), strings.Join(idx.Columns, ", "))
	if strings.EqualFold(idx.Kind, "HASH") {
		s += " USING HASH"
	}
	return stmt{sql: s}
}

func (m *mariaDialect) dropIndex(table string, idx *entity.Index) stmt {
	return stmt{sql: fmt.Sprintf("DROP INDEX %s ON %s", m.q(idx.Name), m.q(table))}
}

func (m *mariaDialect) addConstraint(table string, c *entity.Constraint) stmt {
	switch c.Type {
	case entity.ConForeign:
		ref := m.q(c.RefTable)
		if c.RefSchema != "" {
			ref = m.q(c.RefSchema) + "." + ref
		}
		s := fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s FOREIGN KEY (%s) REFERENCES %s (%s)",
			m.q(table), m.q(c.Name), m.qList(c.Columns), ref, m.qList(c.RefColumns))
		if c.OnDelete != "" && c.OnDelete != "RESTRICT" {
			s += " ON DELETE " + c.OnDelete
		}
		if c.OnUpdate != "" && c.OnUpdate != "RESTRICT" {
			s += " ON UPDATE " + c.OnUpdate
		}
		return stmt{sql: s}
	case entity.ConCheck:
		return stmt{sql: fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s CHECK (%s)", m.q(table), m.q(c.Name), c.Check)}
	}
	return stmt{sql: fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s UNIQUE (%s)", m.q(table), m.q(c.Name), m.qList(c.Columns))}
}

func (m *mariaDialect) dropConstraint(table string, c *entity.Constraint) stmt {
	if c.Type == entity.ConForeign {
		return stmt{sql: fmt.Sprintf("ALTER TABLE %s DROP FOREIGN KEY %s", m.q(table), m.q(c.Name))}
	}
	return stmt{sql: fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", m.q(table), m.q(c.Name))}
}

func (m *mariaDialect) createSequence(s *entity.Sequence) stmt {
	return stmt{sql: fmt.Sprintf("CREATE SEQUENCE %s START WITH %s %s", m.q(s.Name), s.Start, seqOptions(s, nil))}
}

func (m *mariaDialect) alterSequence(ch SequenceChange) stmt {
	return stmt{sql: fmt.Sprintf("ALTER SEQUENCE %s %s", m.q(ch.Source.Name), seqOptions(ch.Source, ch.Target))}
}

func (m *mariaDialect) dropSequence(s *entity.Sequence) stmt {
	return stmt{sql: "DROP SEQUENCE " + m.q(s.Name), drop: true}
}

func (m *mariaDialect) createCode(c *entity.CodeObject, ddl string) stmt {
	return stmt{sql: ddl, block: c.Kind != entity.KindView}
}

func (m *mariaDialect) dropCode(c *entity.CodeObject) stmt {
	return stmt{sql: fmt.Sprintf("DROP %s %s", c.Kind, m.q(c.Name)), drop: true}
}

func (m *mariaDialect) replaceNeedsDrop(entity.CodeKind) bool { return false }

func (m *mariaDialect) codeRank(kind entity.CodeKind) int {
	switch kind {
	case entity.KindFunction:
		return 1
	case entity.KindView:
		return 2 // 뷰는 생성 시 참조 함수가 있어야 한다
	case entity.KindProcedure:
		return 3
	case entity.KindTrigger:
		return 4
	case entity.KindEvent:
		return 5
	}
	return 9
}

func (m *mariaDialect) qualifierPattern(schema string) string {
	q := regexp.QuoteMeta(schema)
	return "(?i)(`" + q + "`|\\b" + q + ")\\s*\\.\\s*"
}

func (m *mariaDialect) format(s stmt) string {
	if s.block {
		return "DELIMITER $$\n" + s.sql + "\n$$\nDELIMITER ;\n"
	}
	return s.sql + ";\n"
}

func (m *mariaDialect) warnings() []string { return nil }
