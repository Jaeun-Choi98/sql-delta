package oracle

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"

	"sqldelta/internal/repository/entity"
)

// ALL_* 딕셔너리 뷰로 owner 스키마를 읽는다. (Oracle 12c 이상 기준, 11g 는 IDENTITY 조회만 건너뜀)
func (o *Oracle) Extract(ctx context.Context) (*entity.Schema, error) {
	s := entity.NewSchema(entity.Oracle, o.schema)

	steps := []struct {
		name string
		fn   func(context.Context, *entity.Schema) error
	}{
		{"tables", o.loadTables},
		{"columns", o.loadColumns},
		{"identity columns", o.loadIdentity},
		{"constraints", o.loadConstraints},
		{"indexes", o.loadIndexes},
		{"partitions", o.loadPartitions},
		{"sequences", o.loadSequences},
		{"views", o.loadViews},
		{"source", o.loadSource},
		{"scheduler jobs", o.loadJobs},
	}
	for _, step := range steps {
		if err := step.fn(ctx, s); err != nil {
			return nil, fmt.Errorf("oracle %s: %w", step.name, err)
		}
	}
	return s, nil
}

func (o *Oracle) loadTables(ctx context.Context, s *entity.Schema) error {
	rows, err := o.db.QueryContext(ctx, sqlText(qTables), o.schema)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var name, temporary string
		var comment sql.NullString
		if err := rows.Scan(&name, &temporary, &comment); err != nil {
			return err
		}
		if temporary == "Y" {
			s.Warnings = append(s.Warnings, fmt.Sprintf("table %s: 임시 테이블(GLOBAL TEMPORARY)은 비교하지 않습니다", name))
			continue
		}
		s.Tables[name] = &entity.Table{Name: name, Comment: comment.String}
	}
	return rows.Err()
}

func (o *Oracle) loadColumns(ctx context.Context, s *entity.Schema) error {
	comments := map[string]string{}
	crows, err := o.db.QueryContext(ctx, sqlText(qColumnComments), o.schema)
	if err != nil {
		return err
	}
	for crows.Next() {
		var table, column, comment string
		if err := crows.Scan(&table, &column, &comment); err != nil {
			crows.Close()
			return err
		}
		comments[table+"."+column] = comment
	}
	crows.Close()
	if err := crows.Err(); err != nil {
		return err
	}

	rows, err := o.db.QueryContext(ctx, sqlText(qColumns), o.schema)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var table, name, dataType, nullable, virtual string
		var length, charLength int64
		var precision, scale sql.NullInt64
		var charUsed, def sql.NullString
		if err := rows.Scan(&table, &name, &dataType, &length, &precision, &scale,
			&charLength, &charUsed, &nullable, &def, &virtual); err != nil {
			return err
		}
		t := s.Tables[table]
		if t == nil {
			continue // 뷰 등
		}
		col := &entity.Column{
			Name:     name,
			Type:     formatType(dataType, length, precision, scale, charLength, charUsed.String),
			Nullable: nullable == "Y",
			Comment:  comments[table+"."+name],
		}
		expr := strings.TrimSpace(def.String)
		if virtual == "YES" {
			col.Generated = expr
		} else if !strings.EqualFold(expr, "NULL") {
			col.Default = expr
		}
		t.Columns = append(t.Columns, col)
	}
	return rows.Err()
}

// ALL_TAB_COLS 값을 DDL 타입 표기로 조합한다.
func formatType(dataType string, length int64, precision, scale sql.NullInt64, charLength int64, charUsed string) string {
	switch dataType {
	case "VARCHAR2", "CHAR":
		unit := "BYTE"
		if charUsed == "C" {
			unit = "CHAR"
		}
		return fmt.Sprintf("%s(%d %s)", dataType, charLength, unit)
	case "NVARCHAR2", "NCHAR":
		return fmt.Sprintf("%s(%d)", dataType, charLength)
	case "RAW", "UROWID":
		return fmt.Sprintf("%s(%d)", dataType, length)
	case "FLOAT":
		if precision.Valid {
			return fmt.Sprintf("FLOAT(%d)", precision.Int64)
		}
		return "FLOAT"
	case "NUMBER":
		switch {
		case !precision.Valid && !scale.Valid:
			return "NUMBER"
		case !precision.Valid:
			return fmt.Sprintf("NUMBER(*,%d)", scale.Int64)
		case !scale.Valid || scale.Int64 == 0:
			return fmt.Sprintf("NUMBER(%d)", precision.Int64)
		default:
			return fmt.Sprintf("NUMBER(%d,%d)", precision.Int64, scale.Int64)
		}
	}
	return dataType // DATE, TIMESTAMP(6), CLOB, BLOB, INTERVAL ... 는 DATA_TYPE 그대로
}

