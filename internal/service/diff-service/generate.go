package diffservice

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"sqldelta/internal/config"
	"sqldelta/internal/repository/entity"
)

// 하나의 DDL 문
type stmt struct {
	sql   string
	block bool // 내부에 ; 가 있는 복합문 (maria: DELIMITER, oracle: / 종결)
	drop  bool // 삭제 대상: DROP_MODE 에 따라 주석 처리
	note  bool // 실행문이 아닌 안내 주석
}

func note(format string, args ...any) stmt {
	return stmt{sql: fmt.Sprintf(format, args...), note: true}
}

// DB 종류별 DDL 문법
type dialect interface {
	createTable(t *entity.Table) []stmt // PK/UNIQUE/CHECK, 코멘트, 파티션 포함 (FK, 인덱스 제외)
	alterTable(d *TableDiff) []stmt     // 컬럼 추가/변경, 코멘트 (pkInAlter 면 PK 변경 포함)
	pkInAlter() bool                    // PK 변경을 alterTable 에서 함께 처리하는지
	dropPrimaryKey(t *entity.Table) stmt
	renameIndex(table string, r IndexRename) stmt
	addPrimaryKey(table string, pk *entity.Constraint) stmt
	dropColumn(table string, c *entity.Column) stmt
	partition(d *TableDiff) []stmt
	dropTable(t *entity.Table) stmt
	createIndex(table string, idx *entity.Index) stmt
	dropIndex(table string, idx *entity.Index) stmt
	addConstraint(table string, c *entity.Constraint) stmt
	dropConstraint(table string, c *entity.Constraint) stmt
	createSequence(s *entity.Sequence) stmt
	alterSequence(ch SequenceChange) stmt
	dropSequence(s *entity.Sequence) stmt
	createCode(c *entity.CodeObject, ddl string) stmt
	dropCode(c *entity.CodeObject) stmt
	replaceNeedsDrop(kind entity.CodeKind) bool // CREATE OR REPLACE 가 없어 삭제 후 생성해야 하는 종류
	codeRank(kind entity.CodeKind) int          // 같은 의존 단계에서의 생성 순서
	qualifierPattern(schema string) string      // 코드 본문의 자기 스키마 한정자 패턴
	format(s stmt) string                       // 종결자 포함 출력
	warnings() []string
}

// 공통 순서만으로 부족한 DB(postgres)가 추가로 구현한다
type extendedDialect interface {
	prelude(r *Result) []stmt                                       // 맨 앞의 세션 설정
	earlyCodes(r *Result) map[*entity.CodeObject]bool               // 테이블보다 먼저 만들 코드 객체
	rebuildCodes(r *Result) (drops, recreates []*entity.CodeObject) // 테이블 변경 전에 지우고 다시 만들 코드 객체
	replaceCode(src, tgt *entity.CodeObject, ddl string) []stmt     // 정의가 다른 코드 객체 교체
}

func newDialect(t entity.DBType, ts config.Tablespaces) dialect {
	switch t {
	case entity.Oracle:
		return &oracleDialect{ts: ts}
	case entity.Tibero:
		return &tiberoDialect{oracleDialect{ts: ts}}
	case entity.Postgres:
		return &postgresDialect{}
	}
	return &mariaDialect{}
}

type section struct {
	title string
	stmts []stmt
}

