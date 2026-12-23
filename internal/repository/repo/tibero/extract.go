package tibero

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"sqldelta/internal/repository/entity"
)

type extractor struct {
	db     *sql.DB
	schema string
	idSeqs map[string]bool // IDENTITY 컬럼의 내부 시퀀스
}

// ALL_* 딕셔너리 뷰로 owner 스키마를 읽는다. 접속 프로그램(cmd/sqldelta-tibero)이 부른다.
// 뷰 컬럼은 Tibero 7 참조 안내서 기준이다.
func ExtractSchema(ctx context.Context, db *sql.DB, schema string) (*entity.Schema, error) {
	x := &extractor{db: db, schema: schema, idSeqs: map[string]bool{}}
	s := entity.NewSchema(entity.Tibero, schema)

	steps := []struct {
		name string
		fn   func(context.Context, *entity.Schema) error
	}{
		{"tables", x.loadTables},
		{"columns", x.loadColumns},
		{"identity columns", x.loadIdentity},
		{"constraints", x.loadConstraints},
		{"indexes", x.loadIndexes},
		{"partitions", x.loadPartitions},
		{"sequences", x.loadSequences},
		{"views", x.loadViews},
		{"source", x.loadSource},
		{"scheduler jobs", x.loadJobs},
	}
	for _, step := range steps {
		if err := step.fn(ctx, s); err != nil {
			return nil, fmt.Errorf("tibero %s: %w", step.name, err)
		}
	}
	return s, nil
}

var errCharset = errors.New("UTF-8 이 아닌 문자열을 받았습니다. 환경변수 TB_NLS_LANG 을 UTF8 로 설정하고 다시 시작하십시오")

// 조회한 행마다 값을 문자열로 fn 에 넘긴다 (NULL 은 "").
func (x *extractor) each(ctx context.Context, query string, fn func(v []string)) error {
	q := sqlText(query)
	args := make([]any, strings.Count(q, "?"))
	for i := range args {
		args[i] = x.schema
	}
	rows, err := x.db.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return err
	}
	vals := make([]sql.NullString, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		out := make([]string, len(cols))
		for i, v := range vals {
			if !utf8.ValidString(v.String) {
				return errCharset // 그대로 두면 깨진 글자가 스크립트에 들어간다
			}
			out[i] = v.String
		}
		fn(out)
	}
	return rows.Err()
}

// 뷰마다 Y/N, YES/NO 가 섞여 있다.
func isYes(v string) bool { return strings.HasPrefix(v, "Y") }

// ODBC 는 NUMBER 를 실수로 준다 (예: 1e+06).
func number(v string) (int64, bool) {
	var f float64
	if _, err := fmt.Sscan(v, &f); err != nil {
		return 0, false
	}
	return int64(f), true
}

func (x *extractor) loadTables(ctx context.Context, s *entity.Schema) error {
	return x.each(ctx, qTables, func(v []string) {
		if isYes(v[1]) {
			s.Warnings = append(s.Warnings, fmt.Sprintf("table %s: 임시 테이블(GLOBAL TEMPORARY)은 비교하지 않습니다", v[0]))
			return
		}
		s.Tables[v[0]] = &entity.Table{Name: v[0], Comment: v[2]}
	})
}

func (x *extractor) loadColumns(ctx context.Context, s *entity.Schema) error {
	comments := map[string]string{}
	if err := x.each(ctx, qColumnComments, func(v []string) { comments[v[0]+"."+v[1]] = v[2] }); err != nil {
		return err
	}
	return x.each(ctx, qColumns, func(v []string) {
		t := s.Tables[v[0]]
		if t == nil || isYes(v[11]) {
			return // 뷰, 숨은 컬럼
		}
		col := &entity.Column{
			Name:     v[1],
			Type:     formatType(v[2], v[3], v[4], v[5], v[6], v[7]),
			Nullable: v[8] == "Y",
			Comment:  comments[v[0]+"."+v[1]],
		}
		expr := strings.TrimSpace(v[9])
		if isYes(v[10]) {
			col.Generated = expr
		} else if !strings.EqualFold(expr, "NULL") {
			col.Default = expr
		}
		t.Columns = append(t.Columns, col)
	})
}