func (o *Oracle) loadIdentity(ctx context.Context, s *entity.Schema) error {
	rows, err := o.db.QueryContext(ctx, sqlText(qIdentityColumns), o.schema)
	if err != nil {
		// 11g 에는 뷰가 없다
		s.Warnings = append(s.Warnings, "IDENTITY 컬럼 정보를 읽지 못했습니다 (12c 미만이면 정상): "+err.Error())
		return nil
	}
	defer rows.Close()

	for rows.Next() {
		var table, column, genType string
		if err := rows.Scan(&table, &column, &genType); err != nil {
			return err
		}
		t := s.Tables[table]
		if t == nil {
			continue
		}
		for _, c := range t.Columns {
			if c.Name == column {
				c.Extra = "GENERATED " + genType + " AS IDENTITY"
				c.Default = "" // 내부 시퀀스(ISEQ$$_) 참조식
			}
		}
	}
	return rows.Err()
}

var reNotNullCheck = regexp.MustCompile(`^"[^"]+" IS NOT NULL$`)

func (o *Oracle) loadConstraints(ctx context.Context, s *entity.Schema) error {
	// 제약조건 컬럼
	columns := map[string][]string{}
	crows, err := o.db.QueryContext(ctx, sqlText(qConstraintColumns), o.schema)
	if err != nil {
		return err
	}
	for crows.Next() {
		var name, column string
		if err := crows.Scan(&name, &column); err != nil {
			crows.Close()
			return err
		}
		columns[name] = append(columns[name], column)
	}
	crows.Close()
	if err := crows.Err(); err != nil {
		return err
	}

	// FK 가 참조하는 테이블/컬럼
	type ref struct {
		owner, table string
		columns      []string
	}
	refs := map[string]*ref{}
	rrows, err := o.db.QueryContext(ctx, sqlText(qForeignKeyRefs), o.schema)
	if err != nil {
		return err
	}
	for rrows.Next() {
		var name, owner, table, column string
		if err := rrows.Scan(&name, &owner, &table, &column); err != nil {
			rrows.Close()
			return err
		}
		r, ok := refs[name]
		if !ok {
			r = &ref{owner: owner, table: table}
			refs[name] = r
		}
		r.columns = append(r.columns, column)
	}
	rrows.Close()
	if err := rrows.Err(); err != nil {
		return err
	}

	rows, err := o.db.QueryContext(ctx, sqlText(qConstraints), o.schema)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var table, name, typ, generated string
		var cond, deleteRule sql.NullString
		if err := rows.Scan(&table, &name, &typ, &cond, &deleteRule, &generated); err != nil {
			return err
		}
		t := s.Tables[table]
		if t == nil {
			continue
		}
		con := &entity.Constraint{
			Name:        name,
			Columns:     columns[name],
			SystemNamed: generated == "GENERATED NAME",
		}
		switch typ {
		case "P":
			con.Type = entity.ConPrimary
			t.PrimaryKey = con
			continue
		case "U":
			con.Type = entity.ConUnique
		case "C":
			check := strings.TrimSpace(cond.String)
			// NOT NULL 은 컬럼 속성으로 비교한다
			if con.SystemNamed && reNotNullCheck.MatchString(check) {
				continue
			}
			con.Type = entity.ConCheck
			con.Columns = nil
			con.Check = check
		case "R":
			con.Type = entity.ConForeign
			if r := refs[name]; r != nil {
				con.RefTable = r.table
				con.RefColumns = r.columns
				if r.owner != o.schema {
					con.RefSchema = r.owner
				}
			}
			if deleteRule.String != "NO ACTION" {
				con.OnDelete = deleteRule.String
			}
		}
		t.Constraints = append(t.Constraints, con)
	}
	return rows.Err()
}

