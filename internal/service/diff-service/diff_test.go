package diffservice

import (
	"strings"
	"testing"
	"time"

	"sqldelta/internal/config"
	"sqldelta/internal/repository/entity"
)

func TestNormalizeIgnoresCommentsWhitespaceCase(t *testing.T) {
	a := `CREATE OR REPLACE PROCEDURE p_test()
BEGIN
  -- 주석
  SELECT  id, 'Hello'   FROM ` + "`appdb`.`t_user`" + ` WHERE id > 0; /* block */
END`
	b := "create or replace procedure P_TEST ( ) begin # maria comment\n select id,'Hello' from t_user where id>0 ; end"
	na := normalize(a, entity.Maria, "appdb").text
	nb := normalize(b, entity.Maria, "otherdb").text
	if na != nb {
		t.Fatalf("expected equal\n a=%s\n b=%s", na, nb)
	}

	// 문자열 리터럴 대소문자는 구분한다
	c := strings.Replace(b, "'Hello'", "'hello'", 1)
	if normalize(c, entity.Maria, "").text == nb {
		t.Fatal("string literal case must be significant")
	}
}

func TestNormalizeOracle(t *testing.T) {
	a := `CREATE OR REPLACE FUNCTION "APP"."F_X" (p IN NUMBER) RETURN NUMBER IS
BEGIN
  RETURN p * 2; -- double
END;
/`
	b := `create or replace function f_x(P in number) return number is begin return P*2; end;`
	if x, y := normalize(a, entity.Oracle, "APP").text, normalize(b, entity.Oracle, "DEV").text; x != y {
		t.Fatalf("expected equal\n a=%s\n b=%s", x, y)
	}
	// q-quote 안의 주석 기호는 문자열로 취급
	if n := normalize(`x := q'[a -- b]';`, entity.Oracle, ""); !strings.Contains(n.text, "q'[a -- b]'") {
		t.Fatalf("q-quote broken: %s", n.text)
	}
}

func TestNormExprOuterParens(t *testing.T) {
	if normExpr("(`age` > 0)", entity.Maria) != normExpr("age>0", entity.Maria) {
		t.Fatal("outer parens should be ignored")
	}
	if normExpr("(a) + (b)", entity.Maria) == normExpr("a) + (b", entity.Maria) {
		t.Fatal("unbalanced strip")
	}
}

