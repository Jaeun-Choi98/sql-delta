package maria

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"

	"sqldelta/internal/db/entity"
)

// information_schema 와 SHOW CREATE 로 스키마를 읽는다. (MariaDB 10.3 이상)
func (m *Maria) Extract(ctx context.Context) (*entity.Schema, error) {
	s := entity.NewSchema(entity.Maria, m.schema)

	steps := []struct {
		name string
		fn   func(context.Context, *entity.Schema) error
	}{
		{"tables", m.loadTables},
		{"columns", m.loadColumns},
		{"indexes", m.loadIndexes},
		{"foreign keys", m.loadForeignKeys},
		{"check constraints", m.loadChecks},
		{"partitions", m.loadPartitions},
		{"sequences", m.loadSequences},
		{"views", m.loadViews},
		{"routines", m.loadRoutines},
		{"triggers", m.loadTriggers},
		{"events", m.loadEvents},
	}
	for _, step := range steps {
		if err := step.fn(ctx, s); err != nil {
			return nil, fmt.Errorf("maria %s: %w", step.name, err)
		}
	}
	return s, nil
}

func (m *Maria) table(s *entity.Schema, name string) *entity.Table {
	return s.Tables[s.DBType.Fold(name)]
}

func (m *Maria) loadTables(ctx context.Context, s *entity.Schema) error {
	rows, err := m.db.QueryContext(ctx, `
		SELECT TABLE_NAME, TABLE_TYPE, TABLE_COMMENT
		  FROM information_schema.TABLES
		 WHERE TABLE_SCHEMA = ? AND TABLE_TYPE IN ('BASE TABLE', 'SEQUENCE')`, m.schema)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var name, typ string
		var comment sql.NullString
		if err := rows.Scan(&name, &typ, &comment); err != nil {
			return err
		}
		if typ == "SEQUENCE" {
			s.Sequences[s.DBType.Fold(name)] = &entity.Sequence{Name: name}
			continue
		}
		s.Tables[s.DBType.Fold(name)] = &entity.Table{Name: name, Comment: comment.String}
	}
	return rows.Err()
}

func (m *Maria) loadColumns(ctx context.Context, s *entity.Schema) error {
	rows, err := m.db.QueryContext(ctx, `
		SELECT TABLE_NAME, COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE, COLUMN_DEFAULT,
		       EXTRA, COLUMN_COMMENT, IS_GENERATED, GENERATION_EXPRESSION
		  FROM information_schema.COLUMNS
		 WHERE TABLE_SCHEMA = ?
		 ORDER BY TABLE_NAME, ORDINAL_POSITION`, m.schema)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var tableName, name, colType, nullable string
		var def, extra, comment, isGen, genExpr sql.NullString
		if err := rows.Scan(&tableName, &name, &colType, &nullable, &def, &extra, &comment, &isGen, &genExpr); err != nil {
			return err
		}
		t := m.table(s, tableName)
		if t == nil {
			continue // 뷰/시퀀스 컬럼
		}

		col := &entity.Column{
			Name:     name,
			Type:     colType,
			Nullable: nullable == "YES",
			Comment:  comment.String,
		}
		// MariaDB 10.2.7+ 는 리터럴을 따옴표로 감싸고, 명시적 NULL 은 'NULL' 문자열로 준다.
		if def.Valid && !strings.EqualFold(def.String, "NULL") {
			col.Default = def.String
		}

		ex := strings.ToLower(extra.String)
		if isGen.String == "ALWAYS" {
			col.Generated = genExpr.String
			col.Stored = strings.Contains(ex, "stored") || strings.Contains(ex, "persistent")
			col.Default = ""
		} else {
			col.Extra = strings.TrimSpace(extra.String)
		}
		t.Columns = append(t.Columns, col)
	}
	return rows.Err()
}

