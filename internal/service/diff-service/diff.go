package diffservice

import (
	"sort"
	"strings"

	"sqldelta/internal/repository/entity"
)

// 비교 결과. Source 상태로 맞추기 위해 Target 에 적용할 변경 목록이다.
type Result struct {
	Source, Target *entity.Schema

	NewTables   []*entity.Table
	AlterTables []*TableDiff
	DropTables  []*entity.Table

	NewSequences   []*entity.Sequence
	AlterSequences []SequenceChange
	DropSequences  []*entity.Sequence

	NewCodes  []*entity.CodeObject
	ModCodes  []*entity.CodeObject // Source 정의
	DropCodes []*entity.CodeObject
}

type TableDiff struct {
	Name           string
	Source, Target *entity.Table

	AddColumns  []ColumnAdd
	ModColumns  []ColumnChange
	DropColumns []*entity.Column

	PrimaryKeyChanged bool // Target PK 삭제 후 Source PK 생성 (어느 한쪽이 nil 일 수 있음)

	// 변경된 제약/인덱스는 Drop + Add 양쪽에 들어간다
	AddConstraints  []*entity.Constraint
	ModConstraints  []*entity.Constraint // Target 정의 (삭제 후 재생성)
	DropConstraints []*entity.Constraint // Target 에만 있음
	AddIndexes      []*entity.Index
	ModIndexes      []*entity.Index // Target 정의 (삭제 후 재생성)
	DropIndexes     []*entity.Index // Target 에만 있음

	// PK/UNIQUE 제약이 쓰는 인덱스의 구성은 같고 이름만 다를 때 (제약은 그대로 두고 인덱스 이름만 바꾼다)
	RenameIndexes []IndexRename

	CommentChanged bool
	Partition      *PartitionDiff
}

type IndexRename struct {
	Constraint string // Source 제약 이름 (변경 목록 표시용)
	From, To   string
}

type SequenceChange struct {
	Source, Target *entity.Sequence
}

type ColumnAdd struct {
	Column *entity.Column
	After  string // 앞 컬럼 이름. "" 이면 맨 앞
}

// 속성 단위 변경 내역
type ColumnChange struct {
	Source, Target *entity.Column

	Type, Nullable, Default, Extra, Generated, Comment bool
}

type PartitionDiff struct {
	Repartition bool // 방식/키 변경 또는 파티션 추가/해제 → 전체 재정의
	AddParts    []entity.PartitionItem
	DropParts   []entity.PartitionItem
	ChangedPart []string // 경계값이 달라진 파티션
	CountOnly   bool     // HASH/KEY: 개수만 비교
}

func (d *TableDiff) empty() bool {
	return len(d.AddColumns) == 0 && len(d.ModColumns) == 0 && len(d.DropColumns) == 0 &&
		!d.PrimaryKeyChanged && len(d.AddConstraints) == 0 && len(d.ModConstraints) == 0 &&
		len(d.DropConstraints) == 0 && len(d.AddIndexes) == 0 && len(d.ModIndexes) == 0 &&
		len(d.DropIndexes) == 0 && len(d.RenameIndexes) == 0 && !d.CommentChanged && d.Partition == nil
}

func (r *Result) Empty() bool {
	return len(r.NewTables)+len(r.AlterTables)+len(r.DropTables)+
		len(r.NewSequences)+len(r.AlterSequences)+len(r.DropSequences)+
		len(r.NewCodes)+len(r.ModCodes)+len(r.DropCodes) == 0
}