func mariaSchemas() (*entity.Schema, *entity.Schema) {
	src := entity.NewSchema(entity.Maria, "app")
	tgt := entity.NewSchema(entity.Maria, "app_dev")

	src.Tables["t_user"] = &entity.Table{
		Name: "t_user", Comment: "사용자",
		Columns: []*entity.Column{
			{Name: "id", Type: "int(11)", Extra: "auto_increment"},
			{Name: "name", Type: "varchar(200)", Comment: "이름"},
			{Name: "email", Type: "varchar(100)", Nullable: true},
			{Name: "status", Type: "char(1)", Default: "'Y'"},
		},
		PrimaryKey:  &entity.Constraint{Name: "PRIMARY", Type: entity.ConPrimary, Columns: []string{"id"}},
		Indexes:     []*entity.Index{{Name: "ix_user_name", Kind: "BTREE", Columns: []string{"`name`"}}},
		Constraints: []*entity.Constraint{{Name: "ck_status", Type: entity.ConCheck, Check: "`status` in ('Y','N')"}},
	}
	tgt.Tables["t_user"] = &entity.Table{
		Name: "t_user", Comment: "사용자",
		Columns: []*entity.Column{
			{Name: "ID", Type: "int(11)", Extra: "auto_increment"}, // 대소문자만 다름
			{Name: "name", Type: "varchar(100)", Comment: "이름"},
			{Name: "status", Type: "char(1)", Default: "'N'"},
			{Name: "old_col", Type: "int(11)", Nullable: true},
		},
		PrimaryKey: &entity.Constraint{Name: "PRIMARY", Type: entity.ConPrimary, Columns: []string{"id"}},
		Indexes: []*entity.Index{
			{Name: "ix_user_name", Kind: "BTREE", Columns: []string{"`name`", "`status`"}},
			{Name: "ix_only_target", Kind: "BTREE", Columns: []string{"`old_col`"}},
		},
	}

	// 새 테이블 2개: t_order 가 t_order_item 보다 먼저 생성되어야 함
	src.Tables["t_order_item"] = &entity.Table{
		Name:       "t_order_item",
		Columns:    []*entity.Column{{Name: "order_id", Type: "int(11)"}, {Name: "seq", Type: "int(11)"}},
		PrimaryKey: &entity.Constraint{Type: entity.ConPrimary, Columns: []string{"order_id", "seq"}},
		Constraints: []*entity.Constraint{{Name: "fk_item_order", Type: entity.ConForeign, Columns: []string{"order_id"},
			RefTable: "t_order", RefColumns: []string{"id"}, OnDelete: "CASCADE", OnUpdate: "RESTRICT"}},
	}
	src.Tables["t_order"] = &entity.Table{
		Name:       "t_order",
		Columns:    []*entity.Column{{Name: "id", Type: "int(11)"}, {Name: "user_id", Type: "int(11)"}, {Name: "ordered_at", Type: "date"}},
		PrimaryKey: &entity.Constraint{Type: entity.ConPrimary, Columns: []string{"id", "ordered_at"}},
		Indexes:    []*entity.Index{{Name: "ix_order_user", Kind: "BTREE", Columns: []string{"`user_id`"}}},
		Constraints: []*entity.Constraint{{Name: "fk_order_user", Type: entity.ConForeign, Columns: []string{"user_id"},
			RefTable: "t_user", RefColumns: []string{"id"}}},
		Partition: &entity.Partition{Method: "RANGE COLUMNS", Expr: "`ordered_at`", Parts: []entity.PartitionItem{
			{Name: "p2025", Value: "'2026-01-01'"}, {Name: "pmax", Value: "MAXVALUE"}}},
	}
	tgt.Tables["t_legacy"] = &entity.Table{Name: "t_legacy", Columns: []*entity.Column{{Name: "id", Type: "int(11)"}}}

	src.Sequences["seq_a"] = &entity.Sequence{Name: "seq_a", Start: "1", Increment: "1", Min: "1", Max: "9223372036854775806", Cache: "1000"}
	src.Sequences["seq_b"] = &entity.Sequence{Name: "seq_b", Start: "1", Increment: "10", Min: "1", Max: "999", Cache: "0", Cycle: true}
	tgt.Sequences["seq_b"] = &entity.Sequence{Name: "seq_b", Start: "1", Increment: "1", Min: "1", Max: "999", Cache: "0", Cycle: true}

	add := func(s *entity.Schema, kind entity.CodeKind, name, ddl string) {
		s.Codes[s.CodeKey(kind, name)] = &entity.CodeObject{Kind: kind, Name: name, DDL: ddl}
	}
	add(src, entity.KindView, "v_user", "CREATE OR REPLACE ALGORITHM=UNDEFINED SQL SECURITY DEFINER VIEW `v_user` AS select `app`.`t_user`.`id` AS `id`, f_mask(`app`.`t_user`.`name`) AS `name` from `app`.`t_user`")
	add(src, entity.KindFunction, "f_mask", "CREATE OR REPLACE FUNCTION `f_mask`(s varchar(100)) RETURNS varchar(100)\nBEGIN\n  RETURN concat(left(s,1),'***');\nEND")
	add(src, entity.KindProcedure, "p_same", "CREATE OR REPLACE PROCEDURE `p_same`()\nBEGIN\n  SELECT 1;\nEND")
	add(tgt, entity.KindProcedure, "p_same", "create or replace procedure p_same() begin -- 같은 본문\n select 1; end")
	add(src, entity.KindTrigger, "trg_user", "CREATE OR REPLACE TRIGGER `trg_user` BEFORE INSERT ON `t_user` FOR EACH ROW SET NEW.status = 'Y'")
	add(tgt, entity.KindTrigger, "trg_user", "CREATE OR REPLACE TRIGGER `trg_user` BEFORE INSERT ON `t_user` FOR EACH ROW SET NEW.status = 'N'")
	add(tgt, entity.KindEvent, "ev_old", "CREATE OR REPLACE EVENT `ev_old` ON SCHEDULE EVERY 1 DAY DO DELETE FROM t_legacy")
	return src, tgt
}

func render(r *Result, dropMode string) string {
	s, _ := Render(r, scriptMeta{Source: "src", Target: "tgt", DropMode: dropMode, GeneratedAt: time.Date(2026, 12, 15, 9, 0, 0, 0, time.Local)})
	return s
}

func TestCompareMaria(t *testing.T) {
	src, tgt := mariaSchemas()
	r := Compare(src, tgt)

	if len(r.NewTables) != 2 || len(r.DropTables) != 1 || len(r.AlterTables) != 1 {
		t.Fatalf("tables: new=%d drop=%d alter=%d", len(r.NewTables), len(r.DropTables), len(r.AlterTables))
	}
	td := r.AlterTables[0]
	if len(td.AddColumns) != 1 || td.AddColumns[0].Column.Name != "email" || td.AddColumns[0].After != "name" {
		t.Fatalf("add columns: %+v", td.AddColumns)
	}
	if len(td.ModColumns) != 2 {
		t.Fatalf("mod columns: %d", len(td.ModColumns))
	}
	for _, ch := range td.ModColumns {
		switch ch.Source.Name {
		case "name":
			if !ch.Type || ch.Default || ch.Nullable || ch.Comment {
				t.Fatalf("name change flags: %+v", ch)
			}
		case "status":
			if !ch.Default || ch.Type {
				t.Fatalf("status change flags: %+v", ch)
			}
		}
	}
	if len(td.DropColumns) != 1 || len(td.ModIndexes) != 1 || len(td.DropIndexes) != 1 || len(td.AddConstraints) != 1 {
		t.Fatalf("drop cols=%d mod idx=%d drop idx=%d add cons=%d", len(td.DropColumns), len(td.ModIndexes), len(td.DropIndexes), len(td.AddConstraints))
	}
	if len(r.NewSequences) != 1 || len(r.AlterSequences) != 1 {
		t.Fatal("sequences")
	}
	// p_same 은 공백/주석/대소문자만 달라 동일, trg_user 만 변경
	if len(r.NewCodes) != 2 || len(r.ModCodes) != 1 || r.ModCodes[0].Name != "trg_user" || len(r.DropCodes) != 1 {
		t.Fatalf("codes new=%d mod=%d drop=%d", len(r.NewCodes), len(r.ModCodes), len(r.DropCodes))
	}
}