func (o *Oracle) loadIndexes(ctx context.Context, s *entity.Schema) error {
	// PK/UK 제약이 사용하는 인덱스는 제약조건으로 비교하므로 인덱스 목록에서 제외한다.
	// PK/UNIQUE 제약이 제약 이름과 다른 이름의 인덱스를 쓰면 그 인덱스를 제약에 붙여 비교한다.
	type backingCons struct{ table, constraint, typ string }
	backing := map[string][]backingCons{}
	brows, err := o.db.QueryContext(ctx, sqlText(qConstraintIndexes), o.schema)
	if err != nil {
		return err
	}
	for brows.Next() {
		var name string
		var b backingCons
		if err := brows.Scan(&name, &b.table, &b.constraint, &b.typ); err != nil {
			brows.Close()
			return err
		}
		backing[name] = append(backing[name], b)
	}
	brows.Close()
	if err := brows.Err(); err != nil {
		return err
	}

	// 인덱스 컬럼 (함수 기반 인덱스는 식으로 대체)
	columns := map[string][]string{}
	crows, err := o.db.QueryContext(ctx, sqlText(qIndexColumns), o.schema)
	if err != nil {
		return err
	}
	for crows.Next() {
		var name, column, descend string
		var expr sql.NullString
		if err := crows.Scan(&name, &column, &descend, &expr); err != nil {
			crows.Close()
			return err
		}
		col := quote(column)
		if e := strings.TrimSpace(expr.String); e != "" {
			col = e
		}
		if descend == "DESC" {
			col += " DESC"
		}
		columns[name] = append(columns[name], col)
	}
	crows.Close()
	if err := crows.Err(); err != nil {
		return err
	}

	rows, err := o.db.QueryContext(ctx, sqlText(qIndexes), o.schema, o.schema)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var table, name, indexType, uniqueness, generated string
		var locality sql.NullString
		if err := rows.Scan(&table, &name, &indexType, &uniqueness, &generated, &locality); err != nil {
			return err
		}
		t := s.Tables[table]
		if t == nil {
			continue
		}
		if cons, ok := backing[name]; ok {
			for _, b := range cons {
				if b.constraint == name || generated == "Y" {
					continue // 제약이 만든 기본 이름 인덱스
				}
				idx := &entity.Index{Name: name, Unique: uniqueness == "UNIQUE", Kind: "NORMAL", Columns: columns[name]}
				if b.typ == "P" && t.PrimaryKey != nil && t.PrimaryKey.Name == b.constraint {
					t.PrimaryKey.Index = idx
				}
				for _, con := range t.Constraints {
					if b.typ == "U" && con.Type == entity.ConUnique && con.Name == b.constraint {
						con.Index = idx
					}
				}
			}
			continue
		}
		if strings.Contains(indexType, "DOMAIN") {
			s.Warnings = append(s.Warnings, fmt.Sprintf("index %s: DOMAIN 인덱스는 비교하지 않습니다", name))
			continue
		}
		kind := "NORMAL"
		if strings.Contains(indexType, "BITMAP") {
			kind = "BITMAP"
		}
		t.Indexes = append(t.Indexes, &entity.Index{
			Name:        name,
			Unique:      uniqueness == "UNIQUE",
			Kind:        kind,
			Columns:     columns[name],
			Local:       locality.String == "LOCAL",
			SystemNamed: generated == "Y",
		})
	}
	return rows.Err()
}

func (o *Oracle) loadPartitions(ctx context.Context, s *entity.Schema) error {
	keys := map[string][]string{}
	krows, err := o.db.QueryContext(ctx, sqlText(qPartitionKeys), o.schema)
	if err != nil {
		return err
	}
	for krows.Next() {
		var table, column string
		if err := krows.Scan(&table, &column); err != nil {
			krows.Close()
			return err
		}
		keys[table] = append(keys[table], quote(column))
	}
	krows.Close()
	if err := krows.Err(); err != nil {
		return err
	}

	trows, err := o.db.QueryContext(ctx, sqlText(qPartitionTables), o.schema)
	if err != nil {
		return err
	}
	for trows.Next() {
		var table, method, subMethod string
		var interval sql.NullString
		if err := trows.Scan(&table, &method, &subMethod, &interval); err != nil {
			trows.Close()
			return err
		}
		t := s.Tables[table]
		if t == nil {
			continue
		}
		if method != "RANGE" && method != "LIST" && method != "HASH" {
			s.Warnings = append(s.Warnings, fmt.Sprintf("table %s: %s 파티션은 비교하지 않습니다", table, method))
			continue
		}
		if subMethod != "NONE" {
			s.Warnings = append(s.Warnings, fmt.Sprintf("table %s: 서브파티션은 비교하지 않습니다 (상위 파티션만 비교)", table))
		}
		t.Partition = &entity.Partition{
			Method:   method,
			Expr:     strings.Join(keys[table], ", "),
			Interval: strings.TrimSpace(interval.String),
		}
	}
	trows.Close()
	if err := trows.Err(); err != nil {
		return err
	}

	rows, err := o.db.QueryContext(ctx, sqlText(qPartitions), o.schema)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var table, name, interval string
		var high sql.NullString
		if err := rows.Scan(&table, &name, &high, &interval); err != nil {
			return err
		}
		t := s.Tables[table]
		if t == nil || t.Partition == nil || interval == "YES" {
			continue // INTERVAL 로 자동 생성된 파티션은 비교하지 않는다
		}
		t.Partition.Parts = append(t.Partition.Parts, entity.PartitionItem{Name: name, Value: strings.TrimSpace(high.String)})
	}
	return rows.Err()
}