// 스크립트 본문 구성. 실행 순서:
//  1. 시퀀스  2. 변경 대상 제약/인덱스 삭제  3. 테이블 생성  4. 테이블 변경
//  5. 인덱스 생성  6. 제약조건 추가  7. 코드 객체  8. 삭제 대상(타겟에만 존재)
//
// postgres 는 맨 앞에 세션 설정과, 테이블이 쓰는 타입/함수 생성이 더 있다.
func buildSections(r *Result, d dialect) ([]section, []string) {
	var warnings []string
	fold := r.Source.DBType.Fold

	seq := section{title: "시퀀스 생성/변경"}
	for _, s := range r.NewSequences {
		seq.stmts = append(seq.stmts, d.createSequence(s))
	}
	for _, ch := range r.AlterSequences {
		seq.stmts = append(seq.stmts, d.alterSequence(ch))
	}

	// 2. 재생성할 제약/인덱스 삭제: FK → 나머지 제약 → PK → 인덱스
	predrop := section{title: "변경 대상 제약조건/인덱스 삭제 (재생성 전)"}
	var fks, others, pks, idxs []stmt
	for _, td := range r.AlterTables {
		for _, c := range td.ModConstraints {
			if c.Type == entity.ConForeign {
				fks = append(fks, d.dropConstraint(td.Name, c))
			} else {
				others = append(others, d.dropConstraint(td.Name, c))
			}
		}
		if td.PrimaryKeyChanged && !d.pkInAlter() && td.Target.PrimaryKey != nil {
			pks = append(pks, d.dropPrimaryKey(td.Target))
			if refs := referencingFKs(r.Target, td.Name); len(refs) > 0 {
				warnings = append(warnings, fmt.Sprintf("%s: 기본키를 다시 만들어야 하는데 외래키 %s 가 참조하고 있어 삭제가 실패할 수 있습니다 (외래키 삭제 후 재생성 필요)", td.Name, strings.Join(refs, ", ")))
			}
		}
		for _, idx := range td.ModIndexes {
			idxs = append(idxs, d.dropIndex(td.Name, idx))
		}
	}
	predrop.stmts = concat(fks, others, pks, idxs)

	var setup section
	var early map[*entity.CodeObject]bool
	var recreates []*entity.CodeObject
	ext, extended := d.(extendedDialect)
	if extended {
		setup = section{title: "실행 설정", stmts: ext.prelude(r)}
		early = ext.earlyCodes(r)
		var drops []*entity.CodeObject
		drops, recreates = ext.rebuildCodes(r)
		var views []stmt
		for _, c := range drops {
			s := d.dropCode(c)
			s.drop = false // 다시 만들기 위한 삭제는 항상 실행
			views = append(views, s)
		}
		predrop.stmts = concat(views, predrop.stmts)
	}

	create := section{title: "테이블 생성"}
	newTables := orderTables(r.NewTables, fold)
	for _, t := range newTables {
		create.stmts = append(create.stmts, d.createTable(t)...)
	}

	alter := section{title: "테이블 변경 (컬럼, 기본키, 코멘트, 파티션)"}
	for _, td := range r.AlterTables {
		alter.stmts = append(alter.stmts, d.alterTable(td)...)
		for _, rn := range td.RenameIndexes {
			alter.stmts = append(alter.stmts, d.renameIndex(td.Name, rn))
		}
		if td.Partition != nil {
			alter.stmts = append(alter.stmts, d.partition(td)...)
		}
	}

	index := section{title: "인덱스 생성"}
	for _, t := range newTables {
		for _, idx := range t.Indexes {
			if s := d.createIndex(t.Name, idx); s.sql != "" {
				index.stmts = append(index.stmts, s)
			}
		}
	}
	for _, td := range r.AlterTables {
		for _, idx := range td.AddIndexes {
			index.stmts = append(index.stmts, d.createIndex(td.Name, idx))
		}
	}

	// 6. 제약조건: 기존 테이블의 PK/UNIQUE/CHECK → 모든 FK (참조 대상 테이블이 모두 생성된 뒤)
	cons := section{title: "제약조건 추가 (기본키, UNIQUE, CHECK, FOREIGN KEY)"}
	var fkAdds []stmt
	for _, td := range r.AlterTables {
		if td.PrimaryKeyChanged && !d.pkInAlter() && td.Source.PrimaryKey != nil {
			cons.stmts = append(cons.stmts, d.addPrimaryKey(td.Name, td.Source.PrimaryKey))
		}
		for _, c := range td.AddConstraints {
			if c.Type == entity.ConForeign {
				fkAdds = append(fkAdds, d.addConstraint(td.Name, c))
			} else {
				cons.stmts = append(cons.stmts, d.addConstraint(td.Name, c))
			}
		}
	}
	for _, t := range newTables {
		for _, c := range t.Constraints {
			if c.Type == entity.ConForeign {
				fkAdds = append(fkAdds, d.addConstraint(t.Name, c))
			}
		}
	}
	cons.stmts = append(cons.stmts, fkAdds...)

	// 7. 코드 객체
	earlyCode := section{title: "타입, 테이블이 사용하는 함수 생성/변경"}
	code := section{title: "코드 객체 생성/교체 (의존성 순)"}
	modified := map[*entity.CodeObject]bool{}
	for _, c := range r.ModCodes {
		modified[c] = true
	}
	codes := append(append([]*entity.CodeObject{}, r.NewCodes...), r.ModCodes...)
	queued := map[*entity.CodeObject]bool{}
	for _, c := range codes {
		queued[c] = true
	}
	for _, c := range recreates {
		if !queued[c] {
			codes = append(codes, c)
		}
		delete(modified, c) // 이미 지웠으므로 새로 만들기만 한다
	}
	ordered, cyclic := orderCodes(codes, r.Source, d.codeRank)
	if len(cyclic) > 0 {
		warnings = append(warnings, "순환 참조로 의존성 순서를 확정하지 못한 코드 객체(종류 순으로 배치): "+strings.Join(cyclic, ", "))
	}
	rewrite := schemaRewriter(d, r.Source.Name, r.Target.Name)
	for _, c := range ordered {
		if extended {
			stmts := []stmt{d.createCode(c, rewrite(c.DDL))}
			if modified[c] {
				stmts = ext.replaceCode(c, r.Target.Codes[r.Target.CodeKey(c.Kind, c.Name)], rewrite(c.DDL))
			}
			if early[c] {
				earlyCode.stmts = append(earlyCode.stmts, stmts...)
			} else {
				code.stmts = append(code.stmts, stmts...)
			}
			continue
		}
		if modified[c] && d.replaceNeedsDrop(c.Kind) {
			ds := d.dropCode(c)
			ds.drop = false // 교체를 위한 삭제는 항상 실행
			code.stmts = append(code.stmts, ds)
		}
		code.stmts = append(code.stmts, d.createCode(c, rewrite(c.DDL)))
	}

	// 8. 삭제 대상: 코드 → FK → 제약/인덱스 → 컬럼 → 파티션(각 dialect 에서 처리) → 테이블 → 시퀀스
	drop := section{title: "삭제 대상 (타겟에만 존재)"}
	drops := append([]*entity.CodeObject{}, r.DropCodes...)
	sort.SliceStable(drops, func(i, j int) bool { return d.codeRank(drops[i].Kind) > d.codeRank(drops[j].Kind) })
	var types []stmt // 타입은 쓰는 테이블을 지운 뒤에 지운다
	for _, c := range drops {
		if c.Kind == entity.KindType || c.Kind == entity.KindDomain {
			types = append(types, d.dropCode(c))
			continue
		}
		drop.stmts = append(drop.stmts, d.dropCode(c))
	}
	fks, others, idxs = nil, nil, nil
	var cols []stmt
	for _, td := range r.AlterTables {
		for _, c := range td.DropConstraints {
			s := d.dropConstraint(td.Name, c)
			s.drop = true
			if c.Type == entity.ConForeign {
				fks = append(fks, s)
			} else {
				others = append(others, s)
			}
		}
		for _, idx := range td.DropIndexes {
			s := d.dropIndex(td.Name, idx)
			s.drop = true
			idxs = append(idxs, s)
		}
		for _, c := range td.DropColumns {
			cols = append(cols, d.dropColumn(td.Name, c))
		}
	}
	drop.stmts = append(drop.stmts, concat(fks, others, idxs, cols)...)
	dropTables := orderTables(r.DropTables, fold)
	for i := len(dropTables) - 1; i >= 0; i-- { // 참조하는 테이블 먼저 삭제
		drop.stmts = append(drop.stmts, d.dropTable(dropTables[i]))
	}
	for _, s := range r.DropSequences {
		drop.stmts = append(drop.stmts, d.dropSequence(s))
	}
	drop.stmts = append(drop.stmts, types...)

	warnings = append(warnings, d.warnings()...)
	return []section{setup, earlyCode, seq, predrop, create, alter, index, cons, code, drop}, warnings
}