func TestRenderMariaOrder(t *testing.T) {
	src, tgt := mariaSchemas()
	out := render(Compare(src, tgt), config.DropComment)
	t.Log("\n" + out)

	// 실행 순서 검증
	order := []string{
		"CREATE SEQUENCE `seq_a` START WITH 1",
		"ALTER SEQUENCE `seq_b` INCREMENT BY 10;",
		"DROP INDEX `ix_user_name` ON `t_user`;",
		"CREATE TABLE `t_order` (",
		"CREATE TABLE `t_order_item` (",
		"ADD COLUMN `email` varchar(100) NULL AFTER `name`",
		"MODIFY COLUMN `name` varchar(200) NOT NULL COMMENT '이름' /* type varchar(100) -> varchar(200) */",
		"CREATE INDEX `ix_order_user` ON `t_order` (`user_id`);",
		"CREATE INDEX `ix_user_name` ON `t_user` (`name`);",
		"ALTER TABLE `t_user` ADD CONSTRAINT `ck_status` CHECK (`status` in ('Y','N'));",
		"ADD CONSTRAINT `fk_order_user` FOREIGN KEY",
		"CREATE OR REPLACE FUNCTION `f_mask`",
		"CREATE OR REPLACE ALGORITHM=UNDEFINED SQL SECURITY DEFINER VIEW `v_user` AS select `t_user`.`id`",
		"CREATE OR REPLACE TRIGGER `trg_user`",
		"-- DROP EVENT `ev_old`;",
		"-- DROP INDEX `ix_only_target` ON `t_user`;",
		"-- ALTER TABLE `t_user` DROP COLUMN `old_col`;",
		"-- DROP TABLE `t_legacy`;",
	}
	pos := 0
	for _, want := range order {
		i := strings.Index(out[pos:], want)
		if i < 0 {
			t.Fatalf("missing or out of order: %q", want)
		}
		pos += i + len(want)
	}

	for _, must := range []string{
		"PARTITION BY RANGE COLUMNS(`ordered_at`) (\n  PARTITION `p2025` VALUES LESS THAN ('2026-01-01'),\n  PARTITION `pmax` VALUES LESS THAN (MAXVALUE)\n)",
		"DELIMITER $$\nCREATE OR REPLACE FUNCTION",
		"ON DELETE CASCADE;",
	} {
		if !strings.Contains(out, must) {
			t.Fatalf("missing %q", must)
		}
	}
	if strings.Contains(out, "p_same") {
		t.Fatal("p_same should be identical")
	}
	if strings.Contains(out, "ON UPDATE RESTRICT") {
		t.Fatal("default RESTRICT should be omitted")
	}

	exec := render(Compare(src, tgt), config.DropExecute)
	if !strings.Contains(exec, "\nDROP TABLE `t_legacy`;") {
		t.Fatal("execute mode should emit active drop")
	}
}

func TestMariaAutoIncrementInlineIndex(t *testing.T) {
	src := entity.NewSchema(entity.Maria, "a")
	tgt := entity.NewSchema(entity.Maria, "a")
	idx := &entity.Index{Name: "ix_id", Unique: true, Kind: "BTREE", Columns: []string{"`id`"}}
	src.Tables["t"] = &entity.Table{Name: "t",
		Columns: []*entity.Column{{Name: "id", Type: "int(11)", Extra: "auto_increment"}, {Name: "code", Type: "varchar(10)"}},
		Indexes: []*entity.Index{idx}}
	out := render(Compare(src, tgt), config.DropComment)
	if !strings.Contains(out, "  UNIQUE KEY `ix_id` (`id`)\n)") || strings.Contains(out, "CREATE UNIQUE INDEX `ix_id`") {
		t.Fatalf("auto_increment key must be inline:\n%s", out)
	}
}

func TestMariaPartitionAppend(t *testing.T) {
	src := entity.NewSchema(entity.Maria, "a")
	tgt := entity.NewSchema(entity.Maria, "a")
	mk := func(parts ...string) *entity.Table {
		p := &entity.Partition{Method: "RANGE", Expr: "year(`dt`)"}
		for _, n := range parts {
			p.Parts = append(p.Parts, entity.PartitionItem{Name: n, Value: strings.TrimPrefix(n, "p")})
		}
		return &entity.Table{Name: "t", Columns: []*entity.Column{{Name: "dt", Type: "date"}}, Partition: p}
	}
	src.Tables["t"] = mk("p2024", "p2025", "p2026")
	tgt.Tables["t"] = mk("p2023", "p2024", "p2025")
	out := render(Compare(src, tgt), config.DropComment)
	if !strings.Contains(out, "ALTER TABLE `t` ADD PARTITION (\n  PARTITION `p2026` VALUES LESS THAN (2026)\n);") ||
		!strings.Contains(out, "-- ALTER TABLE `t` DROP PARTITION `p2023`;") {
		t.Fatalf("partition append:\n%s", out)
	}
}

