package diffservice

import (
	"fmt"
	"regexp"
	"strings"

	"sqldelta/internal/config"
	"sqldelta/internal/repository/entity"
)

type oracleDialect struct {
	ts    config.Tablespaces // 새로 만드는 테이블/인덱스의 TABLESPACE. 비면 생략
	warns []string
}

// 대소문자/예약어 문제를 피하려고 식별자는 항상 큰따옴표로 감싼다.
func (o *oracleDialect) q(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func (o *oracleDialect) qList(names []string) string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = o.q(n)
	}
	return strings.Join(out, ", ")
}

func (o *oracleDialect) lit(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func (o *oracleDialect) warn(format string, args ...any) stmt {
	msg := fmt.Sprintf(format, args...)
	o.warns = append(o.warns, msg)
	return note("[주의] %s", msg)
}

func (o *oracleDialect) columnDef(c *entity.Column) string {
	var b strings.Builder
	b.WriteString(o.q(c.Name) + " " + c.Type)
	if c.Generated != "" {
		fmt.Fprintf(&b, " GENERATED ALWAYS AS (%s) VIRTUAL", c.Generated)
		return b.String()
	}
	if c.Extra != "" {
		b.WriteString(" " + c.Extra)
	}
	if c.Default != "" {
		b.WriteString(" DEFAULT " + c.Default)
	}
	if !c.Nullable {
		b.WriteString(" NOT NULL")
	}
	return b.String()
}

func (o *oracleDialect) constraintClause(table string, c *entity.Constraint) string {
	name := ""
	if !c.SystemNamed && c.Name != "" {
		name = "CONSTRAINT " + o.q(c.Name) + " "
	}
	switch c.Type {
	case entity.ConPrimary:
		if c.Index != nil {
			return name + "PRIMARY KEY (" + o.qList(c.Columns) + ") USING INDEX (" + o.indexDDL(table, c.Index) + ")"
		}
		return name + "PRIMARY KEY (" + o.qList(c.Columns) + ")" + o.usingIndex()
	case entity.ConUnique:
		if c.Index != nil {
			return name + "UNIQUE (" + o.qList(c.Columns) + ") USING INDEX (" + o.indexDDL(table, c.Index) + ")"
		}
		return name + "UNIQUE (" + o.qList(c.Columns) + ")" + o.usingIndex()
	case entity.ConCheck:
		return name + "CHECK (" + c.Check + ")"
	}
	ref := o.q(c.RefTable)
	if c.RefSchema != "" {
		ref = o.q(c.RefSchema) + "." + ref
	}
	s := fmt.Sprintf("%sFOREIGN KEY (%s) REFERENCES %s (%s)", name, o.qList(c.Columns), ref, o.qList(c.RefColumns))
	if c.OnDelete != "" {
		s += " ON DELETE " + c.OnDelete
	}
	return s
}

// PK/UNIQUE 제약이 새로 만드는 인덱스의 TABLESPACE
func (o *oracleDialect) usingIndex() string {
	if o.ts.Index == "" {
		return ""
	}
	return " USING INDEX TABLESPACE " + o.ts.Index
}

func (o *oracleDialect) createTable(t *entity.Table) []stmt {
	var lines []string
	for _, c := range t.Columns {
		lines = append(lines, "  "+o.columnDef(c))
	}
	if t.PrimaryKey != nil {
		lines = append(lines, "  "+o.constraintClause(t.Name, t.PrimaryKey))
	}
	for _, c := range t.Constraints {
		if c.Type != entity.ConForeign {
			lines = append(lines, "  "+o.constraintClause(t.Name, c))
		}
	}

	sql := fmt.Sprintf("CREATE TABLE %s (\n%s\n)", o.q(t.Name), strings.Join(lines, ",\n"))
	if o.ts.Table != "" {
		sql += "\nTABLESPACE " + o.ts.Table
	}
	if t.Partition != nil {
		sql += "\n" + o.partitionClause(t.Partition)
	}
	out := []stmt{{sql: sql}}

	if t.Comment != "" {
		out = append(out, o.tableComment(t))
	}
	for _, c := range t.Columns {
		if c.Comment != "" {
			out = append(out, o.columnComment(t.Name, c))
		}
	}
	return out
}

func (o *oracleDialect) tableComment(t *entity.Table) stmt {
	return stmt{sql: fmt.Sprintf("COMMENT ON TABLE %s IS %s", o.q(t.Name), o.lit(t.Comment))}
}

func (o *oracleDialect) columnComment(table string, c *entity.Column) stmt {
	return stmt{sql: fmt.Sprintf("COMMENT ON COLUMN %s.%s IS %s", o.q(table), o.q(c.Name), o.lit(c.Comment))}
}

func (o *oracleDialect) alterTable(d *TableDiff) []stmt {
	var out []stmt
	table := o.q(d.Name)

	// 바뀐 속성만 MODIFY 에 넣는다 (같은 NOT NULL 을 다시 지정하면 ORA-01442)
	for _, ch := range d.ModColumns {
		s, t := ch.Source, ch.Target
		col := o.q(s.Name)

		if ch.Type {
			for _, vc := range d.Target.Columns {
				if vc.Generated != "" && normalize(vc.Generated, entity.Oracle, "").refs[strings.ToLower(s.Name)] {
					out = append(out, o.warn("%s.%s: 가상 컬럼 %s 가 참조하고 있어 타입 변경이 실패할 수 있습니다 (가상 컬럼 삭제 후 재생성 필요)", d.Name, s.Name, vc.Name))
				}
			}
		}
		if ch.Extra {
			out = append(out, o.warn("%s.%s: IDENTITY 속성 변경(%q -> %q)은 자동 변환하지 않습니다", d.Name, s.Name, t.Extra, s.Extra))
		}
		if ch.Generated {
			if s.Generated != "" && t.Generated != "" {
				out = append(out, stmt{sql: fmt.Sprintf("ALTER TABLE %s MODIFY (%s AS (%s))", table, col, s.Generated)})
			} else {
				out = append(out, o.warn("%s.%s: 일반 컬럼과 가상 컬럼 간 변경은 컬럼 재생성이 필요합니다", d.Name, s.Name))
			}
		}

		var parts []string
		if ch.Type && s.Generated == "" {
			parts = append(parts, s.Type)
		}
		if ch.Default && s.Generated == "" && s.Extra == "" {
			if s.Default == "" {
				parts = append(parts, "DEFAULT NULL")
			} else {
				parts = append(parts, "DEFAULT "+s.Default)
			}
		}
		if ch.Nullable {
			if s.Nullable {
				parts = append(parts, "NULL")
			} else {
				parts = append(parts, "NOT NULL")
			}
		}
		if len(parts) > 0 {
			out = append(out, stmt{sql: fmt.Sprintf("ALTER TABLE %s MODIFY (%s %s)", table, col, strings.Join(parts, " "))})
		}
		if ch.Comment {
			out = append(out, o.columnComment(d.Name, s))
		}
	}

	// 새 가상 컬럼이 변경 대상 컬럼을 참조할 수 있으므로 MODIFY 다음에 추가한다 (ORA-54031)
	if len(d.AddColumns) > 0 {
		defs := make([]string, len(d.AddColumns))
		for i, a := range d.AddColumns {
			defs[i] = "  " + o.columnDef(a.Column)
		}
		out = append(out, stmt{sql: fmt.Sprintf("ALTER TABLE %s ADD (\n%s\n)", table, strings.Join(defs, ",\n"))})
		for _, a := range d.AddColumns {
			if a.Column.Comment != "" {
				out = append(out, o.columnComment(d.Name, a.Column))
			}
		}
	}

	if d.CommentChanged {
		out = append(out, o.tableComment(d.Source))
	}
	return out
}

func (o *oracleDialect) pkInAlter() bool { return false }

func (o *oracleDialect) dropPrimaryKey(t *entity.Table) stmt {
	sql := fmt.Sprintf("ALTER TABLE %s DROP PRIMARY KEY", o.q(t.Name))
	if t.PrimaryKey != nil && t.PrimaryKey.Index != nil {
		sql += " DROP INDEX" // 따로 이름 붙인 인덱스는 기본적으로 남으므로 함께 지운다
	}
	return stmt{sql: sql}
}

func (o *oracleDialect) renameIndex(_ string, r IndexRename) stmt {
	return stmt{sql: fmt.Sprintf("ALTER INDEX %s RENAME TO %s", o.q(r.From), o.q(r.To))}
}

func (o *oracleDialect) addPrimaryKey(table string, pk *entity.Constraint) stmt {
	return stmt{sql: fmt.Sprintf("ALTER TABLE %s ADD %s", o.q(table), o.constraintClause(table, pk))}
}

func (o *oracleDialect) dropColumn(table string, c *entity.Column) stmt {
	return stmt{sql: fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", o.q(table), o.q(c.Name)), drop: true}
}

func (o *oracleDialect) partitionClause(p *entity.Partition) string {
	var b strings.Builder
	fmt.Fprintf(&b, "PARTITION BY %s (%s)", p.Method, p.Expr)
	if p.Method == "HASH" {
		fmt.Fprintf(&b, " PARTITIONS %d", len(p.Parts))
		return b.String()
	}
	if p.Interval != "" {
		fmt.Fprintf(&b, " INTERVAL (%s)", p.Interval)
	}
	parts := make([]string, len(p.Parts))
	for i, part := range p.Parts {
		parts[i] = "  " + o.partDef(p.Method, part)
	}
	b.WriteString(" (\n" + strings.Join(parts, ",\n") + "\n)")
	return b.String()
}

func (o *oracleDialect) partDef(method string, p entity.PartitionItem) string {
	if method == "LIST" {
		return fmt.Sprintf("PARTITION %s VALUES (%s)", o.q(p.Name), p.Value)
	}
	return fmt.Sprintf("PARTITION %s VALUES LESS THAN (%s)", o.q(p.Name), p.Value)
}

func (o *oracleDialect) partition(d *TableDiff) []stmt {
	pd, s, t := d.Partition, d.Source.Partition, d.Target.Partition
	table := o.q(d.Name)

	if s == nil {
		return []stmt{o.warn("%s: 파티션 해제는 ALTER 로 지원되지 않아 테이블 재생성(또는 DBMS_REDEFINITION)이 필요합니다", d.Name)}
	}
	if pd.Repartition {
		return []stmt{
			note("파티션 방식/키 변경: Oracle 12.2 이상 필요"),
			{sql: fmt.Sprintf("ALTER TABLE %s MODIFY\n%s ONLINE", table, o.partitionClause(s))},
		}
	}
	if pd.CountOnly {
		var out []stmt
		for i := len(t.Parts); i < len(s.Parts); i++ {
			out = append(out, stmt{sql: fmt.Sprintf("ALTER TABLE %s ADD PARTITION", table)})
		}
		for i := len(s.Parts); i < len(t.Parts); i++ {
			out = append(out, stmt{sql: fmt.Sprintf("ALTER TABLE %s COALESCE PARTITION", table)})
		}
		return out
	}

	var out []stmt
	for _, name := range pd.ChangedPart {
		out = append(out, o.warn("%s: 파티션 %s 의 경계값이 다릅니다. SPLIT/MERGE PARTITION 으로 직접 조정이 필요합니다", d.Name, name))
	}
	hasMax := false
	if len(t.Parts) > 0 {
		last := strings.ToUpper(t.Parts[len(t.Parts)-1].Value)
		hasMax = strings.Contains(last, "MAXVALUE") || last == "DEFAULT"
	}
	for _, p := range pd.AddParts {
		if hasMax {
			out = append(out, o.warn("%s: 마지막 파티션이 MAXVALUE/DEFAULT 라서 %s 는 SPLIT PARTITION 으로 추가해야 합니다", d.Name, p.Name))
			continue
		}
		out = append(out, stmt{sql: fmt.Sprintf("ALTER TABLE %s ADD %s", table, o.partDef(s.Method, p))})
	}
	for _, p := range pd.DropParts {
		out = append(out, stmt{sql: fmt.Sprintf("ALTER TABLE %s DROP PARTITION %s", table, o.q(p.Name)), drop: true})
	}
	return out
}

func (o *oracleDialect) dropTable(t *entity.Table) stmt {
	return stmt{sql: fmt.Sprintf("DROP TABLE %s CASCADE CONSTRAINTS", o.q(t.Name)), drop: true}
}

func (o *oracleDialect) createIndex(table string, idx *entity.Index) stmt {
	return stmt{sql: o.indexDDL(table, idx)}
}

func (o *oracleDialect) indexDDL(table string, idx *entity.Index) string {
	kind := ""
	switch {
	case idx.Kind == "BITMAP":
		kind = "BITMAP "
	case idx.Unique:
		kind = "UNIQUE "
	}
	s := fmt.Sprintf("CREATE %sINDEX %s ON %s (%s)", kind, o.q(idx.Name), o.q(table), strings.Join(idx.Columns, ", "))
	if o.ts.Index != "" {
		s += " TABLESPACE " + o.ts.Index
	}
	if idx.Local {
		s += " LOCAL"
	}
	return s
}

func (o *oracleDialect) dropIndex(_ string, idx *entity.Index) stmt {
	return stmt{sql: "DROP INDEX " + o.q(idx.Name)}
}

func (o *oracleDialect) addConstraint(table string, c *entity.Constraint) stmt {
	return stmt{sql: fmt.Sprintf("ALTER TABLE %s ADD %s", o.q(table), o.constraintClause(table, c))}
}

func (o *oracleDialect) dropConstraint(table string, c *entity.Constraint) stmt {
	sql := fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", o.q(table), o.q(c.Name))
	if c.Index != nil {
		sql += " DROP INDEX" // 따로 이름 붙인 인덱스는 기본적으로 남으므로 함께 지운다
	}
	return stmt{sql: sql}
}

func (o *oracleDialect) createSequence(s *entity.Sequence) stmt {
	return stmt{sql: fmt.Sprintf("CREATE SEQUENCE %s START WITH %s %s", o.q(s.Name), s.Start, seqOptions(s, nil))}
}

func (o *oracleDialect) alterSequence(ch SequenceChange) stmt {
	return stmt{sql: fmt.Sprintf("ALTER SEQUENCE %s %s", o.q(ch.Source.Name), seqOptions(ch.Source, ch.Target))}
}

func (o *oracleDialect) dropSequence(s *entity.Sequence) stmt {
	return stmt{sql: "DROP SEQUENCE " + o.q(s.Name), drop: true}
}

func (o *oracleDialect) createCode(c *entity.CodeObject, ddl string) stmt {
	return stmt{sql: ddl, block: c.Kind != entity.KindView}
}

func (o *oracleDialect) dropCode(c *entity.CodeObject) stmt {
	if c.Kind == entity.KindJob {
		return stmt{sql: fmt.Sprintf("BEGIN\n  DBMS_SCHEDULER.DROP_JOB(job_name => %s, force => TRUE);\nEND;", o.lit(c.Name)), block: true, drop: true}
	}
	return stmt{sql: fmt.Sprintf("DROP %s %s", c.Kind, o.q(c.Name)), drop: true}
}

func (o *oracleDialect) replaceNeedsDrop(kind entity.CodeKind) bool { return kind == entity.KindJob }

func (o *oracleDialect) codeRank(kind entity.CodeKind) int {
	switch kind {
	case entity.KindPackage:
		return 1
	case entity.KindFunction:
		return 2
	case entity.KindProcedure:
		return 3
	case entity.KindView:
		return 4
	case entity.KindPackageBody:
		return 5
	case entity.KindTrigger:
		return 6
	case entity.KindJob:
		return 7
	}
	return 9
}

func (o *oracleDialect) qualifierPattern(schema string) string {
	q := regexp.QuoteMeta(schema)
	return `(?i)("` + q + `"|\b` + q + `)\s*\.\s*`
}

func (o *oracleDialect) format(s stmt) string {
	if s.block {
		return s.sql + "\n/\n"
	}
	return s.sql + ";\n"
}

func (o *oracleDialect) warnings() []string { return o.warns }