func (m *Maria) loadIndexes(ctx context.Context, s *entity.Schema) error {
	rows, err := m.db.QueryContext(ctx, `
		SELECT TABLE_NAME, INDEX_NAME, NON_UNIQUE, COLUMN_NAME, SUB_PART, INDEX_TYPE, COLLATION
		  FROM information_schema.STATISTICS
		 WHERE TABLE_SCHEMA = ?
		 ORDER BY TABLE_NAME, INDEX_NAME, SEQ_IN_INDEX`, m.schema)
	if err != nil {
		return err
	}
	defer rows.Close()

	type key struct{ table, index string }
	built := map[key]*entity.Index{}
	var order []key

	for rows.Next() {
		var tableName, indexName, column, indexType string
		var nonUnique int
		var subPart sql.NullInt64
		var collation sql.NullString
		if err := rows.Scan(&tableName, &indexName, &nonUnique, &column, &subPart, &indexType, &collation); err != nil {
			return err
		}
		if m.table(s, tableName) == nil {
			continue
		}

		col := quote(column)
		if subPart.Valid {
			col += fmt.Sprintf("(%d)", subPart.Int64)
		}
		if collation.String == "D" {
			col += " DESC"
		}

		k := key{tableName, indexName}
		idx, ok := built[k]
		if !ok {
			idx = &entity.Index{Name: indexName, Unique: nonUnique == 0, Kind: indexType}
			built[k] = idx
			order = append(order, k)
		}
		idx.Columns = append(idx.Columns, col)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for _, k := range order {
		t := m.table(s, k.table)
		idx := built[k]
		if k.index == "PRIMARY" {
			t.PrimaryKey = &entity.Constraint{Name: "PRIMARY", Type: entity.ConPrimary, Columns: stripIndexColumns(idx.Columns)}
			continue
		}
		t.Indexes = append(t.Indexes, idx)
	}
	return nil
}

// PK 컬럼 목록에는 정렬/길이 표기를 쓰지 않는다.
func stripIndexColumns(cols []string) []string {
	out := make([]string, len(cols))
	for i, c := range cols {
		c = strings.TrimSuffix(c, " DESC")
		if p := strings.LastIndex(c, "`("); p >= 0 {
			c = c[:p+1]
		}
		out[i] = unquote(c)
	}
	return out
}

func (m *Maria) loadForeignKeys(ctx context.Context, s *entity.Schema) error {
	rows, err := m.db.QueryContext(ctx, `
		SELECT k.TABLE_NAME, k.CONSTRAINT_NAME, k.COLUMN_NAME,
		       k.REFERENCED_TABLE_SCHEMA, k.REFERENCED_TABLE_NAME, k.REFERENCED_COLUMN_NAME,
		       r.UPDATE_RULE, r.DELETE_RULE
		  FROM information_schema.KEY_COLUMN_USAGE k
		  JOIN information_schema.REFERENTIAL_CONSTRAINTS r
		    ON r.CONSTRAINT_SCHEMA = k.CONSTRAINT_SCHEMA
		   AND r.TABLE_NAME = k.TABLE_NAME
		   AND r.CONSTRAINT_NAME = k.CONSTRAINT_NAME
		 WHERE k.TABLE_SCHEMA = ? AND k.REFERENCED_TABLE_NAME IS NOT NULL
		 ORDER BY k.TABLE_NAME, k.CONSTRAINT_NAME, k.ORDINAL_POSITION`, m.schema)
	if err != nil {
		return err
	}
	defer rows.Close()

	type key struct{ table, name string }
	built := map[key]*entity.Constraint{}
	var order []key

	for rows.Next() {
		var tableName, name, column, refSchema, refTable, refColumn, onUpdate, onDelete string
		if err := rows.Scan(&tableName, &name, &column, &refSchema, &refTable, &refColumn, &onUpdate, &onDelete); err != nil {
			return err
		}
		k := key{tableName, name}
		fk, ok := built[k]
		if !ok {
			fk = &entity.Constraint{
				Name:     name,
				Type:     entity.ConForeign,
				RefTable: refTable,
				OnDelete: onDelete,
				OnUpdate: onUpdate,
			}
			if !strings.EqualFold(refSchema, m.schema) {
				fk.RefSchema = refSchema
			}
			built[k] = fk
			order = append(order, k)
		}
		fk.Columns = append(fk.Columns, column)
		fk.RefColumns = append(fk.RefColumns, refColumn)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for _, k := range order {
		if t := m.table(s, k.table); t != nil {
			t.Constraints = append(t.Constraints, built[k])
		}
	}
	return nil
}

func (m *Maria) loadChecks(ctx context.Context, s *entity.Schema) error {
	rows, err := m.db.QueryContext(ctx, `
		SELECT TABLE_NAME, CONSTRAINT_NAME, CHECK_CLAUSE
		  FROM information_schema.CHECK_CONSTRAINTS
		 WHERE CONSTRAINT_SCHEMA = ?
		 ORDER BY TABLE_NAME, CONSTRAINT_NAME`, m.schema)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var tableName, name, clause string
		if err := rows.Scan(&tableName, &name, &clause); err != nil {
			return err
		}
		if t := m.table(s, tableName); t != nil {
			t.Constraints = append(t.Constraints, &entity.Constraint{Name: name, Type: entity.ConCheck, Check: clause})
		}
	}
	return rows.Err()
}

func (m *Maria) loadPartitions(ctx context.Context, s *entity.Schema) error {
	rows, err := m.db.QueryContext(ctx, `
		SELECT TABLE_NAME, PARTITION_NAME, PARTITION_METHOD, PARTITION_EXPRESSION,
		       PARTITION_DESCRIPTION, SUBPARTITION_METHOD
		  FROM information_schema.PARTITIONS
		 WHERE TABLE_SCHEMA = ? AND PARTITION_NAME IS NOT NULL
		   AND (SUBPARTITION_ORDINAL_POSITION IS NULL OR SUBPARTITION_ORDINAL_POSITION = 1)
		 ORDER BY TABLE_NAME, PARTITION_ORDINAL_POSITION`, m.schema)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var tableName, partName, method string
		var expr, desc, subMethod sql.NullString
		if err := rows.Scan(&tableName, &partName, &method, &expr, &desc, &subMethod); err != nil {
			return err
		}
		t := m.table(s, tableName)
		if t == nil {
			continue
		}
		if subMethod.Valid && subMethod.String != "" {
			if t.Partition == nil {
				s.Warnings = append(s.Warnings, fmt.Sprintf("table %s: 서브파티션은 비교하지 않습니다 (상위 파티션만 비교)", tableName))
			}
		}
		if t.Partition == nil {
			t.Partition = &entity.Partition{Method: method, Expr: expr.String}
		}
		t.Partition.Parts = append(t.Partition.Parts, entity.PartitionItem{Name: partName, Value: desc.String})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	return m.markDefaultPartitions(ctx, s)
}

// information_schema 는 LIST 의 DEFAULT 파티션 값을 "0" 등으로 보여 줘서 VALUES IN (0) 과 구분되지 않는다.
// LIST 파티션 테이블만 SHOW CREATE TABLE 에서 DEFAULT 파티션 이름을 찾아 값을 "DEFAULT" 로 바꾼다.
func (m *Maria) markDefaultPartitions(ctx context.Context, s *entity.Schema) error {
	for _, t := range s.Tables {
		if t.Partition == nil || !strings.HasPrefix(strings.ToUpper(t.Partition.Method), "LIST") {
			continue
		}
		ddl, err := m.showCreate(ctx, "TABLE", t.Name, "Create Table")
		if err != nil {
			return err
		}
		defaults := map[string]bool{}
		for _, mt := range reDefaultPart.FindAllStringSubmatch(ddl, -1) {
			defaults[strings.ReplaceAll(mt[1], "``", "`")] = true
		}
		for i, p := range t.Partition.Parts {
			if defaults[p.Name] {
				t.Partition.Parts[i].Value = "DEFAULT"
			}
		}
	}
	return nil
}

func (m *Maria) loadSequences(ctx context.Context, s *entity.Schema) error {
	for _, seq := range s.Sequences {
		var cycle int
		q := fmt.Sprintf(`SELECT start_value, minimum_value, maximum_value, increment, cache_size, cycle_option FROM %s.%s`,
			quote(m.schema), quote(seq.Name))
		if err := m.db.QueryRowContext(ctx, q).Scan(&seq.Start, &seq.Min, &seq.Max, &seq.Increment, &seq.Cache, &cycle); err != nil {
			return fmt.Errorf("sequence %s: %w", seq.Name, err)
		}
		seq.Cycle = cycle != 0
	}
	return nil
}

func (m *Maria) loadViews(ctx context.Context, s *entity.Schema) error {
	names, err := m.names(ctx, `SELECT TABLE_NAME FROM information_schema.VIEWS WHERE TABLE_SCHEMA = ?`)
	if err != nil {
		return err
	}
	for _, name := range names {
		ddl, err := m.showCreate(ctx, "VIEW", name, "Create View")
		if err != nil {
			return err
		}
		m.addCode(s, entity.KindView, name, ddl)
	}
	return nil
}

func (m *Maria) loadRoutines(ctx context.Context, s *entity.Schema) error {
	rows, err := m.db.QueryContext(ctx, `
		SELECT ROUTINE_NAME, ROUTINE_TYPE
		  FROM information_schema.ROUTINES
		 WHERE ROUTINE_SCHEMA = ? AND ROUTINE_TYPE IN ('PROCEDURE', 'FUNCTION')`, m.schema)
	if err != nil {
		return err
	}
	type routine struct{ name, typ string }
	var list []routine
	for rows.Next() {
		var r routine
		if err := rows.Scan(&r.name, &r.typ); err != nil {
			rows.Close()
			return err
		}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, r := range list {
		col := "Create Procedure"
		kind := entity.KindProcedure
		if r.typ == "FUNCTION" {
			col, kind = "Create Function", entity.KindFunction
		}
		ddl, err := m.showCreate(ctx, r.typ, r.name, col)
		if err != nil {
			return err
		}
		m.addCode(s, kind, r.name, ddl)
	}
	return nil
}

func (m *Maria) loadTriggers(ctx context.Context, s *entity.Schema) error {
	names, err := m.names(ctx, `SELECT TRIGGER_NAME FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA = ?`)
	if err != nil {
		return err
	}
	for _, name := range names {
		ddl, err := m.showCreate(ctx, "TRIGGER", name, "SQL Original Statement")
		if err != nil {
			return err
		}
		m.addCode(s, entity.KindTrigger, name, ddl)
	}
	return nil
}

func (m *Maria) loadEvents(ctx context.Context, s *entity.Schema) error {
	names, err := m.names(ctx, `SELECT EVENT_NAME FROM information_schema.EVENTS WHERE EVENT_SCHEMA = ?`)
	if err != nil {
		return err
	}
	for _, name := range names {
		ddl, err := m.showCreate(ctx, "EVENT", name, "Create Event")
		if err != nil {
			return err
		}
		m.addCode(s, entity.KindEvent, name, ddl)
	}
	return nil
}

func (m *Maria) addCode(s *entity.Schema, kind entity.CodeKind, name, ddl string) {
	if ddl == "" {
		s.Warnings = append(s.Warnings, fmt.Sprintf("%s %s: 정의를 읽을 권한이 없어 건너뜁니다", kind, name))
		return
	}
	s.Codes[s.CodeKey(kind, name)] = &entity.CodeObject{Kind: kind, Name: name, DDL: toCreateOrReplace(ddl)}
}

func (m *Maria) names(ctx context.Context, query string) ([]string, error) {
	rows, err := m.db.QueryContext(ctx, query, m.schema)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

// SHOW CREATE <kind> 결과에서 지정한 컬럼 값을 읽는다.
func (m *Maria) showCreate(ctx context.Context, kind, name, column string) (string, error) {
	rows, err := m.db.QueryContext(ctx, fmt.Sprintf("SHOW CREATE %s %s.%s", kind, quote(m.schema), quote(name)))
	if err != nil {
		return "", fmt.Errorf("show create %s %s: %w", strings.ToLower(kind), name, err)
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return "", err
	}
	if !rows.Next() {
		return "", rows.Err()
	}
	values := make([]sql.NullString, len(cols))
	ptrs := make([]any, len(cols))
	for i := range values {
		ptrs[i] = &values[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return "", err
	}
	for i, c := range cols {
		if strings.EqualFold(c, column) {
			return values[i].String, nil
		}
	}
	return "", fmt.Errorf("show create %s %s: column %q not found", strings.ToLower(kind), name, column)
}

var (
	reDefiner = regexp.MustCompile("(?i)\\s+DEFINER\\s*=\\s*(`[^`]*`|'[^']*'|[^\\s@]+)(\\s*@\\s*(`[^`]*`|'[^']*'|[^\\s]+))?")
	reCreate  = regexp.MustCompile(`(?i)^\s*CREATE\s+(OR\s+REPLACE\s+)?`)
	// SHOW CREATE TABLE 의 "PARTITION `p_etc` DEFAULT"
	reDefaultPart = regexp.MustCompile("(?i)PARTITION\\s+`((?:[^`]|``)+)`\\s+DEFAULT\\b")
)

// DEFINER 를 제거하고(타겟에 같은 계정이 없을 수 있음) CREATE OR REPLACE 로 바꾼다.
func toCreateOrReplace(ddl string) string {
	ddl = reDefiner.ReplaceAllString(ddl, "")
	return strings.TrimSpace(reCreate.ReplaceAllString(ddl, "CREATE OR REPLACE "))
}

func quote(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

func unquote(name string) string {
	if len(name) >= 2 && name[0] == '`' && name[len(name)-1] == '`' {
		return strings.ReplaceAll(name[1:len(name)-1], "``", "`")
	}
	return name
}