func TestOracleAttributeModify(t *testing.T) {
	src := entity.NewSchema(entity.Oracle, "APP")
	tgt := entity.NewSchema(entity.Oracle, "APP_DEV")
	src.Tables["T_USER"] = &entity.Table{Name: "T_USER", Columns: []*entity.Column{
		{Name: "ID", Type: "NUMBER(10)"},
		{Name: "NAME", Type: "VARCHAR2(200 BYTE)", Nullable: true},
		{Name: "REG_DT", Type: "DATE", Default: "SYSDATE"},
		{Name: "NOTE", Type: "VARCHAR2(10 BYTE)", Nullable: true, Comment: "비고"},
	},
		PrimaryKey: &entity.Constraint{Name: "SYS_C001", Type: entity.ConPrimary, Columns: []string{"ID"}, SystemNamed: true},
		Constraints: []*entity.Constraint{
			{Name: "SYS_C002", Type: entity.ConCheck, Check: `"ID" > 0`, SystemNamed: true},
		},
		Indexes: []*entity.Index{{Name: "IX_NAME", Kind: "NORMAL", Columns: []string{`UPPER("NAME")`}, Local: false}},
	}
	tgt.Tables["T_USER"] = &entity.Table{Name: "T_USER", Columns: []*entity.Column{
		{Name: "ID", Type: "NUMBER(10)"},
		{Name: "NAME", Type: "VARCHAR2(100 BYTE)"},
		{Name: "REG_DT", Type: "DATE", Default: "sysdate  "},
	},
		PrimaryKey: &entity.Constraint{Name: "SYS_C999", Type: entity.ConPrimary, Columns: []string{"ID"}, SystemNamed: true},
		Constraints: []*entity.Constraint{
			{Name: "SYS_C998", Type: entity.ConCheck, Check: `("ID">0)`, SystemNamed: true},
		},
		Indexes: []*entity.Index{{Name: "IX_NAME", Kind: "NORMAL", Columns: []string{`UPPER("NAME")`}}},
	}
	src.Codes[src.CodeKey(entity.KindPackageBody, "PKG")] = &entity.CodeObject{Kind: entity.KindPackageBody, Name: "PKG", DDL: "CREATE OR REPLACE PACKAGE BODY pkg IS PROCEDURE run IS BEGIN NULL; END; END;"}
	src.Codes[src.CodeKey(entity.KindPackage, "PKG")] = &entity.CodeObject{Kind: entity.KindPackage, Name: "PKG", DDL: "CREATE OR REPLACE PACKAGE pkg IS PROCEDURE run; END;"}
	src.Codes[src.CodeKey(entity.KindJob, "JOB_RUN")] = &entity.CodeObject{Kind: entity.KindJob, Name: "JOB_RUN", DDL: "BEGIN\n  DBMS_SCHEDULER.CREATE_JOB(job_name => 'JOB_RUN', job_type => 'PLSQL_BLOCK', job_action => 'BEGIN pkg.run; END;', repeat_interval => 'FREQ=DAILY', enabled => TRUE);\nEND;"}
	tgt.Codes[tgt.CodeKey(entity.KindJob, "JOB_RUN")] = &entity.CodeObject{Kind: entity.KindJob, Name: "JOB_RUN", DDL: "BEGIN\n  DBMS_SCHEDULER.CREATE_JOB(job_name => 'JOB_RUN', job_type => 'PLSQL_BLOCK', job_action => 'BEGIN pkg.run; END;', repeat_interval => 'FREQ=HOURLY', enabled => TRUE);\nEND;"}

	r := Compare(src, tgt)
	out := render(r, config.DropComment)
	t.Log("\n" + out)

	td := r.AlterTables[0]
	if td.PrimaryKeyChanged || len(td.ModConstraints) != 0 || len(td.AddConstraints) != 0 || len(td.ModIndexes) != 0 {
		t.Fatalf("system-named constraints should match by definition: %+v", td)
	}
	for _, want := range []string{
		// NAME: 타입 + NULL 허용만 변경 (기본값은 그대로)
		`ALTER TABLE "T_USER" MODIFY ("NAME" VARCHAR2(200 BYTE) NULL);`,
		`ALTER TABLE "T_USER" ADD (` + "\n" + `  "NOTE" VARCHAR2(10 BYTE)` + "\n);",
		`COMMENT ON COLUMN "T_USER"."NOTE" IS '비고';`,
		"CREATE OR REPLACE PACKAGE pkg IS PROCEDURE run; END;\n/",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q", want)
		}
	}
	if strings.Contains(out, `"REG_DT"`) {
		t.Fatal("REG_DT default differs only in case/space")
	}
	// 패키지 명세 → 본문, 잡은 삭제 후 생성
	if strings.Index(out, "PACKAGE pkg") > strings.Index(out, "PACKAGE BODY pkg") {
		t.Fatal("package spec must precede body")
	}
	dropJob := strings.Index(out, "\nBEGIN\n  DBMS_SCHEDULER.DROP_JOB(job_name => 'JOB_RUN', force => TRUE);\nEND;\n/")
	if dropJob < 0 || dropJob > strings.Index(out, "FREQ=DAILY") {
		t.Fatal("modified job must be dropped (active) before re-create")
	}
}