// Source(기준)와 Target 을 비교한다.
func Compare(src, tgt *entity.Schema) *Result {
	r := &Result{Source: src, Target: tgt}
	c := comparer{dbType: src.DBType}

	for _, k := range sortedKeys(src.Tables) {
		s := src.Tables[k]
		t, ok := tgt.Tables[k]
		if !ok {
			r.NewTables = append(r.NewTables, s)
			continue
		}
		if d := c.table(s, t); !d.empty() {
			r.AlterTables = append(r.AlterTables, d)
		}
	}
	for _, k := range sortedKeys(tgt.Tables) {
		if _, ok := src.Tables[k]; !ok {
			r.DropTables = append(r.DropTables, tgt.Tables[k])
		}
	}

	for _, k := range sortedKeys(src.Sequences) {
		s := src.Sequences[k]
		t, ok := tgt.Sequences[k]
		switch {
		case !ok:
			r.NewSequences = append(r.NewSequences, s)
		case s.Increment != t.Increment || s.Min != t.Min || s.Max != t.Max || s.Cache != t.Cache || s.Cycle != t.Cycle || s.Type != t.Type:
			r.AlterSequences = append(r.AlterSequences, SequenceChange{Source: s, Target: t})
		}
	}
	for _, k := range sortedKeys(tgt.Sequences) {
		if _, ok := src.Sequences[k]; !ok {
			r.DropSequences = append(r.DropSequences, tgt.Sequences[k])
		}
	}

	for _, k := range sortedKeys(src.Codes) {
		s := src.Codes[k]
		t, ok := tgt.Codes[k]
		switch {
		case !ok:
			r.NewCodes = append(r.NewCodes, s)
		case normalize(s.DDL, src.DBType, src.Name).text != normalize(t.DDL, tgt.DBType, tgt.Name).text:
			r.ModCodes = append(r.ModCodes, s)
		}
	}
	for _, k := range sortedKeys(tgt.Codes) {
		if _, ok := src.Codes[k]; !ok {
			r.DropCodes = append(r.DropCodes, tgt.Codes[k])
		}
	}
	return r
}

type comparer struct {
	dbType entity.DBType
}

func (c comparer) fold(name string) string { return c.dbType.Fold(name) }

func (c comparer) table(s, t *entity.Table) *TableDiff {
	d := &TableDiff{Name: s.Name, Source: s, Target: t}

	// 컬럼
	tcols := map[string]*entity.Column{}
	for _, col := range t.Columns {
		tcols[c.fold(col.Name)] = col
	}
	scols := map[string]bool{}
	prev := ""
	for _, sc := range s.Columns {
		scols[c.fold(sc.Name)] = true
		if tc, ok := tcols[c.fold(sc.Name)]; !ok {
			d.AddColumns = append(d.AddColumns, ColumnAdd{Column: sc, After: prev})
		} else if ch := c.column(sc, tc); ch != nil {
			d.ModColumns = append(d.ModColumns, *ch)
		}
		prev = sc.Name
	}
	for _, tc := range t.Columns {
		if !scols[c.fold(tc.Name)] {
			d.DropColumns = append(d.DropColumns, tc)
		}
	}

	// PK: 이름은 무시하고 컬럼 구성만 비교
	if (s.PrimaryKey == nil) != (t.PrimaryKey == nil) ||
		s.PrimaryKey != nil && (c.names(s.PrimaryKey.Columns) != c.names(t.PrimaryKey.Columns) ||
			normExpr(s.PrimaryKey.Def, c.dbType) != normExpr(t.PrimaryKey.Def, c.dbType)) {
		d.PrimaryKeyChanged = true
	} else if s.PrimaryKey != nil && c.consIndex(s.PrimaryKey) != c.consIndex(t.PrimaryKey) {
		if r, ok := c.indexRename(s.PrimaryKey, t.PrimaryKey); ok {
			d.RenameIndexes = append(d.RenameIndexes, r)
		} else {
			d.PrimaryKeyChanged = true
		}
	}

	// UNIQUE/CHECK/FK
	tcons := map[string]*entity.Constraint{}
	for _, con := range t.Constraints {
		tcons[c.consKey(con)] = con
	}
	seen := map[string]bool{}
	for _, sc := range s.Constraints {
		k := c.consKey(sc)
		seen[k] = true
		tc, ok := tcons[k]
		if !ok {
			d.AddConstraints = append(d.AddConstraints, sc)
		} else if c.consSig(sc) != c.consSig(tc) {
			d.ModConstraints = append(d.ModConstraints, tc)
			d.AddConstraints = append(d.AddConstraints, sc)
		} else if c.consIndex(sc) != c.consIndex(tc) {
			if r, ok := c.indexRename(sc, tc); ok {
				d.RenameIndexes = append(d.RenameIndexes, r)
			} else {
				d.ModConstraints = append(d.ModConstraints, tc)
				d.AddConstraints = append(d.AddConstraints, sc)
			}
		}
	}
	for _, tc := range t.Constraints {
		if !seen[c.consKey(tc)] {
			d.DropConstraints = append(d.DropConstraints, tc)
		}
	}

	// 인덱스
	tidx := map[string]*entity.Index{}
	for _, idx := range t.Indexes {
		tidx[c.indexKey(idx)] = idx
	}
	seen = map[string]bool{}
	for _, si := range s.Indexes {
		k := c.indexKey(si)
		seen[k] = true
		ti, ok := tidx[k]
		if !ok {
			d.AddIndexes = append(d.AddIndexes, si)
		} else if c.indexSig(si) != c.indexSig(ti) {
			d.ModIndexes = append(d.ModIndexes, ti)
			d.AddIndexes = append(d.AddIndexes, si)
		}
	}
	for _, ti := range t.Indexes {
		if !seen[c.indexKey(ti)] {
			d.DropIndexes = append(d.DropIndexes, ti)
		}
	}

	d.CommentChanged = s.Comment != t.Comment
	d.Partition = c.partition(s.Partition, t.Partition)
	return d
}