// ALL_TAB_COLS 값을 DDL 타입 표기로 조합한다.
func formatType(dataType, length, precision, scale, charLength, charUsed string) string {
	l, _ := number(length)
	cl, _ := number(charLength)
	p, hasP := number(precision)
	sc, hasS := number(scale)
	switch dataType {
	case "VARCHAR", "VARCHAR2", "CHAR":
		unit := "BYTE"
		if charUsed == "C" {
			unit = "CHAR"
		}
		if dataType == "VARCHAR" {
			dataType = "VARCHAR2" // 같은 타입
		}
		return fmt.Sprintf("%s(%d %s)", dataType, cl, unit)
	case "NVARCHAR", "NVARCHAR2", "NCHAR":
		if dataType == "NVARCHAR" {
			dataType = "NVARCHAR2"
		}
		return fmt.Sprintf("%s(%d)", dataType, cl)
	case "RAW":
		return fmt.Sprintf("RAW(%d)", l)
	case "FLOAT":
		if hasP && p > 0 {
			return fmt.Sprintf("FLOAT(%d)", p)
		}
	case "NUMBER":
		hasP = hasP && p > 0
		switch {
		case !hasP && (!hasS || sc == 0):
			return "NUMBER"
		case !hasP:
			return fmt.Sprintf("NUMBER(*,%d)", sc)
		case !hasS || sc == 0:
			return fmt.Sprintf("NUMBER(%d)", p)
		}
		return fmt.Sprintf("NUMBER(%d,%d)", p, sc)
	}
	if rest, ok := strings.CutPrefix(dataType, "TIMESTAMP"); ok && !strings.Contains(dataType, "(") && hasS {
		return fmt.Sprintf("TIMESTAMP(%d)%s", sc, rest)
	}
	return dataType
}

func (x *extractor) loadIdentity(ctx context.Context, s *entity.Schema) error {
	err := x.each(ctx, qIdentityColumns, func(v []string) {
		x.idSeqs[v[3]] = true
		t := s.Tables[v[0]]
		if t == nil {
			return
		}
		for _, c := range t.Columns {
			if c.Name == v[1] {
				c.Extra = "GENERATED " + v[2] + " AS IDENTITY"
				c.Default = "" // 내부 시퀀스 참조식
			}
		}
	})
	if err != nil && !errors.Is(err, errCharset) && ctx.Err() == nil {
		// IDENTITY 를 지원하지 않는 버전에는 뷰가 없다
		s.Warnings = append(s.Warnings, "IDENTITY 컬럼 정보를 읽지 못했습니다 (Tibero 7 FS02 미만이면 정상): "+err.Error())
		return nil
	}
	return err
}

// 시스템이 붙인 제약 이름 (예: APP_CON12300001)
var reSystemCon = regexp.MustCompile(`_CON\d{6,}$`)

func (x *extractor) loadConstraints(ctx context.Context, s *entity.Schema) error {
	columns := map[string][]string{}
	if err := x.each(ctx, qConstraintColumns, func(v []string) { columns[v[0]] = append(columns[v[0]], v[1]) }); err != nil {
		return err
	}
	type ref struct {
		owner, table string
		columns      []string
	}
	refs := map[string]*ref{}
	err := x.each(ctx, qForeignKeyRefs, func(v []string) {
		if refs[v[0]] == nil {
			refs[v[0]] = &ref{owner: v[1], table: v[2]}
		}
		refs[v[0]].columns = append(refs[v[0]].columns, v[3])
	})
	if err != nil {
		return err
	}

	return x.each(ctx, qConstraints, func(v []string) {
		t := s.Tables[v[0]]
		if t == nil {
			return
		}
		con := &entity.Constraint{
			Name:        v[1],
			Columns:     columns[v[1]],
			SystemNamed: strings.HasPrefix(v[5], "GENERATED") || reSystemCon.MatchString(v[1]),
		}
		switch v[2] {
		case "P":
			con.Type = entity.ConPrimary
			t.PrimaryKey = con
			return
		case "U":
			con.Type = entity.ConUnique
		case "C":
			con.Type = entity.ConCheck
			con.Columns = nil
			con.Check = strings.TrimSpace(v[3])
		case "R":
			con.Type = entity.ConForeign
			if r := refs[v[1]]; r != nil {
				con.RefTable, con.RefColumns = r.table, r.columns
				if r.owner != x.schema {
					con.RefSchema = r.owner
				}
			}
			if v[4] != "NO ACTION" {
				con.OnDelete = v[4]
			}
		}
		t.Constraints = append(t.Constraints, con)
	})
}