func TestTopoSortCycle(t *testing.T) {
	ordered, cyclic := topoSort([]string{"a", "b", "c"}, map[string][]string{"a": {"b"}, "b": {"a"}}, func(string) int { return 0 })
	if len(ordered) != 3 || ordered[0] != "c" || len(cyclic) != 2 {
		t.Fatalf("ordered=%v cyclic=%v", ordered, cyclic)
	}
}

func TestChanges(t *testing.T) {
	src, tgt := mariaSchemas()
	got := map[string]string{}
	for _, c := range Changes(Compare(src, tgt)) {
		got[c.Action+" "+c.Kind+" "+c.Table+"."+c.Name] = c.Detail
	}
	want := map[string]string{
		"alter COLUMN t_user.name":           "타입 varchar(100) → varchar(200)",
		"alter COLUMN t_user.status":         "기본값 'N' → 'Y'",
		"alter INDEX t_user.ix_user_name":    "(`name`)",
		"create CONSTRAINT t_user.ck_status": "CHECK (`status` in ('Y','N'))",
		"drop COLUMN t_user.old_col":         "int(11)",
		"alter SEQUENCE .seq_b":              "INCREMENT BY 10",
		"alter TRIGGER .trg_user":            "본문 변경",
		"drop EVENT .ev_old":                 "",
		"create TABLE .t_order":              "컬럼 3개",
	}
	for k, v := range want {
		if d, ok := got[k]; !ok || d != v {
			t.Errorf("%s: got %q (present=%v), want %q", k, d, ok, v)
		}
	}
}

func TestOracleTablespaces(t *testing.T) {
	src := entity.NewSchema(entity.Oracle, "APP")
	tgt := entity.NewSchema(entity.Oracle, "APP_DEV")
	src.Tables["T_NEW"] = &entity.Table{Name: "T_NEW",
		Columns:     []*entity.Column{{Name: "ID", Type: "NUMBER(10)"}, {Name: "CODE", Type: "VARCHAR2(10 BYTE)"}, {Name: "DT", Type: "DATE"}},
		PrimaryKey:  &entity.Constraint{Name: "PK_NEW", Type: entity.ConPrimary, Columns: []string{"ID", "DT"}},
		Constraints: []*entity.Constraint{{Name: "UK_NEW", Type: entity.ConUnique, Columns: []string{"CODE", "DT"}}},
		Indexes:     []*entity.Index{{Name: "IX_NEW_DT", Kind: "NORMAL", Columns: []string{`"DT"`}, Local: true}},
		Partition:   &entity.Partition{Method: "RANGE", Expr: `"DT"`, Parts: []entity.PartitionItem{{Name: "P1", Value: "MAXVALUE"}}},
	}
	old := &entity.Table{Name: "T_OLD", Columns: []*entity.Column{{Name: "ID", Type: "NUMBER(10)"}}}
	src.Tables["T_OLD"] = &entity.Table{Name: "T_OLD", Columns: old.Columns,
		Indexes: []*entity.Index{{Name: "IX_OLD", Kind: "NORMAL", Columns: []string{`"ID"`}}}}
	tgt.Tables["T_OLD"] = old

	r := Compare(src, tgt)
	meta := scriptMeta{Source: "src", Target: "tgt", DropMode: config.DropComment, GeneratedAt: time.Date(2026, 12, 16, 9, 0, 0, 0, time.Local)}

	// 지정하지 않으면 TABLESPACE 절이 없다
	if s, _ := Render(r, meta); strings.Contains(s, "TABLESPACE") {
		t.Fatalf("no tablespace expected:\n%s", s)
	}

	meta.Tablespaces = config.Tablespaces{Table: "APP_DATA", Index: "APP_IDX"}
	s, _ := Render(r, meta)
	t.Log("\n" + s)
	for _, want := range []string{
		`-- 테이블스페이스: 테이블 APP_DATA / 인덱스 APP_IDX (새로 만드는 객체에만 적용)`,
		`CONSTRAINT "PK_NEW" PRIMARY KEY ("ID", "DT") USING INDEX TABLESPACE APP_IDX`,
		`CONSTRAINT "UK_NEW" UNIQUE ("CODE", "DT") USING INDEX TABLESPACE APP_IDX`,
		")\nTABLESPACE APP_DATA\nPARTITION BY RANGE",
		`CREATE INDEX "IX_NEW_DT" ON "T_NEW" ("DT") TABLESPACE APP_IDX LOCAL;`,
		`CREATE INDEX "IX_OLD" ON "T_OLD" ("ID") TABLESPACE APP_IDX;`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q", want)
		}
	}

	// 인덱스만 지정
	meta.Tablespaces = config.Tablespaces{Index: "APP_IDX"}
	s, _ = Render(r, meta)
	if strings.Contains(s, "\nTABLESPACE ") || !strings.Contains(s, "테이블 (계정 기본값) / 인덱스 APP_IDX") {
		t.Errorf("index only:\n%s", s)
	}

	// maria 는 무시하고 주의 사항을 남긴다
	ms, mt := mariaSchemas()
	meta.Tablespaces = config.Tablespaces{Table: "X"}
	s, warns := Render(Compare(ms, mt), meta)
	if strings.Contains(s, "TABLESPACE X") || !strings.Contains(strings.Join(warns, "\n"), "Oracle, Tibero 에서만") {
		t.Errorf("maria should ignore tablespaces: %v", warns)
	}
}