func (c comparer) column(s, t *entity.Column) *ColumnChange {
	ch := &ColumnChange{
		Source:    s,
		Target:    t,
		Type:      normType(s.Type) != normType(t.Type),
		Nullable:  s.Nullable != t.Nullable,
		Default:   normExpr(s.Default, c.dbType) != normExpr(t.Default, c.dbType),
		Extra:     !strings.EqualFold(s.Extra, t.Extra) || s.OwnedSeq != t.OwnedSeq,
		Generated: normExpr(s.Generated, c.dbType) != normExpr(t.Generated, c.dbType) || s.Stored != t.Stored,
		Comment:   s.Comment != t.Comment,
	}
	if !ch.Type && !ch.Nullable && !ch.Default && !ch.Extra && !ch.Generated && !ch.Comment {
		return nil
	}
	return ch
}

func normType(t string) string {
	return strings.ToLower(strings.Join(strings.Fields(t), ""))
}

func (c comparer) names(cols []string) string {
	out := make([]string, len(cols))
	for i, n := range cols {
		out[i] = c.fold(n)
	}
	return strings.Join(out, ",")
}

// 자동 생성 이름은 DB 마다 달라지므로 정의(signature)로 대조한다.
func (c comparer) consKey(con *entity.Constraint) string {
	if con.SystemNamed {
		return "sig:" + c.consSig(con)
	}
	return "name:" + c.fold(con.Name)
}

func (c comparer) consSig(con *entity.Constraint) string {
	return strings.Join([]string{
		con.Type,
		c.names(con.Columns),
		normExpr(con.Check, c.dbType),
		c.fold(con.RefSchema),
		c.fold(con.RefTable),
		c.names(con.RefColumns),
		strings.ToUpper(con.OnDelete),
		strings.ToUpper(con.OnUpdate),
		normExpr(con.Def, c.dbType),
	}, "|")
}

// UNIQUE 제약이 쓰는 인덱스(이름이 제약과 다를 때만). 없으면 "".
func (c comparer) consIndex(con *entity.Constraint) string {
	if con.Index == nil {
		return ""
	}
	return c.fold(con.Index.Name) + "|" + c.indexSig(con.Index)
}