func (o *Oracle) loadSequences(ctx context.Context, s *entity.Schema) error {
	rows, err := o.db.QueryContext(ctx, sqlText(qSequences), o.schema)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		seq := &entity.Sequence{}
		var cycle string
		// oracle 은 START WITH 를 저장하지 않으므로 LAST_NUMBER 를 시작값으로 쓴다
		if err := rows.Scan(&seq.Name, &seq.Min, &seq.Max, &seq.Increment, &cycle, &seq.Cache, &seq.Start); err != nil {
			return err
		}
		seq.Cycle = cycle == "Y"
		s.Sequences[seq.Name] = seq
	}
	return rows.Err()
}

func (o *Oracle) loadViews(ctx context.Context, s *entity.Schema) error {
	columns := map[string][]string{}
	crows, err := o.db.QueryContext(ctx, sqlText(qViewColumns), o.schema)
	if err != nil {
		return err
	}
	for crows.Next() {
		var view, column string
		if err := crows.Scan(&view, &column); err != nil {
			crows.Close()
			return err
		}
		columns[view] = append(columns[view], quote(column))
	}
	crows.Close()
	if err := crows.Err(); err != nil {
		return err
	}

	rows, err := o.db.QueryContext(ctx, sqlText(qViews), o.schema)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var name string
		var text sql.NullString
		if err := rows.Scan(&name, &text); err != nil {
			return err
		}
		// FORCE: 참조 객체 생성 순서와 무관하게 생성되도록 한다
		ddl := fmt.Sprintf("CREATE OR REPLACE FORCE VIEW %s (%s) AS\n%s",
			quote(name), strings.Join(columns[name], ", "), strings.TrimSpace(text.String))
		s.Codes[s.CodeKey(entity.KindView, name)] = &entity.CodeObject{Kind: entity.KindView, Name: name, DDL: ddl}
	}
	return rows.Err()
}

func (o *Oracle) loadSource(ctx context.Context, s *entity.Schema) error {
	rows, err := o.db.QueryContext(ctx, sqlText(qSource), o.schema)
	if err != nil {
		return err
	}
	defer rows.Close()

	type key struct{ typ, name string }
	texts := map[key]*strings.Builder{}
	var order []key
	for rows.Next() {
		var typ, name string
		var text sql.NullString
		if err := rows.Scan(&typ, &name, &text); err != nil {
			return err
		}
		k := key{typ, name}
		b, ok := texts[k]
		if !ok {
			b = &strings.Builder{}
			texts[k] = b
			order = append(order, k)
		}
		b.WriteString(text.String)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for _, k := range order {
		kind := entity.CodeKind(k.typ)
		ddl := "CREATE OR REPLACE " + strings.TrimSpace(texts[k].String())
		s.Codes[s.CodeKey(kind, k.name)] = &entity.CodeObject{Kind: kind, Name: k.name, DDL: ddl}
	}
	return nil
}

// DBMS_SCHEDULER 잡을 maria EVENT 에 대응하는 관리 대상으로 읽는다.
func (o *Oracle) loadJobs(ctx context.Context, s *entity.Schema) error {
	rows, err := o.db.QueryContext(ctx, sqlText(qJobs), o.schema)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var name string
		var jobType, action, interval, enabled, comments, program, schedule sql.NullString
		var args sql.NullInt64
		if err := rows.Scan(&name, &jobType, &action, &interval, &enabled, &comments, &program, &schedule, &args); err != nil {
			return err
		}
		if program.String != "" || schedule.String != "" || args.Int64 > 0 ||
			(jobType.String != "PLSQL_BLOCK" && jobType.String != "STORED_PROCEDURE") {
			s.Warnings = append(s.Warnings, fmt.Sprintf("job %s: 프로그램/스케줄 객체 또는 인자를 쓰는 잡은 비교하지 않습니다", name))
			continue
		}

		var b strings.Builder
		b.WriteString("BEGIN\n  DBMS_SCHEDULER.CREATE_JOB(\n")
		fmt.Fprintf(&b, "    job_name        => %s,\n", literal(name))
		fmt.Fprintf(&b, "    job_type        => %s,\n", literal(jobType.String))
		fmt.Fprintf(&b, "    job_action      => %s,\n", literal(action.String))
		if interval.String != "" {
			fmt.Fprintf(&b, "    repeat_interval => %s,\n", literal(interval.String))
		}
		if comments.String != "" {
			fmt.Fprintf(&b, "    comments        => %s,\n", literal(comments.String))
		}
		fmt.Fprintf(&b, "    enabled         => %s);\nEND;", strings.ToUpper(enabled.String))

		s.Codes[s.CodeKey(entity.KindJob, name)] = &entity.CodeObject{Kind: entity.KindJob, Name: name, DDL: b.String()}
	}
	return rows.Err()
}

func quote(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func literal(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}