func TestTablespaceValidate(t *testing.T) {
	ok := config.Tablespaces{Table: " app_data ", Index: "IDX$1#"}.Normalize()
	if ok.Table != "APP_DATA" || ok.Validate() != nil {
		t.Fatalf("valid: %+v %v", ok, ok.Validate())
	}
	for _, bad := range []string{"1ABC", "A B", `"X"`, "X;DROP", "가나"} {
		if (config.Tablespaces{Table: bad}).Validate() == nil {
			t.Errorf("%q should be invalid", bad)
		}
	}
}

func TestOracleUniqueIndexName(t *testing.T) {
	uk := func(idx string, unique bool, cols ...string) *entity.Constraint {
		c := &entity.Constraint{Name: "UK_CODE", Type: entity.ConUnique, Columns: []string{"CODE"}}
		if idx != "" {
			c.Index = &entity.Index{Name: idx, Unique: unique, Kind: "NORMAL", Columns: cols}
		}
		return c
	}
	table := func(con *entity.Constraint) *entity.Table {
		return &entity.Table{Name: "T", Columns: []*entity.Column{{Name: "CODE", Type: "VARCHAR2(10 BYTE)"}, {Name: "DT", Type: "DATE"}}, Constraints: []*entity.Constraint{con}}
	}
	run := func(src, tgt *entity.Constraint) (*Result, string) {
		s, g := entity.NewSchema(entity.Oracle, "APP"), entity.NewSchema(entity.Oracle, "APP_DEV")
		s.Tables["T"], g.Tables["T"] = table(src), table(tgt)
		r := Compare(s, g)
		return r, render(r, config.DropComment)
	}

	if r, _ := run(uk("UX_CODE", true, `"CODE"`), uk("UX_CODE", true, `"CODE"`)); !r.Empty() {
		t.Fatalf("same index name should not differ")
	}
	if r, _ := run(uk("", true), uk("", true)); !r.Empty() {
		t.Fatalf("default index should not differ")
	}

	// 이름만 다름: 제약은 그대로 두고 인덱스 이름만 바꾼다
	r, out := run(uk("UX_CODE", true, `"CODE"`), uk("", true))
	if !strings.Contains(out, `ALTER INDEX "UK_CODE" RENAME TO "UX_CODE";`) || strings.Contains(out, "DROP CONSTRAINT") {
		t.Errorf("rename to custom:\n%s", out)
	}
	if ch := Changes(r); len(ch) != 1 || ch[0].Kind != "INDEX" || ch[0].Action != ActionAlter || !strings.Contains(ch[0].Detail, "UK_CODE → UX_CODE") {
		t.Errorf("change list: %+v", ch)
	}
	_, out = run(uk("", true), uk("UX_OLD", true, `"CODE"`))
	if !strings.Contains(out, `ALTER INDEX "UX_OLD" RENAME TO "UK_CODE";`) {
		t.Errorf("rename to default:\n%s", out)
	}

	// 구성이 다름(UNIQUE 아닌 두 컬럼 인덱스): 제약 삭제 후 USING INDEX (CREATE ...) 로 재생성
	_, out = run(uk("IX_CODE_DT", false, `"CODE"`, `"DT"`), uk("", true))
	for _, want := range []string{
		`ALTER TABLE "T" DROP CONSTRAINT "UK_CODE";`,
		`ALTER TABLE "T" ADD CONSTRAINT "UK_CODE" UNIQUE ("CODE") USING INDEX (CREATE INDEX "IX_CODE_DT" ON "T" ("CODE", "DT"));`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q\n%s", want, out)
		}
	}
	_, out = run(uk("", true), uk("IX_CODE_DT", false, `"CODE"`, `"DT"`))
	if !strings.Contains(out, `ALTER TABLE "T" DROP CONSTRAINT "UK_CODE" DROP INDEX;`) ||
		!strings.Contains(out, `ALTER TABLE "T" ADD CONSTRAINT "UK_CODE" UNIQUE ("CODE");`) {
		t.Errorf("target-only index:\n%s", out)
	}
}