func (x *extractor) loadIndexes(ctx context.Context, s *entity.Schema) error {
	// PK/UNIQUE 제약의 인덱스는 목록에서 빼고, 제약 이름과 다른 이름이면 제약에 붙여 비교한다
	type backingCons struct{ constraint, typ string }
	backing := map[string][]backingCons{}
	if err := x.each(ctx, qConstraintIndexes, func(v []string) {
		backing[v[0]] = append(backing[v[0]], backingCons{v[2], v[3]})
	}); err != nil {
		return err
	}
	columns := map[string][]string{}
	if err := x.each(ctx, qIndexColumns, func(v []string) {
		col := quote(v[1])
		if e := strings.TrimSpace(v[3]); e != "" {
			col = e // 함수 기반 인덱스
		}
		if v[2] == "DESC" {
			col += " DESC"
		}
		columns[v[0]] = append(columns[v[0]], col)
	}); err != nil {
		return err
	}

	return x.each(ctx, qIndexes, func(v []string) {
		t, name := s.Tables[v[0]], v[1]
		if t == nil {
			return
		}
		idx := &entity.Index{Name: name, Unique: v[3] == "UNIQUE", Kind: "NORMAL", Columns: columns[name]}
		if cons, ok := backing[name]; ok {
			for _, b := range cons {
				if b.constraint == name || isYes(v[4]) {
					continue // 제약이 만든 기본 이름 인덱스
				}
				if b.typ == "P" && t.PrimaryKey != nil && t.PrimaryKey.Name == b.constraint {
					t.PrimaryKey.Index = idx
				}
				for _, con := range t.Constraints {
					if b.typ == "U" && con.Type == entity.ConUnique && con.Name == b.constraint {
						con.Index = idx
					}
				}
			}
			return
		}
		if strings.Contains(v[2], "DOMAIN") {
			s.Warnings = append(s.Warnings, fmt.Sprintf("index %s: DOMAIN 인덱스는 비교하지 않습니다", name))
			return
		}
		if strings.Contains(v[2], "BITMAP") {
			idx.Kind = "BITMAP"
		}
		idx.Local = v[5] == "LOCAL"
		idx.SystemNamed = isYes(v[4])
		t.Indexes = append(t.Indexes, idx)
	})
}

func (x *extractor) loadPartitions(ctx context.Context, s *entity.Schema) error {
	keys := map[string][]string{}
	if err := x.each(ctx, qPartitionKeys, func(v []string) { keys[v[0]] = append(keys[v[0]], quote(v[1])) }); err != nil {
		return err
	}
	if err := x.each(ctx, qPartitionTables, func(v []string) {
		t := s.Tables[v[0]]
		if t == nil {
			return
		}
		if v[1] != "RANGE" && v[1] != "LIST" && v[1] != "HASH" {
			s.Warnings = append(s.Warnings, fmt.Sprintf("table %s: %s 파티션은 비교하지 않습니다", v[0], v[1]))
			return
		}
		if v[2] != "NONE" && v[2] != "" {
			s.Warnings = append(s.Warnings, fmt.Sprintf("table %s: 서브파티션은 비교하지 않습니다 (상위 파티션만 비교)", v[0]))
		}
		t.Partition = &entity.Partition{Method: v[1], Expr: strings.Join(keys[v[0]], ", "), Interval: strings.TrimSpace(v[3])}
		if t.Partition.Interval != "" {
			s.Warnings = append(s.Warnings, fmt.Sprintf("table %s: INTERVAL 로 자동 생성된 파티션을 구분할 수 없어 일반 파티션과 함께 비교합니다", v[0]))
		}
	}); err != nil {
		return err
	}
	return x.each(ctx, qPartitions, func(v []string) {
		if t := s.Tables[v[0]]; t != nil && t.Partition != nil {
			t.Partition.Parts = append(t.Partition.Parts, entity.PartitionItem{Name: v[1], Value: boundValue(v[2])})
		}
	})
}