// 제약이 쓰는 인덱스. 이름이 제약과 같은 기본 인덱스(Index == nil)는 제약 컬럼의 UNIQUE 인덱스로 본다.
func constraintIndex(con *entity.Constraint) *entity.Index {
	if con.Index != nil {
		return con.Index
	}
	cols := make([]string, len(con.Columns))
	for i, col := range con.Columns {
		cols[i] = `"` + col + `"`
	}
	return &entity.Index{Name: con.Name, Unique: true, Kind: "NORMAL", Columns: cols}
}

// 인덱스 구성(UNIQUE 여부, 컬럼)이 같으면 이름만 바꾸면 된다.
// 바꿀 이름은 Source 인덱스 이름, Source 가 기본 인덱스면 Target 제약 이름(= 기본 인덱스 이름).
func (c comparer) indexRename(src, tgt *entity.Constraint) (IndexRename, bool) {
	si, ti := constraintIndex(src), constraintIndex(tgt)
	if c.indexSig(si) != c.indexSig(ti) {
		return IndexRename{}, false
	}
	to := si.Name
	if src.Index == nil {
		to = tgt.Name
	}
	return IndexRename{Constraint: src.Name, From: ti.Name, To: to}, ti.Name != to
}

func (c comparer) indexKey(idx *entity.Index) string {
	if idx.SystemNamed {
		return "sig:" + c.indexSig(idx)
	}
	return "name:" + c.fold(idx.Name)
}

func (c comparer) indexSig(idx *entity.Index) string {
	cols := make([]string, len(idx.Columns))
	for i, col := range idx.Columns {
		cols[i] = normExpr(col, c.dbType)
	}
	return strings.Join([]string{
		boolStr(idx.Unique),
		strings.ToUpper(idx.Kind),
		strings.Join(cols, ","),
		boolStr(idx.Local),
		normExpr(idx.Def, c.dbType),
	}, "|")
}

func (c comparer) partition(s, t *entity.Partition) *PartitionDiff {
	switch {
	case s == nil && t == nil:
		return nil
	case s == nil || t == nil:
		return &PartitionDiff{Repartition: true}
	}

	if !strings.EqualFold(s.Method, t.Method) ||
		normExpr(s.Expr, c.dbType) != normExpr(t.Expr, c.dbType) ||
		normExpr(s.Interval, c.dbType) != normExpr(t.Interval, c.dbType) {
		return &PartitionDiff{Repartition: true}
	}

	// HASH/KEY 파티션 이름은 자동 생성되는 경우가 많아 개수만 비교한다 (postgres 는 파티션마다 이름 붙인 테이블)
	method := strings.ToUpper(s.Method)
	if c.dbType != entity.Postgres && (strings.Contains(method, "HASH") || strings.Contains(method, "KEY")) {
		if len(s.Parts) != len(t.Parts) {
			return &PartitionDiff{CountOnly: true}
		}
		return nil
	}

	d := &PartitionDiff{}
	tparts := map[string]entity.PartitionItem{}
	for _, p := range t.Parts {
		tparts[c.fold(p.Name)] = p
	}
	seen := map[string]bool{}
	for _, p := range s.Parts {
		seen[c.fold(p.Name)] = true
		tp, ok := tparts[c.fold(p.Name)]
		if !ok {
			d.AddParts = append(d.AddParts, p)
		} else if normExpr(p.Value, c.dbType) != normExpr(tp.Value, c.dbType) {
			d.ChangedPart = append(d.ChangedPart, p.Name)
		}
	}
	for _, p := range t.Parts {
		if !seen[c.fold(p.Name)] {
			d.DropParts = append(d.DropParts, p)
		}
	}
	if len(d.AddParts) == 0 && len(d.DropParts) == 0 && len(d.ChangedPart) == 0 {
		return nil
	}
	return d
}

func boolStr(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