func TestOraclePrimaryKeyIndexName(t *testing.T) {
	pk := func(name, idx string, unique bool, cols ...string) *entity.Constraint {
		c := &entity.Constraint{Name: name, Type: entity.ConPrimary, Columns: []string{"ID"}, SystemNamed: strings.HasPrefix(name, "SYS_")}
		if idx != "" {
			c.Index = &entity.Index{Name: idx, Unique: unique, Kind: "NORMAL", Columns: cols}
		}
		return c
	}
	run := func(src, tgt *entity.Constraint) (*Result, string, []string) {
		s, g := entity.NewSchema(entity.Oracle, "APP"), entity.NewSchema(entity.Oracle, "APP_DEV")
		cols := func() []*entity.Column {
			return []*entity.Column{{Name: "ID", Type: "NUMBER(10)"}, {Name: "DT", Type: "DATE"}}
		}
		s.Tables["T"] = &entity.Table{Name: "T", Columns: cols(), PrimaryKey: src}
		g.Tables["T"] = &entity.Table{Name: "T", Columns: cols(), PrimaryKey: tgt}
		// 타겟에서 T 의 PK 를 참조하는 FK
		g.Tables["C"] = &entity.Table{Name: "C", Columns: []*entity.Column{{Name: "T_ID", Type: "NUMBER(10)"}},
			Constraints: []*entity.Constraint{{Name: "FK_C_T", Type: entity.ConForeign, Columns: []string{"T_ID"}, RefTable: "T", RefColumns: []string{"ID"}}}}
		s.Tables["C"] = g.Tables["C"]
		r := Compare(s, g)
		out, warns := Render(r, scriptMeta{Source: "s", Target: "t", DropMode: config.DropComment, GeneratedAt: time.Now()})
		return r, out, warns
	}

	if r, _, _ := run(pk("PK_T", "PX_T", true, `"ID"`), pk("PK_T", "PX_T", true, `"ID"`)); !r.Empty() {
		t.Fatal("same pk index should not differ")
	}
	// 이름만 다름 → RENAME, PK 는 건드리지 않음
	_, out, _ := run(pk("PK_T", "PX_T", true, `"ID"`), pk("PK_T", "", true))
	if !strings.Contains(out, `ALTER INDEX "PK_T" RENAME TO "PX_T";`) || strings.Contains(out, "DROP PRIMARY KEY") {
		t.Errorf("pk rename:\n%s", out)
	}
	// 시스템 이름 PK: 기본 인덱스로 돌아갈 때는 타겟 제약 이름으로
	_, out, _ = run(pk("SYS_C001", "", true), pk("SYS_C999", "PX_T", true, `"ID"`))
	if !strings.Contains(out, `ALTER INDEX "PX_T" RENAME TO "SYS_C999";`) {
		t.Errorf("system pk rename:\n%s", out)
	}
	// 구성이 다름 → PK 재생성 + FK 참조 주의
	_, out, warns := run(pk("PK_T", "IX_T_ID_DT", false, `"ID"`, `"DT"`), pk("PK_T", "", true))
	for _, want := range []string{
		`ALTER TABLE "T" DROP PRIMARY KEY;`,
		`ALTER TABLE "T" ADD CONSTRAINT "PK_T" PRIMARY KEY ("ID") USING INDEX (CREATE INDEX "IX_T_ID_DT" ON "T" ("ID", "DT"));`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q\n%s", want, out)
		}
	}
	if !strings.Contains(strings.Join(warns, "\n"), "C.FK_C_T") {
		t.Errorf("fk warning missing: %v", warns)
	}
	_, out, _ = run(pk("PK_T", "", true), pk("PK_T", "IX_T_ID_DT", false, `"ID"`, `"DT"`))
	if !strings.Contains(out, `ALTER TABLE "T" DROP PRIMARY KEY DROP INDEX;`) {
		t.Errorf("drop pk with index:\n%s", out)
	}
}

func TestExtractRender(t *testing.T) {
	src, _ := mariaSchemas()
	r := Compare(src, entity.NewSchema(entity.Maria, ""))
	out, _ := Render(r, scriptMeta{Source: "maria root@h/app", Extract: true, DropMode: config.DropComment, GeneratedAt: time.Date(2026, 12, 17, 9, 0, 0, 0, time.Local)})
	for _, want := range []string{"-- sqldelta 스키마 DDL 추출", "-- 추출 대상 : maria root@h/app", "--   TABLE          3"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q\n%s", want, out)
		}
	}
	for _, bad := range []string{"`app`.", "DROP ", "대상(TARGET)", "삭제 처리"} {
		if strings.Contains(out, bad) {
			t.Errorf("unexpected %q\n%s", bad, out)
		}
	}
}