var reBound = regexp.MustCompile(`(?is)^VALUES(?:\s+LESS\s+THAN)?\s*\((.*)\)$`)

// 경계값이 절 전체(VALUES LESS THAN (...))로 나오면 값만 남긴다.
func boundValue(b string) string {
	b = strings.TrimSpace(b)
	if m := reBound.FindStringSubmatch(b); m != nil {
		return strings.TrimSpace(m[1])
	}
	return b
}

func (x *extractor) loadSequences(ctx context.Context, s *entity.Schema) error {
	return x.each(ctx, qSequences, func(v []string) {
		if x.idSeqs[v[0]] || strings.HasPrefix(v[0], "ISEQ$$") {
			return
		}
		s.Sequences[v[0]] = &entity.Sequence{
			Name: v[0], Min: strings.TrimSpace(v[1]), Max: strings.TrimSpace(v[2]), Increment: strings.TrimSpace(v[3]),
			Cycle: v[4] == "Y", Cache: strings.TrimSpace(v[5]), Start: strings.TrimSpace(v[6]),
		}
	})
}

var (
	reCreateView = regexp.MustCompile(`(?is)^CREATE\s.*?\bVIEW\b.*?\bAS\s+`)
	reCreate     = regexp.MustCompile(`(?i)^CREATE\s+(OR\s+REPLACE\s+)?`)
)

func (x *extractor) loadViews(ctx context.Context, s *entity.Schema) error {
	columns := map[string][]string{}
	if err := x.each(ctx, qViewColumns, func(v []string) { columns[v[0]] = append(columns[v[0]], quote(v[1])) }); err != nil {
		return err
	}
	return x.each(ctx, qViews, func(v []string) {
		body := strings.TrimSpace(v[1])
		body = strings.TrimSpace(strings.TrimSuffix(body[len(reCreateView.FindString(body)):], ";"))
		// FORCE: 참조 객체 생성 순서와 무관하게 생성되도록 한다
		addCode(s, entity.KindView, v[0], fmt.Sprintf("CREATE OR REPLACE FORCE VIEW %s (%s) AS\n%s",
			quote(v[0]), strings.Join(columns[v[0]], ", "), body))
	})
}

func (x *extractor) loadSource(ctx context.Context, s *entity.Schema) error {
	type key struct{ typ, name string }
	texts := map[key]string{}
	if err := x.each(ctx, qSource, func(v []string) {
		line := v[2]
		if !strings.HasSuffix(line, "\n") {
			line += "\n"
		}
		texts[key{v[0], v[1]}] += line
	}); err != nil {
		return err
	}
	for k, text := range texts {
		text = strings.TrimSpace(text)
		addCode(s, entity.CodeKind(k.typ), k.name, "CREATE OR REPLACE "+text[len(reCreate.FindString(text)):])
	}
	return nil
}

func (x *extractor) loadJobs(ctx context.Context, s *entity.Schema) error {
	return x.each(ctx, qJobs, func(v []string) {
		name, jobType := v[0], v[1]
		if args, _ := number(v[8]); v[6] != "" || v[7] != "" || args > 0 || jobType != "PSM_BLOCK" && jobType != "PLSQL_BLOCK" {
			s.Warnings = append(s.Warnings, fmt.Sprintf("job %s: 프로그램/스케줄 객체 또는 인자를 쓰는 잡은 비교하지 않습니다", name))
			return
		}
		var b strings.Builder
		b.WriteString("BEGIN\n  DBMS_SCHEDULER.CREATE_JOB(\n")
		for _, p := range [][2]string{{"job_name       ", name}, {"job_type       ", jobType}, {"job_action     ", v[2]},
			{"repeat_interval", v[3]}, {"comments       ", v[5]}} {
			if p[1] != "" {
				fmt.Fprintf(&b, "    %s => %s,\n", p[0], literal(p[1]))
			}
		}
		fmt.Fprintf(&b, "    enabled         => %s);\nEND;", strings.ToUpper(v[4]))
		addCode(s, entity.KindJob, name, b.String())
	})
}

func addCode(s *entity.Schema, kind entity.CodeKind, name, ddl string) {
	s.Codes[s.CodeKey(kind, name)] = &entity.CodeObject{Kind: kind, Name: name, DDL: ddl}
}

func quote(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }

func literal(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