// 스키마 이름이 다르면 코드 본문의 원본 스키마 한정자를 지워 타겟 스키마 기준으로 실행되게 한다.
func schemaRewriter(d dialect, src, tgt string) func(string) string {
	if strings.EqualFold(src, tgt) || src == "" {
		return func(s string) string { return s }
	}
	re := regexp.MustCompile(d.qualifierPattern(src))
	return func(s string) string { return re.ReplaceAllString(s, "") }
}

// 시퀀스 옵션. tgt 가 nil 이면 전체, 아니면 바뀐 옵션만 (바뀌지 않은 MINVALUE 를 다시 지정하면 oracle ORA-04007)
func seqOptions(s, tgt *entity.Sequence) string {
	var opts []string
	if tgt == nil || s.Increment != tgt.Increment {
		opts = append(opts, "INCREMENT BY "+s.Increment)
	}
	if tgt == nil || s.Min != tgt.Min {
		opts = append(opts, "MINVALUE "+s.Min)
	}
	if tgt == nil || s.Max != tgt.Max {
		opts = append(opts, "MAXVALUE "+s.Max)
	}
	if tgt == nil || s.Cache != tgt.Cache {
		if s.Cache == "0" {
			opts = append(opts, "NOCACHE")
		} else {
			opts = append(opts, "CACHE "+s.Cache)
		}
	}
	if tgt == nil || s.Cycle != tgt.Cycle {
		if s.Cycle {
			opts = append(opts, "CYCLE")
		} else {
			opts = append(opts, "NOCYCLE")
		}
	}
	return strings.Join(opts, " ")
}

// table 을 참조하는 다른 테이블의 외래키 이름
func referencingFKs(s *entity.Schema, table string) []string {
	var out []string
	for _, t := range s.Tables {
		for _, c := range t.Constraints {
			if c.Type == entity.ConForeign && c.RefSchema == "" && s.DBType.Fold(c.RefTable) == s.DBType.Fold(table) && s.DBType.Fold(t.Name) != s.DBType.Fold(table) {
				out = append(out, t.Name+"."+c.Name)
			}
		}
	}
	sort.Strings(out)
	return out
}

func concat(lists ...[]stmt) []stmt {
	var out []stmt
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}