// 추출한 정의 형태(pg_get_*)로 만든 두 스키마를 비교한 스크립트의 문장과 순서
func TestPostgresScript(t *testing.T) {
	build := func(name, nameType string, labels []string, viewHeader string) *entity.Schema {
		s := entity.NewSchema(entity.Postgres, name)
		s.Tables["t"] = &entity.Table{Name: "t", Columns: []*entity.Column{
			{Name: "id", Type: "integer", Default: "nextval('t_id_seq'::regclass)", OwnedSeq: "t_id_seq"},
			{Name: "name", Type: nameType, Nullable: true, Default: "'a'::text"},
		}, PrimaryKey: &entity.Constraint{Name: "t_pkey", Type: entity.ConPrimary, Columns: []string{"id"}, Def: "PRIMARY KEY (id)"}}
		s.Sequences["t_id_seq"] = &entity.Sequence{Name: "t_id_seq", Type: "integer", Start: "1", Increment: "1", Min: "1", Max: "2147483647", Cache: "1"}
		add := func(c *entity.CodeObject) { s.Codes[s.CodeKey(c.Kind, c.Name)] = c }
		add(&entity.CodeObject{Kind: entity.KindType, Name: "st", DDL: `CREATE TYPE "st" AS ENUM ('` + strings.Join(labels, "', '") + `')`, Labels: labels})
		add(&entity.CodeObject{Kind: entity.KindView, Name: "v", Header: viewHeader, DDL: "CREATE OR REPLACE VIEW \"v\" AS\n SELECT name FROM t"})
		add(&entity.CodeObject{Kind: entity.KindView, Name: "v2", Header: "name text", DDL: "CREATE OR REPLACE VIEW \"v2\" AS\n SELECT name FROM v"})
		add(&entity.CodeObject{Kind: entity.KindFunction, Name: "f(integer)", Base: "f", Header: "a integer -> integer",
			DDL: "CREATE OR REPLACE FUNCTION " + name + ".f(a integer)\n RETURNS integer\n LANGUAGE sql\nAS $function$ select a $function$"})
		add(&entity.CodeObject{Kind: entity.KindTrigger, Name: "f ON t", Base: "f", Table: "t", DDL: "CREATE TRIGGER f BEFORE UPDATE ON t FOR EACH ROW EXECUTE FUNCTION f()"})
		return s
	}
	src := build("app", "character varying(50)", []string{"new", "paid", "done"}, "name character varying(50)")
	if r := Compare(src, build("app_dev", "character varying(50)", []string{"new", "paid", "done"}, "name character varying(50)")); !r.Empty() {
		t.Fatalf("스키마 이름만 다르면 차이가 없어야 한다: %+v", Changes(r))
	}

	out := render(Compare(src, build("app_dev", "character varying(30)", []string{"paid", "done"}, "name character varying(30)")), config.DropComment)
	last := -1
	for _, want := range []string{
		`SET search_path TO "app_dev";`,
		`ALTER TYPE "st" ADD VALUE 'new' BEFORE 'paid';`,
		`DROP VIEW "v2";`,
		`DROP VIEW "v";`,
		`ALTER TABLE "t" ALTER COLUMN "name" DROP DEFAULT;`,
		`ALTER TABLE "t" ALTER COLUMN "name" TYPE character varying(50) USING "name"::character varying(50);`,
		`ALTER TABLE "t" ALTER COLUMN "name" SET DEFAULT 'a'::text;`,
		`CREATE OR REPLACE VIEW "v" AS`,
		`CREATE OR REPLACE VIEW "v2" AS`,
	} {
		i := strings.Index(out, want)
		if i <= last {
			t.Errorf("%q 가 없거나 순서가 다르다\n%s", want, out)
		}
		last = i
	}

	// 값 삭제는 자동 변환하지 않는다
	out = render(Compare(src, build("app_dev", "character varying(50)", []string{"new", "old", "done"}, "name character varying(50)")), config.DropComment)
	if strings.Contains(out, "ADD VALUE") || !strings.Contains(out, "자동 변환하지 않습니다") {
		t.Errorf("enum 값 삭제:\n%s", out)
	}

	// 추출: 스키마 이름이 없고, 함수가 같은 이름의 트리거보다 먼저 나온다
	out = render(Compare(src, entity.NewSchema(entity.Postgres, "")), config.DropComment)
	if strings.Contains(out, "app.f") || strings.Contains(out, "search_path TO") || !strings.Contains(out, `ALTER SEQUENCE "t_id_seq" OWNED BY "t"."id";`) ||
		strings.Index(out, "FUNCTION f(a integer)") > strings.Index(out, "CREATE TRIGGER f") {
		t.Errorf("extract:\n%s", out)
	}
}

func TestTiberoPartitionChanges(t *testing.T) {
	build := func(p *entity.Partition) *entity.Schema {
		s := entity.NewSchema(entity.Tibero, "APP")
		s.Tables["T"] = &entity.Table{Name: "T", Columns: []*entity.Column{{Name: "ID", Type: "NUMBER"}}, Partition: p}
		return s
	}
	hash := func(n int) *entity.Partition {
		return &entity.Partition{Method: "HASH", Expr: `"ID"`, Parts: make([]entity.PartitionItem, n)}
	}
	for name, r := range map[string]*Result{
		"재분할":     Compare(build(hash(2)), build(nil)),
		"HASH 개수": Compare(build(hash(4)), build(hash(2))),
	} {
		if out := render(r, config.DropComment); strings.Contains(out, "\nALTER TABLE") || !strings.Contains(out, "자동 변환하지 않습니다") {
			t.Errorf("%s:\n%s", name, out)
		}
	}
	// 새 테이블과 TABLESPACE 는 oracle 과 같은 문법
	r := Compare(build(hash(2)), entity.NewSchema(entity.Tibero, ""))
	out, _ := Render(r, scriptMeta{DropMode: config.DropComment, Tablespaces: config.Tablespaces{Table: "TS"}})
	if !strings.Contains(out, "TABLESPACE TS\nPARTITION BY HASH (\"ID\") PARTITIONS 2") {
		t.Error(out)
	}
}
